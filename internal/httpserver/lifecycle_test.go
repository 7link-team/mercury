package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/rtc"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestConversationLifecycleMySQL(t *testing.T) {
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
	defer db.Close()
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	chat := support.New(db)
	chat.SetIDSource(runtime.IDs)
	slug := strings.ToLower(rand.Text())
	provision := func(tenant string) support.Session {
		t.Helper()
		session, err := chat.Provision(ctx, tenant, "Lifecycle test")
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	owner, target, alternative, outsider := provision(slug), provision(slug), provision(slug), provision(strings.ToLower(rand.Text()))
	guest, err := chat.OpenGuest(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	ref := rtc.Ref{Provider: "test", Version: "v1"}
	registry, err := rtc.NewRegistry(map[rtc.Ref]rtc.Adapter{ref: testRTC("test")}, map[string]rtc.Ref{slug: ref})
	if err != nil {
		t.Fatal(err)
	}
	chat.ConfigureRTC(registry)
	var ready atomic.Bool
	api := handler(&ready, chat)
	request := func(method, path, token, body string, status int, out any) {
		t.Helper()
		res := chatRequest(api, method, path, token, body)
		if res.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, res.Code, status, res.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(res.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var room support.Conversation
	request("POST", "/v1/conversations", guest.Token, `{"request_key":"room","subject":"Lifecycle"}`, 200, &room)
	base := "/v1/conversations/" + room.ID.String()
	const message = `{"request_key":"first","body":"Preserve this"}`
	request("POST", base+"/messages", guest.Token, message, 200, nil)
	request("POST", base+"/claim", owner.Token, "", 200, nil)
	var call support.Call
	request("POST", base+"/calls", guest.Token, `{"request_key":"ring"}`, 200, &call)

	request("POST", base+"/transfer", guest.Token, `{"agent_id":"junk"}`, 403, nil)
	request("POST", base+"/transfer", owner.Token, `{"agent_id":"`+outsider.ActorID.String()+`"}`, 404, nil)
	request("POST", base+"/close", outsider.Token, "", 404, nil)

	results := make(chan int, 2)
	for _, destination := range []string{target.ActorID.String(), alternative.ActorID.String()} {
		go func() {
			result := chatRequest(api, "POST", base+"/transfer", owner.Token, `{"agent_id":"`+destination+`"}`)
			results <- result.Code
		}()
	}
	a, b := <-results, <-results
	if !(a == 200 && b == 404 || a == 404 && b == 200) {
		t.Fatalf("concurrent transfers returned %d and %d", a, b)
	}
	var rooms []support.Conversation
	request("GET", "/v1/conversations", guest.Token, "", 200, &rooms)
	if len(rooms) != 1 {
		t.Fatalf("unexpected rooms: %+v", rooms)
	}
	winner := target
	if rooms[0].AgentID == alternative.ActorID {
		winner = alternative
	}
	request("GET", base+"/messages", owner.Token, "", 404, nil)
	request("POST", base+"/messages", owner.Token, message, 404, nil)
	request("GET", base+"/calls/latest", guest.Token, "", 200, &call)
	if call.State != "ended" {
		t.Fatalf("transfer did not end old call: %+v", call)
	}
	request("POST", base+"/calls", guest.Token, `{"request_key":"after-transfer"}`, 200, &call)
	var history []support.Message
	request("GET", base+"/messages", winner.Token, "", 200, &history)
	if len(history) != 1 || history[0].Body != "Preserve this" {
		t.Fatalf("transferred history: %+v", history)
	}

	var closed, retry support.Conversation
	request("POST", base+"/close", winner.Token, "", 200, &closed)
	request("POST", base+"/close", guest.Token, "", 200, &retry)
	if closed.ClosedAt == nil || retry.ClosedAt == nil || !closed.ClosedAt.Equal(*retry.ClosedAt) || retry.ClosedBy != winner.ActorID {
		t.Fatalf("closed metadata did not survive retry: %+v %+v", closed, retry)
	}
	request("POST", base+"/messages", guest.Token, message, 200, nil)
	request("POST", base+"/messages", guest.Token, `{"request_key":"later","body":"Closed"}`, 409, nil)
	request("POST", base+"/claim", winner.Token, "", 409, nil)
	request("GET", base+"/calls/latest", guest.Token, "", 200, &call)
	if call.State != "ended" {
		t.Fatalf("closure did not end call: %+v", call)
	}
	request("GET", base+"/messages", guest.Token, "", 200, &history)
	if len(history) != 1 {
		t.Fatal("closed history changed")
	}
	var transfers int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversation_transfers WHERE conversation_id = ?", room.ID).Scan(&transfers); err != nil || transfers != 1 {
		t.Fatalf("transfer event count %d, error %v", transfers, err)
	}
}
