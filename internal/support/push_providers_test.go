package support

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestPushProviderRequests(t *testing.T) {
	notice := PushNotification{ConversationID: "room", Sequence: 4, ExpiresAt: time.Now().Add(time.Minute)}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("APNs", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/3/device/abcdef" || !strings.HasPrefix(r.Header.Get("Authorization"), "bearer ") ||
				r.Header.Get("apns-topic") != "test.app" || r.Header.Get("apns-push-type") != "alert" {
				t.Error("invalid APNs request")
			}
			var body struct {
				ConversationID string `json:"conversation_id"`
				Sequence       string `json:"sequence"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ConversationID != "room" || body.Sequence != "4" {
				t.Errorf("unexpected notification: %+v, %v", body, err)
			}
			w.WriteHeader(410)
		}))
		defer server.Close()
		provider := apnsPush{client: server.Client(), key: key, keyID: "key", team: "team", topic: "test.app", endpoint: server.URL}
		if got := provider.Send(t.Context(), "abcdef", notice); got != PushInvalidToken {
			t.Errorf("got %v, want invalid token", got)
		}
	})
	t.Run("FCM", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer local-test" {
				t.Error("invalid FCM authentication")
			}
			var body struct {
				Message struct {
					Token string            `json:"token"`
					Data  map[string]string `json:"data"`
				} `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Message.Token != "device" ||
				body.Message.Data["conversation_id"] != "room" || body.Message.Data["sequence"] != "4" {
				t.Errorf("unexpected FCM request: %+v, %v", body, err)
			}
			w.WriteHeader(429)
		}))
		defer server.Close()
		provider := fcmPush{client: server.Client(), endpoint: server.URL,
			tokens: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "local-test"})}
		if got := provider.Send(t.Context(), "device", notice); got != PushRetry {
			t.Errorf("got %v, want retry", got)
		}
	})
}
