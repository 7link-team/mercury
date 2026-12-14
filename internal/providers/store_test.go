package providers

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/settings"
)

func sealer(t *testing.T) *settings.Store {
	t.Helper()
	key := make([]byte, 32)
	rand.Read(key)
	store, err := settings.NewStore(nil, base64.StdEncoding.EncodeToString(key), nil)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestParseLock(t *testing.T) {
	locked, err := ParseLock(" push, sms ,email")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{notify.KindPushApp, notify.KindSMS, notify.KindSMSRoutes, notify.KindEmail} {
		if !locked[kind] {
			t.Errorf("%s not locked", kind)
		}
	}
	if locked[notify.KindWhatsApp] {
		t.Error("whatsapp locked")
	}
	if locked, err := ParseLock(""); err != nil || len(locked) != 0 {
		t.Errorf("empty lock: %v %v", locked, err)
	}
	if _, err := ParseLock("push,s3"); err == nil {
		t.Error("unknown kind accepted")
	}
}

func TestSealingRoundTrip(t *testing.T) {
	s := New(nil, sealer(t), nil, nil, nil)
	key := notify.ItemKey{Kind: notify.KindPushApp, Name: "shop"}
	plain := json.RawMessage(`{"apns":{"key":"-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\n","key_id":"K","team_id":"T","topic":"a.b"},
		"fcm":{"credentials":"{\"type\":\"service_account\"}","project_id":"p-1"}}`)
	sealed, err := s.seal(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sealed), "BEGIN PRIVATE KEY") || strings.Contains(string(sealed), "service_account") ||
		!strings.Contains(string(sealed), `"key_id":"K"`) {
		t.Fatalf("sealed document shows secrets or lost fields: %s", sealed)
	}
	opened, err := s.open(key, sealed)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	_ = json.Unmarshal(plain, &want)
	_ = json.Unmarshal(opened, &got)
	if wantJSON, gotJSON := must(json.Marshal(want)), must(json.Marshal(got)); string(wantJSON) != string(gotJSON) {
		t.Fatalf("round trip:\n%s\n%s", gotJSON, wantJSON)
	}
	// The additional data binds each secret to its kind, name and field.
	if _, err := s.open(notify.ItemKey{Kind: notify.KindPushApp, Name: "other"}, sealed); err == nil {
		t.Error("a sealed field opened under another item name")
	}
	if _, err := New(nil, sealer(t), nil, nil, nil).open(key, sealed); err == nil {
		t.Error("a sealed field opened with another key")
	}
}

func TestRedactionAndAudit(t *testing.T) {
	raw := json.RawMessage(`{"url":"https://mail.example.com","token":"secret-token-value","from":"a@example.com","callback_key":""}`)
	redacted := string(redact(notify.KindEmail, raw))
	if strings.Contains(redacted, "secret-token-value") || !strings.Contains(redacted, `"token":{"set":true}`) ||
		!strings.Contains(redacted, `"callback_key":{"set":false}`) || !strings.Contains(redacted, `"url":"https://mail.example.com"`) {
		t.Fatalf("redacted: %s", redacted)
	}
	audited := string(audit(notify.KindEmail, raw))
	if strings.Contains(audited, "secret-token-value") || !strings.Contains(audited, `"token":"***"`) || !strings.Contains(audited, `"callback_key":""`) {
		t.Fatalf("audited: %s", audited)
	}
	// Sealed values are secrets too.
	sealed := json.RawMessage(`{"apns":{"key":{"sealed":"AAAA"},"key_id":"K"}}`)
	if got := string(audit(notify.KindPushApp, sealed)); !strings.Contains(got, `"key":"***"`) || strings.Contains(got, "AAAA") {
		t.Fatalf("audited sealed: %s", got)
	}
	if got := string(redact(notify.KindPushApp, sealed)); !strings.Contains(got, `"key":{"set":true}`) || strings.Contains(got, "fcm") {
		t.Fatalf("redacted sealed: %s", got)
	}
}

func TestKeepSecrets(t *testing.T) {
	previous := map[string]any{"access_key_secret": "old-secret", "password": "old-password", "sign_name": "Old"}
	document := map[string]any{"type": "aliyun", "sign_name": "New", "password": "", "access_key_secret": map[string]any{"set": true}}
	keepSecrets(notify.KindSMS, document, previous)
	if document["access_key_secret"] != "old-secret" || document["sign_name"] != "New" {
		t.Errorf("kept: %v", document)
	}
	if _, found := document["password"]; found {
		t.Errorf("an empty secret must clear the field: %v", document)
	}
	document = map[string]any{"type": "aliyun", "access_key_secret": "new-secret"}
	keepSecrets(notify.KindSMS, document, previous)
	if document["access_key_secret"] != "new-secret" || document["password"] != "old-password" {
		t.Errorf("replaced: %v", document)
	}
	// Nested secrets follow their object; a removed object takes its secret with it.
	nested := map[string]any{"fcm": map[string]any{"project_id": "p"}}
	keepSecrets(notify.KindPushApp, nested, map[string]any{"apns": map[string]any{"key": "k"}, "fcm": map[string]any{"credentials": "c"}})
	if nested["fcm"].(map[string]any)["credentials"] != "c" || nested["apns"] != nil {
		t.Errorf("nested: %v", nested)
	}
	keepSecrets(notify.KindEmail, map[string]any{}, nil)
}

func TestCallbackKeyGeneration(t *testing.T) {
	// A new SMS provider gets a 32-byte base64url key.
	document := map[string]any{"type": "onewaysms"}
	if err := completeSecrets(notify.KindSMS, document, nil); err != nil {
		t.Fatal(err)
	}
	first, _ := document["callback_key"].(string)
	if raw, err := base64.RawURLEncoding.DecodeString(first); err != nil || len(raw) != 32 {
		t.Fatalf("generated key %q: %v", first, err)
	}
	// A save without the field, or with {"set": true}, keeps it.
	for _, kept := range []map[string]any{{"type": "onewaysms"}, {"type": "onewaysms", "callback_key": map[string]any{"set": true}}} {
		if err := completeSecrets(notify.KindSMS, kept, document); err != nil || kept["callback_key"] != first {
			t.Errorf("kept %v: %v", kept, err)
		}
	}
	// Rotate replaces it; an empty string makes a new one too.
	for _, changed := range []map[string]any{{"callback_key": map[string]any{"rotate": true}}, {"callback_key": ""}} {
		if err := completeSecrets(notify.KindSMS, changed, document); err != nil || changed["callback_key"] == first ||
			len(changed["callback_key"].(string)) != 43 {
			t.Errorf("rotated %v: %v", changed, err)
		}
	}
	// A given key is used as it is; the email gateway keeps the environment's.
	given := map[string]any{"callback_key": strings.Repeat("g", 40)}
	if completeSecrets(notify.KindSMS, given, document); given["callback_key"] != strings.Repeat("g", 40) {
		t.Errorf("given: %v", given)
	}
	email := map[string]any{"url": "https://mail.example.com"}
	if completeSecrets(notify.KindEmail, email, map[string]any{"callback_key": strings.Repeat("e", 32)}); email["callback_key"] != strings.Repeat("e", 32) {
		t.Errorf("email: %v", email)
	}
	// Other kinds never get one.
	routes := map[string]any{"routes": map[string]any{"*": "a"}}
	if completeSecrets(notify.KindSMSRoutes, routes, nil); routes["callback_key"] != nil {
		t.Errorf("routes: %v", routes)
	}
}

func TestReportPath(t *testing.T) {
	sms := json.RawMessage(`{"type":"aliyun","callback_key":"abc_DEF-123"}`)
	if got := reportPath(notify.ItemKey{Kind: notify.KindSMS, Name: "aliyun-cn"}, sms); got != "/v1/notification-callbacks/sms/aliyun-cn/abc_DEF-123" {
		t.Errorf("sms: %s", got)
	}
	if got := reportPath(notify.ItemKey{Kind: notify.KindEmail, Name: "default"}, json.RawMessage(`{"callback_key":"a/b"}`)); got != "/v1/notification-callbacks/email/a%2Fb" {
		t.Errorf("email: %s", got)
	}
	for _, item := range []struct {
		kind string
		raw  string
	}{{notify.KindSMS, `{"type":"aliyun"}`}, {notify.KindSMSRoutes, `{"callback_key":"x"}`}, {notify.KindWhatsApp, `{"verify_token":"x"}`}} {
		if got := reportPath(notify.ItemKey{Kind: item.kind, Name: "default"}, json.RawMessage(item.raw)); got != "" {
			t.Errorf("%s: %s", item.kind, got)
		}
	}
	audited := string(audit(notify.KindSMS, json.RawMessage(`{"type":"aliyun","callback_key":"abc_DEF-123"}`)))
	if strings.Contains(audited, "abc_DEF") || !strings.Contains(audited, `"callback_key":"***"`) {
		t.Errorf("audit: %s", audited)
	}
}

func TestWritable(t *testing.T) {
	locked, _ := ParseLock("sms")
	s := New(nil, sealer(t), nil, nil, locked)
	by := settings.Editor{ID: 1, Login: "ops"}
	if err := s.Put(t.Context(), notify.KindSMSRoutes, "default", json.RawMessage(`{}`), false, "0", "Route", by); !errors.Is(err, ErrLocked) {
		t.Errorf("locked put: %v", err)
	}
	if err := s.Reset(t.Context(), notify.KindSMS, "a", "0", "Reset", by); !errors.Is(err, ErrLocked) {
		t.Errorf("locked reset: %v", err)
	}
	if err := s.Put(t.Context(), "storage", "default", json.RawMessage(`{}`), false, "0", "S3", by); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("unknown kind: %v", err)
	}
	if err := s.Put(t.Context(), notify.KindEmail, "default", json.RawMessage(`{}`), false, "0", " ", by); !errors.Is(err, settings.ErrReason) {
		t.Errorf("blank reason: %v", err)
	}
	unkeyed, _ := settings.NewStore(nil, "", nil)
	if err := New(nil, unkeyed, nil, nil, nil).Put(t.Context(), notify.KindEmail, "default", json.RawMessage(`{}`), false, "0", "Mail", by); !errors.Is(err, settings.ErrNoKey) {
		t.Errorf("without IM_SETTINGS_KEY: %v", err)
	}
	if hint("+60123456789") != "…6789" || hint("ana@example.com") != "@example.com" || hint("+6012") != "" {
		t.Error("hint")
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
