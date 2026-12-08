package httpserver

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestChatRejectsUnauthenticated(t *testing.T) {
	var ready atomic.Bool
	api := handler(&ready, support.New(nil))
	result := chatRequest(api, "GET", "/v1/conversations", "", "")
	if result.Code != http.StatusUnauthorized || result.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("got %d, body %s", result.Code, result.Body.String())
	}
}

func TestChatMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx := context.Background()
	if err := storage.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	chat := newMySQLSupport(t, db)
	var ready atomic.Bool
	api := handler(&ready, chat)
	tenant := strings.ToLower(rand.Text())
	agentA, err := chat.Provision(ctx, tenant, "Support A")
	if err != nil {
		t.Fatal(err)
	}
	agentB, err := chat.Provision(ctx, tenant, "Support A")
	if err != nil {
		t.Fatal(err)
	}
	otherTenant, err := chat.Provision(ctx, strings.ToLower(rand.Text()), "Support B")
	if err != nil {
		t.Fatal(err)
	}

	request := func(method, path, token, body string, status int, out any) {
		t.Helper()
		result := chatRequest(api, method, path, token, body)
		if result.Code != status {
			t.Fatalf("%s %s: got %d, want %d. %s", method, path, result.Code, status, result.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(result.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	request("GET", "/v1/conversations", strings.Repeat("a", 43), "", 401, nil)
	request("POST", "/v1/tenants/INVALID/guest-sessions", "", "", 400, nil)
	request("POST", "/v1/tenants/"+strings.ToLower(rand.Text())+"/guest-sessions", "", "", 404, nil)
	guestPath := "/v1/tenants/" + tenant + "/guest-sessions"
	var guest, otherGuest support.Session
	request("POST", guestPath, "", "", 200, &guest)
	request("POST", guestPath, "", "", 200, &otherGuest)
	const roomRequest = `{"request_key":"create-1","subject":"Help with my account"}`
	var room, repeated support.Conversation
	request("POST", "/v1/conversations", guest.Token, roomRequest, 200, &room)
	request("POST", "/v1/conversations", guest.Token, roomRequest, 200, &repeated)
	if room.ID.Zero() || room.ID != repeated.ID || room.RequesterID != guest.ActorID {
		t.Fatalf("unexpected conversation identity: %+v / %+v", room, repeated)
	}
	request("POST", "/v1/conversations", guest.Token, `{"request_key":"create-1","subject":"Other"}`, 409, nil)
	request("POST", "/v1/conversations", agentA.Token, roomRequest, 403, nil)
	request("POST", "/v1/conversations", guest.Token, `{"request_key":"invalid key","subject":" " }`, 400, nil)
	var queue []support.Conversation
	request("GET", "/v1/conversations", guest.Token, "", 200, &queue)
	if len(queue) != 1 || queue[0].ID != room.ID {
		t.Fatalf("guest conversation missing: %+v", queue)
	}
	request("GET", "/v1/conversations", agentA.Token, "", 200, &queue)
	if len(queue) != 1 || queue[0].ID != room.ID {
		t.Fatalf("room missing from queue: %+v", queue)
	}
	request("GET", "/v1/conversations", otherTenant.Token, "", 200, &queue)
	if len(queue) != 0 {
		t.Fatalf("cross-tenant queue leak: %+v", queue)
	}

	messages := "/v1/conversations/" + room.ID.String() + "/messages"
	claim := "/v1/conversations/" + room.ID.String() + "/claim"
	const first = `{"request_key":"msg-1","body":"Hello"}`
	var message, duplicate support.Message
	request("POST", messages, guest.Token, first, 200, &message)
	request("POST", messages, guest.Token, first, 200, &duplicate)
	if message.Sequence != 1 || duplicate != message {
		t.Fatalf("message retry changed result: %+v / %+v", message, duplicate)
	}
	request("POST", messages, guest.Token, `{"request_key":"msg-1","body":"Different"}`, 409, nil)
	request("GET", messages, agentA.Token, "", 404, nil)
	request("GET", messages, otherGuest.Token, "", 404, nil)
	request("POST", messages, otherGuest.Token, first, 404, nil)
	request("POST", claim, otherTenant.Token, "", 404, nil)
	request("POST", claim, guest.Token, "", 403, nil)

	type claimResult struct {
		token  string
		status int
	}
	claims := make(chan claimResult, 2)
	start := make(chan struct{})
	for _, token := range []string{agentA.Token, agentB.Token} {
		go func() {
			<-start
			claims <- claimResult{token, chatRequest(api, "POST", claim, token, "").Code}
		}()
	}
	close(start)
	firstClaim, second := <-claims, <-claims
	if firstClaim.status == 409 {
		firstClaim, second = second, firstClaim
	}
	if firstClaim.status != 200 || second.status != 409 {
		t.Fatalf("claim statuses: %d and %d", firstClaim.status, second.status)
	}
	request("POST", claim, firstClaim.token, "", 200, nil)
	request("GET", messages, second.token, "", 404, nil)
	request("POST", messages, firstClaim.token, `{"request_key":"reply-1","body":"How can I help?"}`, 200, nil)
	var tail []support.Message
	request("GET", messages+"?after=1&limit=1", guest.Token, "", 200, &tail)
	if len(tail) != 1 || tail[0].Sequence != 2 || tail[0].Body != "How can I help?" {
		t.Fatalf("unexpected cursor result: %+v", tail)
	}
	request("GET", messages+"?after=2", firstClaim.token, "", 200, &tail)
	if len(tail) != 0 {
		t.Fatalf("expected end of history: %+v", tail)
	}
	request("GET", messages+"?limit=101", guest.Token, "", 422, nil)
	request("POST", messages, guest.Token, `{"request_key":"empty","body":" "}`, 400, nil)
	if _, err := db.ExecContext(ctx, "UPDATE chat_sessions SET expires_at = CURRENT_TIMESTAMP WHERE actor_id = ?", guest.ActorID); err != nil {
		t.Fatal(err)
	}
	request("GET", messages, guest.Token, "", 401, nil)
}

func chatRequest(api http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	// Independent workflow tests should not share a rate-limit bucket.
	address := [16]byte{0x20, 0x01, 0x0d, 0xb8}
	rand.Read(address[4:])
	request.RemoteAddr = netip.AddrPortFrom(netip.AddrFrom16(address), 12345).String()
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	result := httptest.NewRecorder()
	api.ServeHTTP(result, request)
	return result
}

func newMySQLSupport(t *testing.T, db *sql.DB) *support.Service {
	t.Helper()
	runtime, err := platform.Open(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	service := support.New(db)
	service.SetIDSource(runtime.IDs)
	return service
}
