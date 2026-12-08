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
	"unicode"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/pkg/guid"
)

type requesterPolicy struct {
	key          [32]byte
	requireQueue bool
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
	for slug, raw := range credentials {
		var config struct {
			Secret                  string `json:"secret"`
			RequireRoutedRequesters bool   `json:"require_routed_requesters"`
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
	}
	s.requesterPolicies = policies
	return nil
}

type requesterIdentity struct {
	Kind    string `json:"kind" enum:"customer,merchant"`
	Subject string `json:"subject" maxLength:"128"`
	Shop    string `json:"shop,omitempty" maxLength:"128"`
	QueueID string `json:"queue_id,omitempty" maxLength:"36"`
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
	if !validText(identity.Subject, 128) || identity.Subject != strings.TrimSpace(identity.Subject) || strings.IndexFunc(identity.Subject, unicode.IsControl) >= 0 ||
		identity.Kind == "merchant" && (!validText(identity.Shop, 128) || identity.Shop != strings.TrimSpace(identity.Shop) || strings.IndexFunc(identity.Shop, unicode.IsControl) >= 0) ||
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
	if _, err := tx.ExecContext(ctx, `INSERT INTO requester_identities (tenant_id, kind, subject_key, actor_id)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE actor_id = actor_id`, tenantID, identity.Kind, subjectKey[:], candidate); err != nil {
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
	return tx.Commit()
}
