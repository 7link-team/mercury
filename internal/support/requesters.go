package support

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"sevenlink.im/internal/notify"
	"sevenlink.im/pkg/guid"
)

// platformLink is the parent organization that agents of a child tenant
// contact as merchant requesters.
type platformLink struct {
	platform string
	shop     string
	// name is the parent's display name; kind is the child's organization type.
	name string
	kind string
}

// requesterIdentity is a customer or merchant person vouched for by the
// platform; kind, shop and subject identify them within the tenant.
type requesterIdentity struct {
	Kind    string // customer or merchant
	Subject string
	Shop    string
	// QueueID binds the session to one queue of the tenant.
	QueueID string
	// DisplayName is shown to agents. A later exchange without it keeps the stored name.
	DisplayName string
	// Attributes are verified facts shown to agents, such as membership level.
	// A later exchange with attributes replaces them; one without keeps them.
	Attributes map[string]string
	// KindLabel is the platform's own requester type, such as "resident".
	KindLabel string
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
	if err := s.notifier.RemoveActor(ctx, tx, tenantID, actorID, notify.Origin{Source: "platform"}); err != nil {
		return err
	}
	if err := s.disconnect(ctx, tx, tenantID, actorID, nil); err != nil {
		return err
	}
	return tx.Commit()
}
