package httpserver

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

// TestQuickRepliesMySQL covers quick replies: who sees and changes which
// replies, ranking for a conversation, validation, pagination, the use
// counter and the platform sync by external key.
func TestQuickRepliesMySQL(t *testing.T) {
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
	signer := testPlatform(t, service)
	api := handler(&atomic.Bool{}, service)

	request := func(method, path, token, body string, want int, result any) {
		t.Helper()
		reply := chatRequest(api, method, path, token, body)
		if reply.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, reply.Code, want, reply.Body)
		}
		if result != nil {
			// Omitted fields must not keep the values of an earlier response.
			reflect.ValueOf(result).Elem().SetZero()
			if err := json.Unmarshal(reply.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	tenant, other := strings.ToLower(rand.Text()), strings.ToLower(rand.Text())
	staff := func(org, subject, role string) support.Session {
		t.Helper()
		var session support.Session
		request("POST", "/v1/platform/sessions", "", assertion(signer, map[string]any{"act": "staff", "tenant": map[string]any{"id": org},
			"sub": subject, "name": subject, "role": role, "queues": []string{"Sales"}}), 200, &session)
		return session
	}
	admin, agentA, agentB := staff(tenant, "admin", "admin"), staff(tenant, "agent-a", "agent"), staff(tenant, "agent-b", "agent")
	outsider := staff(other, "outside-admin", "admin")

	var queues support.QueuePage
	request("GET", "/v1/queues", admin.Token, "", 200, &queues)
	if len(queues.Items) != 1 || queues.Items[0].Name != "Sales" {
		t.Fatalf("queues: %+v", queues)
	}
	sales := queues.Items[0].ID.String()

	// Customers ask about two variants of one product in the Sales queue.
	conversation := func(subject, variant string) string {
		t.Helper()
		var customer support.Session
		request("POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(tenant, "customer-"+variant,
			map[string]any{"queue": "Sales"})), 200, &customer)
		var room support.Conversation
		request("POST", "/v1/conversations", customer.Token, `{"request_key":"qr-`+variant+`","subject":"`+subject+`","queue_id":"`+sales+`",
			"context":{"item":{"type":"product","id":"sku-1","title":"Rain Jacket","variant_id":"sku-1-`+variant+`","variant":"Colour: `+variant+` / Size: L"}}}`, 200, &room)
		return room.ID.String()
	}
	red, blue := conversation("Red jacket", "red"), conversation("Blue jacket", "blue")

	// Agents see the variant as part of the unverified context.
	var context support.ConversationContext
	request("GET", "/v1/conversations/"+red+"/context", agentA.Token, "", 200, &context)
	if context.Item == nil || context.Item.VariantID != "sku-1-red" || context.Item.Variant != "Colour: red / Size: L" || context.QueueName != "Sales" {
		t.Fatalf("context item: %+v, queue %q", context.Item, context.QueueName)
	}

	create := func(token, body string) support.QuickReply {
		t.Helper()
		var reply support.QuickReply
		request("POST", "/v1/quick-replies", token, body, 200, &reply)
		return reply
	}
	reply := func(title, scope string, shared bool) string {
		kind := ""
		if shared {
			kind = `"shared":true,`
		}
		return `{` + kind + `"title":"` + title + `","texts":{"en-US":"` + title + ` text"}` + scope + `}`
	}
	greeting := create(admin.Token, `{"shared":true,"title":"Greeting","shortcut":"hi","texts":{"en-US":"Hello {customer_name}, I am {agent_name}.","zh-CN":"您好"}}`)
	alpha := create(admin.Token, reply("Alpha", "", true))
	queueTip := create(admin.Token, reply("Queue tip", `,"queue_id":"`+sales+`"`, true))
	product := create(admin.Token, reply("Product", `,"item_id":"sku-1"`, true))
	redVariant := create(admin.Token, reply("Red variant", `,"item_id":"sku-1","variant_id":"sku-1-red"`, true))
	blueVariant := create(admin.Token, reply("Blue variant", `,"item_id":"sku-1","variant_id":"sku-1-blue"`, true))
	otherProduct := create(admin.Token, reply("Other product", `,"item_id":"sku-2"`, true))
	mineOrg := create(agentA.Token, reply("Mine org", "", false))
	mineProduct := create(agentA.Token, reply("Mine product", `,"item_id":"sku-1"`, false))
	theirs := create(agentB.Token, `{"title":"B only","shortcut":"hi","texts":{"ms-MY":"Hai"}}`)
	if !greeting.Shared || greeting.Scope != "organization" || queueTip.Scope != "queue" || queueTip.QueueID.String() != sales || queueTip.QueueName != "Sales" || greeting.QueueName != "" ||
		product.Scope != "product" || redVariant.Scope != "variant" || mineOrg.Shared || !mineOrg.Editable || greeting.Revision != 1 {
		t.Fatalf("created replies: %+v %+v %+v %+v %+v", greeting, queueTip, product, redVariant, mineOrg)
	}
	request("POST", "/v1/quick-replies", agentA.Token, reply("Not mine to share", "", true), 403, nil)

	// The use counter orders replies within a level and records who used it last.
	var used support.QuickReply
	request("POST", "/v1/quick-replies/"+greeting.ID.String()+"/use", agentA.Token, "", 200, &used)
	request("POST", "/v1/quick-replies/"+greeting.ID.String()+"/use", agentB.Token, "", 200, &used)
	if used.UseCount != 2 || used.LastUsedAt == nil || used.Revision != 1 || used.Editable {
		t.Fatalf("used reply: %+v", used)
	}
	request("POST", "/v1/quick-replies/"+theirs.ID.String()+"/use", agentA.Token, "", 404, nil)
	request("POST", "/v1/quick-replies/"+greeting.ID.String()+"/use", outsider.Token, "", 404, nil)

	titles := func(items []support.QuickReply) []string {
		result := make([]string, len(items))
		for i, item := range items {
			result[i] = item.Title
		}
		return result
	}
	list := func(token, query string) []support.QuickReply {
		t.Helper()
		var page support.QuickReplyPage
		request("GET", "/v1/quick-replies?"+query, token, "", 200, &page)
		return page.Items
	}
	ranked := []string{"Red variant", "Mine product", "Product", "Queue tip", "Mine org", "Greeting", "Alpha"}
	if got := titles(list(agentA.Token, "conversation_id="+red)); !slices.Equal(got, ranked) {
		t.Fatalf("ranking for the red variant: %v, want %v", got, ranked)
	}
	ranked[0] = "Blue variant"
	if got := titles(list(agentA.Token, "conversation_id="+blue)); !slices.Equal(got, ranked) {
		t.Fatalf("ranking for the blue variant: %v, want %v", got, ranked)
	}
	if got := titles(list(agentB.Token, "conversation_id="+red)); !slices.Equal(got, []string{"Red variant", "Product", "Queue tip", "B only", "Greeting", "Alpha"}) {
		t.Fatalf("agent B sees: %v", got)
	}
	// Without a conversation every visible reply is listed; the owner filter narrows it.
	if got := titles(list(agentA.Token, "")); len(got) != 9 || slices.Contains(got, "B only") {
		t.Fatalf("all replies for agent A: %v", got)
	}
	if got := titles(list(agentA.Token, "owner=personal")); !slices.Equal(got, []string{"Mine product", "Mine org"}) {
		t.Fatalf("personal replies: %v", got)
	}
	if got := titles(list(agentA.Token, "owner=shared")); len(got) != 7 || slices.Contains(got, "Mine org") {
		t.Fatalf("shared replies: %v", got)
	}
	// Search covers the title, the shortcut and every language, ignoring case.
	if got := titles(list(agentA.Token, "q=HELLO")); !slices.Equal(got, []string{"Greeting"}) {
		t.Fatalf("text search: %v", got)
	}
	if got := titles(list(agentB.Token, "q=hi")); !slices.Equal(got, []string{"B only", "Greeting"}) {
		t.Fatalf("shortcut search: %v", got)
	}
	if got := titles(list(agentA.Token, "q=100%25")); len(got) != 0 {
		t.Fatalf("wildcards must be literal: %v", got)
	}
	if got := titles(list(agentA.Token, "q=sku&conversation_id="+red)); len(got) != 0 {
		t.Fatalf("product IDs are not searched: %v", got)
	}

	// Pages follow the ranking without gaps or repeats.
	var paged []string
	cursor := ""
	for range 10 {
		var page support.QuickReplyPage
		request("GET", "/v1/quick-replies?limit=2&conversation_id="+red+"&cursor="+cursor, agentA.Token, "", 200, &page)
		paged = append(paged, titles(page.Items)...)
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	if ranked[0] = "Red variant"; !slices.Equal(paged, ranked) {
		t.Fatalf("pages: %v, want %v", paged, ranked)
	}
	request("GET", "/v1/quick-replies?cursor=bm9wZQ", agentA.Token, "", 400, nil)
	request("GET", "/v1/quick-replies?limit=101", agentA.Token, "", 422, nil)

	// Isolation: other tenants and other agents get 404, shared replies are read-only for agents.
	path := func(r support.QuickReply) string { return "/v1/quick-replies/" + r.ID.String() }
	request("GET", path(greeting), outsider.Token, "", 404, nil)
	request("PATCH", path(greeting), outsider.Token, `{"revision":1,"title":"Taken"}`, 404, nil)
	request("DELETE", path(greeting), outsider.Token, "", 404, nil)
	request("GET", "/v1/quick-replies?conversation_id="+red, outsider.Token, "", 404, nil)
	if got := list(outsider.Token, ""); len(got) != 0 {
		t.Fatalf("another tenant sees replies: %v", titles(got))
	}
	request("GET", path(theirs), agentA.Token, "", 404, nil)
	request("GET", path(mineOrg), admin.Token, "", 404, nil)
	request("PATCH", path(theirs), agentA.Token, `{"revision":1,"title":"Mine now"}`, 404, nil)
	request("DELETE", path(theirs), agentA.Token, "", 404, nil)
	request("PATCH", path(greeting), agentA.Token, `{"revision":1,"title":"Changed"}`, 403, nil)
	request("DELETE", path(greeting), agentA.Token, "", 403, nil)
	var customer support.Session
	request("POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(tenant, "customer-x", nil)), 200, &customer)
	request("GET", "/v1/quick-replies", customer.Token, "", 403, nil)
	request("POST", "/v1/quick-replies", customer.Token, reply("Customer", "", false), 403, nil)
	request("GET", "/v1/quick-replies", "", "", 401, nil)

	// Validation.
	long := func(n int) string { return strings.Repeat("a", n) }
	for name, test := range map[string]struct {
		body string
		want int
	}{
		"title too long":         {`{"title":"` + long(81) + `","texts":{"en-US":"x"}}`, 422},
		"blank title":            {`{"title":"  ","texts":{"en-US":"x"}}`, 400},
		"text too long":          {`{"title":"t","texts":{"en-US":"` + long(2001) + `"}}`, 422},
		"no text":                {`{"title":"t","texts":{"en-US":"  "}}`, 400},
		"unknown placeholder":    {`{"title":"t","texts":{"en-US":"Hi {customer_email}"}}`, 400},
		"stray brace":            {`{"title":"t","texts":{"en-US":"Hi {customer_name"}}`, 400},
		"text direction":         {`{"title":"t","texts":{"en-US":"Refund ‮00.1$"}}`, 400},
		"control character":      {`{"title":"t","texts":{"en-US":"tab\there"}}`, 400},
		"queue and product":      {`{"title":"t","texts":{"en-US":"x"},"queue_id":"` + sales + `","item_id":"sku-1"}`, 400},
		"variant without item":   {`{"title":"t","texts":{"en-US":"x"},"variant_id":"sku-1-red"}`, 400},
		"upper-case shortcut":    {`{"title":"t","shortcut":"Hi","texts":{"en-US":"x"}}`, 400},
		"shortcut with space":    {`{"title":"t","shortcut":"a b","texts":{"en-US":"x"}}`, 400},
		"shortcut too long":      {`{"title":"t","shortcut":"` + long(33) + `","texts":{"en-US":"x"}}`, 422},
		"product ID too long":    {`{"title":"t","texts":{"en-US":"x"},"item_id":"` + long(129) + `"}`, 422},
		"unknown queue":          {`{"title":"t","texts":{"en-US":"x"},"queue_id":"123"}`, 404},
		"other tenant's queue":   {`{"title":"t","texts":{"en-US":"x"},"queue_id":"` + otherQueue(t, request, outsider) + `"}`, 404},
		"duplicate own shortcut": {`{"title":"t","shortcut":"hi","texts":{"en-US":"x"}}`, 409},
	} {
		// Agent B already has the shortcut "hi".
		reply := chatRequest(api, "POST", "/v1/quick-replies", agentB.Token, test.body)
		if reply.Code != test.want {
			t.Errorf("%s: got %d want %d: %s", name, reply.Code, test.want, reply.Body)
		}
	}
	// A shortcut is unique per owner: agent A may also use "hi", which the shared Greeting has.
	mineHi := create(agentA.Token, `{"title":"My hi","shortcut":"hi","texts":{"en-US":"Hi!\r\nWelcome to {organization_name} about {product_title}."}}`)
	if mineHi.Texts.EnUS != "Hi!\nWelcome to {organization_name} about {product_title}." {
		t.Fatalf("texts are stored with LF line breaks: %q", mineHi.Texts.EnUS)
	}

	// Editing: revisions, clearing fields and moving the scope.
	var edited support.QuickReply
	request("PATCH", path(mineProduct), agentA.Token, `{"revision":2,"title":"Stale"}`, 409, nil)
	request("PATCH", path(mineProduct), agentA.Token, `{"revision":1,"queue_id":"`+sales+`"}`, 400, nil)
	request("PATCH", path(mineProduct), agentA.Token, `{"revision":1,"variant_id":"sku-1-red","item_id":""}`, 400, nil)
	request("PATCH", path(mineProduct), agentA.Token, `{"revision":1,"title":"Mine queue","shortcut":"mq","queue_id":"`+sales+`","item_id":""}`, 200, &edited)
	if edited.Scope != "queue" || edited.Title != "Mine queue" || edited.Shortcut != "mq" || edited.Revision != 2 || edited.UpdatedAt == nil ||
		edited.Texts.EnUS != "Mine product text" {
		t.Fatalf("edited: %+v", edited)
	}
	request("PATCH", path(mineProduct), agentA.Token, `{"revision":2,"shortcut":"","queue_id":"","texts":{"zh-CN":"新文本"}}`, 200, &edited)
	if edited.Scope != "organization" || edited.Shortcut != "" || edited.Texts != (support.QuickReplyTexts{ZhCN: "新文本"}) || edited.Revision != 3 {
		t.Fatalf("cleared: %+v", edited)
	}
	request("PATCH", path(mineProduct), agentA.Token, `{"revision":3,"shortcut":"hi"}`, 409, nil)
	request("PATCH", path(greeting), admin.Token, `{"revision":1,"item_id":"sku-1","variant_id":"sku-1-red"}`, 200, &edited)
	if edited.Scope != "variant" || edited.UseCount != 2 || !edited.Editable {
		t.Fatalf("admin edit of a shared reply: %+v", edited)
	}

	// Platform sync: admins only, by external key, all or none, idempotent.
	sync := func(token, items string, want int) []support.QuickReplySyncResult {
		t.Helper()
		var results []support.QuickReplySyncResult
		var out any
		if want == 200 {
			out = &results
		}
		request("PUT", "/v1/quick-replies/external", token, `{"items":[`+items+`]}`, want, out)
		return results
	}
	items := `{"external_key":"faq/shipping","title":"Shipping","shortcut":"ship","texts":{"en-US":"Ships in 2 days."},"item_id":"sku-1","variant_id":"sku-1-red"},
		{"external_key":"faq:returns","title":"Returns","texts":{"zh-CN":"7 天无理由退货"},"queue":"Returns"},
		{"external_key":"FAQ.hours","title":"Hours","texts":{"ms-MY":"Kami dibuka 9 pagi."}}`
	sync(agentA.Token, items, 403)
	first := sync(admin.Token, items, 200)
	again := sync(admin.Token, items, 200)
	if len(first) != 3 || len(again) != 3 {
		t.Fatalf("sync results: %+v %+v", first, again)
	}
	for i := range first {
		if first[i].Outcome != "created" || again[i].Outcome != "unchanged" || first[i].ID != again[i].ID || first[i].ID.Zero() {
			t.Fatalf("idempotent sync: %+v then %+v", first[i], again[i])
		}
	}
	var synced support.QuickReply
	request("GET", "/v1/quick-replies/"+first[0].ID.String(), agentA.Token, "", 200, &synced)
	if !synced.Shared || synced.ExternalKey != "faq/shipping" || synced.Scope != "variant" || synced.Revision != 1 || synced.Editable {
		t.Fatalf("synced reply: %+v", synced)
	}
	request("GET", "/v1/queues", admin.Token, "", 200, &queues)
	if len(queues.Items) != 2 {
		t.Fatalf("the Returns queue is created by name: %+v", queues)
	}
	request("POST", "/v1/quick-replies/"+first[0].ID.String()+"/use", agentA.Token, "", 200, nil)
	// Changing one item updates it in place and keeps its use count; the rest stay unchanged.
	changed := sync(admin.Token, strings.Replace(items, "Ships in 2 days.", "Ships in 3 days.", 1), 200)
	if changed[0].Outcome != "updated" || changed[1].Outcome != "unchanged" || changed[0].ID != first[0].ID {
		t.Fatalf("update by key: %+v", changed)
	}
	request("GET", "/v1/quick-replies/"+first[0].ID.String(), agentA.Token, "", 200, &synced)
	if synced.Texts.EnUS != "Ships in 3 days." || synced.Revision != 2 || synced.UseCount != 1 {
		t.Fatalf("updated synced reply: %+v", synced)
	}
	// A batch can move a shortcut between its own replies.
	moved := sync(admin.Token, `{"external_key":"faq/shipping","title":"Shipping","shortcut":"post","texts":{"en-US":"Ships in 3 days."},"item_id":"sku-1","variant_id":"sku-1-red"},
		{"external_key":"FAQ.hours","title":"Hours","shortcut":"ship","texts":{"ms-MY":"Kami dibuka 9 pagi."}}`, 200)
	if moved[0].Outcome != "updated" || moved[1].Outcome != "updated" {
		t.Fatalf("moved shortcut: %+v", moved)
	}
	// A shortcut held by another shared reply fails the whole batch.
	sync(admin.Token, `{"external_key":"new-one","title":"New","texts":{"en-US":"x"}},
		{"external_key":"clash","title":"Clash","shortcut":"hi","texts":{"en-US":"x"}}`, 409)
	if got := titles(list(admin.Token, "q=New")); len(got) != 0 {
		t.Fatalf("a failed batch wrote replies: %v", got)
	}
	for name, test := range map[string]struct {
		items string
		want  int
	}{
		"duplicate key":     {`{"external_key":"k","title":"t","texts":{"en-US":"x"}},{"external_key":"k","title":"t","texts":{"en-US":"y"}}`, 400},
		"bad key":           {`{"external_key":"has space","title":"t","texts":{"en-US":"x"}}`, 400},
		"queue name and id": {`{"external_key":"k","title":"t","texts":{"en-US":"x"},"queue":"Sales","queue_id":"` + sales + `"}`, 400},
		"queue and product": {`{"external_key":"k","title":"t","texts":{"en-US":"x"},"queue":"Sales","item_id":"sku-1"}`, 400},
		"unknown queue":     {`{"external_key":"k","title":"t","texts":{"en-US":"x"},"queue_id":"123"}`, 404},
		"no items":          {``, 422},
		"too many items":    {strings.TrimSuffix(strings.Repeat(`{"external_key":"k","title":"t","texts":{"en-US":"x"}},`, 101), ","), 422},
	} {
		got := chatRequest(api, "PUT", "/v1/quick-replies/external", admin.Token, `{"items":[`+test.items+`]}`)
		if got.Code != test.want {
			t.Errorf("sync %s: got %d want %d: %s", name, got.Code, test.want, got.Body)
		}
	}
	// A full batch of 100 items fits the request limits.
	var batch []string
	for i := range 100 {
		batch = append(batch, fmt.Sprintf(`{"external_key":"bulk-%d","title":"Bulk %d","texts":{"zh-CN":"%s","en-US":"%s","ms-MY":"%s"}}`,
			i, i, strings.Repeat("好", 2000), long(2000), long(2000)))
	}
	if got := sync(admin.Token, strings.Join(batch, ","), 200); len(got) != 100 || got[99].Outcome != "created" {
		t.Fatalf("full batch: %d results", len(got))
	}

	// Delete by key: admins only, unknown keys ignored, safe to repeat.
	var deletion support.QuickReplyDeletion
	request("POST", "/v1/quick-replies/external/deletions", agentA.Token, `{"external_keys":["faq/shipping"]}`, 403, nil)
	request("POST", "/v1/quick-replies/external/deletions", admin.Token, `{"external_keys":["bad key"]}`, 400, nil)
	request("POST", "/v1/quick-replies/external/deletions", outsider.Token, `{"external_keys":["faq/shipping"]}`, 200, &deletion)
	if deletion.Deleted != 0 {
		t.Fatalf("another tenant deleted %d replies", deletion.Deleted)
	}
	request("POST", "/v1/quick-replies/external/deletions", admin.Token, `{"external_keys":["faq/shipping","faq:returns","never-synced"]}`, 200, &deletion)
	if deletion.Deleted != 2 {
		t.Fatalf("deleted %d, want 2", deletion.Deleted)
	}
	request("POST", "/v1/quick-replies/external/deletions", admin.Token, `{"external_keys":["faq/shipping"]}`, 200, &deletion)
	if deletion.Deleted != 0 {
		t.Fatalf("repeated delete removed %d", deletion.Deleted)
	}
	request("GET", "/v1/quick-replies/"+first[0].ID.String(), agentA.Token, "", 404, nil)
	bulk := make([]string, 100)
	for i := range bulk {
		bulk[i] = fmt.Sprintf(`"bulk-%d"`, i)
	}
	request("POST", "/v1/quick-replies/external/deletions", admin.Token, `{"external_keys":[`+strings.Join(bulk, ",")+`]}`, 200, &deletion)
	if deletion.Deleted != 100 {
		t.Fatalf("bulk delete removed %d", deletion.Deleted)
	}

	// Owners delete their own replies; admins delete shared ones.
	request("DELETE", path(mineOrg), agentA.Token, "", 200, nil)
	request("GET", path(mineOrg), agentA.Token, "", 404, nil)
	request("DELETE", path(otherProduct), admin.Token, "", 200, nil)
	for _, gone := range []support.QuickReply{alpha, blueVariant} {
		request("DELETE", path(gone), admin.Token, "", 200, nil)
	}
	if got := titles(list(agentA.Token, "conversation_id="+blue)); !slices.Equal(got, []string{"Product", "Queue tip", "Mine queue", "My hi", "Hours"}) {
		t.Fatalf("after deletions: %v", got)
	}
}

// otherQueue returns the ID of a queue in the outsider's tenant.
func otherQueue(t *testing.T, request func(string, string, string, string, int, any), outsider support.Session) string {
	t.Helper()
	var queues support.QueuePage
	request("GET", "/v1/queues", outsider.Token, "", 200, &queues)
	if len(queues.Items) == 0 {
		t.Fatal("the outsider has no queue")
	}
	return queues.Items[0].ID.String()
}
