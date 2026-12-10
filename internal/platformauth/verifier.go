// Package platformauth verifies assertions that an integrating platform signs
// with its private key. IM holds only the public keys, fetched from the
// platform's JWKS URL, so nothing stored on the IM side can sign.
// See docs/zero-config.md.
package platformauth

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Audience is the aud value every assertion must carry.
const Audience = "7link-im"

const (
	// MaxLifetime bounds exp − iat.
	MaxLifetime = 5 * time.Minute
	// MaxSize bounds an encoded assertion.
	MaxSize = 16 << 10
	// Skew is the clock difference tolerated on iat and exp. A used ID must be
	// remembered until Expires plus Skew, or it could be replayed in that gap.
	Skew      = 30 * time.Second
	keysTTL   = 10 * time.Minute
	refetchAt = 30 * time.Second
	// maxStale bounds how long a cached key is used while the JWKS URL cannot
	// be reached, so a key the platform withdrew stops working.
	maxStale     = time.Hour
	fetchTimeout = 5 * time.Second
)

var (
	// ErrInvalid is returned for any assertion that must not be trusted.
	ErrInvalid = errors.New("invalid platform assertion")
	// ErrUnavailable is returned when no key could be loaded.
	ErrUnavailable = errors.New("platform keys are unavailable")
)

// Assertion is a verified token: its claims and its single-use ID.
type Assertion struct {
	Claims  json.RawMessage
	ID      string
	Expires time.Time
}

// Verifier checks assertions against the keys published at a JWKS URL.
type Verifier struct {
	url    string
	client *http.Client
	now    func() time.Time

	mu        sync.Mutex
	keys      map[string]crypto.PublicKey
	fetchedAt time.Time
	triedAt   time.Time
	// failed is set while the last fetch could not load the keys.
	failed bool
	// fetching is closed when the fetch in progress ends.
	fetching chan struct{}
}

// NewVerifier accepts an HTTPS URL, or HTTP for a loopback host.
func NewVerifier(rawURL string) (*Verifier, error) {
	address, err := url.Parse(rawURL)
	if err != nil || address.Host == "" || address.User != nil || address.Fragment != "" {
		return nil, errors.New("IM_PLATFORM_JWKS_URL must be an absolute URL")
	}
	host := address.Hostname()
	loopback := host == "localhost"
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		loopback = true
	}
	if address.Scheme != "https" && !(address.Scheme == "http" && loopback) {
		return nil, errors.New("IM_PLATFORM_JWKS_URL must use HTTPS")
	}
	return &Verifier{url: address.String(), client: &http.Client{Timeout: 5 * time.Second}, now: time.Now}, nil
}

// Verify checks the signature, audience, lifetime and ID of an assertion.
// The caller records the ID to refuse replays.
func (v *Verifier) Verify(ctx context.Context, token string) (Assertion, error) {
	if len(token) > MaxSize {
		return Assertion{}, ErrInvalid
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Assertion{}, ErrInvalid
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodePart(parts[0], &header); err != nil || header.Kid == "" {
		return Assertion{}, ErrInvalid
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Assertion{}, ErrInvalid
	}
	key, err := v.key(ctx, header.Kid)
	if err != nil {
		return Assertion{}, err
	}
	if !verifySignature(header.Alg, key, []byte(parts[0]+"."+parts[1]), signature) {
		return Assertion{}, ErrInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Assertion{}, ErrInvalid
	}
	var claims struct {
		Aud json.RawMessage `json:"aud"`
		Iat *int64          `json:"iat"`
		Exp *int64          `json:"exp"`
		Jti string          `json:"jti"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Iat == nil || claims.Exp == nil {
		return Assertion{}, ErrInvalid
	}
	issued, expires := time.Unix(*claims.Iat, 0), time.Unix(*claims.Exp, 0)
	now := v.now()
	if !audience(claims.Aud) || len(claims.Jti) < 8 || len(claims.Jti) > 128 ||
		expires.Before(issued) || expires.Sub(issued) > MaxLifetime ||
		issued.After(now.Add(Skew)) || !expires.After(now.Add(-Skew)) {
		return Assertion{}, ErrInvalid
	}
	return Assertion{Claims: payload, ID: claims.Jti, Expires: expires}, nil
}

func audience(raw json.RawMessage) bool {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one == Audience
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for _, value := range many {
			if value == Audience {
				return true
			}
		}
	}
	return false
}

func decodePart(part string, out any) error {
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func verifySignature(alg string, key crypto.PublicKey, signed, signature []byte) bool {
	digest := sha256.Sum256(signed)
	switch k := key.(type) {
	case *rsa.PublicKey:
		return alg == "RS256" && rsa.VerifyPKCS1v15(k, crypto.SHA256, digest[:], signature) == nil
	case *ecdsa.PublicKey:
		if alg != "ES256" || len(signature) != 64 {
			return false
		}
		r, s := new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])
		return ecdsa.Verify(k, digest[:], r, s)
	case ed25519.PublicKey:
		return (alg == "EdDSA" || alg == "Ed25519") && ed25519.Verify(k, signed, signature)
	}
	return false
}

// Warm loads the keys once, so the first sign-in after start does not wait.
func (v *Verifier) Warm(ctx context.Context) error {
	_, err := v.key(ctx, "")
	if errors.Is(err, ErrInvalid) {
		return nil
	}
	return err
}

// key returns the public key for a key ID, fetching the JWKS when the cache
// is stale or the ID is new (at most once per 30 seconds). The fetch runs
// outside the lock and outside the request's context, so a caller that hangs
// up cannot fail the fetch for everyone else; concurrent callers wait for it.
func (v *Verifier) key(ctx context.Context, kid string) (crypto.PublicKey, error) {
	for {
		v.mu.Lock()
		now := v.now()
		key, known := v.keys[kid]
		if known && now.Sub(v.fetchedAt) <= keysTTL {
			v.mu.Unlock()
			return key, nil
		}
		if wait := v.fetching; wait != nil {
			v.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, fmt.Errorf("%w: %v", ErrUnavailable, ctx.Err())
			}
		}
		if now.Sub(v.triedAt) < refetchAt {
			defer v.mu.Unlock()
			switch {
			case known && now.Sub(v.fetchedAt) <= maxStale:
				return key, nil // keep serving the cached key while the platform is unreachable
			case v.keys == nil || v.failed:
				// The key may well exist; the platform cannot be asked, so
				// this is an outage, not a bad assertion.
				return nil, ErrUnavailable
			}
			return nil, ErrInvalid
		}
		v.triedAt = now
		done := make(chan struct{})
		v.fetching = done
		v.mu.Unlock()

		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
		keys, err := v.fetch(fetchCtx)
		cancel()

		v.mu.Lock()
		v.fetching = nil
		close(done)
		v.failed = err != nil
		if err == nil {
			v.keys, v.fetchedAt = keys, v.now()
		} else if v.keys == nil {
			v.mu.Unlock()
			return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		v.mu.Unlock()
	}
}

func (v *Verifier) fetch(ctx context.Context) (map[string]crypto.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := v.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JWKS returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return ParseJWKS(body)
}

// ParseJWKS reads RSA, P-256 and Ed25519 signing keys; other keys are skipped.
func ParseJWKS(body []byte) (map[string]crypto.PublicKey, error) {
	var document struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Crv string `json:"crv"`
			N   string `json:"n"`
			E   string `json:"e"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"keys"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("decode JWKS: %w", err)
	}
	keys := make(map[string]crypto.PublicKey)
	for _, jwk := range document.Keys {
		if jwk.Kid == "" || (jwk.Use != "" && jwk.Use != "sig") {
			continue
		}
		field := func(value string) []byte {
			raw, err := base64.RawURLEncoding.DecodeString(value)
			if err != nil {
				return nil
			}
			return raw
		}
		switch {
		case jwk.Kty == "RSA":
			n, e := field(jwk.N), field(jwk.E)
			if len(n) < 256 || len(e) == 0 || len(e) > 4 {
				continue // at least 2048-bit keys
			}
			keys[jwk.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		case jwk.Kty == "EC" && jwk.Crv == "P-256":
			x, y := field(jwk.X), field(jwk.Y)
			if len(x) != 32 || len(y) != 32 {
				continue
			}
			key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
			if err != nil {
				continue
			}
			keys[jwk.Kid] = key
		case jwk.Kty == "OKP" && jwk.Crv == "Ed25519":
			if x := field(jwk.X); len(x) == ed25519.PublicKeySize {
				keys[jwk.Kid] = ed25519.PublicKey(x)
			}
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("JWKS has no usable signing key")
	}
	return keys, nil
}
