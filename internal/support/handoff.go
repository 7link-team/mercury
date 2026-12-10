package support

// Session hand-off codes: a page opened for a signed-in person receives a
// one-time code in its fragment instead of a session token. A code works once,
// for one minute, and yields a fresh session for the same person. A link that
// leaks through history, a screenshot or a shared screen is useless after
// that, and a link carrying someone else's session expires before it can be
// sent around to plant that session in a victim's browser.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// HandoffLifetime bounds how long a hand-off code can be redeemed.
const HandoffLifetime = time.Minute

// Handoff is a one-time code for opening a page as the session's owner.
type Handoff struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Service) registerHandoffs(api huma.API) {
	secured(api, "POST", "/v1/session/handoffs", "createSessionHandoff", func(ctx context.Context, caller actor, _ *struct{}) (Handoff, error) {
		return s.createHandoff(ctx, s.db, caller.tokenHash)
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/v1/session/handoffs/redeem", OperationID: "redeemSessionHandoff",
		MaxBodyBytes: 1024, Errors: []int{400, 401, 429, 503},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Code string `json:"code" minLength:"43" maxLength:"43"`
		}
	}) (*response[Session], error) {
		return respond(s.redeemHandoff(ctx, in.Body.Code))
	})
}

type execQuery interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// createHandoff issues a code for the session whose token hashes to session.
func (s *Service) createHandoff(ctx context.Context, q execQuery, session [32]byte) (Handoff, error) {
	code, digest := newToken()
	handoff := Handoff{Code: code, ExpiresAt: time.Now().UTC().Truncate(time.Second).Add(HandoffLifetime)}
	if _, err := q.ExecContext(ctx, `INSERT INTO session_handoffs (code_hash, session_hash, expires_at) VALUES (?, ?, ?)`,
		digest[:], session[:], handoff.ExpiresAt); err != nil {
		return Handoff{}, err
	}
	return handoff, nil
}

// redeemHandoff consumes a code and opens a new session for the same person,
// ending when the original session expires or signs out (see logout).
func (s *Service) redeemHandoff(ctx context.Context, code string) (Session, error) {
	digest := sha256.Sum256([]byte(code))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	var source [32]byte
	var sourceBytes []byte
	err = tx.QueryRowContext(ctx, `SELECT session_hash FROM session_handoffs
		WHERE code_hash = ? AND expires_at > UTC_TIMESTAMP(6) FOR UPDATE`, digest[:]).Scan(&sourceBytes)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrUnauthorized
	}
	if err != nil {
		return Session{}, err
	}
	copy(source[:], sourceBytes)
	if _, err := tx.ExecContext(ctx, `DELETE FROM session_handoffs WHERE code_hash = ?`, digest[:]); err != nil {
		return Session{}, err
	}
	var session Session
	var tenant int64
	var queue sql.NullInt64
	// The shared lock makes a concurrent sign-out of the source wait for this
	// session, or this redeem for the sign-out, so neither outlives the other.
	err = tx.QueryRowContext(ctx, `SELECT tenant_id, actor_id, expires_at, requester_queue_id FROM chat_sessions
		WHERE token_hash = ? AND expires_at > CURRENT_TIMESTAMP FOR SHARE`, source[:]).Scan(&tenant, &session.ActorID, &session.ExpiresAt, &queue)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrUnauthorized
	}
	if err != nil {
		return Session{}, err
	}
	token, hash := newToken()
	session.Token = token
	if _, err := tx.ExecContext(ctx, `INSERT INTO chat_sessions (token_hash, tenant_id, actor_id, expires_at, requester_queue_id, parent_hash)
		VALUES (?, ?, ?, ?, ?, ?)`, hash[:], tenant, session.ActorID, session.ExpiresAt, queue, source[:]); err != nil {
		return Session{}, err
	}
	// Expired codes carry nothing worth keeping.
	if _, err := tx.ExecContext(ctx, `DELETE FROM session_handoffs WHERE expires_at < UTC_TIMESTAMP(6) LIMIT 100`); err != nil {
		return Session{}, err
	}
	if err := tx.Commit(); err != nil {
		return Session{}, err
	}
	return session, nil
}
