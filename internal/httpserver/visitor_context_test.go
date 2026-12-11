package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

type fixedLocations map[netip.Addr]support.Location

func (f fixedLocations) Locate(ip netip.Addr) (support.Location, bool) {
	location, found := f[ip]
	return location, found
}

// TestVisitorContextMySQL covers what agents learn about the requester of a
// chat conversation and what every session learns about its tenant.
func TestVisitorContextMySQL(t *testing.T) {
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
	// This test opens many conversations from one guest to probe validation.
	quotas := support.DefaultGuestQuotas
	quotas.Conversations, quotas.AddressConversations = 100, 100
	service.SetGuestQuotas(quotas)
	service.SetIDSource(runtime.IDs)
	tenant, other := strings.ToLower(rand.Text()), strings.ToLower(rand.Text())
	const password = "sample secure test password"
	for slug, name := range map[string]string{tenant: "Platform Support", other: "Other Shop"} {
		if err := service.BootstrapAdmin(ctx, slug, name, "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	signer := testPlatform(t, service)
	openGuests(t, db, tenant)
	proxies, err := support.ParseTrustedProxies("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	service.ConfigureClientAddresses(proxies)
	visitor := netip.MustParseAddr("203.0.113.7")
	service.ConfigureGeoIP(fixedLocations{visitor: {CountryCode: "MY", Region: "Kuala Lumpur", City: "Kuala Lumpur", Sources: []string{"geolite2", "dbip"}, Checked: 3}})
	var ready atomic.Bool
	api := handler(&ready, service)
	send := func(method, path, token, body string, headers map[string]string, remote string, status int, out any) {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = remote
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		for name, value := range headers {
			request.Header.Set(name, value)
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
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		send(method, path, token, body, nil, "198.51.100.20:4000", status, out)
	}
	login := func(slug string) support.Session {
		t.Helper()
		var session support.Session
		check("POST", "/v1/staff/login", "", `{"tenant":"`+slug+`","login":"owner","password":"`+password+`"}`, 200, &session)
		return session
	}
	agent, outsider := login(tenant), login(other)

	// Every session reports its tenant.
	var info map[string]any
	check("GET", "/v1/session", agent.Token, "", 200, &info)
	if got, _ := info["tenant"].(map[string]any); got["slug"] != tenant || got["name"] != "Platform Support" {
		t.Fatalf("session must report its tenant: %+v", info)
	}

	// A signed-in customer with verified attributes opens a conversation from a product page behind the proxy.
	var customer support.Session
	check("POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(tenant, "account-14",
		map[string]any{"name": "Ana Lim", "attributes": map[string]string{"Membership": "Gold", "Orders": "12"}})), 200, &customer)
	info = nil
	check("GET", "/v1/session", customer.Token, "", 200, &info)
	if got, _ := info["tenant"].(map[string]any); got["name"] != "Platform Support" {
		t.Fatalf("requester sessions must report the tenant: %+v", info)
	}
	contextBody := `{"request_key":"ctx-1","subject":"Is this jacket waterproof?","context":{
		"channel":"h5","page_url":"https://m.shop.example/products/77?utm=ad","page_title":"Rain Jacket","referrer":"https://search.example/q=jacket",
		"locale":"ms-MY","time_zone":"Asia/Kuala_Lumpur",
		"item":{"type":"product","id":"sku-77","title":"Rain Jacket","url":"https://m.shop.example/products/77","price":"RM 199.00"}}}`
	headers := map[string]string{"User-Agent": "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) MicroMessenger/8.0", "X-Forwarded-For": "203.0.113.7", "Accept-Language": "en-US,en;q=0.9"}
	var room support.Conversation
	send("POST", "/v1/conversations", customer.Token, contextBody, headers, "10.1.2.3:5000", 200, &room)
	// A retry with the same request key keeps the original context.
	send("POST", "/v1/conversations", customer.Token, strings.Replace(contextBody, `"h5"`, `"web"`, 1), headers, "10.1.2.3:5000", 200, nil)

	var got map[string]any
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", agent.Token, "", 200, &got)
	want := map[string]any{
		"client_ip": "203.0.113.7", "user_agent": headers["User-Agent"], "channel": "h5",
		"page_url": "https://m.shop.example/products/77?utm=ad", "page_title": "Rain Jacket", "referrer": "https://search.example/q=jacket",
		"locale": "ms-MY", "time_zone": "Asia/Kuala_Lumpur",
	}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("context %s = %v, want %v: %+v", key, got[key], value, got)
		}
	}
	if location, _ := got["location"].(map[string]any); location["country_code"] != "MY" || location["city"] != "Kuala Lumpur" ||
		location["checked"] != float64(3) || len(location["sources"].([]any)) != 2 || location["sources"].([]any)[1] != "dbip" {
		t.Fatalf("location: %+v", got["location"])
	}
	if item, _ := got["item"].(map[string]any); item["type"] != "product" || item["id"] != "sku-77" || item["price"] != "RM 199.00" {
		t.Fatalf("item: %+v", got["item"])
	}
	requester, _ := got["requester"].(map[string]any)
	attributes, _ := requester["attributes"].(map[string]any)
	if requester["kind"] != "customer" || requester["name"] != "Ana Lim" || attributes["Membership"] != "Gold" || attributes["Orders"] != "12" {
		t.Fatalf("requester: %+v", got["requester"])
	}
	if got["created_at"] == nil {
		t.Fatalf("context needs its creation time: %+v", got)
	}

	// Attributes persist until the backend sends new ones.
	check("POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(tenant, "account-14", nil)), 200, nil)
	got = nil
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", agent.Token, "", 200, &got)
	requester, _ = got["requester"].(map[string]any)
	if attributes, _ = requester["attributes"].(map[string]any); attributes["Membership"] != "Gold" {
		t.Fatalf("attributes must persist: %+v", requester)
	}
	check("POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(tenant, "account-14",
		map[string]any{"attributes": map[string]string{"Membership": "Platinum"}})), 200, nil)
	got = nil
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", agent.Token, "", 200, &got)
	requester, _ = got["requester"].(map[string]any)
	if attributes, _ = requester["attributes"].(map[string]any); len(attributes) != 1 || attributes["Membership"] != "Platinum" {
		t.Fatalf("new attributes must replace the old ones: %+v", requester)
	}

	// Only agents who can see the conversation read its context.
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", customer.Token, "", 404, nil)
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", outsider.Token, "", 404, nil)
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", "", "", 401, nil)

	// The requester who comes back from another product points their open
	// conversation at it; the rest of the context stays.
	itemPath := "/v1/conversations/" + room.ID.String() + "/context/item"
	var changed support.ContextItem
	check("PUT", itemPath, customer.Token, `{"type":"product","id":"sku-tee","title":"Tee","price":"RM 59.00","variant_id":"tee-01","variant":"Colour: White / Size: L"}`, 200, &changed)
	if changed.ID != "sku-tee" || changed.VariantID != "tee-01" {
		t.Fatalf("changed item: %+v", changed)
	}
	got = nil
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", agent.Token, "", 200, &got)
	if item, _ := got["item"].(map[string]any); item["id"] != "sku-tee" || item["variant"] != "Colour: White / Size: L" || item["url"] != nil ||
		got["channel"] != "h5" || got["client_ip"] != "203.0.113.7" {
		t.Fatalf("context after the item changed: %+v", got)
	}
	// Only the requester changes it, validated like creation, and only while the conversation is open.
	check("PUT", itemPath, agent.Token, `{"type":"product","id":"x"}`, 403, nil)
	check("PUT", itemPath, outsider.Token, `{"type":"product","id":"x"}`, 403, nil)
	var stranger support.Session
	check("POST", "/v1/tenants/"+tenant+"/guest-sessions", "", "", 200, &stranger)
	check("PUT", itemPath, stranger.Token, `{"type":"product","id":"x"}`, 404, nil)
	check("PUT", itemPath, "", `{"type":"product","id":"x"}`, 401, nil)
	check("PUT", itemPath, customer.Token, `{"type":"product","url":"javascript:alert(1)"}`, 400, nil)
	check("PUT", itemPath, customer.Token, `{"type":"product","title":"Refund ‮00.1$"}`, 400, nil)
	if resp := chatRequest(api, "PUT", itemPath, customer.Token, `{"type":"car"}`); resp.Code != 422 {
		t.Fatalf("unknown item type returned %d", resp.Code)
	}
	var closing support.Conversation
	send("POST", "/v1/conversations", customer.Token, `{"request_key":"ctx-close","subject":"Done"}`, headers, "10.1.2.3:5000", 200, &closing)
	check("POST", "/v1/conversations/"+closing.ID.String()+"/close", customer.Token, "", 200, nil)
	check("PUT", "/v1/conversations/"+closing.ID.String()+"/context/item", customer.Token, `{"type":"product","id":"x"}`, 409, nil)

	// An untrusted peer cannot spoof its address, and a guest without context still records network details.
	var guest support.Session
	check("POST", "/v1/tenants/"+tenant+"/guest-sessions", "", "", 200, &guest)
	var plain support.Conversation
	send("POST", "/v1/conversations", guest.Token, `{"request_key":"ctx-2","subject":"Hello"}`, map[string]string{"X-Forwarded-For": "203.0.113.7", "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8"}, "198.51.100.9:4000", 200, &plain)
	got = nil
	check("GET", "/v1/conversations/"+plain.ID.String()+"/context", agent.Token, "", 200, &got)
	// Without a reported locale the first Accept-Language tag fills in.
	if got["client_ip"] != "198.51.100.9" || got["location"] != nil || got["channel"] != nil || got["locale"] != "zh-CN" {
		t.Fatalf("guest context: %+v", got)
	}
	if requester, _ := got["requester"].(map[string]any); requester["kind"] != "guest" {
		t.Fatalf("guest requester: %+v", got["requester"])
	}

	// Visitor IP addresses are cleared after archive.client_ip_days; the rest of the context stays.
	service.ConfigureArchivePolicy(support.ArchivePolicy{HotDays: 90, ClientIPDays: 90})
	if _, err := db.ExecContext(context.Background(), `UPDATE conversation_contexts SET created_at = UTC_TIMESTAMP(6) - INTERVAL 91 DAY
		WHERE conversation_id = ?`, plain.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RetentionRound(context.Background(), slog.Default()); err != nil {
		t.Fatal(err)
	}
	got = nil
	check("GET", "/v1/conversations/"+plain.ID.String()+"/context", agent.Token, "", 200, &got)
	if got["client_ip"] != nil || got["locale"] != "zh-CN" {
		t.Fatalf("IP kept past 90 days or other context lost: %+v", got)
	}
	got = nil
	check("GET", "/v1/conversations/"+room.ID.String()+"/context", agent.Token, "", 200, &got)
	if got["client_ip"] == nil {
		t.Fatalf("a recent IP address was cleared: %+v", got)
	}

	// Invalid context creates nothing.
	for _, invalid := range []string{
		`{"channel":"fax"}`,
		`{"page_url":"javascript:alert(1)"}`,
		`{"page_url":"/relative"}`,
		`{"referrer":"ftp://files.example/x"}`,
		`{"time_zone":"Mars/Olympus"}`,
		`{"locale":"en_US<script>"}`,
		`{"page_title":"bad\u0007title"}`,
		`{"item":{"type":"car","title":"x"}}`,
		`{"item":{"type":"product","url":"data:text/html,hi"}}`,
	} {
		// Schema enums answer 422 and semantic checks answer 400; both reject the request.
		resp := chatRequest(api, "POST", "/v1/conversations", guest.Token, `{"request_key":"bad-`+strings.ToLower(rand.Text())[:8]+`","subject":"Bad","context":`+invalid+`}`)
		if resp.Code != 400 && resp.Code != 422 {
			t.Fatalf("invalid context %s returned %d: %s", invalid, resp.Code, resp.Body)
		}
	}
	// Text-direction characters and URLs carrying credentials or a fragment
	// are refused like they are in cards and subjects.
	for _, invalid := range []string{
		`{"page_title":"Order ‮gnp.exe"}`,
		`{"item":{"type":"product","title":"Refund ‮00.1$"}}`,
		`{"page_url":"https://user:secret@shop.example/p"}`,
		`{"page_url":"https://shop.example/p#access_token=abc"}`,
		`{"item":{"type":"product","url":"http://user:pw@shop.example/x"}}`,
		`{"referrer":"https://search.example/#q"}`,
	} {
		resp := chatRequest(api, "POST", "/v1/conversations", guest.Token, `{"request_key":"bad-`+strings.ToLower(rand.Text())[:8]+`","subject":"Bad","context":`+invalid+`}`)
		if resp.Code != 400 {
			t.Fatalf("unsafe context %s returned %d: %s", invalid, resp.Code, resp.Body)
		}
	}
	for _, invalid := range []map[string]string{
		{"": "x"},
		{"Level": "bad\u0007"},
		{strings.Repeat("L", 33): "x"},
		{"a": "1", "b": "1", "c": "1", "d": "1", "e": "1", "f": "1", "g": "1", "h": "1", "i": "1", "j": "1", "k": "1", "l": "1", "m": "1"},
	} {
		resp := chatRequest(api, "POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(tenant, "a", map[string]any{"attributes": invalid})))
		if resp.Code != 400 && resp.Code != 422 {
			t.Fatalf("invalid attributes %s returned %d: %s", invalid, resp.Code, resp.Body)
		}
	}
	var conversations []support.Conversation
	check("GET", "/v1/conversations", guest.Token, "", 200, &conversations)
	if len(conversations) != 1 {
		t.Fatalf("invalid context must not create conversations: %+v", conversations)
	}

	// Operators can turn off IP capture, which also disables location.
	service.ConfigureVisitorIP(false)
	var hidden support.Conversation
	send("POST", "/v1/conversations", guest.Token, `{"request_key":"ctx-3","subject":"No IP"}`, map[string]string{"Accept-Language": "<script>"}, "203.0.113.7:4000", 200, &hidden)
	got = nil
	check("GET", "/v1/conversations/"+hidden.ID.String()+"/context", agent.Token, "", 200, &got)
	if got["locale"] != nil {
		t.Fatalf("a malformed Accept-Language must be ignored: %+v", got)
	}
	if got["client_ip"] != nil || got["location"] != nil {
		t.Fatalf("IP capture must be disabled: %+v", got)
	}
	_ = http.MethodGet
}
