package support

// Platform assertions: the integrating platform signs a short-lived JWT for
// each call and IM creates whatever it names on first use. See
// docs/zero-config.md.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-sql-driver/mysql"

	"sevenlink.im/internal/platformauth"
	"sevenlink.im/pkg/guid"
)

// ErrPlatformUnavailable means the platform's public keys could not be loaded.
var ErrPlatformUnavailable = errors.New("platform keys are unavailable")

var labelPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

const maxPlatformQueues = 20

// PlatformVerifier checks a platform assertion and returns its claims.
type PlatformVerifier interface {
	Verify(ctx context.Context, token string) (platformauth.Assertion, error)
}

// ConfigurePlatform enables the platform endpoints before serving requests.
func (s *Service) ConfigurePlatform(verifier PlatformVerifier) { s.platform = verifier }

type platformOrg struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Type   string       `json:"type"`
	Parent *platformOrg `json:"parent"`
}

type platformClaims struct {
	Act        string            `json:"act"`
	Tenant     *platformOrg      `json:"tenant"`
	Subject    string            `json:"sub"`
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	Org        string            `json:"org"`
	Attributes map[string]string `json:"attributes"`
	Queue      string            `json:"queue"`
	Role       string            `json:"role"`
	Position   string            `json:"position"`
	Queues     *[]string         `json:"queues"`
	Target     string            `json:"target"`
	Disabled   *bool             `json:"disabled"`
	// Notification acts; see docs/notifications.md.
	Notification json.RawMessage `json:"notification"`
	Query        json.RawMessage `json:"query"`
	Category     json.RawMessage `json:"category"`
	Preference   json.RawMessage `json:"preference"`
	Contacts     json.RawMessage `json:"contacts"`
	Template     json.RawMessage `json:"template"`
	Suppression  json.RawMessage `json:"suppression"`
	Topic        json.RawMessage `json:"topic"`
	Policy       json.RawMessage `json:"policy"`
	// digest identifies the assertion in the notification audit trail.
	digest [32]byte
}

type platformInput struct {
	Body struct {
		// Assertion is a JWT signed by the platform; see docs/zero-config.md.
		Assertion string `json:"assertion" minLength:"16" maxLength:"16384"`
	}
}

func (s *Service) registerPlatform(api huma.API) {
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/v1/platform/sessions", OperationID: "openPlatformSession",
		MaxBodyBytes: 20 << 10, Errors: []int{400, 401, 403, 404, 409, 503},
	}, func(ctx context.Context, in *platformInput) (*response[Session], error) {
		session, err := s.platformSession(ctx, in.Body.Assertion)
		return respond(session, err)
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/v1/platform/revocations", OperationID: "revokePlatformIdentity",
		MaxBodyBytes: 20 << 10, Errors: []int{400, 401, 404, 409, 503},
	}, func(ctx context.Context, in *platformInput) (*response[completedAction], error) {
		err := s.platformRevoke(ctx, in.Body.Assertion)
		return respond(completedAction{Completed: err == nil}, err)
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/v1/platform/tenant-states", OperationID: "setPlatformTenantState",
		MaxBodyBytes: 20 << 10, Errors: []int{400, 401, 404, 409, 503},
	}, func(ctx context.Context, in *platformInput) (*response[completedAction], error) {
		err := s.platformTenantState(ctx, in.Body.Assertion)
		return respond(completedAction{Completed: err == nil}, err)
	})
}

// accept verifies an assertion, records its ID as used and decodes the claims
// for act. The caller defers settle(&err) on its result: when the work fails,
// the ID is released again, so the platform can retry the same assertion after
// a transient failure instead of getting 401. A successful use keeps the ID,
// and concurrent uses conflict on its primary key, so only one of them runs.
func (s *Service) accept(ctx context.Context, token string, acts ...string) (claims platformClaims, settle func(*error), err error) {
	if s.platform == nil {
		return platformClaims{}, nil, ErrNotFound
	}
	assertion, err := s.platform.Verify(ctx, token)
	switch {
	case errors.Is(err, platformauth.ErrUnavailable):
		return platformClaims{}, nil, ErrPlatformUnavailable
	case err != nil:
		return platformClaims{}, nil, ErrUnauthorized
	}
	decoder := json.NewDecoder(bytes.NewReader(assertion.Claims))
	if err := decoder.Decode(&claims); err != nil {
		return platformClaims{}, nil, ErrInvalid
	}
	allowed := false
	for _, act := range acts {
		allowed = allowed || claims.Act == act
	}
	if !allowed || claims.Tenant == nil {
		return platformClaims{}, nil, ErrInvalid
	}
	digest := sha256.Sum256([]byte(assertion.ID))
	if _, err := s.db.ExecContext(ctx, `INSERT INTO platform_assertions (jti_hash, expires_at) VALUES (?, ?)`,
		digest[:], assertion.Expires.Add(platformauth.Skew).UTC()); err != nil {
		if errors.Is(dbConflict(err), ErrConflict) {
			return platformClaims{}, nil, ErrUnauthorized
		}
		return platformClaims{}, nil, err
	}
	// Used IDs are kept until the assertion would be refused anyway: exp plus the tolerated skew.
	_, _ = s.db.ExecContext(ctx, `DELETE FROM platform_assertions WHERE expires_at < CURRENT_TIMESTAMP(6) LIMIT 100`)
	claims.digest = assertionDigest(assertion.ID)
	slog.Info("platform assertion", "act", claims.Act, "tenant", claims.Tenant.ID, "subject", claims.Subject, "jti", assertion.ID)
	settle = func(failed *error) {
		if *failed == nil {
			return
		}
		// The caller may have hung up; the release must still happen.
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := s.db.ExecContext(release, `DELETE FROM platform_assertions WHERE jti_hash = ?`, digest[:]); err != nil {
			slog.Warn("platform assertion not released", "jti", assertion.ID, "err", err)
		}
	}
	return claims, settle, nil
}

// chain validates an organization and its ancestors, root last.
func (org *platformOrg) chain() ([]platformOrg, error) {
	var chain []platformOrg
	seen := map[string]bool{}
	for node := org; node != nil; node = node.Parent {
		if !slugPattern.MatchString(node.ID) || seen[node.ID] ||
			(node.Name != "" && !cleanText(node.Name, 160)) || (node.Type != "" && !labelPattern.MatchString(node.Type)) {
			return nil, ErrInvalid
		}
		seen[node.ID] = true
		chain = append(chain, *node)
	}
	return chain, nil
}

func cleanText(value string, max int) bool {
	return validText(value, max) && value == strings.TrimSpace(value) && !strings.ContainsFunc(value, unsafeRune)
}

type orgRow struct {
	id       guid.ID
	name     string
	kind     sql.NullString
	parent   sql.NullInt64
	origin   string
	disabled bool
}

func readOrg(ctx context.Context, query rowQuerier, slug string) (orgRow, error) {
	var row orgRow
	err := query.QueryRowContext(ctx, `SELECT id, display_name, kind, parent_id, origin, disabled_at IS NOT NULL
		FROM tenants WHERE slug = ?`, slug).Scan(&row.id, &row.name, &row.kind, &row.parent, &row.origin, &row.disabled)
	return row, err
}

// ensureOrgs creates or updates every organization in the chain, root first,
// and returns the ID of the first one. An omitted name, type or parent keeps
// the stored value. Rows are written only when something changed, so the
// shared ancestors of busy organizations are not locked by every assertion.
func (s *Service) ensureOrgs(ctx context.Context, org *platformOrg) (guid.ID, error) {
	chain, err := org.chain()
	if err != nil {
		return 0, err
	}
	var parent guid.ID
	for i := len(chain) - 1; i >= 0; i-- {
		node := chain[i]
		row, err := readOrg(ctx, s.db, node.ID)
		if errors.Is(err, sql.ErrNoRows) {
			id, idErr := s.nextBusinessID()
			if idErr != nil {
				return 0, idErr
			}
			name := node.Name
			if name == "" {
				name = node.ID
			}
			if _, err := s.db.ExecContext(ctx, `INSERT INTO tenants (id, slug, display_name, kind, parent_id, origin)
				VALUES (?, ?, ?, NULLIF(?, ''), NULLIF(?, 0), 'platform') ON DUPLICATE KEY UPDATE slug = slug`,
				id, node.ID, name, node.Type, parent); err != nil {
				return 0, err
			}
			row, err = readOrg(ctx, s.db, node.ID)
		}
		if err != nil {
			return 0, err
		}
		wantParent := row.parent.Int64
		if i < len(chain)-1 {
			wantParent = int64(parent)
		}
		if (node.Name != "" && node.Name != row.name) || (node.Type != "" && node.Type != row.kind.String) ||
			wantParent != row.parent.Int64 || row.origin != "platform" {
			if wantParent != row.parent.Int64 {
				if err := s.refuseCycle(ctx, row.id, guid.ID(wantParent)); err != nil {
					return 0, err
				}
			}
			if _, err := s.db.ExecContext(ctx, `UPDATE tenants SET display_name = COALESCE(NULLIF(?, ''), display_name),
				kind = COALESCE(NULLIF(?, ''), kind), parent_id = NULLIF(?, 0), origin = 'platform',
				updated_at = CURRENT_TIMESTAMP(6), updated_by = 0 WHERE id = ?`, node.Name, node.Type, wantParent, row.id); err != nil {
				return 0, err
			}
		}
		if i == len(chain)-1 && node.Type == "platform" && wantParent == 0 {
			if err := s.claimOperator(ctx, row.id); err != nil {
				return 0, err
			}
		}
		parent = row.id
	}
	return parent, nil
}

// claimOperator marks a top-level organization of type "platform" as the
// operator unless one is already marked; the unique key keeps it to one.
func (s *Service) claimOperator(ctx context.Context, tenant guid.ID) error {
	if s.operatorClaimed.Load() {
		return nil
	}
	result, err := s.db.ExecContext(ctx, `UPDATE tenants SET operator_at = CURRENT_TIMESTAMP(6), operator_by = 0
		WHERE id = ? AND operator_at IS NULL`, tenant)
	switch {
	case errors.Is(dbConflict(err), ErrConflict):
		s.operatorClaimed.Store(true) // another organization already holds the role
		return nil
	case err != nil:
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 1 {
		slog.Info("operator organization set", "tenant", tenant)
	}
	s.operatorClaimed.Store(true)
	return nil
}

// ancestors walks up from a tenant, including it, and stops on a repeat.
func (s *Service) ancestors(ctx context.Context, from guid.ID, visit func(id guid.ID, disabled bool) error) error {
	seen := map[guid.ID]bool{}
	for id := from; !id.Zero() && !seen[id]; {
		seen[id] = true
		var parent sql.NullInt64
		var disabled bool
		err := s.db.QueryRowContext(ctx, `SELECT parent_id, disabled_at IS NOT NULL FROM tenants WHERE id = ?`, id).Scan(&parent, &disabled)
		if err != nil {
			return lookupError(err)
		}
		if err := visit(id, disabled); err != nil {
			return err
		}
		id = guid.ID(parent.Int64)
	}
	return nil
}

func (s *Service) refuseCycle(ctx context.Context, tenant, parent guid.ID) error {
	return s.ancestors(ctx, parent, func(id guid.ID, _ bool) error {
		if id == tenant {
			return ErrInvalid
		}
		return nil
	})
}

func (s *Service) refuseDisabled(ctx context.Context, tenant guid.ID) error {
	return s.ancestors(ctx, tenant, func(_ guid.ID, disabled bool) error {
		if disabled {
			return ErrForbidden
		}
		return nil
	})
}

// ensureQueue returns the queue with this name, creating it if needed.
func (s *Service) ensureQueue(ctx context.Context, query interface {
	rowQuerier
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, tenant guid.ID, name string) (guid.ID, error) {
	var id guid.ID
	err := query.QueryRowContext(ctx, `SELECT id FROM support_queues WHERE tenant_id = ? AND name = ?`, tenant, name).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	candidate, err := s.nextBusinessID()
	if err != nil {
		return 0, err
	}
	if _, err := query.ExecContext(ctx, `INSERT INTO support_queues (tenant_id, id, name) VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE name = name`, tenant, candidate, name); err != nil {
		return 0, err
	}
	err = query.QueryRowContext(ctx, `SELECT id FROM support_queues WHERE tenant_id = ? AND name = ?`, tenant, name).Scan(&id)
	return id, err
}

// platformSession signs a person in and returns their session with a hand-off
// code; the browser gets the code, never the token (see handoff.go).
func (s *Service) platformSession(ctx context.Context, token string) (session Session, err error) {
	claims, settle, err := s.accept(ctx, token, "requester", "staff")
	if err != nil {
		return Session{}, err
	}
	defer settle(&err)
	session, err = s.platformPerson(ctx, claims)
	if err != nil {
		return Session{}, err
	}
	handoff, err := s.createHandoff(ctx, s.db, sha256.Sum256([]byte(session.Token)))
	if err != nil {
		return Session{}, err
	}
	session.Handoff = &handoff
	return session, nil
}

func (s *Service) platformPerson(ctx context.Context, claims platformClaims) (Session, error) {
	tenant, err := s.ensureOrgs(ctx, claims.Tenant)
	if err != nil {
		return Session{}, err
	}
	if err := s.refuseDisabled(ctx, tenant); err != nil {
		return Session{}, err
	}
	if claims.Act == "staff" {
		return s.platformStaffSession(ctx, tenant, claims)
	}
	identity, err := claims.requester()
	if err != nil {
		return Session{}, err
	}
	if claims.Queue != "" {
		if !cleanText(claims.Queue, 100) {
			return Session{}, ErrInvalid
		}
		queue, err := s.ensureQueue(ctx, s.db, tenant, claims.Queue)
		if err != nil {
			return Session{}, err
		}
		identity.QueueID = queue.String()
	}
	return s.issueRequesterSession(ctx, claims.Tenant.ID, identity)
}

// requester maps claims to the stored identity: people speaking for an
// organization are merchants of that "shop", everyone else is a customer.
func (claims platformClaims) requester() (requesterIdentity, error) {
	identity := requesterIdentity{Kind: "customer", Subject: claims.Subject, Shop: claims.Org,
		DisplayName: claims.Name, Attributes: claims.Attributes, KindLabel: claims.Kind}
	if claims.Org != "" {
		identity.Kind = "merchant"
	}
	if (claims.Name != "" && !cleanText(claims.Name, 160)) || (claims.Kind != "" && !labelPattern.MatchString(claims.Kind)) ||
		!validAttributes(claims.Attributes) {
		return requesterIdentity{}, ErrInvalid
	}
	_, err := identity.subjectKey()
	return identity, err
}

func staffSubjectKey(subject string) ([32]byte, error) {
	if !cleanText(subject, 128) {
		return [32]byte{}, ErrInvalid
	}
	return sha256.Sum256([]byte(subject)), nil
}

func (s *Service) platformStaffSession(ctx context.Context, tenant guid.ID, claims platformClaims) (Session, error) {
	key, err := staffSubjectKey(claims.Subject)
	if err != nil {
		return Session{}, err
	}
	if claims.Role == "" {
		claims.Role = "agent"
	}
	if (claims.Role != "agent" && claims.Role != "admin") || (claims.Name != "" && !cleanText(claims.Name, 160)) ||
		(claims.Position != "" && !cleanText(claims.Position, 64)) {
		return Session{}, ErrInvalid
	}
	var queues []string
	if claims.Queues != nil {
		seen := map[string]bool{}
		for _, name := range *claims.Queues {
			if !cleanText(name, 100) {
				return Session{}, ErrInvalid
			}
			if !seen[name] {
				seen[name] = true
				queues = append(queues, name)
			}
		}
		if len(queues) > maxPlatformQueues {
			return Session{}, ErrInvalid
		}
	}
	// Two first sign-ins of one person race on the same new rows; the loser retries.
	for attempt := 0; ; attempt++ {
		session, err := s.issueStaffSession(ctx, tenant, key, claims, queues)
		if attempt < 2 && retryable(err) {
			continue
		}
		return session, err
	}
}

func retryable(err error) bool {
	var mysqlError *mysql.MySQLError
	return errors.As(err, &mysqlError) && (mysqlError.Number == 1062 || mysqlError.Number == 1213)
}

func (s *Service) issueStaffSession(ctx context.Context, tenant guid.ID, key [32]byte, claims platformClaims, queues []string) (Session, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	admin := claims.Role == "admin"
	var agent guid.ID
	err = tx.QueryRowContext(ctx, `SELECT actor_id FROM staff_identities WHERE tenant_id = ? AND subject_key = ? FOR UPDATE`,
		tenant, key[:]).Scan(&agent)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if agent, err = s.nextBusinessID(); err != nil {
			return Session{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO actors (tenant_id, id, role, is_admin, position)
			VALUES (?, ?, 'agent', ?, NULLIF(?, ''))`, tenant, agent, admin, claims.Position); err != nil {
			return Session{}, err
		}
		// The password hash is random bytes, so no password ever matches it.
		if _, err := tx.ExecContext(ctx, `INSERT INTO staff_accounts (tenant_id, login_name, actor_id, salt, password_hash, display_name)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''))`, tenant, "sso-"+hex.EncodeToString(key[:8]), agent, randBytes(16), randBytes(32),
			claims.Name); err != nil {
			return Session{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO staff_identities (tenant_id, subject_key, actor_id) VALUES (?, ?, ?)`,
			tenant, key[:], agent); err != nil {
			return Session{}, err
		}
	case err != nil:
		return Session{}, err
	default:
		// A member an administrator disabled in IM stays disabled; one the
		// platform disabled (disabled_by 0) is back once the platform signs them in.
		var enabled bool
		var disabledBy int64
		if err := tx.QueryRowContext(ctx, `SELECT enabled, disabled_by FROM actors WHERE tenant_id = ? AND id = ? FOR UPDATE`,
			tenant, agent).Scan(&enabled, &disabledBy); err != nil {
			return Session{}, err
		}
		if !enabled && disabledBy != 0 {
			return Session{}, ErrForbidden
		}
		if _, err := tx.ExecContext(ctx, `UPDATE actors SET is_admin = ?, position = NULLIF(?, ''), enabled = TRUE,
			disabled_at = NULL, disabled_by = 0 WHERE tenant_id = ? AND id = ?`, admin, claims.Position, tenant, agent); err != nil {
			return Session{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE staff_accounts SET display_name = COALESCE(NULLIF(?, ''), display_name)
			WHERE tenant_id = ? AND actor_id = ?`, claims.Name, tenant, agent); err != nil {
			return Session{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE staff_identities SET updated_at = CURRENT_TIMESTAMP(6), updated_by = 0
			WHERE tenant_id = ? AND subject_key = ?`, tenant, key[:]); err != nil {
			return Session{}, err
		}
	}
	if claims.Queues != nil {
		if err := s.setPlatformQueues(ctx, tx, tenant, agent, queues); err != nil {
			return Session{}, err
		}
	}
	token, digest := newToken()
	session := Session{Token: token, ActorID: agent, ExpiresAt: time.Now().UTC().Truncate(time.Second).Add(8 * time.Hour)}
	if _, err := tx.ExecContext(ctx, `INSERT INTO chat_sessions (token_hash, tenant_id, actor_id, expires_at) VALUES (?, ?, ?, ?)`,
		digest[:], tenant, agent, session.ExpiresAt); err != nil {
		return Session{}, err
	}
	if err := tx.Commit(); err != nil {
		return Session{}, err
	}
	return session, nil
}

// setPlatformQueues makes the agent a member of exactly these queues.
func (s *Service) setPlatformQueues(ctx context.Context, tx *sql.Tx, tenant, agent guid.ID, names []string) error {
	want := map[guid.ID]bool{}
	for _, name := range names {
		id, err := s.ensureQueue(ctx, tx, tenant, name)
		if err != nil {
			return err
		}
		want[id] = true
	}
	rows, err := tx.QueryContext(ctx, `SELECT queue_id FROM support_queue_members WHERE tenant_id = ? AND agent_id = ? FOR UPDATE`, tenant, agent)
	if err != nil {
		return err
	}
	have := map[guid.ID]bool{}
	for rows.Next() {
		var id guid.ID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		have[id] = true
	}
	if err := rows.Close(); err != nil {
		return err
	}
	changed := false
	for id := range have {
		if want[id] {
			continue
		}
		if err := releaseTicketAssignments(ctx, tx, actor{tenantID: tenant}, agent, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM support_queue_members WHERE tenant_id = ? AND queue_id = ? AND agent_id = ?`,
			tenant, id, agent); err != nil {
			return err
		}
		changed = true
	}
	for id := range want {
		if have[id] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO support_queue_members (tenant_id, queue_id, agent_id) VALUES (?, ?, ?)`,
			tenant, id, agent); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		return s.notify(ctx, tx, actorChannel(tenant, agent))
	}
	return nil
}

func (s *Service) platformRevoke(ctx context.Context, token string) (err error) {
	claims, settle, err := s.accept(ctx, token, "revoke")
	if err != nil {
		return err
	}
	defer settle(&err)
	if _, err := claims.Tenant.chain(); err != nil {
		return err
	}
	row, err := readOrg(ctx, s.db, claims.Tenant.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // Nothing was ever issued there.
	}
	if err != nil {
		return err
	}
	switch claims.Target {
	case "requester":
		identity, err := claims.requester()
		if err != nil {
			return err
		}
		return s.revokeRequester(ctx, claims.Tenant.ID, identity)
	case "staff":
		key, err := staffSubjectKey(claims.Subject)
		if err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var agent guid.ID
		err = tx.QueryRowContext(ctx, `SELECT actor_id FROM staff_identities WHERE tenant_id = ? AND subject_key = ? FOR UPDATE`,
			row.id, key[:]).Scan(&agent)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.deactivateAgent(ctx, tx, actor{tenantID: row.id}, agent); err != nil {
			return err
		}
		return tx.Commit()
	}
	return ErrInvalid
}

func (s *Service) platformTenantState(ctx context.Context, token string) (err error) {
	claims, settle, err := s.accept(ctx, token, "tenant")
	if err != nil {
		return err
	}
	defer settle(&err)
	if claims.Disabled == nil {
		return ErrInvalid
	}
	tenant, err := s.ensureOrgs(ctx, claims.Tenant)
	if err != nil {
		return err
	}
	if !*claims.Disabled {
		_, err := s.db.ExecContext(ctx, `UPDATE tenants SET disabled_at = NULL, disabled_by = 0,
			updated_at = CURRENT_TIMESTAMP(6), updated_by = 0 WHERE id = ? AND disabled_at IS NOT NULL`, tenant)
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE tenants SET disabled_at = COALESCE(disabled_at, CURRENT_TIMESTAMP(6)), disabled_by = 0
		WHERE id = ?`, tenant); err != nil {
		return err
	}
	// Sessions end for the organization and everything below it.
	seen := map[guid.ID]bool{tenant: true}
	for level := []guid.ID{tenant}; len(level) > 0; {
		var next []guid.ID
		for _, id := range level {
			rows, err := tx.QueryContext(ctx, `SELECT DISTINCT actor_id FROM chat_sessions WHERE tenant_id = ?`, id)
			if err != nil {
				return err
			}
			var actors []guid.ID
			for rows.Next() {
				var actorID guid.ID
				if err := rows.Scan(&actorID); err != nil {
					rows.Close()
					return err
				}
				actors = append(actors, actorID)
			}
			if err := rows.Close(); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM chat_sessions WHERE tenant_id = ?`, id); err != nil {
				return err
			}
			for _, actorID := range actors {
				if err := s.disconnect(ctx, tx, id, actorID, nil); err != nil {
					return err
				}
			}
			children, err := tx.QueryContext(ctx, `SELECT id FROM tenants WHERE parent_id = ?`, id)
			if err != nil {
				return err
			}
			for children.Next() {
				var child guid.ID
				if err := children.Scan(&child); err != nil {
					children.Close()
					return err
				}
				if !seen[child] {
					seen[child] = true
					next = append(next, child)
				}
			}
			if err := children.Close(); err != nil {
				return err
			}
		}
		level = next
	}
	return tx.Commit()
}
