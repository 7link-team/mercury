package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestNotificationSchedulingMySQL(t *testing.T) {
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
	t.Cleanup(func() { _ = db.Close() })
	service := newMySQLSupport(t, db)
	operatorSlug, tenant := "op-"+strings.ToLower(rand.Text()), "sched-"+strings.ToLower(rand.Text())
	const password = "sample secure test password"
	for _, slug := range []string{operatorSlug, tenant} {
		if err := service.BootstrapAdmin(ctx, slug, "Org "+slug, "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	service.ConfigureConsole(support.ConsoleConfig{OperatorTenant: operatorSlug})
	signer := testPlatform(t, service)
	pushes := make(chan string, 32) // device token of each push
	service.ConfigurePush(nil, testPushProvider(func(token string, _ notify.Message) notify.Outcome {
		pushes <- token
		if strings.HasPrefix(token, "Rejecting") {
			return notify.Rejected
		}
		return notify.Accepted
	}))
	sms := &fakeSender{run: tenant, name: "sms", sent: make(chan notify.Envelope, 16)}
	service.Notifier().ConfigureChannels(notify.Channels{SMS: map[string]notify.Sender{"sms": sms}, Routes: map[string]string{"*": "sms"}})
	service.ConfigureNotifyLimits(notify.Limits{AddressHourly: 1000})
	var ready atomic.Bool
	api := handler(&ready, service)
	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = "198.51.100.32:4000"
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		api.ServeHTTP(response, request)
		return response
	}
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		response := call(method, path, token, body)
		if response.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		if out != nil {
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	platform := func(path string, claims map[string]any, status int, out any) {
		t.Helper()
		check("POST", path, "", assertion(signer, claims), status, out)
	}
	org := map[string]any{"id": tenant}
	var owner support.Session
	check("POST", "/v1/staff/login", "", `{"tenant":"`+tenant+`","login":"owner","password":"`+password+`"}`, 200, &owner)
	for key, kind := range map[string]string{"promo.flash": "marketing", "order.shipped": "transactional"} {
		platform("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": org,
			"category": map[string]any{"key": key, "kind": kind, "names": map[string]string{"en-US": key}}}, 200, nil)
	}
	tokens := map[string]string{}
	sessions := map[string]support.Session{}
	for _, sub := range []string{"c-1", "c-2", "c-3"} {
		var session support.Session
		platform("/v1/platform/sessions", requesterClaims(tenant, sub, nil), 200, &session)
		sessions[sub] = session
		tokens[sub] = sub + "Token" + rand.Text()
		if sub == "c-1" {
			tokens[sub] = "Rejecting" + rand.Text()
		}
		check("PUT", "/v1/devices/phone-"+sub+"/fcm", session.Token, `{"token":"`+tokens[sub]+`"}`, 200, nil)
	}
	platform("/v1/platform/notification-contacts", map[string]any{"act": "notify.contact", "tenant": org,
		"contacts": []map[string]any{{"target": map[string]any{"sub": "c-1"}, "phone": "+60124444444"}}}, 200, nil)
	who := map[string]string{}
	for sub, token := range tokens {
		who[token] = sub
	}
	receive := func(n int) map[string]int {
		t.Helper()
		got := map[string]int{}
		for range n {
			select {
			case token := <-pushes:
				got[who[token]]++
			case <-time.After(10 * time.Second):
				t.Fatalf("got %v, want %d pushes", got, n)
			}
		}
		select {
		case token := <-pushes:
			t.Fatalf("unexpected push to %s after %v", who[token], got)
		case <-time.After(1500 * time.Millisecond):
		}
		return got
	}
	send := func(notification map[string]any, status int) support.NotificationSent {
		t.Helper()
		var result support.NotificationSent
		platform("/v1/platform/notifications", map[string]any{"act": "notify", "tenant": org, "notification": notification}, status, &result)
		return result
	}
	content := map[string]any{"title": map[string]string{"en-US": "Hi"}, "body": map[string]string{"en-US": "Hello"}}

	// Cancel before the worker runs: queued deliveries never go out.
	early := send(map[string]any{"client_ref": "early", "category": "order.shipped", "content": content,
		"targets": []map[string]any{{"sub": "c-2"}}}, 200)
	var canceled notify.Canceled
	platform("/v1/platform/notification-cancellations", map[string]any{"act": "notify.cancel", "tenant": org,
		"query": map[string]any{"client_ref": "early"}}, 200, &canceled)
	if early.Queued != 1 || canceled.Canceled != 1 || canceled.Already || canceled.ID != early.ID {
		t.Fatalf("cancel %+v %+v", early, canceled)
	}
	platform("/v1/platform/notification-cancellations", map[string]any{"act": "notify.cancel", "tenant": org,
		"query": map[string]any{"client_ref": "early"}}, 200, &canceled)
	platform("/v1/platform/notification-cancellations", map[string]any{"act": "notify.cancel", "tenant": org,
		"query": map[string]any{"client_ref": "missing"}}, 404, nil)
	if !canceled.Already {
		t.Fatalf("second cancel %+v", canceled)
	}
	later := send(map[string]any{"client_ref": "later", "category": "order.shipped", "content": content,
		"send_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339), "targets": []map[string]any{{"sub": "c-2"}}}, 200)
	platform("/v1/platform/notification-cancellations", map[string]any{"act": "notify.cancel", "tenant": org,
		"query": map[string]any{"id": later.ID.String()}}, 200, &canceled)
	if !later.Scheduled || later.Queued != 0 || canceled.Canceled != 0 || canceled.Already {
		t.Fatalf("scheduled cancel %+v %+v", later, canceled)
	}
	send(map[string]any{"client_ref": "too-late", "category": "order.shipped", "content": content,
		"send_at": time.Now().Add(31 * 24 * time.Hour).UTC().Format(time.RFC3339), "targets": []map[string]any{{"sub": "c-2"}}}, 400)
	send(map[string]any{"client_ref": "both", "category": "order.shipped", "content": content, "topic": "x",
		"targets": []map[string]any{{"sub": "c-2"}}}, 400)

	work, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); service.DeliverPush(work, slog.Default()) }()
	defer func() { stop(); <-done }()
	receive(0)

	// Topics: the platform adds people, a person may leave.
	var topics support.TopicsResult
	platform("/v1/platform/notification-topics", map[string]any{"act": "notify.topic", "tenant": org, "topic": map[string]any{
		"topic": "store-1", "add": []map[string]any{{"sub": "c-1"}, {"sub": "c-2"}, {"sub": "c-3"}, {"sub": "ghost"}}}}, 200, &topics)
	if topics.Added != 3 || len(topics.Unknown) != 1 {
		t.Fatalf("topic add %+v", topics)
	}
	var mine support.TopicList
	check("GET", "/v1/notification-topics", sessions["c-3"].Token, "", 200, &mine)
	if len(mine.Topics) != 1 || mine.Topics[0].Topic != "store-1" {
		t.Fatalf("topics %+v", mine)
	}
	check("DELETE", "/v1/notification-topics/default/store-1", sessions["c-3"].Token, "", 200, nil)
	check("DELETE", "/v1/notification-topics/default/store-1", sessions["c-3"].Token, "", 404, nil)

	// A topic send fans out in the background; c-1's push fails and falls back to SMS.
	topicSent := send(map[string]any{"client_ref": "topic-1", "category": "order.shipped", "content": content,
		"template": nil, "topic": "store-1", "channels": []string{"push"}}, 200)
	if !topicSent.Scheduled || topicSent.Queued != 0 {
		t.Fatalf("topic send %+v", topicSent)
	}
	if got := receive(2); got["c-1"] != 1 || got["c-2"] != 1 {
		t.Fatalf("topic pushes %v", got)
	}

	platform("/v1/platform/notification-templates", map[string]any{"act": "notify.template", "tenant": org, "template": map[string]any{
		"key": "news", "channel": "sms", "body": "News", "variables": []string{}}}, 200, nil)
	platform("/v1/platform/notification-templates", map[string]any{"act": "notify.template", "tenant": org, "template": map[string]any{
		"key": "news", "channel": "push", "body": "News", "variables": []string{}}}, 200, nil)
	send(map[string]any{"client_ref": "topic-2", "category": "order.shipped", "template": map[string]any{"key": "news"},
		"topic": "store-1", "channels": []string{"push"}, "fallback": []string{"sms"}}, 200)
	receive(2)
	if e := sms.next(t); e.To != "+60124444444" || e.Text != "News" {
		t.Fatalf("topic fallback sms %+v", e)
	}

	// Broadcast to every customer, and a scheduled send that waits for its time.
	if broadcast := send(map[string]any{"client_ref": "all-1", "category": "order.shipped", "content": content,
		"audience": "customers"}, 200); !broadcast.Scheduled {
		t.Fatalf("broadcast %+v", broadcast)
	}
	if got := receive(3); len(got) != 3 {
		t.Fatalf("broadcast pushes %v", got)
	}
	send(map[string]any{"client_ref": "at-1", "category": "order.shipped", "content": content,
		"send_at": time.Now().Add(3 * time.Second).UTC().Format(time.RFC3339), "targets": []map[string]any{{"sub": "c-3"}}}, 200)
	select {
	case token := <-pushes:
		t.Fatalf("scheduled push to %s came early", who[token])
	case <-time.After(1500 * time.Millisecond):
	}
	if got := receive(1); got["c-3"] != 1 {
		t.Fatalf("scheduled push %v", got)
	}

	// Policies: a marketing cap per person and day, then quiet hours.
	policy := func(p map[string]any, status int) {
		t.Helper()
		platform("/v1/platform/notification-policies", map[string]any{"act": "notify.policy", "tenant": org, "policy": p}, status, nil)
	}
	policy(map[string]any{"marketing_daily": map[string]int{"push": 1}, "shared": true}, 403)
	policy(map[string]any{"quiet_start": 60}, 400)
	policy(map[string]any{"marketing_daily": map[string]int{"push": 1}, "sms_daily": 1}, 200)
	if first := send(map[string]any{"client_ref": "promo-1", "category": "promo.flash", "content": content,
		"targets": []map[string]any{{"sub": "c-3"}}}, 200); first.Queued != 1 {
		t.Fatalf("first promo %+v", first)
	}
	receive(1)
	if second := send(map[string]any{"client_ref": "promo-2", "category": "promo.flash", "content": content,
		"targets": []map[string]any{{"sub": "c-3"}}}, 200); second.Queued != 0 || second.Skipped != 1 {
		t.Fatalf("capped promo %+v", second)
	}
	platform("/v1/platform/notification-templates", map[string]any{"act": "notify.template", "tenant": org, "template": map[string]any{
		"key": "code", "channel": "sms", "body": "Code", "variables": []string{}}}, 200, nil)
	codes := send(map[string]any{"client_ref": "codes", "category": "order.shipped", "channels": []string{"sms"},
		"template": map[string]any{"key": "code"}, "targets": []map[string]any{{"phone": "+60125555555"}, {"phone": "+60126666666"}}}, 200)
	if codes.Queued != 0 || codes.Skipped != 2 { // the topic fallback already used today's one SMS
		t.Fatalf("sms daily cap %+v", codes)
	}
	now := time.Now().UTC()
	minute := now.Hour()*60 + now.Minute()
	policy(map[string]any{"quiet_start": (minute + 1430) % 1440, "quiet_end": (minute + 30) % 1440, "time_zone": "UTC"}, 200)
	quiet := send(map[string]any{"client_ref": "promo-3", "category": "promo.flash", "content": content,
		"targets": []map[string]any{{"sub": "c-2"}}}, 200)
	receive(0)
	var held notify.Page[notify.DeliveryRecord]
	check("GET", "/v1/console/notification-deliveries?notification="+quiet.ID.String(), owner.Token, "", 200, &held)
	if len(held.Items) != 1 || held.Items[0].State != "queued" || held.Items[0].Reason != "quiet_hours" || held.Items[0].Attempts != 0 {
		t.Fatalf("held delivery %+v", held.Items)
	}
	// Transactional notifications ignore quiet hours.
	send(map[string]any{"client_ref": "ship-q", "category": "order.shipped", "content": content, "targets": []map[string]any{{"sub": "c-2"}}}, 200)
	receive(1)
	var view support.PolicyView
	check("GET", "/v1/console/notification-policy", owner.Token, "", 200, &view)
	if view.Own == nil || view.Effective.TimeZone != "UTC" || view.Effective.MarketingDaily != nil {
		t.Fatalf("policy view %+v", view)
	}

	// Sends per minute.
	policy(map[string]any{"sends_per_minute": 1}, 200)
	response := call("POST", "/v1/platform/notifications", "", assertion(signer, map[string]any{"act": "notify", "tenant": org,
		"notification": map[string]any{"client_ref": "burst", "category": "order.shipped", "content": content,
			"targets": []map[string]any{{"sub": "c-2"}}}}))
	if response.Code != 429 || response.Header().Get("Retry-After") != "60" {
		t.Fatalf("rate limit: %d %s", response.Code, response.Body)
	}
	var audit notify.Page[notify.AuditRecord]
	check("GET", "/v1/console/notification-audit?entity=policy", owner.Token, "", 200, &audit)
	if len(audit.Items) != 3 {
		t.Fatalf("policy audit %+v", audit.Items)
	}
}
