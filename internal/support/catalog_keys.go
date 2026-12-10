package support

// IM's own signing key: IM signs a short-lived JWT for every call to the
// platform's product catalog, and the platform verifies it with the public
// keys at GET /v1/platform/jwks.json. See docs/product-catalog.md.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"

	"sevenlink.im/internal/platformauth"
	"sevenlink.im/internal/settings"
)

const (
	// catalogIssuer is the iss claim of IM's catalog tokens.
	catalogIssuer = "7link-im"
	// catalogTokenLifetime is exp − iat of a catalog token.
	catalogTokenLifetime = 60 * time.Second
	// signingKeyName binds a sealed private key to its key ID.
	signingKeyName = "platform_signing_key:"
	// jwksTTL is how long a replica reuses the published key list.
	jwksTTL = time.Minute
)

// JWKS is the document of IM's public signing keys.
type JWKS struct {
	Keys []platformauth.JWK `json:"keys"`
}

type signingKey struct {
	kid     string
	private ed25519.PrivateKey
}

// signingKeys loads IM's signing key, creating it on first need. Replicas
// race on the unique active slot; a loser reads the winner's key.
type signingKeys struct {
	db      *sql.DB
	secrets *settings.Store

	mu      sync.Mutex
	key     *signingKey
	jwks    JWKS
	jwksAt  time.Time
	hasJWKS bool
}

func (k *signingKeys) signer(ctx context.Context) (*signingKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.key != nil {
		return k.key, nil
	}
	key, err := k.load(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		key, err = k.create(ctx)
	}
	if err != nil {
		return nil, err
	}
	k.key = key
	return key, nil
}

func (k *signingKeys) load(ctx context.Context) (*signingKey, error) {
	var kid string
	var public, sealed []byte
	if err := k.db.QueryRowContext(ctx, `SELECT kid, public_key, private_key FROM platform_signing_keys WHERE active = 1`).
		Scan(&kid, &public, &sealed); err != nil {
		return nil, err
	}
	encoded, err := k.secrets.OpenSecret(signingKeyName+kid, sealed)
	if err != nil {
		return nil, fmt.Errorf("open signing key %s: %w", kid, err)
	}
	seed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("signing key %s is malformed", kid)
	}
	private := ed25519.NewKeyFromSeed(seed)
	if derived := private.Public().(ed25519.PublicKey); !bytes.Equal(derived, public) || platformauth.Thumbprint(derived) != kid {
		return nil, fmt.Errorf("signing key %s does not match its public key", kid)
	}
	return &signingKey{kid: kid, private: private}, nil
}

func (k *signingKeys) create(ctx context.Context) (*signingKey, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	kid := platformauth.Thumbprint(public)
	sealed, err := k.secrets.SealSecret(signingKeyName+kid, base64.StdEncoding.EncodeToString(private.Seed()))
	if err != nil {
		return nil, err
	}
	_, err = k.db.ExecContext(ctx, `INSERT INTO platform_signing_keys (kid, public_key, private_key, active, created_by)
		VALUES (?, ?, ?, 1, 0)`, kid, []byte(public), string(sealed))
	if isDuplicateKey(err) {
		// Another replica created the key first; use that one.
		return k.load(ctx)
	}
	if err != nil {
		return nil, err
	}
	return &signingKey{kid: kid, private: private}, nil
}

// publicKeys returns every stored public key, creating the signing key first
// if none exists, so the platform can fetch the key before IM's first call.
func (k *signingKeys) publicKeys(ctx context.Context) (JWKS, error) {
	if _, err := k.signer(ctx); err != nil {
		return JWKS{}, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.hasJWKS && time.Since(k.jwksAt) < jwksTTL {
		return k.jwks, nil
	}
	rows, err := k.db.QueryContext(ctx, `SELECT kid, public_key FROM platform_signing_keys ORDER BY created_at, kid`)
	if err != nil {
		return JWKS{}, err
	}
	defer rows.Close()
	document := JWKS{Keys: []platformauth.JWK{}}
	for rows.Next() {
		var kid string
		var public []byte
		if err := rows.Scan(&kid, &public); err != nil {
			return JWKS{}, err
		}
		if len(public) == ed25519.PublicKeySize {
			document.Keys = append(document.Keys, platformauth.PublicJWK(kid, public))
		}
	}
	if err := rows.Err(); err != nil {
		return JWKS{}, err
	}
	k.jwks, k.jwksAt, k.hasJWKS = document, time.Now(), true
	return document, nil
}

// catalogClaims are the claims of a catalog token.
type catalogClaims struct {
	Issuer   string `json:"iss"`
	Audience string `json:"aud"`
	IssuedAt int64  `json:"iat"`
	Expires  int64  `json:"exp"`
	ID       string `json:"jti"`
	Tenant   string `json:"tenant"`
	Subject  string `json:"sub"`
	Role     string `json:"role"`
}

// token signs a catalog token for one call made on behalf of caller.
func (k *signingKeys) token(ctx context.Context, audience, tenant string, caller actor) (string, error) {
	key, err := k.signer(ctx)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	role := "requester"
	if caller.role == "agent" {
		role = "agent"
	}
	now := time.Now()
	return platformauth.SignEdDSA(key.kid, key.private, catalogClaims{
		Issuer: catalogIssuer, Audience: audience, IssuedAt: now.Unix(), Expires: now.Add(catalogTokenLifetime).Unix(),
		ID: base64.RawURLEncoding.EncodeToString(nonce), Tenant: tenant, Subject: caller.id.String(), Role: role,
	})
}
