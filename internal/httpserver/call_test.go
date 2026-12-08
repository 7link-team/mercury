package httpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/rtc"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

type testRTC string

func (f testRTC) Issue(_ context.Context, room, participant string, expiry time.Time) (rtc.Credentials, error) {
	return rtc.Credentials{Token: string(f) + "/" + room + "/" + participant}, nil
}

func TestCallMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := storage.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tenant := strings.ToLower(rand.Text())
	first, second := rtc.Ref{Provider: "alpha", Version: "v1"}, rtc.Ref{Provider: "beta", Version: "v2"}
	controllers := map[rtc.Ref]rtc.Adapter{first: testRTC("alpha"), second: testRTC("beta")}
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	service := support.New(db)
	service.SetIDSource(runtime.IDs)
	agent, err := service.Provision(ctx, tenant, "Voice test")
	if err != nil {
		t.Fatal(err)
	}
	extraToken := rand.Text() + rand.Text()[:17]
	extraHash := sha256.Sum256([]byte(extraToken))
	if _, err := db.ExecContext(ctx, "INSERT INTO chat_sessions (token_hash, tenant_id, actor_id, expires_at) SELECT ?, tenant_id, actor_id, expires_at FROM chat_sessions WHERE actor_id = ?", extraHash[:], agent.ActorID); err != nil {
		t.Fatal(err)
	}
	guest, err := service.OpenGuest(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	outsider, err := service.Provision(ctx, strings.ToLower(rand.Text()), "Other tenant")
	if err != nil {
		t.Fatal(err)
	}
	deliveries := make(chan support.PushNotification, 8)
	provider := testPushProvider(func(_ string, event support.PushNotification) support.PushResult {
		deliveries <- event
		return support.PushAccepted
	})
	initAPI := func(ref rtc.Ref) http.Handler {
		var ready atomic.Bool
		chat := support.New(db)
		chat.SetIDSource(runtime.IDs)
		chat.ConfigurePush(nil, provider)
		if ref.Provider != "" {
			registry, err := rtc.NewRegistry(controllers, map[string]rtc.Ref{tenant: ref})
			if err != nil {
				t.Fatal(err)
			}
			chat.ConfigureRTC(registry)
		}
		return handler(&ready, chat)
	}
	disabled, original, switched := initAPI(rtc.Ref{}), initAPI(first), initAPI(second)
	check := func(api http.Handler, method, path, token, body string, status int, out any) {
		t.Helper()
		result := chatRequest(api, method, path, token, body)
		if result.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, result.Code, status, result.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(result.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var voice struct{ Voice bool }
	check(disabled, "GET", "/v1/capabilities", guest.Token, "", 200, &voice)
	if voice.Voice {
		t.Fatal("voice enabled without registry")
	}
	check(original, "GET", "/v1/capabilities", outsider.Token, "", 200, &voice)
	if voice.Voice {
		t.Fatal("voice enabled in other tenant")
	}
	check(original, "GET", "/v1/capabilities", guest.Token, "", 200, &voice)
	if !voice.Voice {
		t.Fatal("voice capability disabled")
	}

	var room support.Conversation
	check(original, "POST", "/v1/conversations", guest.Token, `{"request_key":"room","subject":"Voice"}`, 200, &room)
	roomPath := "/v1/conversations/" + room.ID.String()
	path := roomPath + "/calls"
	const request = `{"request_key":"first-call"}`
	check(original, "POST", path, guest.Token, request, 409, nil)
	check(original, "POST", roomPath+"/claim", agent.Token, "", 200, nil)
	check(disabled, "POST", path, guest.Token, request, 503, nil)
	check(original, "GET", path+"/latest", guest.Token, "", 404, nil)
	check(original, "PUT", "/v1/devices/target/fcm", agent.Token, `{"token":"`+rand.Text()+`"}`, 200, nil)
	check(original, "PUT", "/v1/devices/source/fcm", guest.Token, `{"token":"`+rand.Text()+`"}`, 200, nil)
	var call, current support.Call
	check(original, "POST", path, guest.Token, request, 200, &call)
	check(switched, "POST", path, guest.Token, request, 200, &current)
	if call != current || call.Provider != first || call.State != "ringing" {
		t.Fatalf("call identity not pinned: %+v vs %+v", call, current)
	}
	check(switched, "POST", path, guest.Token, `{"request_key":"parallel"}`, 409, nil)
	check(switched, "GET", path+"/latest", agent.Token, "", 200, &current)
	if current.ID != call.ID {
		t.Fatal("callee missing invitation")
	}
	var active []support.Call
	check(switched, "GET", "/v1/calls", agent.Token, "", 200, &active)
	if len(active) != 1 || active[0].ID != call.ID {
		t.Fatalf("unexpected callee invitations: %+v", active)
	}
	check(switched, "GET", "/v1/calls", outsider.Token, "", 200, &active)
	if len(active) != 0 {
		t.Fatalf("cross-tenant invitations visible: %+v", active)
	}

	action, credentials := path+"/"+call.ID.String()+"/state", path+"/"+call.ID.String()+"/credentials"
	check(original, "POST", credentials, guest.Token, "", 409, nil)
	check(original, "POST", action, guest.Token, `{"action":"accept"}`, 403, nil)
	check(original, "POST", action, outsider.Token, `{"action":"accept"}`, 404, nil)
	type outcome struct {
		token  string
		result int
	}
	answers := make(chan outcome, 2)
	start := make(chan struct{})
	for _, token := range []string{agent.Token, extraToken} {
		go func() {
			<-start
			result := chatRequest(switched, "POST", action, token, `{"action":"accept"}`)
			answers <- outcome{token, result.Code}
		}()
	}
	close(start)
	winner, rejected := <-answers, <-answers
	if winner.result == 409 {
		winner, rejected = rejected, winner
	}
	if winner.result != 200 || rejected.result != 409 {
		t.Fatalf("device acceptance codes: %d and %d", winner.result, rejected.result)
	}
	check(switched, "POST", action, winner.token, `{"action":"accept"}`, 200, &current)
	check(switched, "POST", credentials, rejected.token, "", 403, nil)
	check(switched, "POST", credentials, winner.token, "", 200, nil)
	if current.State != "accepted" || current.Provider != first {
		t.Fatalf("unexpected acceptance: %+v", current)
	}
	check(switched, "POST", action, agent.Token, `{"action":"decline"}`, 409, nil)
	check(switched, "POST", credentials, outsider.Token, "", 404, nil)
	var ticket rtc.Credentials
	check(switched, "POST", credentials, guest.Token, "", 200, &ticket)
	if ticket.Provider != "alpha" || ticket.Room != call.ID.String() || ticket.Participant != guest.ActorID.String() || !strings.HasPrefix(ticket.Token, "alpha/") {
		t.Fatalf("wrong credential for pinned provider: %+v", ticket)
	}
	const legacyCallKey = "legacy-rtc-key"
	if _, err := db.ExecContext(ctx, "UPDATE calls SET legacy_call_key = ? WHERE id = ?", legacyCallKey, call.ID); err != nil {
		t.Fatal(err)
	}
	legacyCredentials := path + "/" + legacyCallKey + "/credentials"
	check(switched, "POST", legacyCredentials, guest.Token, "", 200, &ticket)
	if ticket.Room != legacyCallKey {
		t.Fatalf("legacy call room changed: %+v", ticket)
	}
	check(switched, "POST", credentials, winner.token, "", 200, &ticket)
	if ticket.Room != legacyCallKey {
		t.Fatalf("canonical call URL issued a different room: %+v", ticket)
	}
	check(switched, "POST", action, guest.Token, `{"action":"end"}`, 200, &current)
	if current.State != "ended" {
		t.Fatalf("unexpected end: %+v", current)
	}
	check(switched, "GET", "/v1/calls", agent.Token, "", 200, &active)
	if len(active) != 0 {
		t.Fatalf("ended call still active: %+v", active)
	}

	check(switched, "POST", credentials, guest.Token, "", 409, nil)
	check(switched, "POST", path, agent.Token, `{"request_key":"second-call"}`, 200, &current)
	if current.Provider != second || current.CalleeID != guest.ActorID {
		t.Fatalf("new configuration not selected: %+v", current)
	}

	if _, err := db.ExecContext(ctx, "UPDATE calls SET deadline = CURRENT_TIMESTAMP(6) WHERE id = ?", current.ID); err != nil {
		t.Fatal(err)
	}
	check(switched, "GET", path+"/latest", guest.Token, "", 200, &current)
	if current.State != "expired" {
		t.Fatalf("expired call state: %+v", current)
	}
	check(switched, "POST", path+"/"+current.ID.String()+"/state", guest.Token, `{"action":"accept"}`, 409, nil)
	check(switched, "POST", path, guest.Token, `{"request_key":"third-call"}`, 200, &current)
	check(switched, "POST", path+"/"+current.ID.String()+"/state", agent.Token, `{"action":"decline"}`, 200, &current)
	if current.State != "declined" {
		t.Fatalf("unexpected decline: %+v", current)
	}
	check(switched, "POST", path, guest.Token, `{"request_key":"push-live"}`, 200, &current)
	check(original, "POST", path, guest.Token, `{"request_key":"push-live"}`, 200, nil)
	service.ConfigurePush(nil, provider)
	pushCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); service.DeliverPush(pushCtx, slog.Default()) }()
	defer func() { stop(); <-done }()
	timeout := time.NewTimer(4 * time.Second)
	defer timeout.Stop()
	for {
		var remaining int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM push_outbox WHERE conversation_id = ?", room.ID).Scan(&remaining); err != nil {
			t.Fatal(err)
		}
		if remaining == 0 {
			break
		}
		select {
		case <-timeout.C:
			t.Fatal("timed out waiting for call push queue")
		case <-time.After(20 * time.Millisecond):
		}
	}
	select {
	case notice := <-deliveries:
		if notice.CallID != current.ID || notice.Sequence != 0 || notice.ConversationID != room.ID {
			t.Fatalf("unexpected call push: %+v", notice)
		}
	default:
		t.Fatal("ringing call push was not delivered")
	}
	if len(deliveries) != 0 {
		t.Fatal("stale or duplicate call push delivered")
	}
}
