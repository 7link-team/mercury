package notify

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func smsItems(endpoint string) Items {
	return Items{
		{KindSMS, "oneway"}:        json.RawMessage(`{"type":"onewaysms","endpoint":"` + endpoint + `","username":"u","password":"p","sender_id":"INFO"}`),
		{KindSMSRoutes, "default"}: json.RawMessage(`{"routes":{"*":"oneway"},"callback_key":"` + strings.Repeat("k", 32) + `"}`),
	}
}

func TestDecodeConfigItems(t *testing.T) {
	config := `{"apps":{"default":{},"shop":{}},"sms":{"providers":{"oneway":{"type":"onewaysms","username":"u","password":"p","sender_id":"INFO"}},
		"routes":{"60":"oneway"},"callback_key":"` + strings.Repeat("k", 32) + `"},
		"whatsapp":{"phone_number_id":"1234","access_token":"x","app_secret":"` + strings.Repeat("s", 32) + `","verify_token":"verify-token-123"}}`
	items, err := DecodeConfig(strings.NewReader(config))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []ItemKey{{KindPushApp, "default"}, {KindPushApp, "shop"}, {KindSMS, "oneway"}, {KindSMSRoutes, "default"}, {KindWhatsApp, "default"}} {
		if _, found := items[key]; !found {
			t.Errorf("item %v missing from %v", key, items)
		}
	}
	if len(items) != 5 || !strings.Contains(string(items[ItemKey{KindSMSRoutes, "default"}]), `"routes":{"60":"oneway"}`) {
		t.Errorf("items %v", items)
	}
	// The items of a file build exactly what the file did.
	s := New(nil)
	if err := s.ApplyConfig(items); err != nil {
		t.Fatal(err)
	}
	if !s.configured("sms", "default") || !s.configured("whatsapp", "default") || !s.HasApp("shop") || s.configured("email", "default") {
		t.Error("configuration not applied")
	}
}

func TestBuildChecks(t *testing.T) {
	routes := json.RawMessage(`{"routes":{"*":"oneway"},"callback_key":"` + strings.Repeat("k", 32) + `"}`)
	oneway := json.RawMessage(`{"type":"onewaysms","username":"u","password":"p","sender_id":"INFO"}`)
	for name, c := range map[string]struct {
		items Items
		ok    bool
	}{
		"provider before routes":  {Items{{KindSMS, "oneway"}: oneway}, true},
		"routes without provider": {Items{{KindSMSRoutes, "default"}: routes}, false},
		"provider and routes":     {Items{{KindSMS, "oneway"}: oneway, {KindSMSRoutes, "default"}: routes}, true},
		"bad provider alone":      {Items{{KindSMS, "oneway"}: json.RawMessage(`{"type":"onewaysms"}`)}, false},
		"unknown field":           {Items{{KindSMS, "oneway"}: json.RawMessage(`{"type":"onewaysms","username":"u","password":"p","sender_id":"I","x":1}`)}, false},
		"routes not default":      {Items{{KindSMS, "oneway"}: oneway, {KindSMSRoutes, "asia"}: routes}, false},
		"bad app name":            {Items{{KindPushApp, "Bad App"}: json.RawMessage(`{}`)}, false},
		"unknown kind":            {Items{{"storage", "default"}: json.RawMessage(`{}`)}, false},
		"http email":              {Items{{KindEmail, "default"}: json.RawMessage(`{"url":"http://mail.example.com"}`)}, false},
	} {
		if err := CheckItems(c.items); (err == nil) != c.ok {
			t.Errorf("%s: error %v, want ok %v", name, err, c.ok)
		}
	}
	// SMS providers saved before their routes do not send yet.
	s := New(nil)
	if err := s.ApplyConfig(Items{{KindSMS, "oneway"}: oneway}); err != nil || s.configured("sms", "default") {
		t.Errorf("sms without routes: %v", err)
	}
}

func TestConsoleItemRefusesFiles(t *testing.T) {
	if err := ConsoleItem(ItemKey{KindPushApp, "default"}, json.RawMessage(`{"apns":{"key_file":"/etc/passwd","key_id":"k","team_id":"t","topic":"a"}}`)); err == nil {
		t.Error("a key file path accepted from the console")
	}
	if err := ConsoleItem(ItemKey{KindPushApp, "default"}, json.RawMessage(`{"fcm":{"credentials_file":"/x.json","project_id":"p"}}`)); err == nil {
		t.Error("a credentials file path accepted from the console")
	}
	if err := ConsoleItem(ItemKey{KindEmail, "other"}, json.RawMessage(`{}`)); err == nil {
		t.Error("a second email item accepted")
	}
	if err := ConsoleItem(ItemKey{KindPushApp, "default"}, json.RawMessage(`{"apns":{"key":"x","key_id":"k","team_id":"t","topic":"a"}}`)); err != nil {
		t.Error(err)
	}
}

func TestPushKeyContent(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	text := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	for name, content := range map[string]string{"pem": text, "base64": base64.StdEncoding.EncodeToString([]byte(text))} {
		document, _ := json.Marshal(map[string]any{"apns": map[string]any{"key": content, "key_id": "k", "team_id": "t", "topic": "a.b", "pushkit": true}})
		s := New(nil)
		if err := s.ApplyConfig(Items{{KindPushApp, "default"}: document}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if app := s.current().apps["default"]; app.APNs == nil || app.PushKit == nil {
			t.Fatalf("%s: no APNs provider", name)
		}
	}
	both, _ := json.Marshal(map[string]any{"apns": map[string]any{"key": text, "key_file": "x.p8", "key_id": "k", "team_id": "t", "topic": "a.b"}})
	if CheckItems(Items{{KindPushApp, "default"}: both}) == nil {
		t.Error("a key file and key content together accepted")
	}
	if CheckItems(Items{{KindPushApp, "default"}: json.RawMessage(`{"fcm":{"credentials":"{}","project_id":"p-1"}}`)}) == nil {
		t.Error("invalid FCM credentials accepted")
	}
}

// TestSwapUnderLoad replaces the providers while deliveries read them; run
// with -race. A send keeps the set it loaded.
func TestSwapUnderLoad(t *testing.T) {
	var sent sync.Map
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.Store(r.URL.Query().Get("senderid"), true)
		w.Write([]byte("1001"))
	}))
	defer server.Close()
	endpoint := server.URL
	s := New(nil)
	if err := s.ApplyConfig(smsItems(endpoint)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			for ctx.Err() == nil {
				p := s.current()
				name, _ := p.route("+60123456789")
				if provider, ok := p.sms[name]; ok {
					if result := provider.sender.Send(ctx, Envelope{To: "+60123456789", Text: "hi"}); result.Outcome != Accepted && ctx.Err() == nil {
						t.Errorf("send: %+v", result)
					}
				}
				_ = s.configured("sms", "default")
				_ = s.CallbackKey("sms", strings.Repeat("k", 32))
				_ = s.unsubscribeURL(1, 2, "default", "promo")
			}
		})
	}
	for i := 0; ctx.Err() == nil; i++ {
		items := smsItems(endpoint)
		items[ItemKey{KindSMS, "oneway"}] = json.RawMessage(`{"type":"onewaysms","endpoint":"` + endpoint + `","username":"u","password":"p","sender_id":"S` +
			string(rune('A'+i%26)) + `"}`)
		if err := s.ApplyConfig(items); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	group.Wait()
	count := 0
	sent.Range(func(any, any) bool { count++; return true })
	if count < 2 {
		t.Errorf("sends used %d configurations, want the swaps to take effect", count)
	}
}

func TestUnsubscribeKeySwitch(t *testing.T) {
	s := New(nil)
	email := json.RawMessage(`{"url":"https://mail.example.com/send","token":"` + strings.Repeat("t", 32) + `","from":"n@example.com",
		"message_id_domain":"example.com","public_url":"https://im.example.com","callback_key":"` + strings.Repeat("e", 32) + `"}`)
	if err := s.ApplyConfig(Items{{KindEmail, "default"}: email}); err != nil {
		t.Fatal(err)
	}
	token := func() string {
		return strings.TrimPrefix(s.unsubscribeURL(17, 99, "shop", "promo.flash"), "https://im.example.com/v1/notification-unsubscribe?token=")
	}
	legacy := token()
	mac := hmac.New(sha256.New, []byte(strings.Repeat("t", 32)))
	mac.Write([]byte("notify unsubscribe"))
	if s.Unsubscribe(t.Context(), legacy, false) != nil || string(s.current().keys.unsubscribe) != string(mac.Sum(nil)) {
		t.Fatal("the derived key signs before the switch")
	}
	random := make([]byte, 32)
	rand.Read(random)
	s.SetUnsubscribeKey(random, time.Now())
	fresh := token()
	if fresh == legacy || s.Unsubscribe(t.Context(), fresh, false) != nil || s.Unsubscribe(t.Context(), legacy, false) != nil {
		t.Fatal("new links use the random key; old links stay valid")
	}
	// The gateway token changes: links signed with the random key still work.
	changed := json.RawMessage(strings.Replace(string(email), strings.Repeat("t", 32), strings.Repeat("u", 32), 1))
	if err := s.ApplyConfig(Items{{KindEmail, "default"}: changed}); err != nil {
		t.Fatal(err)
	}
	if s.Unsubscribe(t.Context(), fresh, false) != nil {
		t.Error("a new gateway token broke a link")
	}
	s.SetUnsubscribeKey(random, time.Now().Add(-legacyUnsubscribe-time.Hour))
	if err := s.ApplyConfig(Items{{KindEmail, "default"}: email}); err != nil {
		t.Fatal(err)
	}
	if s.Unsubscribe(t.Context(), legacy, false) == nil || s.Unsubscribe(t.Context(), fresh, false) != nil {
		t.Error("links of the derived key expire 90 days after the switch")
	}
}

func TestTestItem(t *testing.T) {
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.Write([]byte("5005"))
	}))
	defer server.Close()
	items := smsItems(server.URL)
	result, err := TestItem(t.Context(), ItemKey{KindSMSRoutes, "default"}, items, Probe{To: "+60 12-345 6789", Text: "Hello"})
	if err != nil || result.Outcome != Accepted || result.MessageID != "5005" || !strings.Contains(query, "mobileno=60123456789") {
		t.Fatalf("result %+v %v %s", result, err, query)
	}
	if _, err := TestItem(t.Context(), ItemKey{KindSMS, "oneway"}, items, Probe{To: "not a number"}); err == nil {
		t.Error("a bad number accepted")
	}
	if _, err := TestItem(t.Context(), ItemKey{KindPushApp, "default"}, Items{{KindPushApp, "default"}: json.RawMessage(`{}`)},
		Probe{Channel: "fcm", To: "token"}); err == nil {
		t.Error("an app without FCM tested")
	}
}
