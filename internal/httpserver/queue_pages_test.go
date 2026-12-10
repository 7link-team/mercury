package httpserver

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

// TestQueuePagesMySQL covers the paged queue lists at scale: cursor stability,
// name search, the customized filter, limit bounds, other organizations, and
// that each page reads a bounded range of the queue_name index.
func TestQueuePagesMySQL(t *testing.T) {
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
	service.ConfigureQueueDefaults(support.QueueDefaults{AbandonMinutes: 10, MessageMinutes: 15, Bot: true})
	const password = "sample secure test password"
	slug := "pages-" + strings.ToLower(rand.Text()[:10])
	otherSlug := "pages-" + strings.ToLower(rand.Text()[:10])
	for _, tenant := range []string{slug, otherSlug} {
		if err := service.BootstrapAdmin(ctx, tenant, tenant, "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	var ready atomic.Bool
	api := handler(&ready, service)
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = "198.51.100.23:4000"
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		request.Header.Set("Authorization", "Bearer "+token)
		resp := httptest.NewRecorder()
		api.ServeHTTP(resp, request)
		if resp.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, resp.Code, status, resp.Body.Bytes())
		}
		if out != nil {
			if err := json.Unmarshal(resp.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	login := func(tenant string) string {
		t.Helper()
		request := httptest.NewRequest("POST", "/v1/staff/login", strings.NewReader(`{"tenant":"`+tenant+`","login":"owner","password":"`+password+`"}`))
		request.RemoteAddr = "198.51.100.23:4000"
		request.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		api.ServeHTTP(resp, request)
		var session support.Session
		if err := json.Unmarshal(resp.Body.Bytes(), &session); err != nil || session.Token == "" {
			t.Fatalf("login %s: %d %s", tenant, resp.Code, resp.Body.Bytes())
		}
		return session.Token
	}
	owner, outsider := login(slug), login(otherSlug)
	tenantID := func(tenant string) int64 {
		var id int64
		if err := db.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ?", tenant).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	// Seed a few thousand queues the way the platform would name them, and
	// some in another organization that must never show.
	const seeded = 3000
	seed := func(tenant int64, prefix string, count int, idBase int64) {
		for start := 0; start < count; start += 500 {
			var values []string
			var args []any
			for i := start; i < min(start+500, count); i++ {
				values = append(values, "(?, ?, ?)")
				args = append(args, tenant, idBase+int64(i), fmt.Sprintf("%s-%04d", prefix, i))
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO support_queues (tenant_id, id, name) VALUES "+strings.Join(values, ","), args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	mine, theirs := tenantID(slug), tenantID(otherSlug)
	seed(mine, "Shop", seeded, 7_000_000_000)
	seed(theirs, "Shop", 40, 7_100_000_000)

	pageOf := func(token, query string) support.QueueOverridesPage {
		t.Helper()
		var page support.QueueOverridesPage
		check("GET", "/v1/console/queue-policies"+query, token, "", 200, &page)
		return page
	}

	// The default page is 50 queues in name order with a cursor.
	first := pageOf(owner, "")
	if len(first.Items) != 50 || first.NextCursor == "" || first.Items[0].Name != "Shop-0000" || first.Items[49].Name != "Shop-0049" {
		t.Fatalf("first page: %d items, cursor %q, first %+v", len(first.Items), first.NextCursor, first.Items[0])
	}
	// Walking every page with the largest limit visits each queue once, in order.
	var names []string
	for cursor, pages := "", 0; ; pages++ {
		if pages > seeded/100+1 {
			t.Fatal("paging does not end")
		}
		page := pageOf(owner, "?limit=100&cursor="+url.QueryEscape(cursor))
		if len(page.Items) > 100 {
			t.Fatalf("page of %d", len(page.Items))
		}
		for _, item := range page.Items {
			names = append(names, item.Name)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(names) != seeded || !sort.StringsAreSorted(names) || names[0] != "Shop-0000" || names[seeded-1] != fmt.Sprintf("Shop-%04d", seeded-1) {
		t.Fatalf("walked %d queues, sorted %v", len(names), sort.StringsAreSorted(names))
	}
	// A cursor stays valid when queues are added before and after it: the
	// next page continues after the same name, with no repeats or gaps.
	second := pageOf(owner, "?cursor="+url.QueryEscape(first.NextCursor))
	seed(mine, "Aaa", 5, 7_200_000_000)
	seed(mine, "Shop-0050-new", 1, 7_300_000_000)
	again := pageOf(owner, "?cursor="+url.QueryEscape(first.NextCursor))
	if second.Items[0].Name != "Shop-0050" || again.Items[0].Name != "Shop-0050" || again.Items[1].Name != "Shop-0050-new-0000" {
		t.Fatalf("cursor after inserts: %q then %q, %q", second.Items[0].Name, again.Items[0].Name, again.Items[1].Name)
	}

	// Limits are bounded; a broken cursor is refused.
	check("GET", "/v1/console/queue-policies?limit=101", owner, "", 422, nil)
	check("GET", "/v1/console/queue-policies?limit=0", owner, "", 422, nil)
	check("GET", "/v1/console/queue-policies?cursor=%25%25", owner, "", 400, nil)
	if page := pageOf(owner, "?limit=1"); len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("limit 1: %+v", page)
	}

	// Search matches names containing the text, ignoring case, and pages too.
	found := pageOf(owner, "?q=p-012&limit=5")
	if len(found.Items) != 5 || found.Items[0].Name != "Shop-0120" || found.NextCursor == "" {
		t.Fatalf("search: %+v", found)
	}
	rest := pageOf(owner, "?q=P-012&limit=5&cursor="+url.QueryEscape(found.NextCursor))
	if len(rest.Items) != 5 || rest.Items[0].Name != "Shop-0125" || rest.NextCursor != "" {
		t.Fatalf("search, second page: %+v", rest)
	}
	if page := pageOf(owner, "?q=100%25"); len(page.Items) != 0 {
		t.Fatalf("a percent sign is matched literally: %+v", page)
	}
	if page := pageOf(owner, "?q=nothing-like-this"); len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatalf("no match: %+v", page)
	}

	// Customized: only queues that set a value; clearing every value drops a queue again.
	var picks []support.QueueOverrides
	for _, i := range []int{7, 1500, 2999} {
		picks = append(picks, pageOf(owner, fmt.Sprintf("?q=Shop-%04d&limit=1", i)).Items[0])
	}
	check("PUT", "/v1/console/queue-policies/"+picks[0].Queue, owner, `{"bot":false}`, 200, nil)
	check("PUT", "/v1/console/queue-policies/"+picks[1].Queue, owner, `{"message_minutes":5}`, 200, nil)
	check("PUT", "/v1/console/queue-policies/"+picks[2].Queue, owner, `{"replies":{"welcome":{"en-US":"Hi"}}}`, 200, nil)
	check("PUT", "/v1/console/queue-policies/default", owner, `{"abandon_minutes":3}`, 200, nil)
	custom := pageOf(owner, "?customized=true&limit=2")
	if len(custom.Items) != 2 || custom.Items[0].Name != "Shop-0007" || custom.Items[0].Bot == nil || *custom.Items[0].Bot ||
		custom.Items[1].Name != "Shop-1500" || custom.NextCursor == "" {
		t.Fatalf("customized: %+v", custom)
	}
	tail := pageOf(owner, "?customized=true&limit=2&cursor="+url.QueryEscape(custom.NextCursor))
	if len(tail.Items) != 1 || tail.Items[0].Name != "Shop-2999" || tail.Items[0].Replies.Welcome.EnUS != "Hi" || tail.NextCursor != "" {
		t.Fatalf("customized, second page: %+v", tail)
	}
	if page := pageOf(owner, "?customized=true&q=1500"); len(page.Items) != 1 || *page.Items[0].MessageMinutes != 5 {
		t.Fatalf("customized search: %+v", page)
	}
	check("PUT", "/v1/console/queue-policies/"+picks[0].Queue, owner, `{"bot":null,"replies":{}}`, 200, nil)
	if page := pageOf(owner, "?customized=true"); len(page.Items) != 2 || page.Items[0].Name != "Shop-1500" {
		t.Fatalf("customized after clearing: %+v", page)
	}
	var policy support.QueuePolicy
	check("GET", "/v1/console/queue-policies/"+picks[1].Queue, owner, "", 200, &policy)
	if policy.Name != "Shop-1500" || *policy.MessageMinutes != 5 || policy.Effective.MessageMinutes != 5 || policy.Effective.AbandonMinutes != 3 ||
		policy.Inherited.AbandonMinutes != 3 || policy.AbandonMinutes != nil {
		t.Fatalf("one queue: %+v", policy)
	}

	// Another organization sees only its own queues, and none of these.
	theirsPage := pageOf(outsider, "?limit=100")
	if len(theirsPage.Items) != 40 || theirsPage.NextCursor != "" {
		t.Fatalf("other organization: %d items", len(theirsPage.Items))
	}
	if page := pageOf(outsider, "?customized=true"); len(page.Items) != 0 {
		t.Fatalf("other organization, customized: %+v", page)
	}
	check("GET", "/v1/console/queue-policies/"+picks[1].Queue, outsider, "", 404, nil)
	check("PUT", "/v1/console/queue-policies/"+picks[1].Queue, outsider, `{"bot":true}`, 404, nil)
	var organization support.QueuePolicy
	check("GET", "/v1/console/queue-policies/default", outsider, "", 200, &organization)
	if organization.AbandonMinutes != nil || organization.Effective.AbandonMinutes != 10 {
		t.Fatalf("other organization default: %+v", organization)
	}

	// The queue list for pickers pages the same way.
	var queues support.QueuePage
	check("GET", "/v1/queues?q=shop-29&limit=100", owner, "", 200, &queues)
	if len(queues.Items) != 100 || queues.Items[0].Name != "Shop-2900" || queues.NextCursor != "" {
		t.Fatalf("queue picker: %d items, cursor %q", len(queues.Items), queues.NextCursor)
	}
	queues = support.QueuePage{}
	check("GET", "/v1/queues", owner, "", 200, &queues)
	if len(queues.Items) != 50 || queues.Items[0].Name != "Aaa-0000" || queues.NextCursor == "" {
		t.Fatalf("queue picker, first page: %d items", len(queues.Items))
	}
	check("GET", "/v1/queues?limit=500", owner, "", 422, nil)

	// The live dashboard lists only queues with open conversations, not every queue.
	var live support.LiveDashboard
	check("GET", "/v1/console/live", owner, "", 200, &live)
	if len(live.Conversations.Queues) != 0 || live.Conversations.QueuesTruncated {
		t.Fatalf("live queues of an idle organization: %d", len(live.Conversations.Queues))
	}

	// Staff pickers search logins and names and can leave out disabled accounts.
	var staff []support.StaffMember
	check("GET", "/v1/staff?q=OWN&enabled=true", owner, "", 200, &staff)
	if len(staff) != 1 || staff[0].Login != "owner" {
		t.Fatalf("staff search: %+v", staff)
	}
	staff = nil
	check("GET", "/v1/staff?q="+url.QueryEscape("客服"), owner, "", 200, &staff)
	if len(staff) != 0 {
		t.Fatalf("staff search in Chinese: %+v", staff)
	}
	check("GET", "/v1/staff?q=nobody", owner, "", 200, &staff)
	if len(staff) != 0 {
		t.Fatalf("staff search without match: %+v", staff)
	}

	// The page reads a range of the queue_name index in order: no full scan
	// of the organization's queues and no sort of them.
	explain := func(query string, args ...any) (key, extra string, rows int64) {
		t.Helper()
		result, err := db.QueryContext(ctx, "EXPLAIN "+query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer result.Close()
		columns, _ := result.Columns()
		for result.Next() {
			values := make([]sql.NullString, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := result.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			row := map[string]string{}
			for i, column := range columns {
				row[column] = values[i].String
			}
			if row["table"] == "q" {
				fmt.Sscan(row["rows"], &rows)
				return row["key"], row["Extra"], rows
			}
		}
		t.Fatal("no plan row for q")
		return
	}
	key, extra, _ := explain(`SELECT q.id, q.name, p.abandon_minutes FROM support_queues AS q
		LEFT JOIN queue_policies AS p ON p.tenant_id = q.tenant_id AND p.queue_id = q.id
		WHERE q.tenant_id = ? AND q.name > ? ORDER BY q.name LIMIT 51`, mine, "Shop-1000")
	if key != "queue_name" || strings.Contains(extra, "filesort") {
		t.Fatalf("queue page plan: key %q, extra %q", key, extra)
	}
	// Customized starts from the organization's policy rows and looks each queue up by key.
	key, _, rows := explain(`SELECT q.id, q.name FROM queue_policies AS p STRAIGHT_JOIN support_queues AS q ON q.tenant_id = p.tenant_id AND q.id = p.queue_id
		WHERE p.tenant_id = ? AND p.queue_id <> 0 AND (p.bot IS NOT NULL OR p.replies IS NOT NULL) ORDER BY q.name LIMIT 51`, mine)
	if key != "PRIMARY" || rows != 1 {
		t.Fatalf("customized plan: key %q, rows %d", key, rows)
	}
}
