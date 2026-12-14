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

func TestBusinessNotificationsMySQL(t *testing.T) {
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
	operatorSlug, tenant, other := "op-"+strings.ToLower(rand.Text()), "shop-"+strings.ToLower(rand.Text()), "x-"+strings.ToLower(rand.Text())
	const password = "sample secure test password"
	for _, slug := range []string{operatorSlug, tenant, other} {
		if err := service.BootstrapAdmin(ctx, slug, "Org "+slug, "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	signer := testPlatform(t, service)
	service.ConfigureConsole(support.ConsoleConfig{OperatorTenant: operatorSlug})
	sent := make(chan notify.Message, 8)
	service.ConfigurePush(nil, testPushProvider(func(_ string, message notify.Message) notify.Outcome {
		sent <- message
		return notify.Accepted
	}))
	var ready atomic.Bool
	api := handler(&ready, service)
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = "198.51.100.30:4000"
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		api.ServeHTTP(response, request)
		if response.Code != status || strings.Contains(response.Body.String(), "SecretDeviceToken") {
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
	login := func(slug string) support.Session {
		t.Helper()
		var session support.Session
		check("POST", "/v1/staff/login", "", `{"tenant":"`+slug+`","login":"owner","password":"`+password+`"}`, 200, &session)
		return session
	}
	org := map[string]any{"id": tenant}
	operator, owner, outsider := login(operatorSlug), login(tenant), login(other)

	// Categories: an organization's own, and shared ones only from the operator.
	names := map[string]string{"zh-CN": "物流通知", "en-US": "Shipping updates", "ms-MY": "Kemas kini penghantaran"}
	platform("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": org,
		"category": map[string]any{"key": "order.shipped", "kind": "transactional", "names": names}}, 200, nil)
	platform("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": org,
		"category": map[string]any{"key": "promo.flash", "kind": "marketing", "names": map[string]string{"en-US": "Flash sales"}}}, 200, nil)
	platform("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": org,
		"category": map[string]any{"key": "account.security", "kind": "transactional", "names": names, "shared": true}}, 403, nil)
	platform("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": map[string]any{"id": operatorSlug},
		"category": map[string]any{"key": "account.security", "kind": "transactional", "locked": true, "default_enabled": true,
			"names": map[string]string{"en-US": "Security alerts"}, "shared": true}}, 200, nil)
	platform("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": org,
		"category": map[string]any{"key": "im.message", "kind": "transactional", "names": names}}, 400, nil)

	// Two known customers, one with a device; a third the platform names but IM never saw.
	var first, second support.Session
	platform("/v1/platform/sessions", requesterClaims(tenant, "c-1", nil), 200, &first)
	platform("/v1/platform/sessions", requesterClaims(tenant, "c-2", nil), 200, &second)
	token := "SecretDeviceToken" + rand.Text()
	check("PUT", "/v1/devices/phone-1/fcm", first.Token, `{"token":"`+token+`","locale":"ms-MY","time_zone":"Asia/Kuala_Lumpur"}`, 200, nil)
	check("PUT", "/v1/devices/phone-1/fcm", first.Token, `{"token":"`+token+`","app_id":"unknown"}`, 400, nil)
	check("PUT", "/v1/devices/phone-1/fcm", first.Token, `{"token":"`+token+`","time_zone":"Mars/Base"}`, 400, nil)

	send := func(ref, category string, status int) support.NotificationSent {
		t.Helper()
		var result support.NotificationSent
		platform("/v1/platform/notifications", map[string]any{"act": "notify", "tenant": org, "notification": map[string]any{
			"client_ref": ref, "category": category, "priority": "high",
			"targets": []map[string]any{{"sub": "c-1"}, {"sub": "c-2"}, {"sub": "ghost"}},
			"content": map[string]any{"title": names, "body": map[string]string{"en-US": "Order 1029 is on its way",
				"ms-MY": "Pesanan 1029 dalam perjalanan"}, "link": "app://orders/1029", "data": map[string]string{"order": "1029"}},
		}}, status, &result)
		return result
	}
	shipped := send("order-1029-shipped", "order.shipped", 200)
	if shipped.Duplicate || shipped.Queued != 1 || shipped.Skipped != 1 || len(shipped.Unknown) != 1 || shipped.Unknown[0].Sub != "ghost" {
		t.Fatalf("first send: %+v", shipped)
	}
	if again := send("order-1029-shipped", "order.shipped", 200); !again.Duplicate || again.ID != shipped.ID || again.Queued != 1 {
		t.Fatalf("repeated client_ref: %+v", again)
	}
	send("order-1030", "no.such.category", 400)

	work, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); service.DeliverPush(work, slog.Default()) }()
	defer func() { stop(); <-done }()
	select {
	case message := <-sent:
		if message.NotificationID != shipped.ID || message.Title != names["ms-MY"] || message.Body != "Pesanan 1029 dalam perjalanan" ||
			!message.High || message.Link != "app://orders/1029" || message.Data["order"] != "1029" {
			t.Fatalf("delivered message: %+v", message)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("business notification was not delivered")
	}

	// Status for the platform, by client_ref.
	var detail notify.NotificationDetail
	deadline := time.Now().Add(5 * time.Second)
	for detail.Counts["accepted"] != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("status counts: %+v", detail.Counts)
		}
		platform("/v1/platform/notification-queries", map[string]any{"act": "notify.read", "tenant": org,
			"query": map[string]any{"client_ref": "order-1029-shipped"}}, 200, &detail)
	}
	if detail.ID != shipped.ID || detail.Counts["skipped"] != 1 || len(detail.Targets) != 3 || !detail.Targets[0].Known ||
		detail.Targets[0].Deliveries[0].Reason != "" || detail.Targets[1].Deliveries[0].Reason != "no_endpoint" || detail.Targets[2].Known {
		t.Fatalf("status: %+v", detail)
	}

	// Preferences: locked categories stay on; a switched-off category is skipped.
	var preferences notify.Preferences
	check("GET", "/v1/notification-preferences?locale=en-US", first.Token, "", 200, &preferences)
	found := map[string]notify.Preference{}
	for _, p := range preferences.Categories {
		found[p.Key] = p
	}
	if !found["im.call"].Locked || !found["account.security"].Locked || found["order.shipped"].Name != "Shipping updates" ||
		found["promo.flash"].Kind != "marketing" || !found["im.message"].Enabled || !preferences.Marketing {
		t.Fatalf("preferences: %+v", preferences)
	}
	check("PUT", "/v1/notification-preferences/default/im.call", first.Token, `{"enabled":false}`, 409, nil)
	check("PUT", "/v1/notification-preferences/default/promo.flash", first.Token, `{"enabled":false,"channel":"push"}`, 200, nil)
	if promo := send("promo-1", "promo.flash", 200); promo.Queued != 0 || promo.Skipped != 2 {
		t.Fatalf("switched-off category: %+v", promo)
	}

	// Records for the organization's administrator; not for another organization.
	var records notify.Page[notify.NotificationRecord]
	check("GET", "/v1/console/notifications", owner.Token, "", 200, &records)
	if len(records.Items) != 2 || records.Items[1].ID != shipped.ID || records.Items[1].Counts["accepted"] != 1 {
		t.Fatalf("records: %+v", records)
	}
	check("GET", "/v1/console/notifications?limit=1", owner.Token, "", 200, &records)
	if len(records.Items) != 1 || records.Next == "" {
		t.Fatalf("paged records: %+v", records)
	}
	check("GET", "/v1/console/notifications?limit=1&cursor="+records.Next, owner.Token, "", 200, &records)
	if len(records.Items) != 1 || records.Items[0].ID != shipped.ID {
		t.Fatalf("second page: %+v", records)
	}
	check("GET", "/v1/console/notifications/"+shipped.ID.String(), outsider.Token, "", 404, nil)
	check("GET", "/v1/console/notifications?tenant="+tenant, outsider.Token, "", 404, nil)
	check("GET", "/v1/console/notifications?tenant=*", owner.Token, "", 403, nil)
	check("GET", "/v1/console/notifications/"+shipped.ID.String()+"?tenant="+tenant, operator.Token, "", 200, nil)
	var deliveries notify.Page[notify.DeliveryRecord]
	check("GET", "/v1/console/notification-deliveries?source=business&state=accepted", owner.Token, "", 200, &deliveries)
	if len(deliveries.Items) != 1 || deliveries.Items[0].EndpointHint != token[len(token)-4:] || deliveries.Items[0].Channel != "fcm" {
		t.Fatalf("deliveries: %+v", deliveries)
	}
	var history notify.DeliveryDetail
	check("GET", "/v1/console/notification-deliveries/"+jsonNumber(deliveries.Items[0].ID), owner.Token, "", 200, &history)
	if len(history.History) != 1 || history.History[0].Outcome != "accepted" || history.History[0].HTTPStatus != 200 {
		t.Fatalf("attempts: %+v", history)
	}
	check("GET", "/v1/console/notification-deliveries/"+jsonNumber(deliveries.Items[0].ID), outsider.Token, "", 404, nil)

	// Sign-out and revocation remove devices; every change is audited.
	check("PUT", "/v1/devices/phone-2/fcm", second.Token, `{"token":"Other`+rand.Text()+`"}`, 200, nil)
	check("POST", "/v1/session/logout", first.Token, "", 200, nil)
	platform("/v1/platform/revocations", map[string]any{"act": "revoke", "target": "requester", "tenant": org, "sub": "c-2"}, 200, nil)
	var devices int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notify_devices d JOIN tenants t ON t.id = d.tenant_id WHERE t.slug = ?`,
		tenant).Scan(&devices); err != nil || devices != 0 {
		t.Fatalf("devices left after sign-out and revocation: %d, %v", devices, err)
	}
	var audit notify.Page[notify.AuditRecord]
	check("GET", "/v1/console/notification-audit?limit=100", owner.Token, "", 200, &audit)
	actions := map[string]bool{}
	for _, event := range audit.Items {
		actions[event.Entity+"."+event.Action] = true
		if event.Entity == "device" && event.Action == "register" && (event.ClientIP != "198.51.100.30" || event.OccurredBy.Zero()) {
			t.Fatalf("device audit lacks its origin: %+v", event)
		}
		if strings.Contains(string(event.After)+string(event.Before), token) {
			t.Fatal("audit stored a full device token")
		}
	}
	for _, want := range []string{"category.create", "device.register", "notification.create", "preference.set", "device.sign_out", "device.revoke"} {
		if !actions[want] {
			t.Fatalf("audit lacks %s: %v", want, actions)
		}
	}

	// Retention removes old notifications with their deliveries and attempts.
	if _, err := db.ExecContext(ctx, `UPDATE notify_notifications SET created_at = UTC_TIMESTAMP(6) - INTERVAL 40 DAY WHERE id = ?`, shipped.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Notifier().Purge(ctx, notify.DefaultRetention); err != nil {
		t.Fatal(err)
	}
	check("GET", "/v1/console/notifications/"+shipped.ID.String(), owner.Token, "", 404, nil)
}

func jsonNumber(n int64) string {
	data, _ := json.Marshal(n)
	return string(data)
}
