// Package platformtest signs platform assertions for tests, the way an
// integrating platform backend does, and serves the matching JWKS.
package platformtest

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"
)

// Platform holds Ed25519 signing keys and serves their public halves.
type Platform struct {
	mu     sync.Mutex
	keys   map[string]ed25519.PrivateKey
	active string
	Server *httptest.Server
}

// New starts a JWKS server with one key.
func New() *Platform {
	p := &Platform{keys: map[string]ed25519.PrivateKey{}}
	p.Rotate("k1")
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		keys := []map[string]string{}
		for kid, key := range p.keys {
			keys = append(keys, map[string]string{"kty": "OKP", "crv": "Ed25519", "kid": kid, "use": "sig",
				"x": base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	return p
}

// URL is the JWKS address.
func (p *Platform) URL() string { return p.Server.URL + "/.well-known/jwks.json" }

// Rotate adds a key and signs with it from now on; older keys stay published.
func (p *Platform) Rotate(kid string) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keys[kid], p.active = key, kid
}

// Close stops the JWKS server.
func (p *Platform) Close() { p.Server.Close() }

// Sign returns an assertion with aud, iat, exp and a fresh jti added to claims.
func (p *Platform) Sign(claims map[string]any) string {
	full := map[string]any{"aud": "7link-im", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "jti": randomID()}
	for name, value := range claims {
		full[name] = value
	}
	p.mu.Lock()
	kid, key := p.active, p.keys[p.active]
	p.mu.Unlock()
	return SignWith(kid, key, full)
}

// SignWith signs exactly the given claims.
func SignWith(kid string, key ed25519.PrivateKey, claims map[string]any) string {
	header, _ := json.Marshal(map[string]string{"alg": "EdDSA", "typ": "JWT", "kid": kid})
	payload, _ := json.Marshal(claims)
	signed := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	return signed + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(signed)))
}

func randomID() string {
	raw := make([]byte, 12)
	_, _ = rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}
