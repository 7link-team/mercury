package httpserver

import (
	"database/sql"
	"encoding/json"
	"testing"

	"sevenlink.im/internal/platformauth"
	"sevenlink.im/internal/platformauth/platformtest"
	"sevenlink.im/internal/support"
)

// testPlatform makes service accept assertions signed by a test platform, the
// only way an integrating backend opens requester sessions.
func testPlatform(t *testing.T, service *support.Service) *platformtest.Platform {
	t.Helper()
	signer := platformtest.New()
	t.Cleanup(signer.Close)
	verifier, err := platformauth.NewVerifier(signer.URL())
	if err != nil {
		t.Fatal(err)
	}
	service.ConfigurePlatform(verifier)
	return signer
}

// assertion returns a request body for /v1/platform/* with signed claims.
func assertion(signer *platformtest.Platform, claims map[string]any) string {
	raw, _ := json.Marshal(map[string]string{"assertion": signer.Sign(claims)})
	return string(raw)
}

// requesterClaims names a requester of tenant; extra claims are merged in.
func requesterClaims(tenant, subject string, extra map[string]any) map[string]any {
	claims := map[string]any{"act": "requester", "tenant": map[string]any{"id": tenant}, "sub": subject}
	for name, value := range extra {
		claims[name] = value
	}
	return claims
}

// openGuests lets anonymous visitors reach tenant while a platform is configured.
func openGuests(t *testing.T, db *sql.DB, tenant string) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), `UPDATE tenants SET guests_open_at = CURRENT_TIMESTAMP(6) WHERE slug = ?`, tenant); err != nil {
		t.Fatal(err)
	}
}
