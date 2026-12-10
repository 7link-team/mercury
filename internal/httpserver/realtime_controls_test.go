package httpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/realtime"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

type fakeStatus struct {
	mu      sync.Mutex
	online  map[string]bool
	nodes   []realtime.NodeUsers
	prefix  string
	failure error
}

func (f *fakeStatus) Online(user string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.online[user], f.failure
}

func (f *fakeStatus) Users(_ context.Context, prefix string) ([]realtime.NodeUsers, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prefix = prefix
	var nodes []realtime.NodeUsers
	for _, node := range f.nodes {
		filtered := realtime.NodeUsers{Node: node.Node, Name: node.Name, Users: map[string]int{}}
		for user, count := range node.Users {
			if strings.HasPrefix(user, prefix) {
				filtered.Users[user] = count
				filtered.Connections += count
			}
		}
		nodes = append(nodes, filtered)
	}
	return nodes, f.failure
}

// TestRealtimeControlsMySQL covers disconnect signals written with revocations,
// last-seen times, online status for agents, and the tenant's online users.
func TestRealtimeControlsMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx := t.Context()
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
	service := support.NewWithRealtime(db)
	service.SetIDSource(runtime.IDs)
	tenant, other := strings.ToLower(rand.Text()), strings.ToLower(rand.Text())
	const password = "sample secure test password"
	for _, slug := range []string{tenant, other} {
		if err := service.BootstrapAdmin(ctx, slug, "Realtime "+slug[:6], "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	secret := rand.Text() + rand.Text()
	if err := service.ConfigureRequesterSessions(strings.NewReader(`{"` + tenant + `":"` + secret + `"}`)); err != nil {
		t.Fatal(err)
	}
	var ready atomic.Bool
	api := handler(&ready, service)
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = "198.51.100.20:4000"
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		resp := httptest.NewRecorder()
		api.ServeHTTP(resp, request)
		if resp.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, resp.Code, status, resp.Body)
		}
		if out != nil {
			if err := json.Unmarshal(resp.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var tenantID string
	if err := db.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ?", tenant).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	user := func(actor string) string { return "user:" + tenantID + ":" + actor }
	queued := func(channel string) bool {
		t.Helper()
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM realtime_outbox WHERE channel_name = ?", channel).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count > 0
	}
	login := func(slug, name, secret string) support.Session {
		t.Helper()
		var session support.Session
		check("POST", "/v1/staff/login", "", `{"tenant":"`+slug+`","login":"`+name+`","password":"`+secret+`"}`, 200, &session)
		return session
	}
	owner := login(tenant, "owner", password)
	var invitation struct {
		Token string `json:"token"`
	}
	check("POST", "/v1/staff/invitations", owner.Token, `{"login":"helper"}`, 200, &invitation)
	check("POST", "/v1/staff/invitations/accept", "", `{"token":"`+invitation.Token+`","password":"`+password+`"}`, 200, nil)
	first, second := login(tenant, "helper", password), login(tenant, "helper", password)

	var customer support.Session
	check("POST", "/v1/tenants/"+tenant+"/requester-sessions", secret,
		`{"kind":"customer","subject":"account-77","display_name":"Siti Aminah"}`, 200, &customer)
	var room support.Conversation
	check("POST", "/v1/conversations", customer.Token, `{"request_key":"rt-1","subject":"Hello"}`, 200, &room)

	// Without realtime status the context has no presence and the online list is unavailable.
	var got map[string]any
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", owner.Token, "", 200, &got)
	if got["presence"] != nil {
		t.Fatalf("presence without status or history: %+v", got["presence"])
	}
	check("GET", "/v1/realtime/users", owner.Token, "", 503, nil)

	status := &fakeStatus{online: map[string]bool{user(customer.ActorID.String()): true}, nodes: []realtime.NodeUsers{
		{Node: "a", Name: "replica-a", Users: map[string]int{user(customer.ActorID.String()): 1, user(first.ActorID.String()): 2, "user:other:x": 5}},
		{Node: "b", Name: "replica-b", Users: map[string]int{user(customer.ActorID.String()): 1, user("not-an-id"): 1}},
	}}
	service.ConfigureRealtimeStatus(status)

	// Agents see whether the requester is online and when they were last seen.
	got = nil
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", owner.Token, "", 200, &got)
	if presence, _ := got["presence"].(map[string]any); presence["online"] != true || presence["last_seen_at"] != nil {
		t.Fatalf("online presence: %+v", got["presence"])
	}
	service.MarkSeen(user(customer.ActorID.String()))
	service.MarkSeen("user:bad")
	service.MarkSeen("user:x:y")
	deadline := time.Now().Add(5 * time.Second)
	for {
		got = nil
		check("GET", "/v1/conversations/"+room.ID.String()+"/context", owner.Token, "", 200, &got)
		if presence, _ := got["presence"].(map[string]any); presence["last_seen_at"] != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("last seen was not recorded: %+v", got["presence"])
		}
		time.Sleep(50 * time.Millisecond)
	}
	status.mu.Lock()
	status.online = map[string]bool{}
	status.mu.Unlock()
	got = nil
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", owner.Token, "", 200, &got)
	if presence, _ := got["presence"].(map[string]any); presence["online"] != false || presence["last_seen_at"] == nil {
		t.Fatalf("offline presence: %+v", got["presence"])
	}

	// Admins list the tenant's online users across replicas; other agents cannot.
	var online support.RealtimeUsers
	check("GET", "/v1/realtime/users", owner.Token, "", 200, &online)
	if status.prefix != "user:"+tenantID+":" || online.Connections != 5 || len(online.Nodes) != 2 || len(online.Users) != 2 {
		t.Fatalf("online users: %+v (prefix %s)", online, status.prefix)
	}
	if top := online.Users[0]; top.Connections != 2 || top.Role != "agent" || top.Name != "helper" {
		t.Fatalf("most connected user: %+v", top)
	}
	if requester := online.Users[1].Requester; requester == nil || requester.Kind != "customer" || requester.Name != "Siti Aminah" {
		t.Fatalf("requester profile: %+v", online.Users[1])
	}
	check("GET", "/v1/realtime/users", first.Token, "", 403, nil)

	// Sessions redeemed from a hand-off code, directly or through another
	// redeemed session, end when the session that issued the code signs out.
	redeem := func(token string) support.Session {
		t.Helper()
		var handoff support.Handoff
		check("POST", "/v1/session/handoffs", token, "", 200, &handoff)
		var session support.Session
		check("POST", "/v1/session/handoffs/redeem", "", `{"code":"`+handoff.Code+`"}`, 200, &session)
		return session
	}
	derived := redeem(first.Token)
	grandchild := redeem(derived.Token)
	check("GET", "/v1/session", derived.Token, "", 200, nil)

	// Logging out queues a disconnect for that token and the ones derived from it only.
	check("POST", "/v1/session/logout", first.Token, "", 200, nil)
	hash := sha256.Sum256([]byte(first.Token))
	if !queued(realtime.DisconnectEntry(user(first.ActorID.String()), hash[:])) {
		t.Fatal("logout must queue a disconnect for its token")
	}
	for _, token := range []string{derived.Token, grandchild.Token} {
		check("GET", "/v1/session", token, "", 401, nil)
		derivedHash := sha256.Sum256([]byte(token))
		if !queued(realtime.DisconnectEntry(user(first.ActorID.String()), derivedHash[:])) {
			t.Fatal("logout must queue a disconnect for the sessions derived from its token")
		}
	}
	if queued(realtime.DisconnectEntry(user(first.ActorID.String()), nil)) {
		t.Fatal("logout must not disconnect the user's other sessions")
	}
	check("GET", "/v1/session", second.Token, "", 200, nil)

	// Disabling staff and revoking a requester disconnect every session.
	check("POST", "/v1/staff/"+first.ActorID.String()+"/disable", owner.Token, "", 200, nil)
	if !queued(realtime.DisconnectEntry(user(first.ActorID.String()), nil)) {
		t.Fatal("disabling staff must disconnect all of their sessions")
	}
	check("POST", "/v1/tenants/"+tenant+"/requester-sessions/revoke", secret, `{"kind":"customer","subject":"account-77"}`, 200, nil)
	if !queued(realtime.DisconnectEntry(user(customer.ActorID.String()), nil)) {
		t.Fatal("revoking a requester must disconnect all of their sessions")
	}
	check("GET", "/v1/session", customer.Token, "", 401, nil)
}
