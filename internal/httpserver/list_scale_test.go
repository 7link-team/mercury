package httpserver

import (
	"cmp"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
	"sevenlink.im/pkg/guid"
)

// TestListsAtScaleMySQL seeds thousands of agents, messages, child
// organizations, quick replies and articles and checks that each list pages
// through them in a stable order, searches, keeps other organizations out,
// and reads a bounded range of an index (EXPLAIN) instead of every row.
func TestListsAtScaleMySQL(t *testing.T) {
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
	service := support.New(db)
	service.SetIDSource(runtime.IDs)
	suffix := strings.ToLower(rand.Text()[:8])
	slug, otherSlug, operatorSlug := "scale-"+suffix, "scale-other-"+suffix, "scale-ops-"+suffix
	const password = "scale integration password"
	for _, tenant := range []string{slug, otherSlug, operatorSlug} {
		if err := service.BootstrapAdmin(ctx, tenant, "Scale "+tenant, "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	service.ConfigureConsole(support.ConsoleConfig{OperatorTenant: operatorSlug})
	api := handler(&atomic.Bool{}, service)
	request := func(method, path, token, body string, want int, output any) {
		t.Helper()
		response := chatRequest(api, method, path, token, body)
		if response.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, response.Code, want, response.Body)
		}
		if output != nil {
			if err := json.Unmarshal(response.Body.Bytes(), output); err != nil {
				t.Fatal(err)
			}
		}
	}
	login := func(tenant string) support.Session {
		t.Helper()
		var session support.Session
		request("POST", "/v1/staff/login", "", `{"tenant":"`+tenant+`","login":"owner","password":"`+password+`"}`, 200, &session)
		return session
	}
	owner, outsider, operator := login(slug), login(otherSlug), login(operatorSlug)
	agent, err := service.Provision(ctx, slug, slug)
	if err != nil {
		t.Fatal(err)
	}
	guest, err := service.OpenGuest(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	tenantOf := func(tenant string) guid.ID {
		var id guid.ID
		if err := db.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ?", tenant).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mine, theirs := tenantOf(slug), tenantOf(otherSlug)
	// insert adds rows in batches of 500.
	insert := func(table, columns string, count int, row func(i int) []any) {
		t.Helper()
		width := strings.Count(columns, ",") + 1
		placeholder := "(" + strings.TrimSuffix(strings.Repeat("?,", width), ",") + ")"
		for start := 0; start < count; start += 500 {
			var values []string
			var args []any
			for i := start; i < min(start+500, count); i++ {
				values = append(values, placeholder)
				args = append(args, row(i)...)
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO "+table+" ("+columns+") VALUES "+strings.Join(values, ","), args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	explain := func(query string, args ...any) []map[string]string {
		t.Helper()
		result, err := db.QueryContext(ctx, "EXPLAIN "+query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer result.Close()
		columns, _ := result.Columns()
		var plan []map[string]string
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
			plan = append(plan, row)
		}
		return plan
	}
	// planFor returns the plan rows of one table and fails on a full scan or a sort of it.
	planFor := func(plan []map[string]string, table string) []map[string]string {
		t.Helper()
		var rows []map[string]string
		for _, row := range plan {
			if row["table"] != table {
				continue
			}
			if row["type"] == "ALL" || strings.Contains(row["Extra"], "filesort") {
				t.Fatalf("plan for %s scans or sorts: %+v", table, plan)
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			t.Fatalf("no plan rows for %s: %+v", table, plan)
		}
		return rows
	}

	// Agents: 3,000 enabled accounts, the first 1,500 in the Sales queue, and
	// 40 in another organization with the same logins.
	const agents = 3000
	var sales support.Queue
	request("POST", "/v1/queues", owner.Token, `{"name":"Sales"}`, 200, &sales)
	var other support.Queue
	request("POST", "/v1/queues", owner.Token, `{"name":"Other"}`, 200, &other)
	request("PUT", "/v1/queues/"+sales.ID.String()+"/members/"+agent.ActorID.String(), owner.Token, `{"member":true}`, 200, nil)
	agentID := func(base int64, i int) int64 { return base + int64(i) }
	name := func(i int) string {
		if i%10 == 0 {
			return fmt.Sprintf("客服 %04d", i)
		}
		return fmt.Sprintf("Agent %04d", i)
	}
	seedAgents := func(tenant guid.ID, base int64, count int) {
		insert("actors", "tenant_id, id, role", count, func(i int) []any { return []any{tenant, agentID(base, i), "agent"} })
		insert("staff_accounts", "tenant_id, login_name, actor_id, salt, password_hash, display_name", count, func(i int) []any {
			return []any{tenant, fmt.Sprintf("agent-%04d", i), agentID(base, i), make([]byte, 16), make([]byte, 32), name(i)}
		})
	}
	seedAgents(mine, 8_100_000_000, agents)
	seedAgents(theirs, 8_110_000_000, 40)
	insert("support_queue_members", "tenant_id, queue_id, agent_id", 1500, func(i int) []any { return []any{mine, sales.ID, agentID(8_100_000_000, i)} })

	var room support.Conversation
	request("POST", "/v1/conversations", guest.Token, `{"request_key":"scale","subject":"Scale","queue_id":"`+sales.ID.String()+`"}`, 200, &room)
	base := "/v1/conversations/" + room.ID.String()
	request("POST", base+"/claim", agent.Token, "", 200, nil)

	// Transfer targets and assignees search and page.
	{
		targets := func(token, query string) []support.TransferTarget {
			t.Helper()
			var page []support.TransferTarget
			request("GET", "/v1/conversations/transfer-targets?conversation_id="+room.ID.String()+query, token, "", 200, &page)
			return page
		}
		walk := func(path string) []string {
			t.Helper()
			var logins []string
			for after := ""; ; {
				var page []support.TransferTarget
				request("GET", path+"&after="+url.QueryEscape(after), agent.Token, "", 200, &page)
				for _, target := range page {
					logins = append(logins, target.Login)
				}
				if len(page) < 100 {
					return logins
				}
				after = page[len(page)-1].Login
			}
		}
		first := targets(agent.Token, "")
		if len(first) != 100 || first[0].Login != "agent-0000" || first[99].Login != "agent-0099" {
			t.Fatalf("first page: %d, %+v", len(first), first[0])
		}
		all := walk("/v1/conversations/transfer-targets?conversation_id=" + room.ID.String())
		if len(all) != 1500 || !slices.IsSorted(all) || all[1499] != "agent-1499" {
			t.Fatalf("walked %d targets", len(all))
		}
		if found := targets(agent.Token, "&q=agent-14"); len(found) != 100 || found[0].Login != "agent-1400" {
			t.Fatalf("search by login: %d", len(found))
		}
		if found := walk("/v1/conversations/transfer-targets?conversation_id=" + room.ID.String() + "&q=" + url.QueryEscape("客服")); len(found) != 150 {
			t.Fatalf("search by name: %d", len(found))
		}
		if found := targets(agent.Token, "&q=AGENT-0007"); len(found) != 1 || found[0].Name != "Agent 0007" {
			t.Fatalf("search ignoring case: %+v", found)
		}
		// Agents outside the queue are not offered, nor are other organizations'.
		if found := targets(agent.Token, "&q=agent-2"); len(found) != 0 {
			t.Fatalf("non-members offered: %+v", found)
		}
		request("GET", "/v1/conversations/transfer-targets?conversation_id="+room.ID.String(), outsider.Token, "", 404, nil)
		request("GET", "/v1/conversations/transfer-targets?q="+url.QueryEscape("a\nb"), agent.Token, "", 400, nil)

		var ticket support.Ticket
		request("POST", base+"/ticket", agent.Token, "", 200, &ticket)
		var assignees []support.TransferTarget
		request("GET", "/v1/tickets/"+ticket.ID.String()+"/assignees?q=agent-149", agent.Token, "", 200, &assignees)
		if len(assignees) != 10 || assignees[0].Login != "agent-1490" {
			t.Fatalf("assignee search: %+v", assignees)
		}
		request("GET", "/v1/tickets/"+ticket.ID.String()+"/assignees?q=agent-0&after=agent-0998", agent.Token, "", 200, &assignees)
		if len(assignees) != 1 || assignees[0].Login != "agent-0999" {
			t.Fatalf("assignee search after a login: %+v", assignees)
		}

		// The page walks staff logins in order and stops when it is full.
		plan := explain(`SELECT a.id FROM staff_accounts AS sa STRAIGHT_JOIN actors AS a ON a.tenant_id = sa.tenant_id AND a.id = sa.actor_id
			WHERE sa.tenant_id = ? AND a.role = 'agent' AND a.enabled AND a.id <> ? AND sa.login_name > ?
			AND (CONVERT(sa.login_name USING utf8mb4) COLLATE utf8mb4_0900_ai_ci LIKE ? ESCAPE '!' OR sa.display_name LIKE ? ESCAPE '!')
			ORDER BY sa.login_name LIMIT 100`, mine, agent.ActorID, "", "%客服%", "%客服%")
		if row := planFor(plan, "sa")[0]; row["key"] != "PRIMARY" {
			t.Fatalf("transfer target plan: %+v", plan)
		}
	}

	// Message history opens at the newest page and walks back.
	{
		var last int64
		if err := db.QueryRowContext(ctx, "SELECT last_seq FROM conversations WHERE tenant_id = ? AND id = ?", mine, room.ID).Scan(&last); err != nil {
			t.Fatal(err)
		}
		const seeded = 3000
		insert("messages", "tenant_id, conversation_id, seq, author_id, request_key, body, id", seeded, func(i int) []any {
			seq := last + int64(i) + 1
			return []any{mine, room.ID, seq, guest.ActorID, fmt.Sprintf("scale-%030d", seq), fmt.Sprintf("message %d", seq), 8_200_000_000 + int64(i)}
		})
		last += seeded
		if _, err := db.ExecContext(ctx, "UPDATE conversations SET last_seq = ? WHERE tenant_id = ? AND id = ?", last, mine, room.ID); err != nil {
			t.Fatal(err)
		}
		history := func(token, query string) []support.Message {
			t.Helper()
			var page []support.Message
			request("GET", base+"/messages?"+query, token, "", 200, &page)
			return page
		}
		newest := history(agent.Token, fmt.Sprintf("before=%d", last+1))
		if len(newest) != 50 || newest[0].Sequence != last-49 || newest[49].Sequence != last {
			t.Fatalf("newest page: %d from %d", len(newest), newest[0].Sequence)
		}
		var sequences []int64
		for before := last + 1; ; {
			page := history(guest.Token, fmt.Sprintf("before=%d&limit=100", before))
			if len(page) == 0 {
				break
			}
			for i := len(page) - 1; i >= 0; i-- {
				sequences = append(sequences, page[i].Sequence)
			}
			before = page[0].Sequence
		}
		if int64(len(sequences)) != last {
			t.Fatalf("walked back %d of %d messages", len(sequences), last)
		}
		for i, sequence := range sequences {
			if sequence != last-int64(i) {
				t.Fatalf("message %d is %d", i, sequence)
			}
		}
		// Sync keeps reading forward from the newest message it has.
		if page := history(agent.Token, fmt.Sprintf("after=%d", last-10)); len(page) != 10 || page[9].Sequence != last {
			t.Fatalf("forward sync: %d", len(page))
		}
		if page := history(agent.Token, "after=100&before=200&limit=50"); len(page) != 50 || page[0].Sequence != 150 || page[49].Sequence != 199 {
			t.Fatalf("between: %d from %d", len(page), page[0].Sequence)
		}
		if page := history(agent.Token, "before=1"); len(page) != 0 {
			t.Fatalf("before the first message: %d", len(page))
		}
		request("GET", base+"/messages?before=10", outsider.Token, "", 404, nil)
		plan := explain(`SELECT m.seq, m.body, m.created_at FROM messages AS m FORCE INDEX (PRIMARY) WHERE m.tenant_id = ? AND m.conversation_id = ?
			AND m.seq > ? AND m.seq < ? ORDER BY m.seq DESC LIMIT 50`, mine, room.ID, 0, 1500)
		if row := planFor(plan, "m")[0]; row["key"] != "PRIMARY" || row["type"] != "range" {
			t.Fatalf("history plan: %+v", plan)
		}
	}

	// Child organizations search and page.
	{
		const children = 3000
		childSlug := func(i int) string { return fmt.Sprintf("c%s-%04d", suffix, i) }
		insert("tenants", "id, slug, display_name, kind, parent_id", children, func(i int) []any {
			display := fmt.Sprintf("Shop %04d", i)
			if i%100 == 0 {
				display = fmt.Sprintf("商场 %04d", i)
			}
			return []any{8_300_000_000 + int64(i), childSlug(i), display, "merchant", mine}
		})
		insert("tenants", "id, slug, display_name, parent_id", 20, func(i int) []any {
			return []any{8_310_000_000 + int64(i), fmt.Sprintf("d%s-%04d", suffix, i), fmt.Sprintf("Shop %04d", i), theirs}
		})
		page := func(token, query string) support.ChildTenantPage {
			t.Helper()
			var page support.ChildTenantPage
			request("GET", "/v1/console/children"+query, token, "", 200, &page)
			return page
		}
		walk := func(token, query string) []string {
			t.Helper()
			var slugs []string
			for cursor := ""; ; {
				next := page(token, "?limit=100&cursor="+url.QueryEscape(cursor)+query)
				for _, child := range next.Items {
					slugs = append(slugs, child.Slug)
				}
				if next.NextCursor == "" {
					return slugs
				}
				cursor = next.NextCursor
			}
		}
		first := page(owner.Token, "")
		if len(first.Items) != 50 || first.Items[0].Slug != childSlug(0) || first.Items[0].Kind != "merchant" || first.NextCursor == "" {
			t.Fatalf("first page: %+v", first)
		}
		if all := walk(owner.Token, ""); len(all) != children || !slices.IsSorted(all) {
			t.Fatalf("walked %d children", len(all))
		}
		if found := walk(owner.Token, "&q="+url.QueryEscape(fmt.Sprintf("C%s-12", suffix))); len(found) != 100 || found[0] != childSlug(1200) {
			t.Fatalf("slug prefix: %d", len(found))
		}
		if found := walk(owner.Token, "&q="+url.QueryEscape("商场")); len(found) != 30 {
			t.Fatalf("name search: %d", len(found))
		}
		if found := page(owner.Token, "?q="+url.QueryEscape("SHOP 0007")); len(found.Items) != 1 || found.Items[0].Slug != childSlug(7) {
			t.Fatalf("name search ignoring case: %+v", found)
		}
		if theirsPage := walk(outsider.Token, ""); len(theirsPage) != 20 || !strings.HasPrefix(theirsPage[0], "d") {
			t.Fatalf("other organization: %d", len(theirsPage))
		}
		request("GET", "/v1/console/children?cursor=%25%25", owner.Token, "", 400, nil)
		request("GET", "/v1/console/children?limit=101", owner.Token, "", 422, nil)
		request("GET", "/v1/console/children", agent.Token, "", 403, nil)
		plan := explain(`SELECT slug FROM tenants FORCE INDEX (tenant_parent_slug) WHERE parent_id = ? AND (slug LIKE ? ESCAPE '!' OR display_name LIKE ? ESCAPE '!')
			AND slug > ? ORDER BY slug LIMIT 51`, mine, "c%", "%c%", childSlug(1000))
		if row := planFor(plan, "tenants")[0]; row["key"] != "tenant_parent_slug" {
			t.Fatalf("children plan: %+v", plan)
		}
	}

	// Quick replies rank a bounded page.
	{
		type seed struct {
			owner        guid.ID
			title        string
			queue        any
			item, varied any
			uses         int
		}
		var replies []seed
		add := func(count int, make func(i int) seed) {
			for i := range count {
				replies = append(replies, make(i))
			}
		}
		add(3000, func(i int) seed { return seed{title: fmt.Sprintf("Org %05d", i), uses: i % 7} })
		add(300, func(i int) seed { return seed{owner: agent.ActorID, title: fmt.Sprintf("Mine %05d", i), uses: i % 5} })
		add(300, func(i int) seed { return seed{title: fmt.Sprintf("Sales %05d", i), queue: sales.ID, uses: i % 3} })
		add(300, func(i int) seed { return seed{title: fmt.Sprintf("Other %05d", i), queue: other.ID} })
		add(200, func(i int) seed { return seed{title: fmt.Sprintf("Jacket %05d", i), item: "sku-1", uses: i % 4} })
		add(100, func(i int) seed { return seed{title: fmt.Sprintf("Boots %05d", i), item: "sku-2"} })
		add(50, func(i int) seed {
			return seed{title: fmt.Sprintf("Red %05d", i), item: "sku-1", varied: "sku-1-red", uses: i % 2}
		})
		add(50, func(i int) seed {
			return seed{owner: agent.ActorID, title: fmt.Sprintf("My red %05d", i), item: "sku-1", varied: "sku-1-red"}
		})
		add(50, func(i int) seed { return seed{title: fmt.Sprintf("Blue %05d", i), item: "sku-1", varied: "sku-1-blue"} })
		add(100, func(i int) seed { return seed{owner: owner.ActorID, title: fmt.Sprintf("Owner %05d", i)} })
		insert("quick_replies", "tenant_id, id, owner_id, title, texts, queue_id, item_id, variant_id, use_count", len(replies), func(i int) []any {
			r := replies[i]
			return []any{mine, 8_400_000_000 + int64(i), r.owner, r.title, `{"en-US":"` + r.title + `"}`, r.queue, r.item, r.varied, r.uses}
		})
		insert("quick_replies", "tenant_id, id, title, texts", 100, func(i int) []any {
			return []any{theirs, 8_410_000_000 + int64(i), fmt.Sprintf("Org %05d", i), `{"en-US":"x"}`}
		})
		type ranked struct {
			level, shared, uses int
			title               string
			id                  int64
		}
		expected := func(visible func(seed) (int, bool)) []string {
			var order []ranked
			for i, r := range replies {
				if r.owner != 0 && r.owner != agent.ActorID {
					continue
				}
				level, ok := visible(r)
				if !ok {
					continue
				}
				shared := 0
				if r.owner == 0 {
					shared = 1
				}
				order = append(order, ranked{level, shared, r.uses, r.title, 8_400_000_000 + int64(i)})
			}
			slices.SortFunc(order, func(a, b ranked) int {
				return cmp.Or(cmp.Compare(a.level, b.level), cmp.Compare(a.shared, b.shared), cmp.Compare(b.uses, a.uses),
					cmp.Compare(a.title, b.title), cmp.Compare(a.id, b.id))
			})
			titles := make([]string, len(order))
			for i, r := range order {
				titles[i] = r.title
			}
			return titles
		}
		level := func(r seed) int {
			switch {
			case r.varied != nil:
				return 0
			case r.item != nil:
				return 1
			case r.queue != nil:
				return 2
			}
			return 3
		}
		walk := func(query string) []string {
			t.Helper()
			var titles []string
			for cursor, pages := "", 0; ; pages++ {
				if pages > 100 {
					t.Fatal("paging does not end")
				}
				var page support.QuickReplyPage
				request("GET", "/v1/quick-replies?limit=100&cursor="+url.QueryEscape(cursor)+query, agent.Token, "", 200, &page)
				for _, reply := range page.Items {
					titles = append(titles, reply.Title)
				}
				if page.NextCursor == "" {
					return titles
				}
				cursor = page.NextCursor
			}
		}
		// Without a conversation: every reply the agent can see, in rank order.
		if got, want := walk(""), expected(func(r seed) (int, bool) { return level(r), true }); !slices.Equal(got, want) {
			t.Fatalf("all replies: got %d, want %d; first %v / %v", len(got), len(want), got[:min(3, len(got))], want[:3])
		}
		if got := walk("&owner=personal"); len(got) != 350 || got[0] != "My red 00000" {
			t.Fatalf("personal: %d %v", len(got), got[:1])
		}
		// For a conversation about the red variant in Sales: its variant, product, queue, then general.
		var context support.Conversation
		request("POST", "/v1/conversations", guest.Token, `{"request_key":"scale-red","subject":"Red","queue_id":"`+sales.ID.String()+`",
			"context":{"item":{"type":"product","id":"sku-1","title":"Jacket","variant_id":"sku-1-red","variant":"Red"}}}`, 200, &context)
		want := expected(func(r seed) (int, bool) {
			l := level(r)
			return l, (l == 0 && r.varied == "sku-1-red") || (l == 1 && r.item == "sku-1") || (l == 2 && r.queue == sales.ID) || l == 3
		})
		if got := walk("&conversation_id=" + context.ID.String()); !slices.Equal(got, want) || got[0] != "My red 00000" {
			t.Fatalf("ranked for a conversation: got %d, want %d", len(got), len(want))
		}
		if got := walk("&conversation_id=" + context.ID.String() + "&q=red"); len(got) != 100 {
			t.Fatalf("search in a conversation: %d", len(got))
		}
		// Each part reads its own index range in rank order: no sort of the organization's replies.
		for name, part := range map[string]struct {
			where string
			args  []any
			key   string
		}{
			"scope":   {"owner_id = 0 AND scope_level = ?", []any{3}, "quick_reply_rank"},
			"variant": {"owner_id = 0 AND item_id = ? AND variant_id = ?", []any{"sku-1", "sku-1-red"}, "quick_reply_item_rank"},
			"product": {"owner_id = 0 AND item_id = ? AND variant_id IS NULL", []any{"sku-1"}, "quick_reply_item_rank"},
			"queue":   {"owner_id = 0 AND queue_id = ?", []any{sales.ID}, "quick_reply_queue_rank"},
		} {
			plan := explain(`SELECT id FROM quick_replies WHERE tenant_id = ? AND `+part.where+`
				AND (use_count < ? OR (use_count = ? AND (title > ? OR (title = ? AND id > ?)))) ORDER BY use_count DESC, title, id LIMIT 101`,
				append(append([]any{mine}, part.args...), 3, 3, "M", "M", 1)...)
			if row := planFor(plan, "quick_replies")[0]; row["key"] != part.key {
				t.Fatalf("%s plan: %+v", name, plan)
			}
		}
	}

	// Knowledge search uses the full-text index.
	{
		const articles = 5000
		body := func(i int) string {
			switch i {
			case 10:
				return "退货运费说明：七天无理由退货"
			case 20:
				return "Meet at the main gate"
			}
			return fmt.Sprintf("常见问题 %05d", i)
		}
		insert("knowledge_articles", "tenant_id, id, draft_title, draft_body, live_title, live_body", articles, func(i int) []any {
			title := fmt.Sprintf("Article %05d", i)
			return []any{mine, 8_500_000_000 + int64(i), title, body(i), title, body(i)}
		})
		insert("knowledge_articles", "tenant_id, id, draft_title, draft_body, live_title, live_body", 50, func(i int) []any {
			return []any{theirs, 8_510_000_000 + int64(i), "退货运费", body(10), "退货运费", body(10)}
		})
		search := func(token, query string) []support.Article {
			t.Helper()
			var found []support.Article
			request("GET", "/v1/knowledge/articles?"+query, token, "", 200, &found)
			return found
		}
		for query, want := range map[string]int{"退货运费": 1, "main": 1, "MAIN GATE": 1, "退": 1, "Article 0001": 10, "无理由 退货": 0, "gate main": 0} {
			if found := search(agent.Token, "q="+url.QueryEscape(query)); len(found) != want {
				t.Fatalf("search %q: %d, want %d", query, len(found), want)
			}
		}
		first := search(agent.Token, "q="+url.QueryEscape("常见问题"))
		next := search(agent.Token, "q="+url.QueryEscape("常见问题")+"&after="+first[49].ID.String())
		if len(first) != 50 || len(next) != 50 || next[0].ID <= first[49].ID {
			t.Fatalf("search pages: %d then %d", len(first), len(next))
		}
		if drafts := search(owner.Token, "drafts=true&q="+url.QueryEscape("main gate")); len(drafts) != 1 {
			t.Fatalf("draft search: %d", len(drafts))
		}
		if theirsFound := search(outsider.Token, "q="+url.QueryEscape("退货运费")); len(theirsFound) != 50 {
			t.Fatalf("other organization: %d", len(theirsFound))
		}
		// The index finds the matching articles; only those are sorted by ID.
		for column, key := range map[string]string{"live": "knowledge_search", "draft": "knowledge_draft_search"} {
			plan := explain(`SELECT id FROM knowledge_articles WHERE tenant_id = ? AND id > ? AND MATCH(`+column+`_title, `+column+`_body)
				AGAINST (? IN BOOLEAN MODE) AND (LOCATE(?, `+column+`_title) > 0 OR LOCATE(?, `+column+`_body) > 0) ORDER BY id LIMIT 50`,
				mine, 0, `+"退货运费"`, "退货运费", "退货运费")
			if row := plan[0]; len(plan) != 1 || row["type"] != "fulltext" || row["key"] != key {
				t.Fatalf("%s search plan: %+v", column, plan)
			}
		}
	}

	// Live dashboard reads busy agents and the first logins.
	{
		// Agents agent-0000 to agent-0029 hold 30 down to 1 open conversations.
		var rows [][]any
		for i := range 30 {
			for range 30 - i {
				rows = append(rows, []any{mine, 8_600_000_000 + int64(len(rows)), guest.ActorID, agentID(8_100_000_000, i),
					fmt.Sprintf("busy-%031d", len(rows)), "Busy"})
			}
		}
		insert("conversations", "tenant_id, id, requester_id, agent_id, request_key, subject", len(rows), func(i int) []any { return rows[i] })
		var enabled, active int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM actors WHERE tenant_id = ? AND role = 'agent' AND enabled`, mine).Scan(&enabled); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM conversations WHERE tenant_id = ? AND closed_at IS NULL AND agent_id IS NOT NULL`,
			mine).Scan(&active); err != nil {
			t.Fatal(err)
		}
		var live support.LiveDashboard
		request("GET", "/v1/console/live", owner.Token, "", 200, &live)
		list := live.Agents.List
		if live.Agents.Enabled != enabled || live.Agents.ActiveConversations != active || len(list) != 200 || !live.Agents.Truncated {
			t.Fatalf("agents: enabled %d/%d, active %d/%d, listed %d", live.Agents.Enabled, enabled, live.Agents.ActiveConversations, active, len(list))
		}
		// The provisioned agent holds one conversation and has no login, so it
		// ranks first among those with one; idle agents follow by login.
		if list[0].Login != "agent-0000" || list[0].Active != 30 || list[29].ID != agent.ActorID || list[30].Login != "agent-0029" ||
			list[30].Active != 1 || list[31].Active != 0 || list[31].Login != "agent-0030" || list[199].Login != "agent-0198" {
			t.Fatalf("agent order: %+v %+v %+v %+v", list[0], list[29], list[30], list[31])
		}
		plan := explain(`SELECT COUNT(*), COALESCE(SUM(a.capacity), 0) FROM actors AS a FORCE INDEX (actor_enabled_agents)
			WHERE a.tenant_id = ? AND a.role = 'agent' AND a.enabled = TRUE`, mine)
		if row := planFor(plan, "a")[0]; row["key"] != "actor_enabled_agents" || !strings.Contains(row["Extra"], "Using index") {
			t.Fatalf("agent count plan: %+v", plan)
		}

		// The platform overview starts from open conversations, not from every tenant.
		var overview support.PlatformOverview
		request("GET", "/v1/console/overview", operator.Token, "", 200, &overview)
		if len(overview.Tenants) != 100 || overview.Tenants[0].Slug != slug || overview.Tenants[0].Active != active {
			t.Fatalf("overview: %d tenants, first %+v", len(overview.Tenants), overview.Tenants[0])
		}
		request("GET", "/v1/console/overview?q="+suffix[:4], operator.Token, "", 200, &overview)
		plan = explain(`SELECT tenant_id, COUNT(*) FROM conversations WHERE closed_at IS NULL GROUP BY tenant_id`)
		if row := plan[0]; row["type"] == "ALL" || row["key"] == "" {
			t.Fatalf("busy tenants plan: %+v", plan)
		}
		plan = explain(`SELECT id, slug, display_name FROM tenants FORCE INDEX (tenants_slug_uq) WHERE slug LIKE ? ORDER BY slug LIMIT 600`, "c%")
		if row := planFor(plan, "tenants")[0]; row["key"] != "tenants_slug_uq" {
			t.Fatalf("idle tenants plan: %+v", plan)
		}
	}
}
