package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestRoutingMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := storage.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	chat := newMySQLSupport(t, db)
	tenant := strings.ToLower(rand.Text())
	const password = "routing test safe password"
	if err := chat.BootstrapAdmin(ctx, tenant, tenant, "owner", password); err != nil {
		t.Fatal(err)
	}
	agent, err := chat.Provision(ctx, tenant, tenant)
	if err != nil {
		t.Fatal(err)
	}
	guest, err := chat.OpenGuest(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	var ready atomic.Bool
	api := handler(&ready, chat)
	check := func(method, path, token, body string, want int, result any) {
		t.Helper()
		response := chatRequest(api, method, path, token, body)
		if response.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, response.Code, want, response.Body)
		}
		if result != nil {
			if err := json.Unmarshal(response.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	var owner support.Session
	credentials, _ := json.Marshal(map[string]string{"tenant": tenant, "login": "owner", "password": password})
	check("POST", "/v1/staff/login", "", string(credentials), 200, &owner)
	path := "/v1/staff/" + agent.ActorID.String() + "/capacity"
	check("PUT", path, agent.Token, "{\"capacity\":1}", 403, nil)
	check("PUT", path, owner.Token, "{\"capacity\":1}", 200, nil)
	schedulePath := "/v1/staff/" + agent.ActorID.String() + "/schedule"
	check("PUT", schedulePath, agent.Token, `{"enabled":true,"revision":0,"shifts":[]}`, 403, nil)
	check("GET", schedulePath, owner.Token, "", 200, nil)
	check("PUT", schedulePath, owner.Token, `{"enabled":true,"revision":0,"shifts":[]}`, 200, nil)
	check("PUT", schedulePath, owner.Token, `{"enabled":false,"revision":0,"shifts":[]}`, 409, nil)
	room := func(key string) support.Conversation {
		t.Helper()
		var result support.Conversation
		check("POST", "/v1/conversations", guest.Token, "{\"request_key\":\""+key+"\",\"subject\":\"Waiting\"}", 200, &result)
		return result
	}
	first, second := room("first"), room("second")
	results := make(chan int, 2)
	for _, id := range []string{first.ID.String(), second.ID.String()} {
		go func() { results <- chatRequest(api, "POST", "/v1/conversations/"+id+"/claim", agent.Token, "").Code }()
	}
	a, b := <-results, <-results
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("concurrent claims: %d, %d", a, b)
	}
	var state support.AgentRouting
	check("GET", "/v1/routing", agent.Token, "", 200, &state)
	if state.Available || state.Capacity != 1 || state.Active != 1 {
		t.Fatalf("routing after manual claim: %+v", state)
	}

	dispatchCtx, stop := context.WithCancel(ctx)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() { support.New(db).AssignWaiting(dispatchCtx, logger) })
	}
	defer func() { stop(); workers.Wait() }()
	var assigned, waiting string
	if err := db.QueryRowContext(ctx, "SELECT id FROM conversations WHERE id IN (?, ?) AND agent_id = ?", first.ID, second.ID, agent.ActorID).Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	waiting = first.ID.String()
	if waiting == assigned {
		waiting = second.ID.String()
	}
	check("PUT", "/v1/routing/availability", agent.Token, "{\"available\":true}", 200, &state)
	if !state.Available || state.OnShift {
		t.Fatal("online heartbeat failed")
	}
	check("POST", "/v1/conversations/"+assigned+"/close", guest.Token, "", 200, nil)
	time.Sleep(1100 * time.Millisecond)
	var actual string
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(agent_id, '') FROM conversations WHERE id = ?", waiting).Scan(&actual); err != nil || actual != "" {
		t.Fatalf("off-shift agent received assignment: %q, %v", actual, err)
	}
	var now time.Time
	if err := db.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&now); err != nil {
		t.Fatal(err)
	}
	shift := support.AgentShift{StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Hour)}
	body, err := json.Marshal(support.AgentSchedule{Enabled: true, Revision: 1, Shifts: []support.AgentShift{shift, shift}})
	if err != nil {
		t.Fatal(err)
	}
	check("PUT", schedulePath, owner.Token, string(body), 400, nil)
	body, err = json.Marshal(support.AgentSchedule{Enabled: true, Revision: 1, Shifts: []support.AgentShift{shift}})
	if err != nil {
		t.Fatal(err)
	}
	check("PUT", schedulePath, owner.Token, string(body), 200, nil)
	check("GET", "/v1/routing", agent.Token, "", 200, &state)
	if !state.OnShift {
		t.Fatal("current shift was not applied")
	}
	for {
		var actual string
		if err := db.QueryRowContext(ctx, "SELECT COALESCE(agent_id, '') FROM conversations WHERE id = ?", waiting).Scan(&actual); err != nil {
			t.Fatal(err)
		}
		if actual == agent.ActorID.String() {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("waiting conversation was not assigned after capacity freed")
		case <-time.After(100 * time.Millisecond):
		}
	}
	check("PUT", "/v1/routing/availability", agent.Token, "{\"available\":false}", 200, &state)
	if state.Available {
		t.Fatal("offline agent still considered available")
	}
}
