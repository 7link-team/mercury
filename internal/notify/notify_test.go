package notify

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestLoadConfigApps(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "apns.p8")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	apns := `{"key_file":` + string(must(json.Marshal(file))) + `,"key_id":"k","team_id":"t","topic":"com.example.app","pushkit":true}`
	for _, c := range []struct {
		name, document string
		apps           []string
		fail           bool
	}{
		{"single app document", `{"apns":` + apns + `}`, []string{"default"}, false},
		{"apps", `{"apps":{"default":{"apns":` + apns + `},"merchant":{"apns":` + apns + `}}}`, []string{"default", "merchant"}, false},
		{"apps and a top-level provider", `{"apps":{"default":{}},"apns":` + apns + `}`, nil, true},
		{"empty apps", `{"apps":{}}`, nil, true},
		{"bad app id", `{"apps":{"Bad App":{}}}`, nil, true},
		{"unknown field", `{"apps":{"default":{"sms":{}}}}`, nil, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := New(nil)
			err := s.LoadConfig(t.Context(), strings.NewReader(c.document))
			if (err != nil) != c.fail {
				t.Fatalf("error = %v, want failure %v", err, c.fail)
			}
			for _, app := range c.apps {
				if !s.HasApp(app) || s.current().apps[app].APNs == nil || s.current().apps[app].PushKit == nil {
					t.Fatalf("app %s not configured", app)
				}
			}
		})
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func TestBusinessPushRequests(t *testing.T) {
	badge := 3
	message := Message{NotificationID: 9007199254740993, Category: "order.shipped", High: true, CollapseKey: "order-1029",
		Title: "Pesanan dihantar", Body: "Pesanan 1029 dalam perjalanan", Link: "app://orders/1029",
		Data: map[string]string{"order": "1029", "category": "spoofed"}, Badge: &badge, ExpiresAt: time.Now().Add(time.Hour)}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("APNs", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("apns-push-type") != "alert" || r.Header.Get("apns-priority") != "10" ||
				r.Header.Get("apns-collapse-id") != "order-1029" || r.Header.Get("apns-topic") != "test.app" {
				t.Error("invalid APNs headers")
			}
			var body struct {
				APS struct {
					Alert map[string]string `json:"alert"`
					Badge int               `json:"badge"`
				} `json:"aps"`
				NotificationID string            `json:"notification_id"`
				Link           string            `json:"link"`
				Data           map[string]string `json:"data"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.APS.Alert["title"] != message.Title ||
				body.APS.Badge != 3 || body.NotificationID != "9007199254740993" || body.Link != message.Link || body.Data["order"] != "1029" {
				t.Errorf("APNs payload: %+v, %v", body, err)
			}
			w.WriteHeader(400)
			w.Write([]byte(`{"reason":"BadDeviceToken"}`))
		}))
		defer server.Close()
		provider := apnsPush{client: server.Client(), key: key, keyID: "key", team: "team", topic: "test.app", endpoint: server.URL}
		if got := provider.Send(t.Context(), "abcdef", message); got.Outcome != InvalidToken || got.Status != 400 || got.Reason != "BadDeviceToken" {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("FCM", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Message struct {
					Data    map[string]string `json:"data"`
					Android struct {
						Priority     string         `json:"priority"`
						CollapseKey  string         `json:"collapse_key"`
						Notification map[string]any `json:"notification"`
					} `json:"android"`
				} `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			m := body.Message
			if m.Data["category"] != "order.shipped" || m.Data["order"] != "1029" || m.Data["link"] != message.Link ||
				m.Android.Priority != "HIGH" || m.Android.CollapseKey != "order-1029" || m.Android.Notification["body"] != message.Body {
				t.Errorf("FCM payload: %+v", m)
			}
			w.WriteHeader(503)
		}))
		defer server.Close()
		provider := fcmPush{client: server.Client(), endpoint: server.URL, tokens: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "x"})}
		if got := provider.Send(t.Context(), "device", message); got.Outcome != Retry || got.Status != 503 {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestPick(t *testing.T) {
	values := map[string]string{"zh-CN": "中文", "en-US": "English", "ms-MY": "Melayu"}
	for locale, want := range map[string]string{"ms-MY": "Melayu", "zh-TW": "中文", "ms": "Melayu", "fr-FR": "English", "": "English"} {
		if got := pick(values, locale); got != want {
			t.Errorf("pick(%q) = %q, want %q", locale, got, want)
		}
	}
	if got := pick(map[string]string{"zh-CN": "a", "ms-MY": "b"}, "fr"); got != "b" {
		t.Errorf("first tag in order: %q", got)
	}
}

func TestContentValidation(t *testing.T) {
	text := map[string]string{"en-US": "Hi"}
	long := strings.Repeat("x", 101)
	for _, c := range []struct {
		name    string
		content Content
		ok      bool
	}{
		{"text", Content{Title: text, Body: text}, true},
		{"loc key", Content{LocKey: "order_shipped", LocArgs: []string{"1029"}}, true},
		{"nothing", Content{}, false},
		{"both", Content{Title: text, Body: text, LocKey: "x"}, false},
		{"long title", Content{Title: map[string]string{"en-US": long}, Body: text}, false},
		{"javascript link", Content{Title: text, Body: text, Link: "javascript:alert(1)"}, false},
		{"http image", Content{Title: text, Body: text, Image: "http://example.com/a.png"}, false},
		{"bad data key", Content{Title: text, Body: text, Data: map[string]string{"1x": "y"}}, false},
		{"badge range", Content{Title: text, Body: text, Badge: func() *int { n := 10000; return &n }()}, false},
	} {
		if got := c.content.validate(); got != c.ok {
			t.Errorf("%s: valid = %v, want %v", c.name, got, c.ok)
		}
	}
}
