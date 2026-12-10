package support

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"sevenlink.im/internal/rtc"
	"sevenlink.im/pkg/guid"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrUnauthorized = errors.New("invalid or expired session")
	ErrForbidden    = errors.New("operation is not allowed")
	ErrConflict     = errors.New("request conflicts with current state")
	ErrInvalid      = errors.New("invalid input")
	// ErrTooManyRequests means a per-account or per-session limit was reached.
	ErrTooManyRequests = errors.New("too many requests")
	slugPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	keyPattern         = regexp.MustCompile(`^[A-Za-z0-9_-]{1,36}$`)
)

type Service struct {
	guestQuotas       *GuestQuotas
	operatorClaimed   atomic.Bool
	push              map[string]PushProvider
	mailboxes         map[string]Mailbox
	db                *sql.DB
	realtimeEnabled   bool
	rtc               *rtc.Registry
	attachments       AttachmentStore
	clientAddresses   ClientAddresses
	requesterPolicies map[string]requesterPolicy
	platformLinks     map[string]platformLink
	platform          PlatformVerifier
	geo               GeoLocator
	visitorIPOff      atomic.Bool
	queue             queueState
	archive           archiveState
	console           consoleState
	status            RealtimeStatus
	ids               interface{ Next() (int64, error) }
}

func (s *Service) ConfigureClientAddresses(addresses ClientAddresses) { s.clientAddresses = addresses }

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) SetIDSource(source interface{ Next() (int64, error) }) {
	s.ids = source
}

func (s *Service) nextBusinessID() (guid.ID, error) {
	if s.ids == nil {
		return 0, errors.New("business ID generator is unavailable")
	}
	id, err := s.ids.Next()
	return guid.ID(id), err
}

func NewWithRealtime(db *sql.DB) *Service {
	return &Service{db: db, realtimeEnabled: true}
}

// ConfigureRTC is called during service startup before serving requests.
func (s *Service) ConfigureRTC(registry *rtc.Registry) { s.rtc = registry }

type actor struct {
	tenantID         guid.ID
	id               guid.ID
	role             string
	admin            bool
	requesterQueueID guid.ID
	expiresAt        time.Time
	tokenHash        [32]byte
}

type SessionInfo struct {
	ActorID   guid.ID   `json:"actor_id"`
	Role      string    `json:"role"`
	Admin     bool      `json:"admin"`
	ExpiresAt time.Time `json:"expires_at"`
	// QueueID is the queue a requester session is bound to, if any.
	QueueID string `json:"queue_id,omitempty"`
	// Tenant identifies the support organization of the session.
	Tenant SessionTenant `json:"tenant"`
	// Operator marks administrators of the platform operator tenant.
	Operator bool `json:"operator,omitempty"`
}

// SessionTenant names the tenant of a session.
type SessionTenant struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Session struct {
	Token     string    `json:"token"`
	ActorID   guid.ID   `json:"actor_id"`
	ExpiresAt time.Time `json:"expires_at"`
	// Handoff opens the support page as this person: /#handoff=<code>, or
	// /console.html#handoff=<code> for administrators. It works once, within a minute.
	Handoff *Handoff `json:"handoff,omitempty"`
}

func (s *Service) Provision(ctx context.Context, slug, name string) (Session, error) {
	name = strings.TrimSpace(name)
	if !slugPattern.MatchString(slug) || !validText(name, 160) {
		return Session{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	id, err := s.nextBusinessID()
	if err != nil {
		return Session{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO tenants (id, slug, display_name) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE slug = slug`, id, slug, name)
	if err != nil {
		return Session{}, err
	}
	return s.createSession(ctx, tx, slug, "agent", 8*time.Hour)
}

func (s *Service) OpenGuest(ctx context.Context, slug string) (Session, error) {
	if !slugPattern.MatchString(slug) {
		return Session{}, ErrInvalid
	}
	if s.requesterPolicies[slug].requireQueue {
		return Session{}, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	if s.platform != nil {
		// With a platform, customers sign in through it; anonymous visitors
		// reach only organizations that opened anonymous chat. A closed one
		// answers like an unknown one, so slugs cannot be enumerated.
		var open bool
		err := tx.QueryRowContext(ctx, `SELECT guests_open_at IS NOT NULL FROM tenants WHERE slug = ?`, slug).Scan(&open)
		if err != nil || !open {
			if err == nil || errors.Is(err, sql.ErrNoRows) {
				err = ErrNotFound
			}
			return Session{}, err
		}
	}
	return s.createSession(ctx, tx, slug, "guest", 24*time.Hour)
}

func (s *Service) createSession(ctx context.Context, tx *sql.Tx, slug, role string, lifetime time.Duration) (Session, error) {
	var tenantID guid.ID
	err := tx.QueryRowContext(ctx, `SELECT id FROM tenants WHERE slug = ?`, slug).Scan(&tenantID)
	if err != nil {
		return Session{}, lookupError(err)
	}
	if err := refuseBlocked(ctx, tx, tenantID); err != nil {
		return Session{}, err
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Session{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	hash := sha256.Sum256([]byte(token))
	id, err := s.nextBusinessID()
	if err != nil {
		return Session{}, err
	}
	session := Session{Token: token, ActorID: id, ExpiresAt: time.Now().UTC().Truncate(time.Second).Add(lifetime)}
	if _, err := tx.ExecContext(ctx, `INSERT INTO actors (tenant_id, id, role) VALUES (?, ?, ?)`, tenantID, session.ActorID, role); err != nil {
		return Session{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO chat_sessions (token_hash, tenant_id, actor_id, expires_at) VALUES (?, ?, ?, ?)`, hash[:], tenantID, session.ActorID, session.ExpiresAt); err != nil {
		return Session{}, err
	}
	if err := tx.Commit(); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *Service) authenticate(ctx context.Context, authorization string) (actor, error) {
	scheme, token, ok := strings.Cut(authorization, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(token) != 43 {
		return actor{}, ErrUnauthorized
	}
	hash := sha256.Sum256([]byte(token))
	caller := actor{tokenHash: hash}
	var parent sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT a.tenant_id, a.id, a.role, a.is_admin, t.expires_at,
		t.requester_queue_id, o.parent_id FROM chat_sessions AS t
		JOIN actors AS a ON a.tenant_id = t.tenant_id AND a.id = t.actor_id
		JOIN tenants AS o ON o.id = t.tenant_id
		WHERE t.token_hash = ? AND a.enabled AND o.disabled_at IS NULL AND t.expires_at > CURRENT_TIMESTAMP`, hash[:]).
		Scan(&caller.tenantID, &caller.id, &caller.role, &caller.admin, &caller.expiresAt, &caller.requesterQueueID, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUnauthorized
	}
	if err == nil && parent.Valid {
		// A disabled organization locks out everything beneath it.
		if blocked, checkErr := tenantBlocked(ctx, s.db, guid.ID(parent.Int64)); checkErr != nil {
			err = checkErr
		} else if blocked {
			err = ErrUnauthorized
		}
	}
	return caller, err
}

// tenantBlocked reports whether a tenant or any organization above it is
// disabled. It walks the whole ancestry, however deep, because the platform
// can nest organizations without limit; UNION (not UNION ALL) drops a row
// already visited, so a cycle in the stored tree ends the walk.
func tenantBlocked(ctx context.Context, q rowQuery, tenant guid.ID) (bool, error) {
	var blocked bool
	err := q.QueryRowContext(ctx, `WITH RECURSIVE up (id, parent_id, disabled) AS (
			SELECT id, parent_id, disabled_at IS NOT NULL FROM tenants WHERE id = ?
			UNION
			SELECT t.id, t.parent_id, t.disabled_at IS NOT NULL FROM up JOIN tenants AS t ON t.id = up.parent_id)
		SELECT COALESCE(MAX(disabled), FALSE) FROM up`, tenant).Scan(&blocked)
	return blocked, err
}

// refuseBlocked returns ErrNotFound for a tenant that is disabled or beneath a
// disabled organization, so new sessions are not issued there.
func refuseBlocked(ctx context.Context, q rowQuery, tenant guid.ID) error {
	blocked, err := tenantBlocked(ctx, q, tenant)
	if err == nil && blocked {
		err = ErrNotFound
	}
	return err
}

// unsafeRune matches control characters and the bidirectional formatting
// characters that reorder text on screen, which can disguise a file name
// ("invoice\u202Efdp.exe" shows as "invoiceexe.pdf") or a name in a list.
func unsafeRune(r rune) bool {
	return unicode.IsControl(r) || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 ||
		r == 0x200E || r == 0x200F || r == 0x061C
}

// singleLine reports whether a label is valid text without unsafe characters.
func singleLine(value string, max int) bool {
	return validText(value, max) && !strings.ContainsFunc(value, unsafeRune)
}

func validText(value string, max int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= max
}

func lookupError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Service) resolveActorID(ctx context.Context, tenant guid.ID, key string) (guid.ID, error) {
	id, err := guid.Parse(key)
	if err == nil && !id.Zero() && id.String() == key {
		return id, nil
	}
	if !keyPattern.MatchString(key) {
		return 0, ErrNotFound
	}
	err = s.db.QueryRowContext(ctx, `SELECT new_id FROM actor_legacy_keys WHERE tenant_id = ? AND legacy_id = ?`, tenant, key).Scan(&id)
	return id, lookupError(err)
}
