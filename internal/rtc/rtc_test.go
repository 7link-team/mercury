package rtc

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const sampleApp = "0123456789abcdef0123456789abcdef"
const sampleCert = "fedcba9876543210fedcba9876543210"

func TestAgoraCredentialsAndRegistration(t *testing.T) {
	json := `{"agora":[{"version":"old","app_id":"` + sampleApp + `","certificate":"` + sampleCert + `"},{"version":"new","app_id":"` + sampleCert + `","certificate":"` + sampleApp + `"}],"tenants":{"demo":{"provider":"agora","version":"new"}}}`
	registry, err := DecodeConfig(strings.NewReader(json))
	if err != nil {
		t.Fatal(err)
	}
	ref, enabled := registry.Select("demo")
	if !enabled || ref.Version != "new" {
		t.Fatal("new registration not selected")
	}
	if _, enabled := registry.Select("disabled"); enabled {
		t.Fatal("tenant without configuration is enabled")
	}
	old := Ref{Provider: "agora", Version: "old"}
	expiry := time.Now().Add(time.Minute)
	result, err := registry.Issue(context.Background(), old, "room", "caller", expiry)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.Token, "007") || result.AppID != sampleApp || result.ExpiresAt != expiry || result.Room != "room" || result.Participant != "caller" {
		t.Fatalf("invalid credential metadata: %+v", result)
	}
	if _, err := registry.Issue(context.Background(), Ref{Provider: "missing"}, "room", "caller", expiry); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unknown provider error: %v", err)
	}
	if _, err := registry.Issue(context.Background(), old, "room", "caller", time.Now()); err == nil {
		t.Fatal("expired credential accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := registry.Issue(ctx, old, "room", "caller", expiry); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error: %v", err)
	}

	for _, invalid := range []string{"{", json + "{}", strings.Replace(json, `"new","app_id"`, `"old","app_id"`, 1),
		strings.Replace(json, sampleApp, "not-a-key", 1), strings.Replace(json, `"version":"new"}}`, `"version":"missing"}}`, 1)} {
		if _, err := DecodeConfig(strings.NewReader(invalid)); err == nil {
			t.Fatal("invalid registration accepted")
		}
	}
	if _, err := NewRegistry(map[Ref]Adapter{{}: nil}, nil); err == nil {
		t.Fatal("invalid provider accepted")
	}
}
