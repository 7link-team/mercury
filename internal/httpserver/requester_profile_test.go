package httpserver

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

type requesterProfile struct {
	Kind string `json:"kind"`
	Shop string `json:"shop"`
	Name string `json:"name"`
}

type profiledInbox struct {
	Items []struct {
		ID        string            `json:"id"`
		Subject   string            `json:"subject"`
		Requester *requesterProfile `json:"requester"`
	} `json:"items"`
}

// TestRequesterProfilesMySQL covers how agents identify requesters, how
// queue-bound sessions report their queue, and how staff of a child
// organization open a platform support session from their own workbench.
func TestRequesterProfilesMySQL(t *testing.T) {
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
	platformTenant, shopTenant, otherTenant := strings.ToLower(rand.Text()), strings.ToLower(rand.Text()), strings.ToLower(rand.Text())
	const password = "sample secure test password"
	for slug, name := range map[string]string{platformTenant: "Platform support", shopTenant: "Seventh Street Fashion", otherTenant: "Unlinked shop"} {
		if err := service.BootstrapAdmin(ctx, slug, name, "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	signer := testPlatform(t, service)
	openGuests(t, db, platformTenant)
	var ready atomic.Bool
	api := handler(&ready, service)
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		resp := chatRequest(api, method, path, token, body)
		if resp.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, resp.Code, status, resp.Body)
		}
		if out != nil {
			if err := json.Unmarshal(resp.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	login := func(slug string) support.Session {
		t.Helper()
		var session support.Session
		check("POST", "/v1/staff/login", "", `{"tenant":"`+slug+`","login":"owner","password":"`+password+`"}`, 200, &session)
		return session
	}
	platformAgent, shopAgent, otherAgent := login(platformTenant), login(shopTenant), login(otherTenant)
	var merchantQueue support.Queue
	check("POST", "/v1/queues", platformAgent.Token, `{"name":"Merchant inquiries"}`, 200, &merchantQueue)
	check("PUT", "/v1/queues/"+merchantQueue.ID.String()+"/members/"+platformAgent.ActorID.String(), platformAgent.Token, `{"member":true}`, 200, nil)
	// The platform places the shop under itself.
	check("POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(shopTenant, "shop-customer",
		map[string]any{"tenant": map[string]any{"id": shopTenant, "parent": map[string]any{"id": platformTenant}}})), 200, nil)

	// Agents see whether a conversation comes from a customer, a merchant, or a guest.
	exchange := func(subject string, extra map[string]any) support.Session {
		t.Helper()
		var session support.Session
		check("POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(platformTenant, subject, extra)), 200, &session)
		return session
	}
	customer := exchange("account-14", map[string]any{"name": "Ana Lim"})
	merchant := exchange("member-23", map[string]any{"org": "shop-9", "name": "Shop 9 · Ben"})
	var guest support.Session
	check("POST", "/v1/tenants/"+platformTenant+"/guest-sessions", "", "", 200, &guest)
	for _, opened := range []struct{ token, subject string }{{customer.Token, "Order refund"}, {merchant.Token, "Settlement delay"}, {guest.Token, "Anonymous question"}} {
		check("POST", "/v1/conversations", opened.token, `{"request_key":"`+strings.ToLower(rand.Text())+`","subject":"`+opened.subject+`"}`, 200, nil)
	}
	// A later exchange without a display name keeps the stored name.
	exchange("account-14", nil)
	profiles := func(token string) map[string]*requesterProfile {
		t.Helper()
		var inbox profiledInbox
		check("GET", "/v1/conversations/page", token, "", 200, &inbox)
		found := map[string]*requesterProfile{}
		for _, item := range inbox.Items {
			found[item.Subject] = item.Requester
		}
		return found
	}
	seen := profiles(platformAgent.Token)
	if got := seen["Order refund"]; got == nil || *got != (requesterProfile{Kind: "customer", Name: "Ana Lim"}) {
		t.Fatalf("customer profile: %+v", got)
	}
	if got := seen["Settlement delay"]; got == nil || *got != (requesterProfile{Kind: "merchant", Shop: "shop-9", Name: "Shop 9 · Ben"}) {
		t.Fatalf("merchant profile: %+v", got)
	}
	if got := seen["Anonymous question"]; got == nil || *got != (requesterProfile{Kind: "guest"}) {
		t.Fatalf("guest profile: %+v", got)
	}
	if got := profiles(customer.Token)["Order refund"]; got != nil {
		t.Fatalf("requesters must not receive requester profiles: %+v", got)
	}
	for _, name := range []string{" ", "bad\u0007name", strings.Repeat("名", 161)} {
		check("POST", "/v1/platform/sessions", "", assertion(signer, requesterClaims(platformTenant, "account-15", map[string]any{"name": name})), 400, nil)
	}

	// A queue-bound session reports its queue so clients do not offer others.
	bound := exchange("member-24", map[string]any{"org": "shop-9", "queue": "Merchant inquiries"})
	var info map[string]any
	check("GET", "/v1/session", bound.Token, "", 200, &info)
	if info["queue_id"] != merchantQueue.ID.String() {
		t.Fatalf("bound session must report its queue: %+v", info)
	}
	info = nil
	check("GET", "/v1/session", customer.Token, "", 200, &info)
	if _, present := info["queue_id"]; present {
		t.Fatalf("unbound session must omit the queue: %+v", info)
	}

	// Merchant staff contact the platform from their workbench.
	var capabilities map[string]any
	check("GET", "/v1/capabilities", shopAgent.Token, "", 200, &capabilities)
	if capabilities["platform_support"] != true {
		t.Fatalf("agents of a child organization need platform support: %+v", capabilities)
	}
	for _, token := range []string{otherAgent.Token, platformAgent.Token, customer.Token} {
		capabilities = nil
		check("GET", "/v1/capabilities", token, "", 200, &capabilities)
		if capabilities["platform_support"] != false {
			t.Fatalf("platform support must be limited to agents of a child organization: %+v", capabilities)
		}
	}
	check("POST", "/v1/platform-support/sessions", otherAgent.Token, "", 404, nil)
	check("POST", "/v1/platform-support/sessions", customer.Token, "", 403, nil)
	check("POST", "/v1/platform-support/sessions", "", "", 401, nil)
	var contact, again support.Session
	check("POST", "/v1/platform-support/sessions", shopAgent.Token, "", 200, &contact)
	check("POST", "/v1/platform-support/sessions", shopAgent.Token, "", 200, &again)
	if contact.ActorID != again.ActorID || contact.Token == again.Token {
		t.Fatal("platform contact must reuse the merchant requester and issue a new token")
	}
	info = nil
	check("GET", "/v1/session", contact.Token, "", 200, &info)
	if _, bound := info["queue_id"]; bound || info["role"] != "guest" {
		t.Fatalf("platform contact must be an unbound merchant requester: %+v", info)
	}
	check("POST", "/v1/conversations", contact.Token, `{"request_key":"platform-contact","subject":"Payout question"}`, 200, nil)
	if got := profiles(platformAgent.Token)["Payout question"]; got == nil || *got != (requesterProfile{Kind: "merchant", Shop: shopTenant, Name: "Seventh Street Fashion · owner"}) {
		t.Fatalf("platform agents must see the child organization: %+v", got)
	}
	// The platform contact session cannot read the merchant tenant's own conversations.
	check("GET", "/v1/conversations", contact.Token, "", 200, nil)
	var shopView []support.Conversation
	check("GET", "/v1/conversations", shopAgent.Token, "", 200, &shopView)
	for _, room := range shopView {
		if room.Subject == "Payout question" {
			t.Fatal("platform conversations must stay in the platform tenant")
		}
	}
}
