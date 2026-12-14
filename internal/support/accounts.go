package support

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"time"

	mysql "github.com/go-sql-driver/mysql"

	"sevenlink.im/internal/notify"
	"sevenlink.im/pkg/guid"
)

var loginPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._@-]{2,63}$`)

func staffLogin(login string) string { return strings.ToLower(strings.TrimSpace(login)) }

func passwordKey(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, 600000, 32)
}

func validateStaff(login, password string) bool {
	return loginPattern.MatchString(login) && len(password) >= 12 && len(password) <= 256
}

func newToken() (string, [32]byte) {
	token := base64.RawURLEncoding.EncodeToString(randBytes(32))
	return token, sha256.Sum256([]byte(token))
}

func randBytes(size int) []byte {
	result := make([]byte, size)
	rand.Read(result)
	return result
}

// mysqlErrorNumber returns the server error number, or 0 for other errors.
func mysqlErrorNumber(err error) uint16 {
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) {
		return mysqlError.Number
	}
	return 0
}

// isDuplicateKey reports ER_DUP_ENTRY (1062).
func isDuplicateKey(err error) bool { return mysqlErrorNumber(err) == 1062 }

// isQueryTimeout reports ER_QUERY_TIMEOUT (3024) from a MAX_EXECUTION_TIME hint.
func isQueryTimeout(err error) bool { return mysqlErrorNumber(err) == 3024 }

func dbConflict(err error) error {
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
		return ErrConflict
	}
	return err
}

func (s *Service) BootstrapAdmin(ctx context.Context, slug, name, login, password string) error {
	login, name = staffLogin(login), strings.TrimSpace(name)
	if !slugPattern.MatchString(slug) || !validText(name, 160) || !validateStaff(login, password) {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id, err := s.nextBusinessID()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO tenants (id, slug, display_name)
		VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE slug = slug`, id, slug, name)
	if err != nil {
		return err
	}
	var tenant guid.ID
	if err := tx.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ? FOR UPDATE", slug).Scan(&tenant); err != nil {
		return err
	}
	var adminCount int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM actors WHERE tenant_id = ? AND is_admin", tenant).Scan(&adminCount); err != nil {
		return err
	}
	if adminCount != 0 {
		return ErrConflict
	}
	if err := s.insertStaff(ctx, tx, tenant, login, password, true); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) insertStaff(ctx context.Context, tx *sql.Tx, tenant guid.ID, login, password string, admin bool) error {
	salt := randBytes(16)
	hash, err := passwordKey(password, salt)
	if err != nil {
		return err
	}
	id, err := s.nextBusinessID()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO actors (tenant_id, id, role, is_admin)
		VALUES (?, ?, 'agent', ?)`, tenant, id, admin); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO staff_accounts (tenant_id, login_name, actor_id, salt, password_hash)
		VALUES (?, ?, ?, ?, ?)`, tenant, login, id, salt, hash)
	return dbConflict(err)
}

// Sign-in attempts each minute. One address gets 10 tries at one login, so a
// stranger guessing from one place cannot lock the real person out from
// theirs; all addresses together get 100, which still keeps guessing from many
// addresses slow.
const (
	loginAttemptsPerAddress = 10
	loginAttemptsPerAccount = 100
)

// loginSourceKey carries the caller's limit bucket (IPv6 by /64) to loginStaff.
type loginSourceKey struct{}

// RetryAfter is a limit reached for a number of seconds; it is ErrTooManyRequests.
type RetryAfter int

func (r RetryAfter) Error() string        { return ErrTooManyRequests.Error() }
func (r RetryAfter) Is(target error) bool { return target == ErrTooManyRequests }

func (s *Service) loginStaff(ctx context.Context, slug, login, password string) (Session, error) {
	login = staffLogin(login)
	if !slugPattern.MatchString(slug) || !validateStaff(login, password) {
		return Session{}, ErrUnauthorized
	}
	// Attempts per login from this address, then per login from all addresses.
	// Counted before hashing, so guessing costs no password work.
	account := slug + "/" + login
	source, _ := ctx.Value(loginSourceKey{}).(string)
	for _, limit := range []struct {
		scope, key string
		attempts   int
	}{{"login-account-address", account + "|" + source, loginAttemptsPerAddress}, {"login-account", account, loginAttemptsPerAccount}} {
		if wait, err := s.countRequest(ctx, limit.scope, limit.key, limit.attempts); err != nil {
			return Session{}, err
		} else if wait > 0 {
			return Session{}, RetryAfter(wait)
		}
	}
	var tenant guid.ID
	var id guid.ID
	var salt, stored []byte
	err := s.db.QueryRowContext(ctx, `SELECT t.id, a.id, u.salt, u.password_hash
		FROM tenants AS t JOIN staff_accounts AS u ON u.tenant_id = t.id
		JOIN actors AS a ON a.tenant_id = u.tenant_id AND a.id = u.actor_id
		WHERE t.slug = ? AND u.login_name = ? AND a.enabled`, slug, login).Scan(&tenant, &id, &salt, &stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Session{}, err
	}
	if errors.Is(err, sql.ErrNoRows) {
		salt = make([]byte, 16)
	}
	hash, hashErr := passwordKey(password, salt)
	if hashErr != nil {
		return Session{}, hashErr
	}
	if subtle.ConstantTimeCompare(hash, stored) != 1 {
		return Session{}, ErrUnauthorized
	}
	if blocked, err := tenantBlocked(ctx, s.db, tenant); err != nil || blocked {
		if err == nil {
			err = ErrUnauthorized
		}
		return Session{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	var enabled bool
	if err := tx.QueryRowContext(ctx, "SELECT enabled FROM actors WHERE tenant_id = ? AND id = ? FOR UPDATE", tenant, id).Scan(&enabled); err != nil {
		return Session{}, err
	}
	if !enabled {
		return Session{}, ErrUnauthorized
	}
	token, digest := newToken()
	session := Session{Token: token, ActorID: id, ExpiresAt: time.Now().UTC().Truncate(time.Second).Add(8 * time.Hour)}
	if _, err := tx.ExecContext(ctx, `INSERT INTO chat_sessions (token_hash, tenant_id, actor_id, expires_at)
		VALUES (?, ?, ?, ?)`, digest[:], tenant, id, session.ExpiresAt); err != nil {
		return Session{}, err
	}
	if err := tx.Commit(); err != nil {
		return Session{}, err
	}
	return session, nil
}

type Invitation struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Service) inviteStaff(ctx context.Context, caller actor, login string) (Invitation, error) {
	if !caller.admin {
		return Invitation{}, ErrForbidden
	}
	login = staffLogin(login)
	if !loginPattern.MatchString(login) {
		return Invitation{}, ErrInvalid
	}
	token, hash := newToken()
	invite := Invitation{Token: token, ExpiresAt: time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)}
	_, err := s.db.ExecContext(ctx, `INSERT INTO staff_invitations (token_hash, tenant_id, login_name, expires_at)
		VALUES (?, ?, ?, ?)`, hash[:], caller.tenantID, login, invite.ExpiresAt)
	if err != nil {
		return Invitation{}, err
	}
	return invite, nil
}

func (s *Service) acceptInvite(ctx context.Context, token, password string) error {
	if len(token) != 43 || len(password) < 12 || len(password) > 256 {
		return ErrInvalid
	}
	hash := sha256.Sum256([]byte(token))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var tenant guid.ID
	var login string
	err = tx.QueryRowContext(ctx, `SELECT tenant_id, login_name FROM staff_invitations
		WHERE token_hash = ? AND accepted_at IS NULL AND expires_at > CURRENT_TIMESTAMP FOR UPDATE`, hash[:]).Scan(&tenant, &login)
	if err != nil {
		return lookupError(err)
	}
	if err := s.insertStaff(ctx, tx, tenant, login, password, false); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE staff_invitations SET accepted_at = CURRENT_TIMESTAMP WHERE token_hash = ?", hash[:]); err != nil {
		return err
	}
	return tx.Commit()
}

type StaffMember struct {
	ID    guid.ID `json:"id"`
	Login string  `json:"login"`
	// Name is the display name, or the login when none is set.
	Name     string `json:"name"`
	Position string `json:"position,omitempty"`
	Admin    bool   `json:"admin"`
	Enabled  bool   `json:"enabled"`
}

// StaffQuery pages the staff list by login. Query matches logins and display
// names that contain it; Enabled leaves out disabled accounts, for pickers.
type StaffQuery struct {
	After   string `query:"after" maxLength:"64"`
	Query   string `query:"q" maxLength:"100"`
	Enabled bool   `query:"enabled"`
}

// staffSearch returns the condition on staff_accounts AS sa for logins and
// display names that contain query, ignoring case; none for an empty query.
// Pages walk the staff_accounts primary key in login order and stop as soon as
// a page is full.
func staffSearch(query string) (string, []any, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", nil, nil
	}
	if !singleLine(query, 100) {
		return "", nil, ErrInvalid
	}
	pattern := likePattern(query)
	return ` AND (CONVERT(sa.login_name USING utf8mb4) COLLATE utf8mb4_0900_ai_ci LIKE ? ESCAPE '!' OR sa.display_name LIKE ? ESCAPE '!')`,
		[]any{pattern, pattern}, nil
}

// staffMembers lists up to 100 staff accounts after a login, walking the
// staff_accounts primary key (tenant_id, login_name).
func (s *Service) staffMembers(ctx context.Context, caller actor, in StaffQuery) ([]StaffMember, error) {
	if !caller.admin {
		return nil, ErrForbidden
	}
	where, search, err := staffSearch(in.Query)
	if err != nil {
		return nil, err
	}
	args := append([]any{caller.tenantID, in.After}, search...)
	if in.Enabled {
		where += ` AND a.enabled`
	}
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, sa.login_name, COALESCE(sa.display_name, sa.login_name), COALESCE(a.position, ''), a.is_admin, a.enabled
		FROM staff_accounts AS sa STRAIGHT_JOIN actors AS a ON a.tenant_id = sa.tenant_id AND a.id = sa.actor_id
		WHERE sa.tenant_id = ? AND sa.login_name > ?`+where+` ORDER BY sa.login_name LIMIT 100`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := make([]StaffMember, 0)
	for rows.Next() {
		var member StaffMember
		if err := rows.Scan(&member.ID, &member.Login, &member.Name, &member.Position, &member.Admin, &member.Enabled); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (s *Service) disableStaff(ctx context.Context, caller actor, id guid.ID) error {
	if !caller.admin {
		return ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var admin bool
	err = tx.QueryRowContext(ctx, `SELECT is_admin FROM actors
		WHERE tenant_id = ? AND id = ? AND role = 'agent' FOR UPDATE`, caller.tenantID, id).Scan(&admin)
	if err != nil {
		return lookupError(err)
	}
	if admin {
		return ErrForbidden
	}
	if err := s.deactivateAgent(ctx, tx, caller, id); err != nil {
		return err
	}
	return tx.Commit()
}

// deactivateAgent disables an agent, ends its sessions, calls and queue
// memberships, and puts its open conversations back in the queue. The caller
// commits; caller.id is recorded as the actor (0 for the platform).
func (s *Service) deactivateAgent(ctx context.Context, tx *sql.Tx, caller actor, id guid.ID) error {
	if _, err := tx.ExecContext(ctx, `UPDATE actors SET enabled = FALSE, disabled_at = CURRENT_TIMESTAMP(6), disabled_by = ?
		WHERE tenant_id = ? AND id = ?`, caller.id, caller.tenantID, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM chat_sessions WHERE tenant_id = ? AND actor_id = ?`, caller.tenantID, id); err != nil {
		return err
	}
	if err := s.notifier.RemoveActor(ctx, tx, caller.tenantID, id, notify.Origin{Source: "console", By: caller.id}); err != nil {
		return err
	}
	if err := s.disconnect(ctx, tx, caller.tenantID, id, nil); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE calls SET state = 'ended', deadline = CURRENT_TIMESTAMP(6)
		WHERE tenant_id = ? AND (caller_id = ? OR callee_id = ?) AND state IN ('ringing','accepted')`, caller.tenantID, id, id); err != nil {
		return err
	}
	if s.realtimeEnabled {
		if _, err := tx.ExecContext(ctx, `INSERT INTO realtime_outbox (channel_name)
			SELECT DISTINCT CONCAT('user:', tenant_id, ':', requester_id)
			FROM conversations WHERE tenant_id = ? AND agent_id = ?`, caller.tenantID, id); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, "UPDATE conversations SET agent_id = NULL WHERE tenant_id = ? AND agent_id = ? AND closed_at IS NULL", caller.tenantID, id)
	if err != nil {
		return err
	}
	if err := releaseTicketAssignments(ctx, tx, caller, id, 0); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM support_queue_members WHERE tenant_id = ? AND agent_id = ?", caller.tenantID, id); err != nil {
		return err
	}
	requeued, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if requeued > 0 {
		if err := s.notify(ctx, tx, queueChannel(caller.tenantID)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) logout(ctx context.Context, caller actor) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Sessions redeemed from this session's hand-off codes, and from theirs,
	// end with it: a leaked token must not outlive its owner's sign-out.
	ended := [][]byte{caller.tokenHash[:]}
	for next := 0; next < len(ended); next++ {
		hash := ended[next]
		if err := s.notifier.RemoveSession(ctx, tx, hash, s.userOrigin(ctx, caller, "user")); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM chat_sessions WHERE token_hash = ?", hash); err != nil {
			return err
		}
		if err := s.disconnect(ctx, tx, caller.tenantID, caller.id, hash); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "SELECT token_hash FROM chat_sessions WHERE parent_hash = ? FOR UPDATE", hash)
		if err != nil {
			return err
		}
		for rows.Next() {
			var child []byte
			if err := rows.Scan(&child); err != nil {
				rows.Close()
				return err
			}
			ended = append(ended, child)
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return tx.Commit()
}
