package support

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"sevenlink.im/internal/realtime"
	"sevenlink.im/internal/settings"
	"sevenlink.im/pkg/guid"
)

// MessageRates counts messages for the console.
type MessageRates interface {
	Add(ctx context.Context, tenant string, at time.Time) error
	Rates(ctx context.Context, tenant string, now time.Time) (realtime.Rates, error)
	LastHour(ctx context.Context, tenants []string, now time.Time) (map[string]int64, error)
}

// GeoFeed is the state of one GeoIP download feed.
type GeoFeed struct {
	Feed      string     `json:"feed"`
	Kind      string     `json:"kind"`
	Loaded    bool       `json:"loaded"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
}

// ConsoleConfig wires the operations console.
type ConsoleConfig struct {
	// OperatorTenant is the slug whose administrators operate the platform.
	OperatorTenant string
	Settings       *settings.Store
	Messages       MessageRates
	// Trends keeps per-minute gauges for the charts.
	Trends TrendStore
	// Probes check dependencies by name.
	Probes map[string]func(context.Context) error
	// GeoIP reports the download feeds.
	GeoIP func() []GeoFeed
}

type consoleState struct {
	config ConsoleConfig
}

// ConfigureConsole enables operator features and the console data sources.
func (s *Service) ConfigureConsole(config ConsoleConfig) { s.console.config = config }

// isOperator reports whether the caller administers the deployment: the
// tenant named by IM_OPERATOR_TENANT or, without it, the organization marked
// as operator (the setup form's organization, or the first top-level
// organization a signed platform assertion declares as type "platform").
// Nothing is inferred from an organization's place in the tree.
func (s *Service) isOperator(ctx context.Context, caller actor) (bool, error) {
	if !caller.admin || caller.role != "agent" {
		return false, nil
	}
	var slug string
	var marked bool
	err := s.db.QueryRowContext(ctx, "SELECT slug, operator_at IS NOT NULL FROM tenants WHERE id = ?", caller.tenantID).Scan(&slug, &marked)
	if err != nil {
		return false, lookupError(err)
	}
	if operator := s.console.config.OperatorTenant; operator != "" {
		return slug == operator, nil
	}
	return marked, nil
}

func (s *Service) requireOperator(ctx context.Context, caller actor) error {
	operator, err := s.isOperator(ctx, caller)
	if err == nil && !operator {
		err = ErrForbidden
	}
	return err
}

// counted records a message that the caller's transaction committed.
func (s *Service) counted(tenant guid.ID, message Message) {
	counter := s.console.config.Messages
	if counter == nil || !message.created {
		return
	}
	at := message.CreatedAt
	if at.IsZero() {
		at = time.Now()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := counter.Add(ctx, tenant.String(), at); err != nil {
			slog.Debug("count message", "error", err)
		}
	}()
}

// ConsoleTenant names the tenant a dashboard covers; empty for all tenants.
type ConsoleTenant struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// LiveConversations are a tenant's open conversations and the last 24 hours.
type LiveConversations struct {
	Waiting              int64 `json:"waiting"`
	Active               int64 `json:"active"`
	OldestWaitSeconds    int64 `json:"oldest_wait_seconds"`
	AverageWaitSeconds   int64 `json:"average_wait_seconds"`
	AverageActiveSeconds int64 `json:"average_active_seconds"`
	// LeftMessages counts waiting conversations whose requester left a message; they are included in Waiting.
	LeftMessages int64       `json:"left_messages"`
	Last24h      LiveWindow  `json:"last_24h"`
	Queues       []LiveQueue `json:"queues"`
}

// LiveWindow covers conversations of the last 24 hours.
type LiveWindow struct {
	Opened                      int64 `json:"opened"`
	Closed                      int64 `json:"closed"`
	AverageDurationSeconds      int64 `json:"average_duration_seconds"`
	AverageFirstResponseSeconds int64 `json:"average_first_response_seconds"`
	FirstResponseBreaches       int64 `json:"first_response_breaches"`
	// Abandoned counts conversations closed in the window because the requester left the queue.
	Abandoned int64 `json:"abandoned"`
}

// LiveQueue counts open conversations of one queue. The default queue has an empty ID.
type LiveQueue struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Waiting int64  `json:"waiting"`
	Active  int64  `json:"active"`
}

// LiveAgents describe staff availability and load.
type LiveAgents struct {
	Enabled             int64       `json:"enabled"`
	Connected           int64       `json:"connected"`
	Accepting           int64       `json:"accepting"`
	ActiveConversations int64       `json:"active_conversations"`
	Capacity            int64       `json:"capacity"`
	List                []LiveAgent `json:"list"`
	Truncated           bool        `json:"truncated,omitempty"`
}

// LiveAgent is one enabled agent.
type LiveAgent struct {
	ID    guid.ID `json:"id"`
	Login string  `json:"login"`
	// Name is the display name, or the login when none is set.
	Name      string `json:"name"`
	Position  string `json:"position,omitempty"`
	Connected bool   `json:"connected"`
	Accepting bool   `json:"accepting"`
	Active    int64  `json:"active"`
	Capacity  int64  `json:"capacity"`
}

// LiveUsers count realtime connections by role.
type LiveUsers struct {
	Connections int  `json:"connections"`
	Online      int  `json:"online"`
	Agents      int  `json:"agents"`
	Customers   int  `json:"customers"`
	Merchants   int  `json:"merchants"`
	Guests      int  `json:"guests"`
	Replicas    int  `json:"replicas"`
	Truncated   bool `json:"truncated,omitempty"`
}

// LiveDashboard is the console's live view of one tenant or all tenants.
type LiveDashboard struct {
	// Tenant has the slug "*" for all tenants.
	Tenant        ConsoleTenant     `json:"tenant"`
	GeneratedAt   time.Time         `json:"generated_at"`
	Conversations LiveConversations `json:"conversations"`
	Agents        LiveAgents        `json:"agents"`
	Users         *LiveUsers        `json:"users,omitempty"`
	Messages      *realtime.Rates   `json:"messages,omitempty"`
}

const (
	maxLiveAgents     = 200
	maxClassifiedUser = 10000
)

// scope selects one tenant or, when zero, every tenant.
type scope struct {
	tenant guid.ID
	all    bool
}

func (c scope) where(column string) (string, []any) {
	if c.all {
		return "", nil
	}
	return column + " = ? AND ", []any{c.tenant}
}

func (c scope) key() string {
	if c.all {
		return realtime.AllTenants
	}
	return c.tenant.String()
}

func (c scope) prefix() string {
	if c.all {
		return "user:"
	}
	return "user:" + c.tenant.String() + ":"
}

func (s *Service) consoleScope(ctx context.Context, caller actor, slug string) (scope, ConsoleTenant, error) {
	if !caller.admin || caller.role != "agent" {
		return scope{}, ConsoleTenant{}, ErrForbidden
	}
	operator, err := s.isOperator(ctx, caller)
	if err != nil {
		return scope{}, ConsoleTenant{}, err
	}
	if slug == "*" {
		if !operator {
			return scope{}, ConsoleTenant{}, ErrForbidden
		}
		return scope{all: true}, ConsoleTenant{Slug: "*"}, nil
	}
	if slug != "" && !slugPattern.MatchString(slug) {
		return scope{}, ConsoleTenant{}, ErrInvalid
	}
	tenant := ConsoleTenant{}
	var id guid.ID
	if slug == "" {
		err = s.db.QueryRowContext(ctx, "SELECT id, slug, display_name FROM tenants WHERE id = ?", caller.tenantID).
			Scan(&id, &tenant.Slug, &tenant.Name)
	} else {
		err = s.db.QueryRowContext(ctx, "SELECT id, slug, display_name FROM tenants WHERE slug = ?", slug).
			Scan(&id, &tenant.Slug, &tenant.Name)
	}
	if err != nil {
		return scope{}, ConsoleTenant{}, lookupError(err)
	}
	if id != caller.tenantID && !operator {
		// Parent administrators see their direct children's statistics.
		var parent sql.NullInt64
		if err := s.db.QueryRowContext(ctx, "SELECT parent_id FROM tenants WHERE id = ?", id).Scan(&parent); err != nil {
			return scope{}, ConsoleTenant{}, lookupError(err)
		}
		if guid.ID(parent.Int64) != caller.tenantID {
			// Answer like an unknown slug, so slugs cannot be enumerated.
			return scope{}, ConsoleTenant{}, ErrNotFound
		}
	}
	return scope{tenant: id}, tenant, nil
}

// ChildTenant is an organization directly under the caller's tenant.
type ChildTenant struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Kind string `json:"kind,omitempty"`
}

// consoleChildren lists the direct children of the administrator's tenant,
// by slug prefix, for the console picker.
func (s *Service) consoleChildren(ctx context.Context, caller actor, query string) ([]ChildTenant, error) {
	if !caller.admin || caller.role != "agent" {
		return nil, ErrForbidden
	}
	if strings.ContainsAny(query, "%_\\") {
		return nil, ErrInvalid
	}
	children := []ChildTenant{}
	pattern, ok := slugPrefix(query)
	if !ok {
		return children, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT slug, display_name, COALESCE(kind, '') FROM tenants
		WHERE parent_id = ? AND slug LIKE ? ORDER BY slug LIMIT 100`, caller.tenantID, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var child ChildTenant
		if err := rows.Scan(&child.Slug, &child.Name, &child.Kind); err != nil {
			return nil, err
		}
		children = append(children, child)
	}
	return children, rows.Err()
}

// slugPrefix returns the LIKE pattern for slugs that start with query. Slugs
// are ASCII, so other text matches none; it reports false then, because MySQL
// refuses to compare such text with the slug column (error 3988).
func slugPrefix(query string) (string, bool) {
	for i := 0; i < len(query); i++ {
		if query[i] >= utf8.RuneSelf {
			return "", false
		}
	}
	return strings.ToLower(query) + "%", true
}

func (s *Service) liveDashboard(ctx context.Context, caller actor, slug string) (LiveDashboard, error) {
	target, tenant, err := s.consoleScope(ctx, caller, slug)
	if err != nil {
		return LiveDashboard{}, err
	}
	now := time.Now().UTC()
	live := LiveDashboard{Tenant: tenant, GeneratedAt: now}
	if err := s.liveConversations(ctx, target, &live.Conversations); err != nil {
		return LiveDashboard{}, err
	}
	if err := s.liveAgents(ctx, target, &live.Agents); err != nil {
		return LiveDashboard{}, err
	}
	var group sync.WaitGroup
	group.Go(func() {
		users, connected, ok := s.liveUsers(ctx, target)
		if ok {
			live.Users = &users
			live.Agents.Connected = int64(users.Agents)
			for i := range live.Agents.List {
				live.Agents.List[i].Connected = connected[live.Agents.List[i].ID]
			}
		}
	})
	if counter := s.console.config.Messages; counter != nil {
		group.Go(func() {
			rateCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			if rates, err := counter.Rates(rateCtx, target.key(), now); err == nil {
				live.Messages = &rates
			}
		})
	}
	group.Wait()
	if live.Users != nil {
		sort.SliceStable(live.Agents.List, func(i, j int) bool {
			a, b := live.Agents.List[i], live.Agents.List[j]
			if a.Active != b.Active {
				return a.Active > b.Active
			}
			if a.Connected != b.Connected {
				return a.Connected
			}
			return a.Login < b.Login
		})
	}
	if len(live.Agents.List) > maxLiveAgents {
		live.Agents.List, live.Agents.Truncated = live.Agents.List[:maxLiveAgents], true
	}
	return live, nil
}

func (s *Service) liveConversations(ctx context.Context, target scope, result *LiveConversations) error {
	where, args := target.where("tenant_id")
	err := s.db.QueryRowContext(ctx, `SELECT
		COUNT(CASE WHEN agent_id IS NULL THEN 1 END), COUNT(CASE WHEN agent_id IS NOT NULL THEN 1 END),
		COALESCE(MAX(CASE WHEN agent_id IS NULL THEN TIMESTAMPDIFF(SECOND, created_at, UTC_TIMESTAMP(6)) END), 0),
		COALESCE(ROUND(AVG(CASE WHEN agent_id IS NULL THEN TIMESTAMPDIFF(SECOND, created_at, UTC_TIMESTAMP(6)) END)), 0),
		COALESCE(ROUND(AVG(CASE WHEN agent_id IS NOT NULL THEN
			TIMESTAMPDIFF(SECOND, COALESCE(first_assigned_at, created_at), UTC_TIMESTAMP(6)) END)), 0),
		COUNT(CASE WHEN agent_id IS NULL AND left_message_at IS NOT NULL THEN 1 END)
		FROM conversations WHERE `+where+`closed_at IS NULL`, args...).Scan(&result.Waiting, &result.Active,
		&result.OldestWaitSeconds, &result.AverageWaitSeconds, &result.AverageActiveSeconds, &result.LeftMessages)
	if err != nil {
		return err
	}
	since := time.Now().UTC().Add(-24 * time.Hour)
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(ROUND(AVG(TIMESTAMPDIFF(SECOND, created_at, first_response_at))), 0),
		COUNT(CASE WHEN first_response_due_at < COALESCE(first_response_at, closed_at, UTC_TIMESTAMP(6)) THEN 1 END)
		FROM conversations WHERE `+where+`created_at >= ?`, append(args, since)...).Scan(
		&result.Last24h.Opened, &result.Last24h.AverageFirstResponseSeconds, &result.Last24h.FirstResponseBreaches)
	if err != nil {
		return err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(ROUND(AVG(TIMESTAMPDIFF(SECOND, created_at, closed_at))), 0),
		COUNT(CASE WHEN close_reason = 'abandoned' THEN 1 END)
		FROM conversations WHERE `+where+`closed_at >= ?`, append(args, since)...).Scan(
		&result.Last24h.Closed, &result.Last24h.AverageDurationSeconds, &result.Last24h.Abandoned)
	if err != nil {
		return err
	}
	result.Queues = []LiveQueue{}
	if target.all {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(q.id, 0), COALESCE(q.name, ''), w.waiting, w.active FROM (
			SELECT queue_id, COUNT(CASE WHEN agent_id IS NULL THEN 1 END) AS waiting,
				COUNT(CASE WHEN agent_id IS NOT NULL THEN 1 END) AS active
			FROM conversations WHERE tenant_id = ? AND closed_at IS NULL GROUP BY queue_id
			UNION ALL SELECT q.id, 0, 0 FROM support_queues q WHERE q.tenant_id = ?
		) AS w LEFT JOIN support_queues q ON q.tenant_id = ? AND q.id = w.queue_id`,
		target.tenant, target.tenant, target.tenant)
	if err != nil {
		return err
	}
	defer rows.Close()
	merged := map[guid.ID]*LiveQueue{}
	var order []guid.ID
	for rows.Next() {
		var id guid.ID
		var queue LiveQueue
		if err := rows.Scan(&id, &queue.Name, &queue.Waiting, &queue.Active); err != nil {
			return err
		}
		if existing, found := merged[id]; found {
			existing.Waiting += queue.Waiting
			existing.Active += queue.Active
			continue
		}
		if !id.Zero() {
			queue.ID = id.String()
		}
		merged[id] = &queue
		order = append(order, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range order {
		if queue := merged[id]; !id.Zero() || queue.Waiting+queue.Active > 0 {
			result.Queues = append(result.Queues, *queue)
		}
	}
	sort.SliceStable(result.Queues, func(i, j int) bool {
		a, b := result.Queues[i], result.Queues[j]
		if a.Waiting+a.Active != b.Waiting+b.Active {
			return a.Waiting+a.Active > b.Waiting+b.Active
		}
		return a.Name < b.Name
	})
	return nil
}

const acceptingSQL = `EXISTS(SELECT 1 FROM chat_sessions AS s JOIN agent_presence AS p ON p.token_hash = s.token_hash
	WHERE s.tenant_id = a.tenant_id AND s.actor_id = a.id AND s.expires_at > CURRENT_TIMESTAMP AND p.valid_until > CURRENT_TIMESTAMP)`

func (s *Service) liveAgents(ctx context.Context, target scope, result *LiveAgents) error {
	result.List = []LiveAgent{}
	where, args := target.where("a.tenant_id")
	if target.all {
		return s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(a.capacity), 0), COUNT(CASE WHEN `+acceptingSQL+` THEN 1 END),
			(SELECT COUNT(*) FROM conversations WHERE closed_at IS NULL AND agent_id IS NOT NULL)
			FROM actors AS a WHERE `+where+`a.role = 'agent' AND a.enabled`, args...).
			Scan(&result.Enabled, &result.Capacity, &result.Accepting, &result.ActiveConversations)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, COALESCE(sa.login_name, ''), COALESCE(sa.display_name, sa.login_name, ''),
		COALESCE(a.position, ''), a.capacity,
		(SELECT COUNT(*) FROM conversations AS c WHERE c.tenant_id = a.tenant_id AND c.agent_id = a.id AND c.closed_at IS NULL),
		`+acceptingSQL+`
		FROM actors AS a LEFT JOIN staff_accounts AS sa ON sa.tenant_id = a.tenant_id AND sa.actor_id = a.id
		WHERE `+where+`a.role = 'agent' AND a.enabled`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var agent LiveAgent
		if err := rows.Scan(&agent.ID, &agent.Login, &agent.Name, &agent.Position, &agent.Capacity, &agent.Active, &agent.Accepting); err != nil {
			return err
		}
		result.Enabled++
		result.Capacity += agent.Capacity
		result.ActiveConversations += agent.Active
		if agent.Accepting {
			result.Accepting++
		}
		result.List = append(result.List, agent)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	sort.SliceStable(result.List, func(i, j int) bool {
		a, b := result.List[i], result.List[j]
		if a.Active != b.Active {
			return a.Active > b.Active
		}
		return a.Login < b.Login
	})
	return nil
}

type onlineUser struct {
	tenant, id guid.ID
}

// survey returns realtime connections per replica and per user, keyed by
// tenant and actor. ok is false without realtime delivery.
func (s *Service) survey(ctx context.Context, prefix string) ([]realtime.NodeUsers, map[onlineUser]int, bool) {
	if s.status == nil {
		return nil, nil, false
	}
	surveyCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	nodes, err := s.status.Users(surveyCtx, prefix)
	if err != nil {
		return nil, nil, false
	}
	users := map[onlineUser]int{}
	for _, node := range nodes {
		for user, count := range node.Users {
			parts := strings.Split(user, ":")
			if len(parts) != 3 {
				continue
			}
			tenant, err1 := guid.Parse(parts[1])
			id, err2 := guid.Parse(parts[2])
			if err1 == nil && err2 == nil {
				users[onlineUser{tenant, id}] += count
			}
		}
	}
	return nodes, users, true
}

func (s *Service) liveUsers(ctx context.Context, target scope) (LiveUsers, map[guid.ID]bool, bool) {
	nodes, users, ok := s.survey(ctx, target.prefix())
	if !ok {
		return LiveUsers{}, nil, false
	}
	result := LiveUsers{Online: len(users), Replicas: len(nodes)}
	for _, node := range nodes {
		result.Connections += node.Connections
	}
	keys := make([]onlineUser, 0, len(users))
	for user := range users {
		keys = append(keys, user)
	}
	if len(keys) > maxClassifiedUser {
		sort.Slice(keys, func(i, j int) bool { return users[keys[i]] > users[keys[j]] })
		keys, result.Truncated = keys[:maxClassifiedUser], true
	}
	connected := map[guid.ID]bool{}
	for start := 0; start < len(keys); start += 500 {
		batch := keys[start:min(start+500, len(keys))]
		args := make([]any, 0, 2*len(batch))
		for _, user := range batch {
			args = append(args, user.tenant, user.id)
		}
		rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.role, COALESCE(ri.kind, '') FROM actors AS a
			LEFT JOIN requester_identities AS ri ON ri.tenant_id = a.tenant_id AND ri.actor_id = a.id
			WHERE (a.tenant_id, a.id) IN (`+strings.TrimSuffix(strings.Repeat("(?, ?),", len(batch)), ",")+`)`, args...)
		if err != nil {
			return LiveUsers{}, nil, false
		}
		for rows.Next() {
			var id guid.ID
			var role, kind string
			if rows.Scan(&id, &role, &kind) != nil {
				continue
			}
			switch {
			case role == "agent":
				result.Agents++
				connected[id] = true
			case kind == "customer":
				result.Customers++
			case kind == "merchant":
				result.Merchants++
			default:
				result.Guests++
			}
		}
		rows.Close()
	}
	return result, connected, true
}

// OverviewTotals sum every tenant.
type OverviewTotals struct {
	Tenants           int64   `json:"tenants"`
	Waiting           int64   `json:"waiting"`
	Active            int64   `json:"active"`
	Connections       int     `json:"connections"`
	Online            int     `json:"online"`
	MessagesPerSecond float64 `json:"messages_per_second"`
}

// OverviewTenant is one tenant's activity.
type OverviewTenant struct {
	Slug             string `json:"slug"`
	Name             string `json:"name"`
	Waiting          int64  `json:"waiting"`
	Active           int64  `json:"active"`
	AgentsConnected  int    `json:"agents_connected"`
	Online           int    `json:"online"`
	MessagesLastHour int64  `json:"messages_last_hour"`
}

// OverviewReplica is one replica's connections.
type OverviewReplica struct {
	Name        string `json:"name"`
	Connections int    `json:"connections"`
	Users       int    `json:"users"`
}

// OverviewDependency is a probe result.
type OverviewDependency struct {
	Name  string `json:"name"`
	Up    bool   `json:"up"`
	Error string `json:"error,omitempty"`
}

// OverviewOutbox is the realtime outbox backlog.
type OverviewOutbox struct {
	Pending       int64 `json:"pending"`
	OldestSeconds int64 `json:"oldest_seconds"`
}

// PlatformOverview is the operator's view of the whole platform.
type PlatformOverview struct {
	GeneratedAt  time.Time            `json:"generated_at"`
	Totals       OverviewTotals       `json:"totals"`
	Tenants      []OverviewTenant     `json:"tenants"`
	Replicas     []OverviewReplica    `json:"replicas"`
	Realtime     bool                 `json:"realtime"`
	Dependencies []OverviewDependency `json:"dependencies"`
	Outbox       OverviewOutbox       `json:"outbox"`
	GeoIP        []GeoFeed            `json:"geoip"`
}

const (
	maxOverviewTenants    = 100
	overviewCandidateRows = 500
)

func (s *Service) platformOverview(ctx context.Context, caller actor, query string) (PlatformOverview, error) {
	if err := s.requireOperator(ctx, caller); err != nil {
		return PlatformOverview{}, err
	}
	if len(query) > 64 || strings.ContainsAny(query, "%_\\") {
		return PlatformOverview{}, ErrInvalid
	}
	now := time.Now().UTC()
	overview := PlatformOverview{GeneratedAt: now, Tenants: []OverviewTenant{}, Replicas: []OverviewReplica{},
		Dependencies: []OverviewDependency{}, GeoIP: []GeoFeed{}}
	if err := s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM tenants),
		COUNT(CASE WHEN agent_id IS NULL THEN 1 END), COUNT(CASE WHEN agent_id IS NOT NULL THEN 1 END)
		FROM conversations WHERE closed_at IS NULL`).Scan(&overview.Totals.Tenants, &overview.Totals.Waiting, &overview.Totals.Active); err != nil {
		return PlatformOverview{}, err
	}
	var ids []guid.ID
	tenants := map[guid.ID]*OverviewTenant{}
	if pattern, ok := slugPrefix(query); ok {
		rows, err := s.db.QueryContext(ctx, `SELECT t.id, t.slug, t.display_name,
			COUNT(CASE WHEN c.id IS NOT NULL AND c.agent_id IS NULL THEN 1 END) AS waiting, COUNT(c.agent_id) AS active
			FROM tenants AS t LEFT JOIN conversations AS c ON c.tenant_id = t.id AND c.closed_at IS NULL
			WHERE t.slug LIKE ? GROUP BY t.id, t.slug, t.display_name
			ORDER BY COUNT(c.id) DESC, t.slug LIMIT ?`, pattern, overviewCandidateRows)
		if err != nil {
			return PlatformOverview{}, err
		}
		for rows.Next() {
			var id guid.ID
			var tenant OverviewTenant
			if err := rows.Scan(&id, &tenant.Slug, &tenant.Name, &tenant.Waiting, &tenant.Active); err != nil {
				rows.Close()
				return PlatformOverview{}, err
			}
			ids = append(ids, id)
			tenants[id] = &tenant
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return PlatformOverview{}, err
		}
	}

	var group sync.WaitGroup
	var nodes []realtime.NodeUsers
	var users map[onlineUser]int
	group.Go(func() {
		var ok bool
		nodes, users, ok = s.survey(ctx, "user:")
		overview.Realtime = ok
	})
	if counter := s.console.config.Messages; counter != nil {
		group.Go(func() {
			rateCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			keys := make([]string, len(ids))
			for i, id := range ids {
				keys[i] = id.String()
			}
			if counts, err := counter.LastHour(rateCtx, keys, now); err == nil {
				for _, id := range ids {
					tenants[id].MessagesLastHour = counts[id.String()]
				}
			}
			if rates, err := counter.Rates(rateCtx, realtime.AllTenants, now); err == nil {
				overview.Totals.MessagesPerSecond = rates.PerSecond
			}
		})
	}
	group.Go(func() { overview.Dependencies = s.probe(ctx) })
	if s.realtimeEnabled {
		group.Go(func() {
			_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*),
				COALESCE(GREATEST(0, TIMESTAMPDIFF(SECOND, MIN(enqueued_at), UTC_TIMESTAMP(6))), 0)
				FROM realtime_outbox`).Scan(&overview.Outbox.Pending, &overview.Outbox.OldestSeconds)
		})
	}
	if s.console.config.GeoIP != nil {
		overview.GeoIP = s.console.config.GeoIP()
	}
	group.Wait()

	if overview.Realtime {
		overview.Totals.Online = len(users)
		for _, node := range nodes {
			overview.Totals.Connections += node.Connections
			overview.Replicas = append(overview.Replicas, OverviewReplica{Name: node.Name, Connections: node.Connections, Users: len(node.Users)})
		}
		agents, err := s.agentIDs(ctx, ids)
		if err != nil {
			return PlatformOverview{}, err
		}
		for user := range users {
			if tenant, found := tenants[user.tenant]; found {
				tenant.Online++
				if agents[user] {
					tenant.AgentsConnected++
				}
			}
		}
	}
	for _, id := range ids {
		overview.Tenants = append(overview.Tenants, *tenants[id])
	}
	sort.SliceStable(overview.Tenants, func(i, j int) bool {
		a, b := overview.Tenants[i], overview.Tenants[j]
		if a.Waiting+a.Active != b.Waiting+b.Active {
			return a.Waiting+a.Active > b.Waiting+b.Active
		}
		if a.MessagesLastHour != b.MessagesLastHour {
			return a.MessagesLastHour > b.MessagesLastHour
		}
		return a.Slug < b.Slug
	})
	if len(overview.Tenants) > maxOverviewTenants {
		overview.Tenants = overview.Tenants[:maxOverviewTenants]
	}
	return overview, nil
}

func (s *Service) agentIDs(ctx context.Context, tenants []guid.ID) (map[onlineUser]bool, error) {
	agents := map[onlineUser]bool{}
	if len(tenants) == 0 {
		return agents, nil
	}
	args := make([]any, len(tenants))
	for i, id := range tenants {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT tenant_id, id FROM actors WHERE role = 'agent' AND enabled
		AND tenant_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(tenants)), ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var user onlineUser
		if err := rows.Scan(&user.tenant, &user.id); err != nil {
			return nil, err
		}
		agents[user] = true
	}
	return agents, rows.Err()
}

func (s *Service) probe(ctx context.Context) []OverviewDependency {
	names := make([]string, 0, len(s.console.config.Probes)+1)
	probes := map[string]func(context.Context) error{"mysql": s.db.PingContext}
	for name, probe := range s.console.config.Probes {
		probes[name] = probe
	}
	for name := range probes {
		names = append(names, name)
	}
	sort.Strings(names)
	results := make([]OverviewDependency, len(names))
	var group sync.WaitGroup
	for i, name := range names {
		group.Go(func() {
			probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			results[i] = OverviewDependency{Name: name, Up: true}
			if err := probes[name](probeCtx); err != nil {
				results[i].Up = false
				if errors.Is(err, context.DeadlineExceeded) {
					results[i].Error = "timeout"
				} else {
					results[i].Error = "unavailable"
				}
			}
		})
	}
	group.Wait()
	return results
}

// ErrSettingsUnavailable means the settings store is not configured.
var ErrSettingsUnavailable = errors.New("runtime settings are unavailable")

func (s *Service) settingsStore(ctx context.Context, caller actor) (*settings.Store, error) {
	if err := s.requireOperator(ctx, caller); err != nil {
		return nil, err
	}
	if s.console.config.Settings == nil {
		return nil, ErrSettingsUnavailable
	}
	return s.console.config.Settings, nil
}

func (s *Service) editor(ctx context.Context, caller actor) settings.Editor {
	editor := settings.Editor{ID: caller.id.Int64()}
	_ = s.db.QueryRowContext(ctx, "SELECT COALESCE(display_name, login_name) FROM staff_accounts WHERE tenant_id = ? AND actor_id = ?",
		caller.tenantID, caller.id).Scan(&editor.Login)
	return editor
}

// SettingChange is the body of a settings edit.
type SettingChange struct {
	Value    json.RawMessage `json:"value"`
	Revision string          `json:"revision" maxLength:"20"`
	Reason   string          `json:"reason" maxLength:"200"`
}
