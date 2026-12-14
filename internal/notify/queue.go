package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"sevenlink.im/pkg/guid"
)

// IM deliveries are worth sending for this long after the message.
const messageLifetime = 15 * time.Minute

const deviceColumns = `d.tenant_id, d.actor_id, d.platform, d.app_id, d.installation_id, d.device_token_hash,
	IF(LENGTH(d.device_token) >= 12, RIGHT(CAST(d.device_token AS CHAR CHARACTER SET ascii), 4), NULL)`

// QueueMessage queues a new-message alert for every device of the recipient,
// in the transaction that stores the message.
func (s *Service) QueueMessage(ctx context.Context, tx *sql.Tx, tenant, recipient, conversation guid.ID, sequence int64) error {
	expires := time.Now().UTC().Add(messageLifetime)
	return s.queueIM(ctx, tx, tenant, recipient, Category{Key: CategoryMessage, Kind: "transactional", DefaultEnabled: true},
		[]string{"apns", "fcm"}, "conversation_id, message_seq", []any{conversation, sequence}, expires)
}

// QueueCall queues an incoming-call alert, valid until the call stops ringing.
func (s *Service) QueueCall(ctx context.Context, tx *sql.Tx, tenant, callee, conversation, call guid.ID, deadline time.Time) error {
	return s.queueIM(ctx, tx, tenant, callee, Category{Key: CategoryCall, Kind: "transactional", DefaultEnabled: true, Locked: true},
		[]string{"pushkit", "fcm"}, "conversation_id, call_id", []any{conversation, call}, deadline)
}

func (s *Service) queueIM(ctx context.Context, tx *sql.Tx, tenant, actor guid.ID, category Category, channels []string,
	columns string, values []any, expires time.Time) error {
	if actor.Zero() {
		return nil
	}
	pairs := s.channels(channels...)
	if len(pairs) == 0 {
		return nil
	}
	filter, filterArgs := pairFilter("d", pairs)
	condition, conditionArgs := allowed(category)
	args := append(append([]any{}, values...), expires, tenant, actor)
	args = append(append(args, filterArgs...), conditionArgs...)
	_, err := tx.ExecContext(ctx, `INSERT INTO notify_deliveries (tenant_id, actor_id, channel, app_id, installation_id,
		endpoint_hash, endpoint_hint, `+columns+`, expires_at)
		SELECT `+deviceColumns+`, ?, ?, ? FROM notify_devices d JOIN actors a ON a.tenant_id = d.tenant_id AND a.id = d.actor_id
		WHERE d.tenant_id = ? AND d.actor_id = ? AND d.expires_at > UTC_TIMESTAMP(6) AND a.enabled
		AND `+filter+` AND `+condition, args...)
	return err
}

// Content is what a business notification shows. Either title and body
// (text per locale) or loc_key, which the app translates itself.
type Content struct {
	Title   map[string]string `json:"title,omitempty" doc:"Title per locale, such as {\"zh-CN\": …, \"en-US\": …, \"ms-MY\": …}; up to 100 characters each."`
	Body    map[string]string `json:"body,omitempty" doc:"Text per locale; up to 1000 characters each."`
	LocKey  string            `json:"loc_key,omitempty" doc:"A string key the app localizes, instead of title and body."`
	LocArgs []string          `json:"loc_args,omitempty" doc:"Arguments for loc_key; up to 10 of 100 characters."`
	Link    string            `json:"link,omitempty" doc:"Where a tap leads, such as app://orders/1029 or an https URL."`
	Data    map[string]string `json:"data,omitempty" doc:"Up to 20 extra values passed to the app."`
	Badge   *int              `json:"badge,omitempty" doc:"App icon badge, 0 to 9999."`
	Sound   string            `json:"sound,omitempty"`
	Image   string            `json:"image,omitempty" doc:"An https image URL."`
}

var (
	locKeyPattern   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	dataKeyPattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
	collapsePattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)
	soundPattern    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

func (c Content) validate() bool {
	text := len(c.Title) > 0 || len(c.Body) > 0
	if text == (c.LocKey != "") || (text && (!validLocalized(c.Title, true, 100) || !validLocalized(c.Body, true, 1000))) {
		return false
	}
	if c.LocKey != "" && (!locKeyPattern.MatchString(c.LocKey) || len(c.LocArgs) > 10) {
		return false
	}
	for _, arg := range c.LocArgs {
		if !utf8.ValidString(arg) || utf8.RuneCountInString(arg) > 100 {
			return false
		}
	}
	if c.Link != "" {
		link, err := url.Parse(c.Link)
		if err != nil || len(c.Link) > 2048 || link.Scheme == "" || strings.ContainsAny(c.Link, " \r\n") ||
			strings.EqualFold(link.Scheme, "javascript") || strings.EqualFold(link.Scheme, "data") {
			return false
		}
	}
	if len(c.Data) > 20 {
		return false
	}
	for key, value := range c.Data {
		if !dataKeyPattern.MatchString(key) || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 500 {
			return false
		}
	}
	if c.Badge != nil && (*c.Badge < 0 || *c.Badge > 9999) {
		return false
	}
	if c.Sound != "" && !soundPattern.MatchString(c.Sound) {
		return false
	}
	if c.Image != "" {
		image, err := url.Parse(c.Image)
		if err != nil || image.Scheme != "https" || image.Host == "" || len(c.Image) > 2048 {
			return false
		}
	}
	return true
}

// Target is one person a notification is for. Actor is resolved by the
// caller from the platform's subject; zero means unknown.
type Target struct {
	Sub   string  `json:"sub"`
	Org   string  `json:"org,omitempty"`
	Staff bool    `json:"staff,omitempty"`
	Actor guid.ID `json:"actor,omitempty"`
}

// Request is a business notification to up to 100 people.
type Request struct {
	Tenant      guid.ID
	ClientRef   string
	App         string
	Category    string
	Priority    string
	CollapseKey string
	TTLSeconds  *int
	Content     Content
	Targets     []Target
}

// Sent answers a send. A repeated client_ref returns the first send.
type Sent struct {
	ID        guid.ID `json:"id"`
	ClientRef string  `json:"client_ref"`
	Duplicate bool    `json:"duplicate"`
	Queued    int     `json:"queued" doc:"Deliveries queued, one per device"`
	Skipped   int     `json:"skipped" doc:"People without a device, or who switched this category off"`
}

const maxTargets = 100

func validRef(value string) bool {
	return value != "" && len(value) <= 64 && !strings.ContainsFunc(value, func(r rune) bool { return r < 33 || r > 126 })
}

// Send stores a business notification and queues one delivery per device of
// each known target, or a skipped record for people who cannot get it.
func (s *Service) Send(ctx context.Context, r Request, origin Origin) (Sent, error) {
	if r.App == "" {
		r.App = "default"
	}
	if r.Priority == "" {
		r.Priority = "normal"
	}
	ttl := 86400
	if r.TTLSeconds != nil {
		ttl = *r.TTLSeconds
	}
	if !validRef(r.ClientRef) || !appPattern.MatchString(r.App) || !keyPattern.MatchString(r.Category) ||
		(r.Priority != "normal" && r.Priority != "high") || (r.CollapseKey != "" && !collapsePattern.MatchString(r.CollapseKey)) ||
		ttl < 0 || ttl > 604800 || len(r.Targets) == 0 || len(r.Targets) > maxTargets || !r.Content.validate() {
		return Sent{}, ErrInvalid
	}
	if !s.Enabled() {
		return Sent{}, ErrUnavailable
	}
	if !s.HasApp(r.App) {
		return Sent{}, ErrInvalid
	}
	payload, err := json.Marshal(r.Content)
	if err != nil || len(payload) > 8000 {
		return Sent{}, ErrInvalid
	}
	targets, err := json.Marshal(r.Targets)
	if err != nil {
		return Sent{}, err
	}
	id, err := s.nextID()
	if err != nil {
		return Sent{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Sent{}, err
	}
	defer tx.Rollback()
	category, err := s.category(ctx, tx, r.Tenant, r.App, r.Category)
	if err != nil {
		return Sent{}, err
	}
	if category.Disabled {
		return Sent{}, ErrInvalid
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO notify_notifications (tenant_id, id, client_ref, app_id, category_key, kind,
		target_kind, targets, target_count, priority, collapse_key, payload, send_at, expires_at, fanout_at, created_at, created_by)
		VALUES (?, ?, ?, ?, ?, ?, 'actors', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.Tenant, id, r.ClientRef, r.App, r.Category, category.Kind,
		string(targets), len(r.Targets), r.Priority, nullable(r.CollapseKey), string(payload), now, now.Add(time.Duration(ttl)*time.Second),
		now, now, origin.By); err != nil {
		var mysqlError *mysql.MySQLError
		if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
			tx.Rollback()
			return s.existing(ctx, r.Tenant, r.ClientRef)
		}
		return Sent{}, err
	}
	sent := Sent{ID: id, ClientRef: r.ClientRef}
	if err := s.fanOut(ctx, tx, r, category, id, now.Add(time.Duration(ttl)*time.Second), &sent); err != nil {
		return Sent{}, err
	}
	if err := writeAudit(ctx, tx, r.Tenant, origin, "notification", id.String(), "create", nil, map[string]any{
		"client_ref": r.ClientRef, "app": r.App, "category": r.Category, "targets": len(r.Targets),
		"queued": sent.Queued, "skipped": sent.Skipped}); err != nil {
		return Sent{}, err
	}
	return sent, tx.Commit()
}

type delivery struct {
	actor                      guid.ID
	channel, app, installation string
	hash                       []byte
	hint                       sql.NullString
	state, reason              string
}

func (s *Service) fanOut(ctx context.Context, tx *sql.Tx, r Request, category Category, id guid.ID, expires time.Time, sent *Sent) error {
	var actors []any
	seen := map[guid.ID]bool{}
	for _, target := range r.Targets {
		if !target.Actor.Zero() && !seen[target.Actor] {
			seen[target.Actor] = true
			actors = append(actors, target.Actor)
		}
	}
	if len(actors) == 0 {
		return nil
	}
	filter, filterArgs := pairFilter("d", s.channels("apns", "fcm"))
	condition, conditionArgs := allowed(category)
	args := append(append([]any{}, conditionArgs...), r.Tenant, r.App)
	args = append(append(args, actors...), filterArgs...)
	rows, err := tx.QueryContext(ctx, `SELECT d.actor_id, d.platform, d.app_id, d.installation_id, d.device_token_hash,
		IF(LENGTH(d.device_token) >= 12, RIGHT(CAST(d.device_token AS CHAR CHARACTER SET ascii), 4), NULL), `+condition+`
		FROM notify_devices d JOIN actors a ON a.tenant_id = d.tenant_id AND a.id = d.actor_id
		WHERE d.tenant_id = ? AND d.app_id = ? AND d.actor_id IN (?`+strings.Repeat(", ?", len(actors)-1)+`)
		AND d.expires_at > UTC_TIMESTAMP(6) AND a.enabled AND `+filter+` ORDER BY d.actor_id`, args...)
	if err != nil {
		return err
	}
	var queued []delivery
	optedOut := map[guid.ID]bool{}
	reached := map[guid.ID]bool{}
	for rows.Next() {
		var d delivery
		var ok bool
		if err := rows.Scan(&d.actor, &d.channel, &d.app, &d.installation, &d.hash, &d.hint, &ok); err != nil {
			rows.Close()
			return err
		}
		if !ok {
			optedOut[d.actor] = true
			continue
		}
		d.state = "queued"
		reached[d.actor] = true
		queued = append(queued, d)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, value := range actors {
		actor := value.(guid.ID)
		if reached[actor] {
			continue
		}
		reason := "no_endpoint"
		if optedOut[actor] {
			reason = "opted_out"
		}
		queued = append(queued, delivery{actor: actor, state: "skipped", reason: reason})
		sent.Skipped++
	}
	sent.Queued = len(queued) - sent.Skipped
	for start := 0; start < len(queued); start += 200 {
		batch := queued[start:min(start+200, len(queued))]
		var sqlText strings.Builder
		values := make([]any, 0, 11*len(batch))
		sqlText.WriteString(`INSERT INTO notify_deliveries (tenant_id, actor_id, channel, app_id, installation_id, endpoint_hash,
			endpoint_hint, notification_id, state, reason, expires_at, available_at, finished_at) VALUES `)
		for i, d := range batch {
			if i > 0 {
				sqlText.WriteString(", ")
			}
			sqlText.WriteString("(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, IF(? = 'queued', UTC_TIMESTAMP(6), NULL), IF(? = 'queued', NULL, UTC_TIMESTAMP(6)))")
			values = append(values, r.Tenant, d.actor, nullable(d.channel), nullable(d.app), nullable(d.installation), d.hash, d.hint,
				id, d.state, nullable(d.reason), expires, d.state, d.state)
		}
		if _, err := tx.ExecContext(ctx, sqlText.String(), values...); err != nil {
			return err
		}
	}
	return nil
}

// existing answers a repeated client_ref with the first send.
func (s *Service) existing(ctx context.Context, tenant guid.ID, ref string) (Sent, error) {
	sent := Sent{ClientRef: ref, Duplicate: true}
	// Recipients skipped when queuing never had a channel.
	err := s.db.QueryRowContext(ctx, `SELECT n.id, COALESCE(SUM(d.channel IS NOT NULL), 0), COALESCE(SUM(d.channel IS NULL), 0)
		FROM notify_notifications n LEFT JOIN notify_deliveries d ON d.tenant_id = n.tenant_id AND d.notification_id = n.id
		WHERE n.tenant_id = ? AND n.client_ref = ? GROUP BY n.id`, tenant, ref).Scan(&sent.ID, &sent.Queued, &sent.Skipped)
	if errors.Is(err, sql.ErrNoRows) {
		return Sent{}, ErrConflict
	}
	return sent, err
}
