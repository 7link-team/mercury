package platformauth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sevenlink.im/internal/platformauth/platformtest"
)

func TestVerifierWithRotation(t *testing.T) {
	platform := platformtest.New()
	defer platform.Close()
	verifier, err := NewVerifier(platform.URL())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	assertion, err := verifier.Verify(ctx, platform.Sign(map[string]any{"act": "requester"}))
	if err != nil || len(assertion.ID) < 8 || !strings.Contains(string(assertion.Claims), `"act":"requester"`) {
		t.Fatalf("valid assertion refused: %v %+v", err, assertion)
	}
	// A new key is picked up once the refetch interval has passed.
	platform.Rotate("k2")
	token := platform.Sign(nil)
	if _, err := verifier.Verify(ctx, token); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown key accepted before refetch: %v", err)
	}
	verifier.now = func() time.Time { return time.Now().Add(time.Minute) }
	if _, err := verifier.Verify(ctx, token); err != nil {
		t.Fatalf("rotated key refused: %v", err)
	}
	verifier.now = time.Now
	for name, claims := range map[string]map[string]any{
		"wrong audience": {"aud": "someone-else"},
		"expired":        {"iat": time.Now().Add(-10 * time.Minute).Unix(), "exp": time.Now().Add(-5 * time.Minute).Unix()},
		"too long":       {"exp": time.Now().Add(time.Hour).Unix()},
		"future":         {"iat": time.Now().Add(time.Hour).Unix(), "exp": time.Now().Add(time.Hour + time.Minute).Unix()},
		"short jti":      {"jti": "x"},
		"no iat":         {"iat": nil},
	} {
		if _, err := verifier.Verify(ctx, platform.Sign(claims)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	tampered := platform.Sign(nil)
	parts := strings.Split(tampered, ".")
	parts[1] = base64.RawURLEncoding.EncodeToString([]byte(`{"aud":"7link-im","iat":1,"exp":2,"jti":"abcdefgh"}`))
	for _, bad := range []string{strings.Join(parts, "."), "a.b", strings.Repeat("x", MaxSize+1)} {
		if _, err := verifier.Verify(ctx, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("malformed token accepted: %v", err)
		}
	}
}

func TestVerifierAlgorithms(t *testing.T) {
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	_, edKey, _ := ed25519.GenerateKey(rand.Reader)
	b64 := base64.RawURLEncoding.EncodeToString
	pad := func(n *big.Int) []byte { raw := make([]byte, 32); return n.FillBytes(raw) }
	jwks, _ := json.Marshal(map[string]any{"keys": []map[string]string{
		{"kty": "RSA", "kid": "rsa", "n": b64(rsaKey.N.Bytes()), "e": b64(big.NewInt(int64(rsaKey.E)).Bytes())},
		{"kty": "EC", "crv": "P-256", "kid": "ec", "x": b64(pad(ecKey.X)), "y": b64(pad(ecKey.Y))},
		{"kty": "OKP", "crv": "Ed25519", "kid": "ed", "x": b64(edKey.Public().(ed25519.PublicKey))},
		{"kty": "RSA", "kid": "enc", "use": "enc", "n": b64(rsaKey.N.Bytes()), "e": "AQAB"},
	}})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(jwks) }))
	defer server.Close()
	verifier, err := NewVerifier(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(alg, kid string, sign func([]byte) []byte) string {
		header, _ := json.Marshal(map[string]string{"alg": alg, "kid": kid})
		payload, _ := json.Marshal(map[string]any{"aud": []string{"other", Audience}, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "jti": "abcdefgh12"})
		signed := b64(header) + "." + b64(payload)
		return signed + "." + b64(sign([]byte(signed)))
	}
	tokens := map[string]string{
		"RS256": sign("RS256", "rsa", func(data []byte) []byte {
			digest := sha256.Sum256(data)
			out, _ := rsa.SignPKCS1v15(rand.Reader, rsaKey, crypto.SHA256, digest[:])
			return out
		}),
		"ES256": sign("ES256", "ec", func(data []byte) []byte {
			digest := sha256.Sum256(data)
			r, s, _ := ecdsa.Sign(rand.Reader, ecKey, digest[:])
			return append(pad(r), pad(s)...)
		}),
		"EdDSA": sign("EdDSA", "ed", func(data []byte) []byte { return ed25519.Sign(edKey, data) }),
	}
	for alg, token := range tokens {
		if _, err := verifier.Verify(context.Background(), token); err != nil {
			t.Errorf("%s refused: %v", alg, err)
		}
	}
	// An algorithm that does not match the key type is refused.
	mixed := sign("RS256", "ed", func(data []byte) []byte { return ed25519.Sign(edKey, data) })
	if _, err := verifier.Verify(context.Background(), mixed); !errors.Is(err, ErrInvalid) {
		t.Fatalf("mismatched algorithm accepted: %v", err)
	}
}

func TestVerifierURLAndOutage(t *testing.T) {
	for _, bad := range []string{"http://example.com/jwks", "ftp://127.0.0.1/x", "not a url", "https://user@example.com/"} {
		if _, err := NewVerifier(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	verifier, err := NewVerifier("http://127.0.0.1:1/jwks")
	if err != nil {
		t.Fatal(err)
	}
	platform := platformtest.New()
	defer platform.Close()
	if _, err := verifier.Verify(context.Background(), platform.Sign(nil)); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable JWKS: %v", err)
	}
	if _, err := ParseJWKS([]byte(`{"keys":[{"kty":"RSA","kid":"small","n":"AQAB","e":"AQAB"}]}`)); err == nil {
		t.Fatal("weak RSA key accepted")
	}
}

func TestVerifierFetchIgnoresCallerCancel(t *testing.T) {
	platform := platformtest.New()
	defer platform.Close()
	verifier, err := NewVerifier(platform.URL())
	if err != nil {
		t.Fatal(err)
	}
	// A caller that has already hung up must not fail the fetch for the next
	// caller within the 30-second refetch interval.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = verifier.Verify(canceled, platform.Sign(nil))
	if _, err := verifier.Verify(context.Background(), platform.Sign(nil)); err != nil {
		t.Fatalf("assertion refused after a canceled first request: %v", err)
	}
}

func TestVerifierStopsServingStaleKeys(t *testing.T) {
	platform := platformtest.New()
	verifier, err := NewVerifier(platform.URL())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := verifier.Warm(ctx); err != nil {
		t.Fatal(err)
	}
	token := platform.Sign(nil)
	platform.Close()
	verifier.fetchedAt, verifier.triedAt = time.Now().Add(-20*time.Minute), time.Time{}
	if _, err := verifier.Verify(ctx, token); err != nil {
		t.Fatalf("cached key refused while the platform is briefly unreachable: %v", err)
	}
	verifier.fetchedAt, verifier.triedAt = time.Now().Add(-2*time.Hour), time.Time{}
	// Past the hour the key is no longer used, and the outage is reported as
	// such rather than as a bad assertion.
	if _, err := verifier.Verify(ctx, token); !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrInvalid) {
		t.Fatalf("cached key an hour after the platform became unreachable: %v", err)
	}
	// A key the cache never saw cannot be checked during the outage either.
	platform.Rotate("k-outage")
	verifier.triedAt = time.Time{}
	if _, err := verifier.Verify(ctx, platform.Sign(nil)); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unknown key during an outage: %v", err)
	}
}
