package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/realtime"
	"sevenlink.im/internal/settings"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

type fakeRates struct {
	mu     sync.Mutex
	counts map[string]int
	fail   bool
}

func (f *fakeRates) Add(_ context.Context, tenant string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counts[tenant]++
	return nil
}

func (f *fakeRates) total(tenant string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[tenant]
}

func (f *fakeRates) Rates(_ context.Context, tenant string, now time.Time) (realtime.Rates, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return realtime.Rates{}, errors.New("redis down")
	}
	count := f.counts[tenant]
	if tenant == realtime.AllTenants {
		count = 0
		for _, n := range f.counts {
			count += n
		}
	}
	return realtime.Rates{PerSecond: float64(count) / 10, PerMinute: []realtime.Point{{At: now.Truncate(time.Minute), Count: int64(count)}},
		PerHour: []realtime.Point{{At: now.Truncate(time.Hour), Count: int64(count)}}}, nil
}

func (f *fakeRates) LastHour(_ context.Context, tenants []string, _ time.Time) (map[string]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	result := map[string]int64{}
	for _, tenant := range tenants {
		result[tenant] = int64(f.counts[tenant])
	}
	return result, nil
}

type fakeTrends struct {
	mu      sync.Mutex
	claimed map[int64]bool
	gauges  map[int64]map[string]realtime.Gauge
}

func (f *fakeTrends) ClaimMinute(_ context.Context, minute int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.claimed[minute] {
		return false, nil
	}
	f.claimed[minute] = true
	return true, nil
}

func (f *fakeTrends) WriteGauges(_ context.Context, minute int64, gauges map[string]realtime.Gauge) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gauges[minute] = gauges
	return nil
}

func (f *fakeTrends) Trend(_ context.Context, tenant string, from int64, count int) ([]realtime.Minute, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	result := make([]realtime.Minute, count)
	for i := range result {
		minute := from + int64(i)
		gauges, sampled := f.gauges[minute]
		result[i] = realtime.Minute{Minute: minute, Sampled: sampled, Gauge: gauges[tenant]}
	}
	return result, nil
}

// TestConsoleMySQL covers operator and tenant-admin access, live figures,
// the platform overview, message counting, and audited runtime settings.
func TestConsoleMySQL(t *testing.T) {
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
	operatorSlug, tenant := "ops-"+strings.ToLower(rand.Text()[:10]), "shop-"+strings.ToLower(rand.Text()[:10])
	const password = "sample secure test password"
	for _, slug := range []string{operatorSlug, tenant} {
		if err := service.BootstrapAdmin(ctx, slug, "Console "+slug, "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	secret := rand.Text() + rand.Text()
	if err := service.ConfigureRequesterSessions(strings.NewReader(`{"` + tenant + `":"` + secret + `"}`)); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	rand.Read(key)
	store, err := settings.NewStore(db, base64.StdEncoding.EncodeToString(key), runtime.IDs.Next)
	if err != nil {
		t.Fatal(err)
	}
	rates := &fakeRates{counts: map[string]int{}}
	probeCalls := atomic.Int32{}
	trends := &fakeTrends{claimed: map[int64]bool{}, gauges: map[int64]map[string]realtime.Gauge{}}
	service.ConfigureConsole(support.ConsoleConfig{OperatorTenant: operatorSlug, Settings: store, Messages: rates, Trends: trends,
		Probes: map[string]func(context.Context) error{
			"redis": func(context.Context) error { probeCalls.Add(1); return nil },
			"s3":    func(context.Context) error { probeCalls.Add(1); return errors.New("down") },
		},
		GeoIP: func() []support.GeoFeed { return []support.GeoFeed{{Feed: "dbip", Kind: "dbip", Loaded: true}} },
	})
	var ready atomic.Bool
	api := handler(&ready, service)
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = "198.51.100.21:4000"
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
	login := func(slug, name string) support.Session {
		t.Helper()
		var session support.Session
		check("POST", "/v1/staff/login", "", `{"tenant":"`+slug+`","login":"`+name+`","password":"`+password+`"}`, 200, &session)
		return session
	}
	operator, owner := login(operatorSlug, "owner"), login(tenant, "owner")
	var invitation struct {
		Token string `json:"token"`
	}
	check("POST", "/v1/staff/invitations", owner.Token, `{"login":"agent1"}`, 200, &invitation)
	check("POST", "/v1/staff/invitations/accept", "", `{"token":"`+invitation.Token+`","password":"`+password+`"}`, 200, nil)
	agent := login(tenant, "agent1")
	var tenantID string
	if err := db.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ?", tenant).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}

	// Only administrators of the operator tenant are operators.
	var info support.SessionInfo
	check("GET", "/v1/session", operator.Token, "", 200, &info)
	if !info.Operator {
		t.Fatal("the operator tenant's admin must be an operator")
	}
	info = support.SessionInfo{}
	check("GET", "/v1/session", owner.Token, "", 200, &info)
	if info.Operator {
		t.Fatal("tenant admins are not operators")
	}

	// Two customers wait; one conversation is claimed and answered.
	var customer, merchant support.Session
	check("POST", "/v1/tenants/"+tenant+"/requester-sessions", secret, `{"kind":"customer","subject":"c-1","display_name":"Aisyah"}`, 200, &customer)
	check("POST", "/v1/tenants/"+tenant+"/requester-sessions", secret, `{"kind":"merchant","subject":"m-1","shop":"Kedai 7","display_name":"Faizal"}`, 200, &merchant)
	var first, second support.Conversation
	check("POST", "/v1/conversations", customer.Token, `{"request_key":"console-1","subject":"Delivery"}`, 200, &first)
	check("POST", "/v1/conversations", merchant.Token, `{"request_key":"console-2","subject":"Payout"}`, 200, &second)
	check("POST", "/v1/conversations/"+first.ID.String()+"/messages", customer.Token, `{"request_key":"m-1","body":"Hello"}`, 200, nil)
	check("POST", "/v1/conversations/"+first.ID.String()+"/messages", customer.Token, `{"request_key":"m-1","body":"Hello"}`, 200, nil)
	check("POST", "/v1/conversations/"+first.ID.String()+"/claim", agent.Token, "", 200, nil)
	check("POST", "/v1/conversations/"+first.ID.String()+"/messages", agent.Token, `{"request_key":"m-2","body":"Hi"}`, 200, nil)
	check("PUT", "/v1/routing/availability", agent.Token, `{"available":true}`, 200, nil)
	deadline := time.Now().Add(3 * time.Second)
	for rates.total(tenantID) != 2 {
		if time.Now().After(deadline) {
			t.Fatalf("messages counted = %d, want 2 (a replay is not counted)", rates.total(tenantID))
		}
		time.Sleep(20 * time.Millisecond)
	}

	// The tenant admin sees their own tenant only.
	var live support.LiveDashboard
	check("GET", "/v1/console/live", owner.Token, "", 200, &live)
	c := live.Conversations
	if live.Tenant.Slug != tenant || c.Waiting != 1 || c.Active != 1 || c.Last24h.Opened != 2 || c.Last24h.Closed != 0 {
		t.Fatalf("live conversations: %+v", live)
	}
	if len(c.Queues) != 1 || c.Queues[0].ID != "" || c.Queues[0].Waiting != 1 || c.Queues[0].Active != 1 {
		t.Fatalf("queues: %+v", c.Queues)
	}
	a := live.Agents
	if a.Enabled != 2 || a.Accepting != 1 || a.ActiveConversations != 1 || a.Capacity != 20 || len(a.List) != 2 ||
		a.List[0].Login != "agent1" || a.List[0].Active != 1 || !a.List[0].Accepting {
		t.Fatalf("agents: %+v", a)
	}
	if live.Users != nil {
		t.Fatal("users need realtime status")
	}
	if live.Messages == nil || live.Messages.PerSecond != 0.2 {
		t.Fatalf("messages: %+v", live.Messages)
	}
	check("GET", "/v1/console/live?tenant="+tenant, owner.Token, "", 200, nil)
	// Another existing organization answers exactly like an unknown slug, so a
	// tenant administrator cannot probe which slugs exist.
	var existing, unknown map[string]any
	check("GET", "/v1/console/live?tenant="+operatorSlug, owner.Token, "", 404, &existing)
	check("GET", "/v1/console/live?tenant=no-such-organization", owner.Token, "", 404, &unknown)
	if !reflect.DeepEqual(existing, unknown) {
		t.Fatalf("existing organization %v differs from unknown %v", existing, unknown)
	}
	check("GET", "/v1/console/live?tenant=*", owner.Token, "", 403, nil)
	check("GET", "/v1/console/live?tenant=Bad%20Slug", owner.Token, "", 400, nil)
	// Setup without the code is refused for the missing field, not as a bare 403.
	var problem struct {
		Errors []struct{ Message, Location string }
	}
	check("POST", "/v1/setup", "", `{"name":"Shop","slug":"shop-setup","login":"admin","password":"long-enough-password"}`, 422, &problem)
	if len(problem.Errors) != 1 || !strings.Contains(problem.Errors[0].Message, "property code") {
		t.Fatalf("setup without a code: %+v", problem)
	}
	check("GET", "/v1/console/live", agent.Token, "", 403, nil)
	check("GET", "/v1/console/live", customer.Token, "", 403, nil)
	check("GET", "/v1/console/overview", owner.Token, "", 403, nil)
	check("GET", "/v1/console/settings", owner.Token, "", 403, nil)
	// Slugs are ASCII: other text finds no organization instead of failing.
	for _, query := range []string{"%E4%B8%AD", "a%E4%B8%AD", "%C3%A9"} {
		children := []support.ChildTenant{{Slug: "unset"}}
		check("GET", "/v1/console/children?q="+query, owner.Token, "", 200, &children)
		if len(children) != 0 {
			t.Fatalf("children for %s: %+v", query, children)
		}
	}

	// With realtime status, users are counted by role.
	user := func(id string) string { return "user:" + tenantID + ":" + id }
	service.ConfigureRealtimeStatus(&fakeStatus{nodes: []realtime.NodeUsers{
		{Node: "a", Name: "im-a", Users: map[string]int{user(agent.ActorID.String()): 2, user(customer.ActorID.String()): 1}},
		{Node: "b", Name: "im-b", Users: map[string]int{user(merchant.ActorID.String()): 1, "user:999:1": 3}},
	}})
	live = support.LiveDashboard{}
	check("GET", "/v1/console/live", owner.Token, "", 200, &live)
	if u := live.Users; u == nil || u.Connections != 4 || u.Online != 3 || u.Agents != 1 || u.Customers != 1 || u.Merchants != 1 ||
		u.Replicas != 2 || live.Agents.Connected != 1 || !live.Agents.List[0].Connected {
		t.Fatalf("users: %+v agents %+v", live.Users, live.Agents)
	}

	// The sampler records one reading per minute; trends average it per bucket.
	now := time.Now()
	if err := service.SampleTrends(ctx, now); err != nil {
		t.Fatal(err)
	}
	if err := service.SampleTrends(ctx, now); err != nil {
		t.Fatal(err)
	}
	minute := now.Unix() / 60
	if got := trends.gauges[minute][tenantID]; got != (realtime.Gauge{Waiting: 1, Active: 1, Online: 3, Agents: 1}) {
		t.Fatalf("sampled gauge = %+v", got)
	}
	var trend support.Trends
	check("GET", "/v1/console/trends", owner.Token, "", 200, &trend)
	last := trend.Points[len(trend.Points)-1]
	if trend.Range != "1h" || trend.StepSeconds != 60 || len(trend.Points) != 60 || trend.Points[0].Sampled ||
		!last.Sampled || last.Waiting != 1 || last.Active != 1 || last.Online != 3 || last.Agents != 1 {
		t.Fatalf("1h trend: %+v", last)
	}
	trend = support.Trends{}
	check("GET", "/v1/console/trends?range=24h", owner.Token, "", 200, &trend)
	if trend.StepSeconds != 900 || len(trend.Points) != 96 || !trend.Points[95].Sampled || trend.Points[95].Online != 3 {
		t.Fatalf("24h trend: %+v", trend.Points[95])
	}
	check("GET", "/v1/console/trends?range=6h", owner.Token, "", 200, nil)
	check("GET", "/v1/console/trends?range=2h", owner.Token, "", 422, nil)
	check("GET", "/v1/console/trends?tenant="+operatorSlug, owner.Token, "", 404, nil)
	check("GET", "/v1/console/trends?tenant=no-such-organization", owner.Token, "", 404, nil)
	check("GET", "/v1/console/trends", agent.Token, "", 403, nil)
	trend = support.Trends{}
	check("GET", "/v1/console/trends?tenant=*", operator.Token, "", 200, &trend)
	if p := trend.Points[59]; !p.Sampled || p.Online < 3 || p.Waiting < 1 {
		t.Fatalf("all-tenant trend: %+v", p)
	}

	// Operators see any tenant, all tenants, and the platform overview.
	live = support.LiveDashboard{}
	check("GET", "/v1/console/live?tenant="+tenant, operator.Token, "", 200, &live)
	if live.Tenant.Slug != tenant || live.Conversations.Waiting != 1 {
		t.Fatalf("operator view of a tenant: %+v", live)
	}
	live = support.LiveDashboard{}
	check("GET", "/v1/console/live?tenant=*", operator.Token, "", 200, &live)
	if live.Tenant.Slug != "*" || live.Conversations.Waiting < 1 || len(live.Conversations.Queues) != 0 || len(live.Agents.List) != 0 ||
		live.Agents.Enabled < 3 || live.Users == nil || live.Users.Connections != 7 {
		t.Fatalf("all tenants: %+v", live)
	}
	check("GET", "/v1/console/live?tenant=missing-tenant", operator.Token, "", 404, nil)
	var overview support.PlatformOverview
	check("GET", "/v1/console/overview?q="+tenant, operator.Token, "", 200, &overview)
	if len(overview.Tenants) != 1 || overview.Tenants[0].Slug != tenant || overview.Tenants[0].Waiting != 1 ||
		overview.Tenants[0].AgentsConnected != 1 || overview.Tenants[0].Online != 3 || overview.Tenants[0].MessagesLastHour != 2 {
		t.Fatalf("overview tenants: %+v", overview.Tenants)
	}
	// A tenant without open conversations has nobody waiting.
	var quiet support.PlatformOverview
	check("GET", "/v1/console/overview?q="+operatorSlug, operator.Token, "", 200, &quiet)
	if len(quiet.Tenants) != 1 || quiet.Tenants[0].Waiting != 0 || quiet.Tenants[0].Active != 0 {
		t.Fatalf("quiet tenant: %+v", quiet.Tenants)
	}
	if !overview.Realtime || len(overview.Replicas) != 2 || overview.Totals.Connections != 7 || overview.Totals.Tenants < 2 ||
		len(overview.GeoIP) != 1 || overview.Totals.MessagesPerSecond < 0.2 {
		t.Fatalf("overview: %+v", overview)
	}
	if len(overview.Dependencies) != 3 || overview.Dependencies[0].Name != "mysql" || !overview.Dependencies[0].Up ||
		overview.Dependencies[2].Name != "s3" || overview.Dependencies[2].Up || overview.Dependencies[2].Error != "unavailable" {
		t.Fatalf("dependencies: %+v", overview.Dependencies)
	}
	check("GET", "/v1/console/overview?q=a%25", operator.Token, "", 400, nil)
	var foreign support.PlatformOverview
	check("GET", "/v1/console/overview?q=%E4%B8%AD", operator.Token, "", 200, &foreign)
	if len(foreign.Tenants) != 0 || foreign.Totals.Tenants < 2 {
		t.Fatalf("overview for a non-ASCII search: %+v", foreign)
	}

	// Operators change settings with a reason; every change is audited.
	var list []settings.Setting
	check("GET", "/v1/console/settings", operator.Token, "", 200, &list)
	revision := ""
	for _, setting := range list {
		if setting.Name == "realtime.max_user_connections" {
			revision = setting.Revision
		}
	}
	if revision == "" {
		t.Fatalf("settings: %+v", list)
	}
	check("PUT", "/v1/console/settings/realtime.max_user_connections", operator.Token,
		`{"value":0,"revision":"`+revision+`","reason":"too low"}`, 422, nil)
	check("PUT", "/v1/console/settings/realtime.max_user_connections", operator.Token,
		`{"value":5,"revision":"`+revision+`","reason":""}`, 422, nil)
	check("PUT", "/v1/console/settings/nope", operator.Token, `{"value":5,"revision":"0","reason":"x"}`, 404, nil)
	check("PUT", "/v1/console/settings/realtime.max_user_connections", operator.Token,
		`{"value":5,"revision":"`+revision+`","reason":"Abuse from one account"}`, 200, nil)
	check("PUT", "/v1/console/settings/realtime.max_user_connections", operator.Token,
		`{"value":6,"revision":"`+revision+`","reason":"Second editor"}`, 409, nil)
	check("PUT", "/v1/console/settings/realtime.max_user_connections", owner.Token,
		`{"value":6,"revision":"`+revision+`","reason":"Not allowed"}`, 403, nil)
	var changes []settings.Change
	check("GET", "/v1/console/settings/changes", operator.Token, "", 200, &changes)
	if len(changes) == 0 || changes[0].Name != "realtime.max_user_connections" || string(changes[0].NewValue) != "5" ||
		changes[0].ChangedByLogin != "owner" || changes[0].ChangedBy != operator.ActorID.String() || changes[0].Reason != "Abuse from one account" {
		t.Fatalf("changes: %+v", changes)
	}
	check("GET", "/v1/console/settings/changes?after=x", operator.Token, "", 400, nil)
	check("DELETE", "/v1/console/settings/realtime.max_user_connections?revision="+changes[0].ID+"&reason=Resolved", operator.Token, "", 200, nil)
	check("DELETE", "/v1/console/settings/realtime.max_user_connections?revision="+changes[0].ID+"&reason=Again", operator.Token, "", 409, nil)

	// A deployment without settings or an operator tenant has no console settings.
	plain := support.NewWithRealtime(db)
	plain.SetIDSource(runtime.IDs)
	plainAPI := handler(&ready, plain)
	request := httptest.NewRequest("GET", "/v1/console/settings", nil)
	request.Header.Set("Authorization", "Bearer "+operator.Token)
	resp := httptest.NewRecorder()
	plainAPI.ServeHTTP(resp, request)
	if resp.Code != 403 {
		t.Fatalf("without an operator tenant: %d", resp.Code)
	}
}
