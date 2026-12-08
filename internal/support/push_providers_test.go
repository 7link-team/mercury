package support

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestPushProviderRequests(t *testing.T) {
	notice := PushNotification{ConversationID: 9007199254740993, Sequence: 4, ExpiresAt: time.Now().Add(time.Minute)}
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
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ConversationID != "9007199254740993" || body.Sequence != "4" {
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
				body.Message.Data["conversation_id"] != notice.ConversationID.String() || body.Message.Data["sequence"] != "4" {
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

func TestIncomingCallPushRequests(t *testing.T) {
	notice := PushNotification{
		ConversationID: 9007199254740993,
		CallID:         9007199254740993,
		ExpiresAt:      time.Now().UTC().Add(time.Minute).Truncate(time.Second),
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("PushKit", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/3/device/test-device" ||
				r.Header.Get("apns-topic") != "test.app.voip" || r.Header.Get("apns-push-type") != "voip" ||
				r.Header.Get("apns-priority") != "10" || r.Header.Get("apns-collapse-id") != "" ||
				r.Header.Get("apns-expiration") != strconv.FormatInt(notice.ExpiresAt.Unix(), 10) {
				t.Error("invalid PushKit request metadata")
			}
			var body struct {
				APS            map[string]any `json:"aps"`
				Event          string         `json:"event"`
				ConversationID string         `json:"conversation_id"`
				CallID         string         `json:"call_id"`
				ExpiresAt      time.Time      `json:"expires_at"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.APS == nil ||
				body.Event != "incoming_call" || body.ConversationID != notice.ConversationID.String() ||
				body.CallID != notice.CallID.String() || !body.ExpiresAt.Equal(notice.ExpiresAt) {
				t.Errorf("invalid PushKit payload: %+v, %v", body, err)
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()
		provider := apnsPush{client: server.Client(), key: key, keyID: "key", team: "team",
			topic: "test.app", endpoint: server.URL}
		for range 2 {
			if got := provider.Send(t.Context(), "test-device", notice); got != PushAccepted {
				t.Fatalf("PushKit outcome = %v, want accepted", got)
			}
		}
	})
	t.Run("FCM", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Message struct {
					Token        string            `json:"token"`
					Data         map[string]string `json:"data"`
					Android      map[string]string `json:"android"`
					Notification json.RawMessage   `json:"notification"`
				} `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("invalid FCM JSON: %v", err)
			}
			message := body.Message
			expires, expiryErr := time.Parse(time.RFC3339Nano, message.Data["expires_at"])
			ttl, ttlErr := time.ParseDuration(message.Android["ttl"])
			if message.Token != "test-device" || message.Data["event"] != "incoming_call" ||
				message.Data["conversation_id"] != notice.ConversationID.String() || message.Data["call_id"] != notice.CallID.String() ||
				expiryErr != nil || !expires.Equal(notice.ExpiresAt) || ttlErr != nil || ttl <= 0 || ttl > time.Minute ||
				message.Android["priority"] != "HIGH" || message.Notification != nil {
				t.Errorf("invalid FCM call payload: %+v", message)
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()
		provider := fcmPush{client: server.Client(), endpoint: server.URL,
			tokens: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "local-test"})}
		if got := provider.Send(t.Context(), "test-device", notice); got != PushAccepted {
			t.Fatalf("FCM outcome = %v, want accepted", got)
		}
	})
}
