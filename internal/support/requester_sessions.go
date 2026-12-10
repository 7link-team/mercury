package support

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/pkg/guid"
)

type requesterPolicy struct {
	key          [32]byte
	requireQueue bool
}

// platformLink lets agents of a merchant tenant contact a platform tenant as
// merchant requesters for the configured shop.
type platformLink struct {
	platform string
	shop     string
	queueID  string
	// name and kind are set for a parent organization: its display name and
	// the type of the contacting organization.
	name string
	kind string
}

// ConfigureRequesterSessions loads tenant credentials before serving requests.
func (s *Service) ConfigureRequesterSessions(source io.Reader) error {
	var credentials map[string]json.RawMessage
	decoder := json.NewDecoder(io.LimitReader(source, 65536))
	if err := decoder.Decode(&credentials); err != nil || credentials == nil {
		return errors.New("invalid requester session configuration")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return errors.New("expected a single requester session configuration object")
	}
	policies := make(map[string]requesterPolicy, len(credentials))
	links := map[string]platformLink{}
	for slug, raw := range credentials {
		var config struct {
			Secret                  string `json:"secret"`
			RequireRoutedRequesters bool   `json:"require_routed_requesters"`
			MerchantTenants         map[string]struct {
				Shop    string `json:"shop"`
				QueueID string `json:"queue_id"`
			} `json:"merchant_tenants"`
		}
		if len(raw) > 0 && raw[0] == '"' {
			if err := json.Unmarshal(raw, &config.Secret); err != nil {
				return errors.New("invalid requester session credential")
			}
		} else {
			entry := json.NewDecoder(bytes.NewReader(raw))
			entry.DisallowUnknownFields()
			if err := entry.Decode(&config); err != nil {
				return errors.New("invalid requester session policy")
			}
		}
		if !slugPattern.MatchString(slug) || len(config.Secret) < 32 || len(config.Secret) > 256 || strings.ContainsAny(config.Secret, " \t\r\n") {
			return errors.New("invalid tenant slug or requester session credential")
		}
		policies[slug] = requesterPolicy{key: sha256.Sum256([]byte(config.Secret)), requireQueue: config.RequireRoutedRequesters}
		for merchant, link := range config.MerchantTenants {
			identity := requesterIdentity{Kind: "merchant", Subject: "staff", Shop: link.Shop, QueueID: link.QueueID}
			if _, duplicate := links[merchant]; duplicate || merchant == slug || !slugPattern.MatchString(merchant) {
				return errors.New("invalid or duplicate merchant tenant link")
			}
			if _, err := identity.subjectKey(); err != nil || (link.QueueID != "" && !keyPattern.MatchString(link.QueueID)) ||
				(config.RequireRoutedRequesters && link.QueueID == "") {
				return errors.New("invalid merchant tenant link")
			}
			links[merchant] = platformLink{platform: slug, shop: link.Shop, queueID: link.QueueID}
		}
	}
	s.requesterPolicies = policies
	s.platformLinks = links
	return nil
}

type requesterIdentity struct {
	Kind    string `json:"kind" enum:"customer,merchant"`
	Subject string `json:"subject" maxLength:"128"`
	Shop    string `json:"shop,omitempty" maxLength:"128"`
	QueueID string `json:"queue_id,omitempty" maxLength:"36"`
	// DisplayName is shown to agents. A later exchange without it keeps the stored name.
	DisplayName string `json:"display_name,omitempty" maxLength:"160"`
	// Attributes are verified facts shown to agents, such as membership level.
	// A later exchange with attributes replaces them; one without keeps them.
	Attributes map[string]string `json:"attributes,omitempty" maxProperties:"12"`
	// KindLabel is the platform's own requester type, such as "resident".
	KindLabel string `json:"-"`
}

type requesterSessionInput struct {
	Slug          string `path:"slug" maxLength:"63"`
	Authorization string `header:"Authorization" maxLength:"263"`
	Body          requesterIdentity
}

func (s *Service) registerRequesterSessions(api huma.API) {
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/v1/tenants/{slug}/requester-sessions",
		OperationID: "openRequesterSession", MaxBodyBytes: 2048, Errors: []int{400, 401, 404},
		Security: []map[string][]string{{"requesterKey": {}}},
	}, func(ctx context.Context, in *requesterSessionInput) (*response[Session], error) {
		return respond(s.openRequesterSession(ctx, in.Slug, in.Authorization, in.Body))
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/v1/tenants/{slug}/requester-sessions/revoke",
		OperationID: "revokeRequesterSessions", MaxBodyBytes: 2048, Errors: []int{400, 401, 404},
		Security: []map[string][]string{{"requesterKey": {}}},
	}, func(ctx context.Context, in *requesterSessionInput) (*response[completedAction], error) {
		err := s.revokeRequesterSessions(ctx, in.Slug, in.Authorization, in.Body)
		return respond(completedAction{Completed: err == nil}, err)
	})
}

func (s *Service) requesterAuthorization(slug, authorization string) (requesterPolicy, bool) {
	policy, configured := s.requesterPolicies[slug]
	scheme, secret, present := strings.Cut(authorization, " ")
	supplied := sha256.Sum256([]byte(secret))
	return policy, configured && present && strings.EqualFold(scheme, "Bearer") &&
		subtle.ConstantTimeCompare(policy.key[:], supplied[:]) == 1
}

func (identity requesterIdentity) subjectKey() ([32]byte, error) {
	if !validText(identity.Subject, 128) || identity.Subject != strings.TrimSpace(identity.Subject) || strings.IndexFunc(identity.Subject, unsafeRune) >= 0 ||
		identity.Kind == "merchant" && (!validText(identity.Shop, 128) || identity.Shop != strings.TrimSpace(identity.Shop) || strings.IndexFunc(identity.Shop, unsafeRune) >= 0) ||
		identity.Kind == "customer" && identity.Shop != "" ||
		(identity.Kind != "customer" && identity.Kind != "merchant") {
		return [32]byte{}, ErrInvalid
	}
	return sha256.Sum256([]byte(identity.Shop + "\x00" + identity.Subject)), nil
}

func (s *Service) openRequesterSession(ctx context.Context, slug, authorization string, identity requesterIdentity) (Session, error) {
	policy, authorized := s.requesterAuthorization(slug, authorization)
	if !authorized {
		return Session{}, ErrUnauthorized
	}
	if (policy.requireQueue && identity.QueueID == "") || (identity.QueueID != "" && !keyPattern.MatchString(identity.QueueID)) {
		return Session{}, ErrInvalid
	}
	if identity.DisplayName != "" && (!validText(identity.DisplayName, 160) || identity.DisplayName != strings.TrimSpace(identity.DisplayName) ||
		strings.IndexFunc(identity.DisplayName, unsafeRune) >= 0) {
		return Session{}, ErrInvalid
	}
	if _, err := identity.subjectKey(); err != nil {
		return Session{}, err
	}
	if !validAttributes(identity.Attributes) {
		return Session{}, ErrInvalid
	}
	return s.issueRequesterSession(ctx, slug, identity)
}

// issueRequesterSession creates a session for an identity that the caller has
// already authorized for the tenant.
func (s *Service) issueRequesterSession(ctx context.Context, slug string, identity requesterIdentity) (Session, error) {
	subjectKey, err := identity.subjectKey()
	if err != nil {
		return Session{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	var tenantID guid.ID
	if err := tx.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ?", slug).Scan(&tenantID); err != nil {
		return Session{}, lookupError(err)
	}
	if err := refuseBlocked(ctx, tx, tenantID); err != nil {
		return Session{}, err
	}
	queue, err := resolveQueueID(ctx, tx, tenantID, identity.QueueID)
	if err != nil {
		return Session{}, err
	}
	if !queue.Zero() {
		if err := queueExists(ctx, tx, tenantID, queue); err != nil {
			return Session{}, err
		}
	}
	candidate, err := s.nextBusinessID()
	if err != nil {
		return Session{}, err
	}

	if _, err := tx.ExecContext(ctx, "INSERT INTO actors (tenant_id, id, role) VALUES (?, ?, 'guest')", tenantID, candidate); err != nil {
		return Session{}, err
	}
	var attributes any
	if identity.Attributes != nil {
		encoded, err := json.Marshal(identity.Attributes)
		if err != nil {
			return Session{}, err
		}
		attributes = string(encoded)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO requester_identities (tenant_id, kind, subject_key, actor_id, shop, display_name, attributes, kind_label)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), CAST(? AS JSON), NULLIF(?, '')) AS fresh
		ON DUPLICATE KEY UPDATE shop = fresh.shop, display_name = COALESCE(fresh.display_name, requester_identities.display_name),
		attributes = COALESCE(fresh.attributes, requester_identities.attributes),
		kind_label = COALESCE(fresh.kind_label, requester_identities.kind_label)`,
		tenantID, identity.Kind, subjectKey[:], candidate, identity.Shop, identity.DisplayName, attributes, identity.KindLabel); err != nil {
		return Session{}, err
	}
	var actorID guid.ID
	if err := tx.QueryRowContext(ctx, `SELECT actor_id FROM requester_identities
		WHERE tenant_id = ? AND kind = ? AND subject_key = ? FOR UPDATE`, tenantID, identity.Kind, subjectKey[:]).Scan(&actorID); err != nil {
		return Session{}, err
	}
	if actorID != candidate {
		if _, err := tx.ExecContext(ctx, "DELETE FROM actors WHERE tenant_id = ? AND id = ?", tenantID, candidate); err != nil {
			return Session{}, err
		}
	}
	token, tokenHash := newToken()
	session := Session{Token: token, ActorID: actorID, ExpiresAt: time.Now().UTC().Truncate(time.Second).Add(time.Hour)}
	if _, err := tx.ExecContext(ctx, `INSERT INTO chat_sessions (token_hash, tenant_id, actor_id, expires_at, requester_queue_id)
		VALUES (?, ?, ?, ?, NULLIF(?, 0))`, tokenHash[:], tenantID, actorID, session.ExpiresAt, queue); err != nil {
		return Session{}, err
	}
	if err := tx.Commit(); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *Service) revokeRequesterSessions(ctx context.Context, slug, authorization string, identity requesterIdentity) error {
	if _, authorized := s.requesterAuthorization(slug, authorization); !authorized {
		return ErrUnauthorized
	}
	if identity.QueueID != "" {
		return ErrInvalid
	}
	return s.revokeRequester(ctx, slug, identity)
}

// revokeRequester ends the sessions and connections of an authorized identity.
func (s *Service) revokeRequester(ctx context.Context, slug string, identity requesterIdentity) error {
	key, err := identity.subjectKey()
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var tenantID guid.ID
	var actorID guid.ID
	if err := tx.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ?", slug).Scan(&tenantID); err != nil {
		return lookupError(err)
	}
	// Issuance also locks this identity before writing a session.
	err = tx.QueryRowContext(ctx, `SELECT actor_id FROM requester_identities
		WHERE tenant_id = ? AND kind = ? AND subject_key = ? FOR UPDATE`, tenantID, identity.Kind, key[:]).Scan(&actorID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM chat_sessions WHERE tenant_id = ? AND actor_id = ?", tenantID, actorID); err != nil {
		return err
	}
	if err := s.disconnect(ctx, tx, tenantID, actorID, nil); err != nil {
		return err
	}
	return tx.Commit()
}
