package httpserver

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

// TestQueueExperienceMySQL covers queue status, the bot, leaving a message,
// abandoned waits and queue policies.
func TestQueueExperienceMySQL(t *testing.T) {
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
	tenant := "queue-" + strings.ToLower(rand.Text()[:10])
	const password = "sample secure test password"
	if err := service.BootstrapAdmin(ctx, tenant, "Queue "+tenant, "owner", password); err != nil {
		t.Fatal(err)
	}
	var ready atomic.Bool
	api := handler(&ready, service)
	call := func(method, path, token, body string) (int, []byte) {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = "198.51.100.22:4000"
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		resp := httptest.NewRecorder()
		api.ServeHTTP(resp, request)
		return resp.Code, resp.Body.Bytes()
	}
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		code, data := call(method, path, token, body)
		if code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, code, status, data)
		}
		if out != nil {
			if err := json.Unmarshal(data, out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var owner support.Session
	check("POST", "/v1/staff/login", "", `{"tenant":"`+tenant+`","login":"owner","password":"`+password+`"}`, 200, &owner)
	var tenantID string
	if err := db.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ?", tenant).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	guest := func() support.Session {
		t.Helper()
		var session support.Session
		check("POST", "/v1/tenants/"+tenant+"/guest-sessions", "", `{}`, 200, &session)
		return session
	}
	messages := func(token, id string) []support.Message {
		t.Helper()
		var list []support.Message
		check("GET", "/v1/conversations/"+id+"/messages", token, "", 200, &list)
		return list
	}
	bots := func(list []support.Message) []support.Message {
		var result []support.Message
		for _, message := range list {
			if message.Kind == "bot" {
				result = append(result, message)
			}
		}
		return result
	}

	// A published article for suggestions.
	var article support.Article
	check("POST", "/v1/knowledge/articles", owner.Token, `{"title":"退款多久到账","body":"退款审核通过后 3 到 5 个工作日原路退回。"}`, 200, &article)
	check("PUT", "/v1/knowledge/articles/"+article.ID.String()+"/publication", owner.Token, `{"revision":1,"published":true}`, 200, nil)

	// Two visitors wait. With no agent available there is no estimate.
	alice, bob := guest(), guest()
	var first, second support.Conversation
	check("POST", "/v1/conversations", alice.Token, `{"request_key":"q-1","subject":"Refund","context":{"locale":"zh-CN"}}`, 200, &first)
	check("POST", "/v1/conversations", bob.Token, `{"request_key":"q-2","subject":"Order","context":{"locale":"en-US"}}`, 200, &second)
	welcome := bots(messages(bob.Token, second.ID.String()))
	if len(welcome) != 1 || welcome[0].Bot == nil || welcome[0].Bot.Type != "welcome" || welcome[0].Bot.Queue.Position != 2 ||
		!strings.HasPrefix(welcome[0].Body, "[Auto-reply] ") || !strings.Contains(welcome[0].Body, "No agent is available") {
		t.Fatalf("welcome: %+v", welcome)
	}
	var status support.QueueStatus
	check("GET", "/v1/conversations/"+second.ID.String()+"/queue", bob.Token, "", 200, &status)
	if status.State != "waiting" || status.Position != 2 || status.Waiting != 2 || status.AgentsAvailable || status.EstimatedWaitSeconds != nil {
		t.Fatalf("status without agents: %+v", status)
	}
	check("GET", "/v1/conversations/"+second.ID.String()+"/queue", alice.Token, "", 404, nil)
	check("GET", "/v1/conversations/"+second.ID.String()+"/queue", owner.Token, "", 403, nil)

	// An available agent gives an estimate from the default handle time.
	check("PUT", "/v1/routing/availability", owner.Token, `{"available":true}`, 200, nil)
	status = support.QueueStatus{}
	check("GET", "/v1/conversations/"+second.ID.String()+"/queue", bob.Token, "", 200, &status)
	if !status.AgentsAvailable || status.EstimatedWaitSeconds == nil || *status.EstimatedWaitSeconds != 600 {
		t.Fatalf("status with one agent: %+v", status)
	}
	check("PUT", "/v1/routing/availability", owner.Token, `{"available":false}`, 200, nil)

	// A matching question gets suggestions in the requester's language; the
	// bot does not count as a first response.
	check("POST", "/v1/conversations/"+first.ID.String()+"/messages", alice.Token, `{"request_key":"m-1","body":"请问退款多久到账"}`, 200, nil)
	var suggestion support.Message
	for range 100 {
		for _, message := range bots(messages(alice.Token, first.ID.String())) {
			if message.Bot.Type == "suggestions" {
				suggestion = message
			}
		}
		if suggestion.Bot != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if suggestion.Bot == nil || len(suggestion.Bot.Articles) != 1 || suggestion.Bot.Articles[0].ID != article.ID ||
		!strings.HasPrefix(suggestion.Body, "【自动回复】") {
		t.Fatalf("suggestion: %+v", suggestion)
	}
	var read support.SuggestedArticle
	check("GET", "/v1/conversations/"+first.ID.String()+"/articles/"+article.ID.String(), alice.Token, "", 200, &read)
	if read.Title != "退款多久到账" || !strings.Contains(read.Body, "工作日") {
		t.Fatalf("article: %+v", read)
	}
	check("GET", "/v1/conversations/"+second.ID.String()+"/articles/"+article.ID.String(), bob.Token, "", 404, nil)
	var firstResponse *string
	if err := db.QueryRowContext(ctx, "SELECT CAST(first_response_at AS CHAR) FROM conversations WHERE tenant_id = ? AND id = ?", tenantID, first.ID).Scan(&firstResponse); err != nil || firstResponse != nil {
		t.Fatalf("bot messages must not be a first response: %v %v", firstResponse, err)
	}

	// Leaving a message needs an email or a phone, and works once.
	check("POST", "/v1/conversations/"+second.ID.String()+"/leave-message", bob.Token, `{"name":"Bob"}`, 400, nil)
	check("POST", "/v1/conversations/"+second.ID.String()+"/leave-message", bob.Token, `{"email":"not-an-email"}`, 400, nil)
	check("POST", "/v1/conversations/"+second.ID.String()+"/leave-message", bob.Token, `{"phone":"abc"}`, 400, nil)
	check("POST", "/v1/conversations/"+second.ID.String()+"/leave-message", bob.Token, `{"name":"Bob","email":"bob@example.my","note":"Call me"}`, 200, &status)
	if status.State != "message" {
		t.Fatalf("after leaving a message: %+v", status)
	}
	check("POST", "/v1/conversations/"+second.ID.String()+"/leave-message", bob.Token, `{"email":"bob@example.my"}`, 409, nil)

	// The offer and the abandon close run on old waits only.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	carol := guest()
	var third support.Conversation
	check("POST", "/v1/conversations", carol.Token, `{"request_key":"q-3","subject":"Gone"}`, 200, &third)
	for _, id := range []string{first.ID.String(), second.ID.String(), third.ID.String()} {
		if _, err := db.ExecContext(ctx, "UPDATE conversations SET created_at = created_at - INTERVAL 30 MINUTE WHERE tenant_id = ? AND id = ?", tenantID, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.CheckQueues(ctx, logger); err != nil {
		t.Fatal(err)
	}
	status = support.QueueStatus{}
	check("GET", "/v1/conversations/"+third.ID.String()+"/queue", carol.Token, "", 200, &status)
	if !status.LeaveMessageOffered || status.State != "waiting" {
		t.Fatalf("offer without presence: %+v", status)
	}
	if offers := bots(messages(carol.Token, third.ID.String())); offers[len(offers)-1].Bot.Type != "offer" ||
		len(offers[len(offers)-1].Bot.Actions) != 1 {
		t.Fatalf("offer message: %+v", offers)
	}

	// With presence: an online requester stays, an offline one is closed,
	// and a left message is never closed.
	online := "user:" + tenantID + ":" + alice.ActorID.String()
	service.ConfigureRealtimeStatus(&fakeStatus{online: map[string]bool{online: true}})
	if err := service.CheckQueues(ctx, logger); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		token, id, state, reason string
	}{{alice.Token, first.ID.String(), "waiting", ""}, {bob.Token, second.ID.String(), "message", ""}, {carol.Token, third.ID.String(), "closed", "abandoned"}} {
		status = support.QueueStatus{}
		check("GET", "/v1/conversations/"+c.id+"/queue", c.token, "", 200, &status)
		if status.State != c.state || status.CloseReason != c.reason {
			t.Fatalf("%s: %+v, want %s %s", c.id, status, c.state, c.reason)
		}
	}
	if last := bots(messages(carol.Token, third.ID.String())); last[len(last)-1].Bot.Type != "abandoned" {
		t.Fatalf("abandon note: %+v", last)
	}

	// Queue policies: the default queue first, overrides and validation.
	var policies support.QueueOverridesPage
	check("GET", "/v1/console/queue-policies", owner.Token, "", 200, &policies)
	if len(policies.Items) != 0 || policies.NextCursor != "" {
		t.Fatalf("policies: %+v", policies)
	}
	var organization support.QueuePolicy
	check("GET", "/v1/console/queue-policies/default", owner.Token, "", 200, &organization)
	if organization.Queue != "default" || organization.Effective.AbandonMinutes != 10 || organization.AbandonMinutes != nil {
		t.Fatalf("organization default: %+v", organization)
	}
	check("GET", "/v1/console/queue-policies/default", alice.Token, "", 403, nil)
	check("GET", "/v1/console/queue-policies/123", owner.Token, "", 404, nil)
	check("PUT", "/v1/console/queue-policies/default", owner.Token, `{"abandon_minutes":2000}`, 422, nil)
	check("PUT", "/v1/console/queue-policies/123", owner.Token, `{"abandon_minutes":5}`, 404, nil)
	check("PUT", "/v1/console/queue-policies/default", alice.Token, `{"abandon_minutes":5}`, 403, nil)
	check("PUT", "/v1/console/queue-policies/default", owner.Token, `{"abandon_minutes":0,"bot":false,"replies":{"welcome":{"ms-MY":"  Selamat datang  "}}}`, 200, nil)
	organization = support.QueuePolicy{}
	check("GET", "/v1/console/queue-policies/default", owner.Token, "", 200, &organization)
	if p := organization; p.Effective.AbandonMinutes != 0 || p.Effective.Bot || p.Replies.Welcome.MsMY != "Selamat datang" || p.Replies.Welcome.EnUS != "" ||
		p.Effective.Replies.Welcome.EnUS != "Hello and welcome! We are finding an agent for you." || p.Effective.MessageMinutes != 15 {
		t.Fatalf("policy after edit: %+v", p)
	}
	dave := guest()
	var fourth support.Conversation
	check("POST", "/v1/conversations", dave.Token, `{"request_key":"q-4","subject":"Quiet"}`, 200, &fourth)
	if len(bots(messages(dave.Token, fourth.ID.String()))) != 0 {
		t.Fatal("bot off: no welcome")
	}

	// Automatic replies follow the conversation's language through the queue,
	// the organization default, the system default and the built-in text.
	service.ConfigureQueueDefaults(support.QueueDefaults{AbandonMinutes: 10, MessageMinutes: 15, Bot: true,
		Replies: support.Replies{Welcome: support.ReplyText{EnUS: "System welcome"}, Offline: support.ReplyText{EnUS: "System offline"}}})
	check("PUT", "/v1/console/queue-policies/default", owner.Token,
		`{"replies":{"welcome":{"zh-CN":"组织欢迎语","ms-MY":"Selamat datang organisasi"},"offline":{"zh-CN":"组织暂无客服"}}}`, 200, nil)
	var vip support.Queue
	check("POST", "/v1/queues", owner.Token, `{"name":"VIP"}`, 200, &vip)
	check("PUT", "/v1/console/queue-policies/"+vip.ID.String(), owner.Token, `{"replies":{"welcome":{"zh-CN":"VIP 欢迎语\n第二行"}}}`, 200, nil)
	check("PUT", "/v1/console/queue-policies/default", owner.Token, `{"replies":{"welcome":{"en-US":"Hi \u202edlrow"}}}`, 400, nil)
	check("PUT", "/v1/console/queue-policies/default", owner.Token, `{"replies":{"welcome":{"en-US":"Hi \u0007"}}}`, 400, nil)
	welcomeFor := func(locale, queue, want, offline string) {
		t.Helper()
		requester := guest()
		body := `{"request_key":"r-` + locale + queue + `","subject":"Hello","context":{"locale":"` + locale + `"}`
		if queue != "" {
			body += `,"queue_id":"` + queue + `"`
		}
		var c support.Conversation
		check("POST", "/v1/conversations", requester.Token, body+"}", 200, &c)
		got := bots(messages(requester.Token, c.ID.String()))
		if len(got) != 1 || !strings.Contains(got[0].Body, want) {
			t.Fatalf("welcome in %q for queue %q: want %q, got %+v", locale, queue, want, got)
		}
		if q := got[0].Bot.Queue; q != nil && !q.AgentsAvailable && !strings.Contains(got[0].Body, offline) {
			t.Fatalf("no-agent text in %q: want %q, got %q", locale, offline, got[0].Body)
		}
	}
	check("PUT", "/v1/console/queue-policies/default", owner.Token,
		`{"bot":true,"replies":{"welcome":{"zh-CN":"组织欢迎语","ms-MY":"Selamat datang organisasi"},"offline":{"zh-CN":"组织暂无客服"}}}`, 200, nil)
	welcomeFor("zh-CN", "", "组织欢迎语", "组织暂无客服")
	welcomeFor("ms", "", "Selamat datang organisasi", "Tiada ejen tersedia")
	welcomeFor("fr-FR", "", "System welcome", "System offline")
	welcomeFor("zh-Hans-CN", vip.ID.String(), "VIP 欢迎语\n第二行", "组织暂无客服")
	welcomeFor("en-US", vip.ID.String(), "System welcome", "System offline")
	var vipPolicy support.QueuePolicy
	check("GET", "/v1/console/queue-policies/"+vip.ID.String(), owner.Token, "", 200, &vipPolicy)
	organization = support.QueuePolicy{}
	check("GET", "/v1/console/queue-policies/default", owner.Token, "", 200, &organization)
	if vipPolicy.Name != "VIP" || vipPolicy.Inherited.Replies.Welcome.ZhCN != "组织欢迎语" || vipPolicy.Effective.Replies.Welcome.ZhCN != "VIP 欢迎语\n第二行" ||
		organization.Inherited.Replies.Welcome.EnUS != "System welcome" {
		t.Fatalf("inherited replies: %+v %+v", vipPolicy, organization)
	}
	policies = support.QueueOverridesPage{}
	check("GET", "/v1/console/queue-policies?customized=true", owner.Token, "", 200, &policies)
	if len(policies.Items) != 1 || policies.Items[0].Name != "VIP" || policies.Items[0].Replies.Welcome.ZhCN != "VIP 欢迎语\n第二行" {
		t.Fatalf("customized queues: %+v", policies)
	}
	service.ConfigureQueueDefaults(support.QueueDefaults{AbandonMinutes: 10, MessageMinutes: 15, Bot: true})

	// An agent claiming a conversation closes the queue state.
	check("PUT", "/v1/console/queue-policies/default", owner.Token, `{}`, 200, nil)
	check("POST", "/v1/conversations/"+first.ID.String()+"/claim", owner.Token, "", 200, nil)
	if last := bots(messages(alice.Token, first.ID.String())); last[len(last)-1].Bot.Type != "joined" {
		t.Fatalf("joined note: %+v", last)
	}
	status = support.QueueStatus{}
	check("GET", "/v1/conversations/"+first.ID.String()+"/queue", alice.Token, "", 200, &status)
	if status.State != "assigned" {
		t.Fatalf("assigned: %+v", status)
	}
}
