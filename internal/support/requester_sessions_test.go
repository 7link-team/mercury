package support

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestConfigureRequesterSessions(t *testing.T) {
	const secret = "local-test-secret-at-least-32-characters"
	service := New(nil)
	valid := `{"platform":{"secret":"` + secret + `","require_routed_requesters":true},"shop":"` + secret + `"}`
	if err := service.ConfigureRequesterSessions(strings.NewReader(valid)); err != nil {
		t.Fatal(err)
	}
	wantKey := sha256.Sum256([]byte(secret))
	if got := service.requesterPolicies["platform"]; got.key != wantKey || !got.requireQueue {
		t.Fatal("routed tenant policy was not applied")
	}
	if got := service.requesterPolicies["shop"]; got.key != wantKey || got.requireQueue {
		t.Fatal("legacy tenant policy was not applied")
	}
	for _, test := range []struct{ name, document string }{
		{"null root", "null"},
		{"incomplete JSON", "{"},
		{"multiple documents", "{} {}"},
		{"invalid tenant slug", `{"Invalid":"` + secret + `"}`},
		{"short secret", `{"platform":"too-short"}`},
		{"unknown policy field", `{"platform":{"secret":"` + secret + `","require_routed_requester":true}}`},
		{"wrong policy type", `{"platform":true}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := service.ConfigureRequesterSessions(strings.NewReader(test.document)); err == nil {
				t.Fatal("expected an invalid configuration error")
			}
			if !service.requesterPolicies["platform"].requireQueue {
				t.Fatal("invalid configuration replaced the existing policy")
			}
		})
	}
}
