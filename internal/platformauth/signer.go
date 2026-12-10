package platformauth

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
)

// JWK is the public half of an Ed25519 signing key (RFC 8037).
type JWK struct {
	Kty string `json:"kty" enum:"OKP"`
	Crv string `json:"crv" enum:"Ed25519"`
	Kid string `json:"kid"`
	Use string `json:"use" enum:"sig"`
	Alg string `json:"alg" enum:"EdDSA"`
	X   string `json:"x" doc:"The public key, base64url without padding"`
}

// PublicJWK describes an Ed25519 public key for a JWKS document.
func PublicJWK(kid string, key ed25519.PublicKey) JWK {
	return JWK{Kty: "OKP", Crv: "Ed25519", Kid: kid, Use: "sig", Alg: "EdDSA", X: base64.RawURLEncoding.EncodeToString(key)}
}

// Thumbprint is the RFC 7638 thumbprint of an Ed25519 public key, used as its
// key ID: the same key always has the same ID on every replica.
func Thumbprint(key ed25519.PublicKey) string {
	// The members in lexicographic order, without whitespace, as RFC 7638 requires.
	canonical := `{"crv":"Ed25519","kty":"OKP","x":"` + base64.RawURLEncoding.EncodeToString(key) + `"}`
	digest := sha256.Sum256([]byte(canonical))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

// SignEdDSA returns a compact JWT with the given claims, signed with an
// Ed25519 key and naming it in the kid header.
func SignEdDSA(kid string, key ed25519.PrivateKey, claims any) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "EdDSA", "typ": "JWT", "kid": kid})
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signed := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	return signed + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(signed))), nil
}
