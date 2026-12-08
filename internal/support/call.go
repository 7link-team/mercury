package support

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"sevenlink.im/internal/rtc"
	"sevenlink.im/pkg/guid"
)

type Call struct {
	ID             guid.ID   `json:"id"`
	ConversationID guid.ID   `json:"conversation_id"`
	CallerID       guid.ID   `json:"caller_id"`
	CalleeID       guid.ID   `json:"callee_id"`
	State          string    `json:"state"`
	Deadline       time.Time `json:"deadline"`
	Provider       rtc.Ref   `json:"provider"`
	legacyCallKey  sql.NullString
	callerSession  sql.NullString
	calleeSession  sql.NullString
}

const callColumns = `id, legacy_call_key, conversation_id, caller_id, callee_id, state, deadline, provider, provider_version, caller_session_hash, callee_session_hash`

func scanCall(row scanner) (Call, error) {
	var call Call
	err := row.Scan(&call.ID, &call.legacyCallKey, &call.ConversationID, &call.CallerID, &call.CalleeID, &call.State, &call.Deadline,
		&call.Provider.Provider, &call.Provider.Version, &call.callerSession, &call.calleeSession)
	return call, lookupError(err)
}

func (c Call) at(now time.Time) Call {
	if !now.Before(c.Deadline) && (c.State == "ringing" || c.State == "accepted") {
		c.State = "expired"
	}
	return c
}

func (c Call) transition(actorID guid.ID, action string) (string, error) {
	if (action == "accept" || action == "decline") && actorID != c.CalleeID {
		return "", ErrForbidden
	}
	switch {
	case action == "accept" && (c.State == "ringing" || c.State == "accepted"):
		return "accepted", nil
	case action == "decline" && (c.State == "ringing" || c.State == "declined"):
		return "declined", nil
	case action == "end" && (c.State == "ringing" || c.State == "accepted" || c.State == "ended"):
		return "ended", nil
	default:
		return "", ErrConflict
	}
}

func (s *Service) startCall(ctx context.Context, caller actor, conversationID guid.ID, key string) (Call, error) {
	if !keyPattern.MatchString(key) {
		return Call{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer tx.Rollback()
	room, err := lockConversation(ctx, tx, caller, conversationID)
	if err != nil {
		return Call{}, err
	}
	if !room.readableBy(caller) {
		return Call{}, ErrNotFound
	}
	if room.AgentID.Zero() || room.ClosedAt != nil {
		return Call{}, ErrConflict
	}
	old, err := scanCall(tx.QueryRowContext(ctx, `SELECT `+callColumns+` FROM calls
		WHERE tenant_id = ? AND conversation_id = ? AND caller_id = ? AND request_key = ?`,
		caller.tenantID, room.ID, caller.id, key))
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err == nil {
		return old.at(now), nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Call{}, err
	}
	ref, enabled, err := s.callProvider(ctx, tx, caller.tenantID)
	if err != nil {
		return Call{}, err
	}
	if !enabled {
		return Call{}, rtc.ErrUnavailable
	}
	_, err = tx.ExecContext(ctx, `UPDATE calls SET state = 'expired'
		WHERE tenant_id = ? AND active_conversation = ? AND deadline <= ?`, caller.tenantID, room.ID, now)
	if err != nil {
		return Call{}, err
	}
	var existing int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM calls WHERE tenant_id = ? AND active_conversation = ? FOR UPDATE`,
		caller.tenantID, room.ID).Scan(&existing)
	if err == nil {
		return Call{}, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Call{}, err
	}
	peer := room.AgentID
	if caller.id == peer {
		peer = room.RequesterID
	}
	callID, err := s.nextBusinessID()
	if err != nil {
		return Call{}, err
	}
	call := Call{ID: callID, ConversationID: room.ID, CallerID: caller.id, CalleeID: peer,
		State: "ringing", Deadline: now.Add(45 * time.Second), Provider: ref}
	_, err = tx.ExecContext(ctx, `INSERT INTO calls
		(tenant_id, id, conversation_id, caller_id, callee_id, request_key, provider, provider_version, state, deadline, caller_session_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, caller.tenantID, call.ID, call.ConversationID, caller.id,
		call.CalleeID, key, ref.Provider, ref.Version, call.State, call.Deadline, caller.tokenHash[:])
	if err != nil {
		return Call{}, err
	}
	if err := s.notifyCall(ctx, tx, caller.tenantID, call); err != nil {
		return Call{}, err
	}
	if err := s.queueCallPush(ctx, tx, caller.tenantID, call); err != nil {
		return Call{}, err
	}
	return call, tx.Commit()
}

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Service) callProvider(ctx context.Context, source rowQuerier, tenantID guid.ID) (rtc.Ref, bool, error) {
	if s.rtc == nil {
		return rtc.Ref{}, false, nil
	}
	var slug string
	if err := source.QueryRowContext(ctx, "SELECT slug FROM tenants WHERE id = ?", tenantID).Scan(&slug); err != nil {
		return rtc.Ref{}, false, lookupError(err)
	}
	ref, enabled := s.rtc.Select(slug)
	return ref, enabled, nil
}

func (s *Service) latestCall(ctx context.Context, caller actor, conversationID guid.ID) (Call, error) {
	room, err := scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ?`, caller.tenantID, conversationID))
	if err != nil {
		return Call{}, err
	}
	if !room.readableBy(caller) {
		return Call{}, ErrNotFound
	}
	call, err := scanCall(s.db.QueryRowContext(ctx, `SELECT `+callColumns+` FROM calls
		WHERE tenant_id = ? AND conversation_id = ? AND (caller_id = ? OR callee_id = ?)
		ORDER BY created_at DESC, id DESC LIMIT 1`, caller.tenantID, room.ID, caller.id, caller.id))
	return call.at(time.Now()), err
}

// Lock in conversation then call order, also used by creation.
func lockParticipantCall(ctx context.Context, tx *sql.Tx, caller actor, conversationID guid.ID, callID guid.ID) (Call, error) {
	room, err := lockConversation(ctx, tx, caller, conversationID)
	if err != nil {
		return Call{}, err
	}
	if !room.readableBy(caller) {
		return Call{}, ErrNotFound
	}
	return scanCall(tx.QueryRowContext(ctx, `SELECT `+callColumns+` FROM calls
		WHERE tenant_id = ? AND conversation_id = ? AND id = ? AND (caller_id = ? OR callee_id = ?) FOR UPDATE`,
		caller.tenantID, conversationID, callID, caller.id, caller.id))
}

func (s *Service) changeCall(ctx context.Context, caller actor, conversationID guid.ID, callID guid.ID, action string) (Call, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer tx.Rollback()
	call, err := lockParticipantCall(ctx, tx, caller, conversationID, callID)
	if err != nil {
		return Call{}, err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	call = call.at(now)
	next, err := call.transition(caller.id, action)
	if err != nil {
		return Call{}, err
	}
	if next == call.State {
		if action == "accept" && call.calleeSession.String != string(caller.tokenHash[:]) {
			return Call{}, ErrConflict
		}
		return call, nil
	}
	call.State = next
	if next == "accepted" {
		call.Deadline = now.Add(2 * time.Hour)
		call.calleeSession = sql.NullString{String: string(caller.tokenHash[:]), Valid: true}
	}
	_, err = tx.ExecContext(ctx, `UPDATE calls SET state = ?, deadline = ?, callee_session_hash = ? WHERE tenant_id = ? AND id = ?`,
		call.State, call.Deadline, call.calleeSession, caller.tenantID, call.ID)
	if err != nil {
		return Call{}, err
	}
	if err := s.notifyCall(ctx, tx, caller.tenantID, call); err != nil {
		return Call{}, err
	}
	return call, tx.Commit()
}

func (s *Service) joinCall(ctx context.Context, caller actor, conversationID guid.ID, callID guid.ID) (rtc.Credentials, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return rtc.Credentials{}, err
	}
	defer tx.Rollback()
	call, err := lockParticipantCall(ctx, tx, caller, conversationID, callID)
	if err != nil {
		return rtc.Credentials{}, err
	}
	now := time.Now().UTC()
	if call.at(now).State != "accepted" {
		return rtc.Credentials{}, ErrConflict
	}
	session := call.callerSession
	if caller.id == call.CalleeID {
		session = call.calleeSession
	}
	if !session.Valid || session.String != string(caller.tokenHash[:]) {
		return rtc.Credentials{}, ErrForbidden
	}
	if s.rtc == nil {
		return rtc.Credentials{}, rtc.ErrUnavailable
	}
	expiry := now.Add(2 * time.Minute).Truncate(time.Second)
	if call.Deadline.Before(expiry) {
		expiry = call.Deadline
	}
	if caller.expiresAt.Before(expiry) {
		expiry = caller.expiresAt
	}
	if !now.Before(expiry) {
		return rtc.Credentials{}, ErrUnauthorized
	}
	roomKey := call.ID.String()
	if call.legacyCallKey.Valid {
		roomKey = call.legacyCallKey.String
	}
	participant := caller.id.String()
	if call.legacyCallKey.Valid {
		err := tx.QueryRowContext(ctx, `SELECT legacy_id FROM actor_legacy_keys WHERE tenant_id = ? AND new_id = ?`,
			caller.tenantID, caller.id).Scan(&participant)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return rtc.Credentials{}, err
		}
	}
	return s.rtc.Issue(ctx, call.Provider, roomKey, participant, expiry)
}

func (s *Service) notifyCall(ctx context.Context, tx *sql.Tx, tenantID guid.ID, call Call) error {
	return s.notify(ctx, tx, actorChannel(tenantID, call.CallerID), actorChannel(tenantID, call.CalleeID))
}
