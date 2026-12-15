package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

// fakeSender records envelopes and accepts them with a fresh message ID.
type fakeSender struct {
	name string
	run  string
	sent chan notify.Envelope
	seq  atomic.Int64
}

func (f *fakeSender) Send(_ context.Context, e notify.Envelope) notify.Result {
	f.sent <- e
	return notify.Result{Outcome: notify.Accepted, Status: 200, MessageID: f.id(int(f.seq.Add(1))), Segments: 1}
}

// id is the message ID of the nth send; unique per run, as a provider's are.
func (f *fakeSender) id(n int) string { return fmt.Sprintf("%s-%s-%d", f.name, f.run, n) }

func (f *fakeSender) next(t *testing.T) notify.Envelope {
	t.Helper()
	select {
	case e := <-f.sent:
		return e
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: nothing sent", f.name)
		return notify.Envelope{}
	}
}

func (f *fakeSender) none(t *testing.T) {
	t.Helper()
	select {
	case e := <-f.sent:
		t.Fatalf("%s: unexpected send to %s", f.name, e.To)
	case <-time.After(1500 * time.Millisecond):
	}
}

func TestNotificationChannelsMySQL(t *testing.T) {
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
	tenant := "chan-" + strings.ToLower(rand.Text())
	const password = "sample secure test password"
	if err := service.BootstrapAdmin(ctx, tenant, "Org "+tenant, "owner", password); err != nil {
		t.Fatal(err)
	}
	signer := testPlatform(t, service)
	pushes := make(chan notify.Message, 8)
	service.ConfigurePush(nil, testPushProvider(func(token string, message notify.Message) notify.Outcome {
		pushes <- message
		if strings.HasPrefix(token, "Rejecting") {
			return notify.Rejected
		}
		return notify.Accepted
	}))
	oneway := &fakeSender{run: tenant, name: "oneway", sent: make(chan notify.Envelope, 16)}
	aliyun := &fakeSender{run: tenant, name: "aliyun", sent: make(chan notify.Envelope, 16)}
	mail := &fakeSender{run: tenant, name: "mail", sent: make(chan notify.Envelope, 16)}
	whatsapp := &fakeSender{run: tenant, name: "wa", sent: make(chan notify.Envelope, 16)}
	smsKey, emailKey := strings.Repeat("s", 40), strings.Repeat("e", 40)
	service.Notifier().ConfigureChannels(notify.Channels{
		SMS: map[string]notify.Sender{"oneway": oneway, "aliyun-cn": aliyun}, Routes: map[string]string{"60": "oneway", "*": "aliyun-cn"},
		SMSTypes: map[string]string{"oneway": "onewaysms"}, SMSKeys: map[string]string{"oneway": smsKey},
		Email: mail, WhatsApp: whatsapp, EmailKey: emailKey, WhatsAppSecret: "wa-secret", WhatsAppVerify: "verify-token-123",
		PublicURL: "https://im.example.com", UnsubscribeKey: []byte("unsubscribe-key"),
	})
	// The per-address limit spans organizations and runs; this test checks it with a fresh number.
	service.ConfigureNotifyLimits(notify.Limits{AddressHourly: 1000})
	var ready atomic.Bool
	api := handler(&ready, service)
	call := func(method, target, token, contentType, body string, header map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.RemoteAddr = "198.51.100.31:4000"
		if contentType != "" {
			request.Header.Set("Content-Type", contentType)
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		for name, value := range header {
			request.Header.Set(name, value)
		}
		response := httptest.NewRecorder()
		api.ServeHTTP(response, request)
		return response
	}
	check := func(method, target, token, body string, status int, out any) {
		t.Helper()
		contentType := ""
		if body != "" {
			contentType = "application/json"
		}
		response := call(method, target, token, contentType, body, nil)
		if response.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, target, response.Code, status, response.Body)
		}
		if strings.Contains(response.Body.String(), "+60111111111") || strings.Contains(response.Body.String(), "ana@example.com") {
			t.Fatalf("%s %s exposes an address: %s", method, target, response.Body)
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
	category := func(key, kind string) {
		platform("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": org,
			"category": map[string]any{"key": key, "kind": kind, "names": map[string]string{"en-US": key, "ms-MY": key + " (ms)"}}}, 200, nil)
	}
	category("account.security", "transactional")
	category("order.shipped", "transactional")
	category("promo.flash", "marketing")
	template := func(fields map[string]any, status int) {
		t.Helper()
		platform("/v1/platform/notification-templates", map[string]any{"act": "notify.template", "tenant": org, "template": fields}, status, nil)
	}
	template(map[string]any{"key": "login_code", "channel": "sms", "body": "Your code is {{code}}.", "variables": []string{"code"},
		"provider_refs": map[string]string{"aliyun-cn": "SMS_100"}}, 200)
	template(map[string]any{"key": "login_code", "channel": "sms", "body": "Kod {{code}}", "variables": []string{}}, 400)
	for _, channel := range []string{"push", "sms", "whatsapp"} {
		template(map[string]any{"key": "order_shipped", "channel": channel, "locale": "en-US", "body": "Order {{order}} shipped",
			"variables": []string{"order"}, "provider_refs": map[string]string{"whatsapp": "order_update"}}, 200)
		template(map[string]any{"key": "order_shipped", "channel": channel, "locale": "ms-MY", "body": "Pesanan {{order}} dihantar",
			"variables": []string{"order"}, "provider_refs": map[string]string{"whatsapp": "order_update"}}, 200)
	}
	template(map[string]any{"key": "order_shipped", "channel": "email", "subject": "Order {{order}}", "body": "Order {{order}} shipped",
		"html": "<p>Order {{order}}</p>", "variables": []string{"order"}}, 200)
	template(map[string]any{"key": "flash", "channel": "email", "subject": "Sale", "body": "50% off", "variables": []string{}}, 200)

	// c-1 has a device that rejects and a phone; c-2 a phone with SMS switched off; c-3 an email.
	sessions := map[string]support.Session{}
	for _, sub := range []string{"c-1", "c-2", "c-3"} {
		var session support.Session
		platform("/v1/platform/sessions", requesterClaims(tenant, sub, nil), 200, &session)
		sessions[sub] = session
	}
	check("PUT", "/v1/devices/phone-1/fcm", sessions["c-1"].Token, `{"token":"Rejecting`+rand.Text()+`","locale":"ms-MY"}`, 200, nil)
	var contacts support.ContactsResult
	platform("/v1/platform/notification-contacts", map[string]any{"act": "notify.contact", "tenant": org, "contacts": []map[string]any{
		{"target": map[string]any{"sub": "c-1"}, "phone": "+60 12-222 2222", "locale": "ms-MY"},
		{"target": map[string]any{"sub": "c-2"}, "phone": "+8613800138000"},
		{"target": map[string]any{"sub": "c-3"}, "email": "ana@example.com", "locale": "en-US"},
		{"target": map[string]any{"sub": "ghost"}, "phone": "+60133333333"},
	}}, 200, &contacts)
	if contacts.Updated != 3 || len(contacts.Unknown) != 1 {
		t.Fatalf("contacts %+v", contacts)
	}
	platform("/v1/platform/notification-contacts", map[string]any{"act": "notify.contact", "tenant": org, "contacts": []map[string]any{
		{"target": map[string]any{"sub": "c-1"}, "phone": "0123"}}}, 400, nil)
	check("PUT", "/v1/notification-preferences/default/order.shipped", sessions["c-2"].Token, `{"enabled":false,"channel":"sms"}`, 200, nil)
	var preferences notify.Preferences
	check("GET", "/v1/notification-preferences?locale=en-US", sessions["c-2"].Token, "", 200, &preferences)
	for _, p := range preferences.Categories {
		if p.Key == "order.shipped" && (p.Channels["sms"] || !p.Channels["push"] || !p.Channels["email"]) {
			t.Fatalf("channels %+v", p)
		}
	}

	send := func(notification map[string]any, status int) support.NotificationSent {
		t.Helper()
		var result support.NotificationSent
		platform("/v1/platform/notifications", map[string]any{"act": "notify", "tenant": org, "notification": notification}, status, &result)
		return result
	}
	// Validation: SMS needs a template, addresses only for transactional, known templates only.
	send(map[string]any{"client_ref": "bad-1", "category": "account.security", "channels": []string{"sms"},
		"content": map[string]any{"body": map[string]string{"en-US": "x"}}, "targets": []map[string]any{{"phone": "+60111111111"}}}, 400)
	send(map[string]any{"client_ref": "bad-2", "category": "promo.flash", "channels": []string{"sms"},
		"template": map[string]any{"key": "login_code"}, "targets": []map[string]any{{"phone": "+60111111111"}}}, 400)
	send(map[string]any{"client_ref": "bad-3", "category": "account.security", "channels": []string{"sms"},
		"template": map[string]any{"key": "missing"}, "targets": []map[string]any{{"phone": "+60111111111"}}}, 400)
	send(map[string]any{"client_ref": "bad-4", "category": "account.security", "channels": []string{"sms", "sms"},
		"template": map[string]any{"key": "login_code"}, "targets": []map[string]any{{"phone": "+60111111111"}}}, 400)

	work, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); service.DeliverPush(work, slog.Default()) }()
	defer func() { stop(); <-done }()

	// A one-time code to a bare number goes through the route for +60.
	otp := send(map[string]any{"client_ref": "otp-1", "category": "account.security", "channels": []string{"sms"},
		"template": map[string]any{"key": "login_code", "vars": map[string]string{"code": "482913"}},
		"targets":  []map[string]any{{"phone": "+60111111111"}}}, 200)
	if otp.Queued != 1 || otp.Skipped != 0 {
		t.Fatalf("otp %+v", otp)
	}
	if e := oneway.next(t); e.To != "+60111111111" || e.Text != "Your code is 482913." {
		t.Fatalf("otp envelope %+v", e)
	}
	var deliveries notify.Page[notify.DeliveryRecord]
	waitDelivery := func(query string, state string) notify.DeliveryRecord {
		t.Helper()
		for range 50 {
			deliveries = notify.Page[notify.DeliveryRecord]{}
			check("GET", "/v1/console/notification-deliveries?"+query, owner.Token, "", 200, &deliveries)
			if len(deliveries.Items) > 0 && deliveries.Items[0].State == state {
				return deliveries.Items[0]
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("no %s delivery for %s: %+v", state, query, deliveries.Items)
		return notify.DeliveryRecord{}
	}
	record := waitDelivery("channel=sms&notification="+otp.ID.String(), "accepted")
	if record.Provider != "oneway" || record.Region != "60" || record.EndpointHint != "1111" || record.Segments != 1 {
		t.Fatalf("sms record %+v", record)
	}
	if response := call("GET", "/v1/notification-callbacks/sms/oneway/wrong?mtid=oneway-1&status=1", "", "", "", nil); response.Code != 404 {
		t.Fatalf("wrong callback key: %d", response.Code)
	}
	if response := call("GET", "/v1/notification-callbacks/sms/oneway/"+smsKey+"?mtid="+oneway.id(1)+"&status=1", "", "", "", nil); response.Code != 200 {
		t.Fatalf("oneway report: %d %s", response.Code, response.Body)
	}
	waitDelivery("channel=sms&notification="+otp.ID.String(), "delivered")

	// Push and inbox first; SMS then email for whoever push did not reach.
	shipped := send(map[string]any{"client_ref": "ship-1", "category": "order.shipped", "channels": []string{"push", "inbox"},
		"fallback": []string{"sms", "email"}, "template": map[string]any{"key": "order_shipped", "vars": map[string]string{"order": "1029"}},
		"targets": []map[string]any{{"sub": "c-1"}, {"sub": "c-2"}, {"sub": "c-3"}}}, 200)
	// c-1: push queued + inbox; c-2: push skipped, inbox, SMS off, no email; c-3: push skipped, inbox, no phone, email queued.
	if shipped.Queued != 5 || shipped.Skipped != 5 {
		t.Fatalf("shipped %+v", shipped)
	}
	select {
	case message := <-pushes:
		if message.Title != "" || message.Body != "Pesanan 1029 dihantar" {
			t.Fatalf("push from template %+v", message)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("push not sent")
	}
	if e := mail.next(t); e.To != "ana@example.com" || e.Subject != "Order 1029" || e.HTML != "<p>Order 1029</p>" || e.Unsubscribe != "" {
		t.Fatalf("email envelope %+v", e)
	}
	// The rejected push moves c-1 on to SMS at their contact phone, in their locale.
	if e := oneway.next(t); e.To != "+60122222222" || e.Text != "Pesanan 1029 dihantar" {
		t.Fatalf("fallback sms %+v", e)
	}
	oneway.none(t)
	aliyun.none(t)
	var detail notify.NotificationDetail
	check("GET", "/v1/console/notifications/"+shipped.ID.String(), owner.Token, "", 200, &detail)

	// The inbox shows the item in the reader's locale, and tracks reading.
	var inbox notify.NotificationInbox
	check("GET", "/v1/notification-inbox?locale=en-US", sessions["c-2"].Token, "", 200, &inbox)
	if len(inbox.Items) != 1 || inbox.Unread != 1 || inbox.Items[0].Body != "Order 1029 shipped" || inbox.Items[0].ID != shipped.ID {
		t.Fatalf("inbox %+v", inbox)
	}
	var read support.InboxReadResult
	check("POST", "/v1/notification-inbox/read", sessions["c-2"].Token, `{"ids":["`+shipped.ID.String()+`"]}`, 200, &read)
	check("GET", "/v1/notification-inbox?unread=true", sessions["c-2"].Token, "", 200, &inbox)
	if read.Updated != 1 || inbox.Unread != 0 || len(inbox.Items) != 0 {
		t.Fatalf("after read %+v %+v", read, inbox)
	}
	check("DELETE", "/v1/notification-inbox/"+shipped.ID.String(), sessions["c-2"].Token, "", 200, nil)
	check("DELETE", "/v1/notification-inbox/"+shipped.ID.String(), sessions["c-2"].Token, "", 404, nil)
	check("DELETE", "/v1/notification-inbox/"+shipped.ID.String(), sessions["c-3"].Token, "", 200, nil)

	// WhatsApp uses the provider's template name; Meta signs its reports.
	wa := send(map[string]any{"client_ref": "wa-1", "category": "order.shipped", "channels": []string{"whatsapp"},
		"template": map[string]any{"key": "order_shipped", "vars": map[string]string{"order": "77"}}, "targets": []map[string]any{{"sub": "c-1"}}}, 200)
	if e := whatsapp.next(t); e.Template != "order_update" || e.Locale != "ms-MY" || e.Params["order"] != "77" || len(e.Order) != 1 {
		t.Fatalf("whatsapp envelope %+v", e)
	}
	waitDelivery("channel=whatsapp&notification="+wa.ID.String(), "accepted")
	report := `{"entry":[{"changes":[{"value":{"statuses":[{"id":"` + whatsapp.id(1) + `","status":"failed","errors":[{"code":131026}]}]}}]}]}`
	mac := hmac.New(sha256.New, []byte("wa-secret"))
	mac.Write([]byte(report))
	if response := call("POST", "/v1/notification-callbacks/whatsapp", "", "application/json", report,
		map[string]string{"X-Hub-Signature-256": "sha256=00"}); response.Code != 401 {
		t.Fatalf("unsigned whatsapp report: %d %s", response.Code, response.Body)
	}
	if response := call("POST", "/v1/notification-callbacks/whatsapp", "", "application/json", report,
		map[string]string{"X-Hub-Signature-256": "sha256=" + hex.EncodeToString(mac.Sum(nil))}); response.Code != 200 {
		t.Fatalf("whatsapp report: %d %s", response.Code, response.Body)
	}
	if failed := waitDelivery("channel=whatsapp&notification="+wa.ID.String(), "rejected"); failed.Reason != "whatsapp:131026" {
		t.Fatalf("whatsapp failure %+v", failed)
	}
	if response := call("GET", "/v1/notification-callbacks/whatsapp?hub.mode=subscribe&hub.verify_token=verify-token-123&hub.challenge=42",
		"", "", "", nil); response.Code != 200 || response.Body.String() != "42" {
		t.Fatalf("whatsapp verify: %d %s", response.Code, response.Body)
	}

	// A bounce suppresses the address; the next email is skipped.
	bounce := `{"events":[{"message_id":"` + mail.id(1) + `","event":"bounced"}]}`
	if response := call("POST", "/v1/notification-callbacks/email/"+emailKey, "", "application/json", bounce, nil); response.Code != 200 {
		t.Fatalf("email report: %d %s", response.Code, response.Body)
	}
	again := send(map[string]any{"client_ref": "ship-2", "category": "order.shipped", "channels": []string{"email"},
		"template": map[string]any{"key": "order_shipped", "vars": map[string]string{"order": "1030"}}, "targets": []map[string]any{{"sub": "c-3"}}}, 200)
	if again.Queued != 0 || again.Skipped != 1 {
		t.Fatalf("suppressed send %+v", again)
	}
	platform("/v1/platform/notification-suppressions", map[string]any{"act": "notify.suppression", "tenant": org,
		"suppression": map[string]any{"channel": "email", "address": "ana@example.com", "remove": true}}, 200, nil)

	// Marketing email carries a one-click unsubscribe link.
	send(map[string]any{"client_ref": "flash-1", "category": "promo.flash", "channels": []string{"email"},
		"template": map[string]any{"key": "flash"}, "targets": []map[string]any{{"sub": "c-3"}}}, 200)
	e := mail.next(t)
	link, err := url.Parse(e.Unsubscribe)
	if err != nil || link.Host != "im.example.com" || !strings.Contains(e.Text, e.Unsubscribe) {
		t.Fatalf("unsubscribe link %q in %q", e.Unsubscribe, e.Text)
	}
	if response := call("GET", link.RequestURI(), "", "", "", nil); response.Code != 200 || !strings.Contains(response.Body.String(), "<form") {
		t.Fatalf("unsubscribe page: %d %s", response.Code, response.Body)
	}
	if response := call("POST", link.RequestURI(), "", "application/x-www-form-urlencoded", "List-Unsubscribe=One-Click", nil); response.Code != 200 || strings.Contains(response.Body.String(), "<form") {
		t.Fatalf("one-click unsubscribe: %d %s", response.Code, response.Body)
	}
	check("GET", "/v1/notification-preferences?locale=en-US", sessions["c-3"].Token, "", 200, &preferences)
	for _, p := range preferences.Categories {
		if p.Key == "promo.flash" && (p.Channels["email"] || !p.Channels["push"]) {
			t.Fatalf("after unsubscribe %+v", p)
		}
	}
	if response := call("GET", "/v1/notification-unsubscribe?token=forged.token", "", "", "", nil); response.Code != 200 ||
		strings.Contains(response.Body.String(), "<form") {
		t.Fatalf("forged unsubscribe: %d %s", response.Code, response.Body)
	}

	// Per-address limit across sends.
	service.ConfigureNotifyLimits(notify.Limits{AddressHourly: 1})
	fresh := fmt.Sprintf("+6019%07d", time.Now().UnixNano()%10000000)
	limited := send(map[string]any{"client_ref": "otp-2", "category": "account.security", "channels": []string{"sms"},
		"template": map[string]any{"key": "login_code", "vars": map[string]string{"code": "1"}},
		"targets":  []map[string]any{{"phone": fresh}, {"phone": fresh}}}, 200)
	if limited.Queued != 1 || limited.Skipped != 1 {
		t.Fatalf("limited %+v", limited)
	}
	oneway.next(t)
	waitDelivery("state=accepted&notification="+limited.ID.String(), "accepted")

	// Usage counts what providers took and what they reported.
	var usage support.UsageList
	check("GET", "/v1/console/notification-usage?channel=sms", owner.Token, "", 200, &usage)
	var accepted, delivered int
	for _, row := range usage.Items {
		if row.Provider == "oneway" && row.Region == "60" {
			accepted, delivered = accepted+row.Accepted, delivered+row.Delivered
		}
	}
	if accepted < 3 || delivered != 1 {
		t.Fatalf("usage %+v", usage.Items)
	}
	var audit notify.Page[notify.AuditRecord]
	check("GET", "/v1/console/notification-audit?entity=suppression", owner.Token, "", 200, &audit)
	if len(audit.Items) != 2 {
		t.Fatalf("suppression audit %+v", audit.Items)
	}

	// Revoking a person removes their contacts and inbox.
	countRows := func() int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM notify_contacts c JOIN tenants t ON t.id = c.tenant_id WHERE t.slug = ?)
			+ (SELECT COUNT(*) FROM notify_inbox i JOIN tenants t ON t.id = i.tenant_id WHERE t.slug = ?)`, tenant, tenant).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Contacts of c-1, c-2 and c-3, and c-1's inbox item (c-2 and c-3 deleted theirs above).
	if before := countRows(); before != 4 {
		t.Fatalf("rows before revoke: %d", before)
	}
	platform("/v1/platform/revocations", map[string]any{"act": "revoke", "target": "requester", "tenant": org, "sub": "c-1"}, 200, nil)
	if after := countRows(); after != 2 {
		t.Fatalf("rows after revoke: %d", after)
	}
}

// sameIDSender accepts every message with one message ID, as two accounts of
// one provider can.
type sameIDSender struct {
	id   string
	sent chan notify.Envelope
}

func (f *sameIDSender) Send(_ context.Context, e notify.Envelope) notify.Result {
	f.sent <- e
	return notify.Result{Outcome: notify.Accepted, Status: 200, MessageID: f.id, Segments: 1}
}

// Each SMS provider's report URL updates only that provider's deliveries.
func TestSMSProviderReportsMySQL(t *testing.T) {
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
	tenant := "smsrep-" + strings.ToLower(rand.Text())
	const password = "sample secure test password"
	if err := service.BootstrapAdmin(ctx, tenant, "Org "+tenant, "owner", password); err != nil {
		t.Fatal(err)
	}
	signer := testPlatform(t, service)
	mtid := "mt-" + tenant
	sentA := &sameIDSender{id: mtid, sent: make(chan notify.Envelope, 4)}
	sentB := &sameIDSender{id: mtid, sent: make(chan notify.Envelope, 4)}
	aliyun := &sameIDSender{id: "biz-" + tenant, sent: make(chan notify.Envelope, 4)}
	keyA, keyB, keyAliyun, shared := strings.Repeat("a", 43), strings.Repeat("b", 43), strings.Repeat("c", 43), strings.Repeat("s", 40)
	service.Notifier().ConfigureChannels(notify.Channels{
		SMS:      map[string]notify.Sender{"oneway-a": sentA, "oneway-b": sentB, "aliyun-cn": aliyun},
		SMSTypes: map[string]string{"oneway-a": "onewaysms", "oneway-b": "onewaysms", "aliyun-cn": "aliyun"},
		SMSKeys:  map[string]string{"oneway-a": keyA, "oneway-b": keyB, "aliyun-cn": keyAliyun},
		Routes:   map[string]string{"60": "oneway-a", "65": "oneway-b", "*": "aliyun-cn"}, SMSKey: shared,
	})
	service.ConfigureNotifyLimits(notify.Limits{AddressHourly: 1000})
	var ready atomic.Bool
	api := handler(&ready, service)
	call := func(method, target, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, target, strings.NewReader(body))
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
	check := func(method, target, token, body string, status int, out any) {
		t.Helper()
		response := call(method, target, token, body)
		if response.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, target, response.Code, status, response.Body)
		}
		if out != nil {
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	org := map[string]any{"id": tenant}
	platform := func(path string, claims map[string]any, out any) {
		t.Helper()
		check("POST", path, "", assertion(signer, claims), 200, out)
	}
	var owner support.Session
	check("POST", "/v1/staff/login", "", `{"tenant":"`+tenant+`","login":"owner","password":"`+password+`"}`, 200, &owner)
	platform("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": org,
		"category": map[string]any{"key": "account.security", "kind": "transactional", "names": map[string]string{"en-US": "Security"}}}, nil)
	platform("/v1/platform/notification-templates", map[string]any{"act": "notify.template", "tenant": org, "template": map[string]any{
		"key": "login_code", "channel": "sms", "body": "Code {{code}}", "variables": []string{"code"},
		"provider_refs": map[string]string{"aliyun-cn": "SMS_100"}}}, nil)

	work, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); service.DeliverPush(work, slog.Default()) }()
	defer func() { stop(); <-done }()

	suffix := fmt.Sprintf("%07d", time.Now().UnixNano()%10000000)
	var sent support.NotificationSent
	platform("/v1/platform/notifications", map[string]any{"act": "notify", "tenant": org, "notification": map[string]any{
		"client_ref": "otp-" + suffix, "category": "account.security", "channels": []string{"sms"},
		"template": map[string]any{"key": "login_code", "vars": map[string]string{"code": "1"}},
		"targets":  []map[string]any{{"phone": "+6019" + suffix}, {"phone": "+6591" + suffix}, {"phone": "+4479" + suffix}}}}, &sent)
	if sent.Queued != 3 {
		t.Fatalf("sent %+v", sent)
	}
	for _, sender := range []*sameIDSender{sentA, sentB, aliyun} {
		select {
		case <-sender.sent:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: nothing sent", sender.id)
		}
	}
	states := func() map[string]string {
		t.Helper()
		var page notify.Page[notify.DeliveryRecord]
		check("GET", "/v1/console/notification-deliveries?channel=sms&notification="+sent.ID.String(), owner.Token, "", 200, &page)
		result := map[string]string{}
		for _, d := range page.Items {
			result[d.Provider] = d.State
		}
		return result
	}
	wait := func(want map[string]string) {
		t.Helper()
		var got map[string]string
		for range 50 {
			if got = states(); fmt.Sprint(got) == fmt.Sprint(want) {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("deliveries %v, want %v", got, want)
	}
	wait(map[string]string{"oneway-a": "accepted", "oneway-b": "accepted", "aliyun-cn": "accepted"})

	// Wrong keys, another provider's key, unknown providers and the other type's method answer 404.
	for _, c := range [][2]string{
		{"GET", "/v1/notification-callbacks/sms/oneway-b/" + keyA + "?mtid=" + mtid + "&status=1"},
		{"GET", "/v1/notification-callbacks/sms/oneway-b/wrong?mtid=" + mtid + "&status=1"},
		{"GET", "/v1/notification-callbacks/sms/oneway-c/" + keyB + "?mtid=" + mtid + "&status=1"},
		{"GET", "/v1/notification-callbacks/sms/aliyun-cn/" + keyAliyun + "?mtid=" + mtid + "&status=1"},
		{"POST", "/v1/notification-callbacks/sms/oneway-b/" + keyB},
		{"GET", "/v1/notification-callbacks/onewaysms/" + keyB + "?mtid=" + mtid + "&status=1"},
	} {
		body := ""
		if c[0] == "POST" {
			body = `[{"success":true,"biz_id":"` + mtid + `"}]`
		}
		if response := call(c[0], c[1], "", body); response.Code != 404 {
			t.Fatalf("%s %s: %d %s", c[0], c[1], response.Code, response.Body)
		}
	}
	// B's report carries the message ID A also has: only B's delivery changes.
	check("GET", "/v1/notification-callbacks/sms/oneway-b/"+keyB+"?mtid="+mtid+"&status=1", "", "", 200, nil)
	wait(map[string]string{"oneway-a": "accepted", "oneway-b": "delivered", "aliyun-cn": "accepted"})
	// Aliyun posts to its own URL and gets its own reply.
	var reply struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	check("POST", "/v1/notification-callbacks/sms/aliyun-cn/"+keyAliyun, "", `[{"success":false,"err_code":"MK:0001","biz_id":"biz-`+tenant+`"}]`, 200, &reply)
	if reply.Code != 0 || reply.Msg != "成功" {
		t.Fatalf("aliyun reply %+v", reply)
	}
	wait(map[string]string{"oneway-a": "accepted", "oneway-b": "delivered", "aliyun-cn": "rejected"})
	// Both retired paths return 404 even with a formerly valid shared key.
	check("GET", "/v1/notification-callbacks/onewaysms/"+shared+"?mtid="+mtid+"&status=1", "", "", 404, nil)
	check("POST", "/v1/notification-callbacks/aliyun/"+shared, "", "[]", 404, nil)
	wait(map[string]string{"oneway-a": "accepted", "oneway-b": "delivered", "aliyun-cn": "rejected"})
}
