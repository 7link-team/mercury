package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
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
	condition, conditionArgs := devicesAllowed(category)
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

// Target is one person a notification is for: someone the platform knows
// (sub, resolved by the caller to Actor; zero means unknown), or a bare
// phone number or email address for transactional messages.
type Target struct {
	Sub   string  `json:"sub,omitempty"`
	Org   string  `json:"org,omitempty"`
	Staff bool    `json:"staff,omitempty"`
	Phone string  `json:"phone,omitempty"`
	Email string  `json:"email,omitempty"`
	Actor guid.ID `json:"actor,omitempty"`
}

// TemplateRef names a registered template and its variables.
type TemplateRef struct {
	Key  string            `json:"key"`
	Vars map[string]string `json:"vars,omitempty"`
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
	Channels    []string
	Fallback    []string
	Content     Content
	Template    *TemplateRef
	Locale      string
	Targets     []Target
	Topic       string    // instead of Targets: everyone in this topic of the app
	Audience    string    // instead of Targets: customers or staff of the organization
	SendAt      time.Time // zero or past: now
}

// Sent answers a send. A repeated client_ref returns the first send.
type Sent struct {
	ID        guid.ID `json:"id"`
	ClientRef string  `json:"client_ref"`
	Duplicate bool    `json:"duplicate"`
	Queued    int     `json:"queued" doc:"Deliveries queued or, for the inbox, delivered: one per device, address or inbox"`
	Skipped   int     `json:"skipped" doc:"Deliveries not made: no device or address, switched off, suppressed or over a limit"`
	Scheduled bool    `json:"scheduled" doc:"Deliveries are queued later: at send_at, or in the background for topics and broadcasts; counts are then 0"`
}

// payload is what notify_notifications.payload stores.
type payload struct {
	Content
	Template string            `json:"template,omitempty"`
	Vars     map[string]string `json:"vars,omitempty"`
	Locale   string            `json:"locale,omitempty"`
	Audience string            `json:"audience,omitempty"`
}

const maxTargets = 100

// Channels a business notification can use.
var families = []string{"push", "inbox", "sms", "email", "whatsapp"}

func validRef(value string) bool {
	return value != "" && len(value) <= 64 && !strings.ContainsFunc(value, func(r rune) bool { return r < 33 || r > 126 })
}

func validChannels(channels, fallback []string) bool {
	all := append(append([]string{}, channels...), fallback...)
	if len(channels) == 0 || len(fallback) > 3 || len(dedupe(all)) != len(all) {
		return false
	}
	for _, channel := range all {
		if !slices.Contains(families, channel) {
			return false
		}
	}
	return true
}

func (r *Request) validate() bool {
	if !validRef(r.ClientRef) || !appPattern.MatchString(r.App) || !keyPattern.MatchString(r.Category) ||
		(r.Priority != "normal" && r.Priority != "high") || (r.CollapseKey != "" && !collapsePattern.MatchString(r.CollapseKey)) ||
		len(r.Targets) > maxTargets || !validChannels(r.Channels, r.Fallback) ||
		(len(r.Targets) == 0) == (r.Topic == "" && r.Audience == "") || (r.Topic != "" && r.Audience != "") ||
		(r.Topic != "" && !keyPattern.MatchString(r.Topic)) || (r.Audience != "" && !validAudience(r.Audience)) ||
		(!r.SendAt.IsZero() && r.SendAt.After(time.Now().Add(30*24*time.Hour))) ||
		(r.Locale != "" && !localePattern.MatchString(r.Locale)) {
		return false
	}
	if r.Template == nil {
		if !r.Content.validate() || slices.Contains(r.Channels, "sms") || slices.Contains(r.Channels, "whatsapp") ||
			slices.Contains(r.Fallback, "sms") || slices.Contains(r.Fallback, "whatsapp") {
			return false // SMS and WhatsApp send only registered templates
		}
	} else {
		extras := r.Content
		if len(extras.Title) > 0 || len(extras.Body) > 0 || extras.LocKey != "" || len(extras.LocArgs) > 0 ||
			!keyPattern.MatchString(r.Template.Key) || len(r.Template.Vars) > 20 {
			return false
		}
		extras.LocKey = "template"
		if !extras.validate() {
			return false
		}
		for name, value := range r.Template.Vars {
			if !variablePattern.MatchString(name) || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 200 ||
				strings.ContainsFunc(value, func(r rune) bool { return r < 32 && r != '\n' }) {
				return false
			}
		}
	}
	for i, target := range r.Targets {
		set := 0
		for _, value := range []string{target.Sub, target.Phone, target.Email} {
			if value != "" {
				set++
			}
		}
		if set != 1 {
			return false
		}
		if target.Phone != "" {
			phone, ok := NormalizePhone(target.Phone)
			if !ok {
				return false
			}
			r.Targets[i].Phone = phone
		}
		if target.Email != "" {
			email, ok := NormalizeEmail(target.Email)
			if !ok {
				return false
			}
			r.Targets[i].Email = email
		}
	}
	return true
}

// configured reports whether a channel has a provider.
func (s *Service) configured(channel, app string) bool {
	p := s.current()
	switch channel {
	case "push":
		_, found := p.apps[app]
		return found && p.enabled()
	case "inbox":
		return true
	case "sms":
		return len(p.sms) > 0
	case "email":
		return p.email != nil
	case "whatsapp":
		return p.whatsapp != nil
	}
	return false
}

// Send stores a business notification and queues its deliveries: one per
// device, address or inbox of each known target, or a skipped record saying
// why there is none. Fallback channels are tried, in order, for people no
// earlier channel reached.
func (s *Service) Send(ctx context.Context, r Request, origin Origin) (Sent, error) {
	if r.App == "" {
		r.App = "default"
	}
	if r.Priority == "" {
		r.Priority = "normal"
	}
	if len(r.Channels) == 0 {
		r.Channels = []string{"push"}
	}
	ttl := 86400
	if r.TTLSeconds != nil {
		ttl = *r.TTLSeconds
	}
	if ttl < 0 || ttl > 604800 || !r.validate() {
		return Sent{}, ErrInvalid
	}
	for _, channel := range append(append([]string{}, r.Channels...), r.Fallback...) {
		if !s.configured(channel, r.App) {
			if channel == "push" && s.Enabled() {
				return Sent{}, ErrInvalid // an app that is not configured
			}
			return Sent{}, ErrUnavailable
		}
	}
	stored := payload{Content: r.Content, Locale: r.Locale, Audience: r.Audience}
	if r.Template != nil {
		stored.Template, stored.Vars = r.Template.Key, r.Template.Vars
	}
	body, err := json.Marshal(stored)
	if err != nil || len(body) > 8000 {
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
	policy, err := s.PolicyFor(ctx, tx, r.Tenant)
	if err != nil {
		return Sent{}, err
	}
	if policy.SendsPerMinute != nil {
		var recent int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM notify_notifications WHERE tenant_id = ?
			AND created_at > UTC_TIMESTAMP(6) - INTERVAL 1 MINUTE`, r.Tenant).Scan(&recent); err != nil {
			return Sent{}, err
		}
		if recent >= *policy.SendsPerMinute {
			return Sent{}, ErrRateLimited
		}
	}
	for _, target := range r.Targets {
		if (target.Phone != "" || target.Email != "") && category.Kind != "transactional" {
			return Sent{}, ErrInvalid // marketing goes only to people who can switch it off
		}
	}
	if r.Template != nil {
		for _, channel := range append(append([]string{}, r.Channels...), r.Fallback...) {
			t, err := s.templateFor(ctx, tx, r.Tenant, r.Template.Key, channel, "")
			if err == nil && t == nil && channel == "inbox" {
				t, err = s.templateFor(ctx, tx, r.Tenant, r.Template.Key, "push", "")
			}
			if err != nil {
				return Sent{}, err
			}
			if t == nil {
				return Sent{}, ErrInvalid
			}
		}
	}
	now := time.Now().UTC()
	sendAt := now
	if r.SendAt.After(now) {
		sendAt = r.SendAt.UTC()
	}
	expires := sendAt.Add(time.Duration(ttl) * time.Second)
	kind := targetKind(r)
	// Scheduled sends, topics and broadcasts are fanned out by the worker.
	deferred := kind != "actors" || sendAt.After(now.Add(time.Second))
	var fanout any = now
	if deferred {
		fanout = nil
	}
	var targetJSON any = string(targets)
	if kind != "actors" {
		targetJSON = nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notify_notifications (tenant_id, id, client_ref, app_id, category_key, kind,
		target_kind, topic, targets, target_count, priority, collapse_key, channels, fallback, template_key, payload, send_at, expires_at,
		fanout_at, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Tenant, id, r.ClientRef, r.App, r.Category, category.Kind, kind, nullable(r.Topic), targetJSON, len(r.Targets), r.Priority,
		nullable(r.CollapseKey), strings.Join(r.Channels, ","), nullable(strings.Join(r.Fallback, ",")), nullable(stored.Template),
		string(body), sendAt, expires, fanout, now, origin.By); err != nil {
		var mysqlError *mysql.MySQLError
		if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
			tx.Rollback()
			return s.existing(ctx, r.Tenant, r.ClientRef)
		}
		return Sent{}, err
	}
	n := &notification{tenant: r.Tenant, id: id, app: r.App, category: category, channels: r.Channels, fallback: r.Fallback,
		payload: stored, expires: expires}
	var people []person
	for i, target := range r.Targets {
		if !target.Actor.Zero() || target.Phone != "" || target.Email != "" {
			people = append(people, person{index: i, actor: target.Actor, phone: target.Phone, email: target.Email})
		}
	}
	sent := Sent{ID: id, ClientRef: r.ClientRef, Scheduled: deferred}
	if !deferred {
		if err := s.queueStep(ctx, tx, n, people, 0, &sent); err != nil {
			return Sent{}, err
		}
	}
	if err := writeAudit(ctx, tx, r.Tenant, origin, "notification", id.String(), "create", nil, map[string]any{
		"client_ref": r.ClientRef, "app": r.App, "category": r.Category, "targets": len(r.Targets), "channels": r.Channels,
		"fallback": r.Fallback, "template": stored.Template, "topic": r.Topic, "audience": r.Audience, "send_at": sendAt,
		"queued": sent.Queued, "skipped": sent.Skipped}); err != nil {
		return Sent{}, err
	}
	return sent, tx.Commit()
}

// notification is a stored business notification, as fan-out needs it.
type notification struct {
	tenant, id         guid.ID
	app                string
	category           Category
	channels, fallback []string
	payload            payload
	expires            time.Time
}

// person is one known target: a person, or a bare address.
type person struct {
	index        int
	actor        guid.ID
	phone, email string
}

type delivery struct {
	actor                      guid.ID
	channel, app, installation string
	hash                       []byte
	hint                       sql.NullString
	index, step                int
	endpoint, locale           string
	provider, region           string
	state, reason              string
}

// queueStep queues one step for people: step 0 uses the notification's
// channels, step n its nth fallback. People it reaches nobody for move on to
// the next step at once.
func (s *Service) queueStep(ctx context.Context, tx *sql.Tx, n *notification, people []person, step int, sent *Sent) error {
	channels := n.channels
	if step > 0 {
		channels = n.fallback[step-1 : step]
	}
	policy, err := s.PolicyFor(ctx, tx, n.tenant)
	if err != nil {
		return err
	}
	var rows []delivery
	for _, channel := range channels {
		var found []delivery
		var err error
		switch channel {
		case "push":
			found, err = s.pushDeliveries(ctx, tx, n, people)
		case "inbox":
			found, err = s.inboxDeliveries(ctx, tx, n, people)
		default:
			found, err = s.addressDeliveries(ctx, tx, n, people, channel, policy)
		}
		if err != nil {
			return err
		}
		for i := range found {
			found[i].step = step
		}
		rows = append(rows, found...)
	}
	if err := s.capped(ctx, tx, n, policy, rows); err != nil {
		return err
	}
	reached := map[int64]bool{}
	for _, d := range rows {
		// The inbox is passive: it never counts as reaching someone.
		if d.state != "skipped" && d.channel != "inbox" {
			reached[personKey(d.index, d.actor)] = true
		}
	}
	for _, d := range rows {
		if d.state == "skipped" {
			sent.Skipped++
		} else {
			sent.Queued++
		}
	}
	if err := insertDeliveries(ctx, tx, n, rows); err != nil {
		return err
	}
	if step >= len(n.fallback) {
		return nil
	}
	var next []person
	for _, p := range people {
		if !reached[personKey(p.index, p.actor)] {
			next = append(next, p)
		}
	}
	if len(next) == 0 {
		return nil
	}
	return s.queueStep(ctx, tx, n, next, step+1, sent)
}

// personKey identifies a person within one notification: their target
// position, or for topics and broadcasts their actor.
func personKey(index int, actor guid.ID) int64 {
	if index >= 0 {
		return int64(index)
	}
	return -int64(actor)
}

func knownActors(people []person) ([]any, map[guid.ID][]int) {
	var actors []any
	indexes := map[guid.ID][]int{}
	for _, p := range people {
		if p.actor.Zero() {
			continue
		}
		if indexes[p.actor] == nil {
			actors = append(actors, p.actor)
		}
		indexes[p.actor] = append(indexes[p.actor], p.index)
	}
	return actors, indexes
}

func (s *Service) pushDeliveries(ctx context.Context, tx *sql.Tx, n *notification, people []person) ([]delivery, error) {
	var out []delivery
	actors, indexes := knownActors(people)
	for _, p := range people {
		if p.actor.Zero() {
			out = append(out, delivery{index: p.index, state: "skipped", reason: "no_endpoint"})
		}
	}
	if len(actors) == 0 {
		return out, nil
	}
	filter, filterArgs := pairFilter("d", s.channels("apns", "fcm"))
	condition, conditionArgs := devicesAllowed(n.category)
	args := append(append([]any{}, conditionArgs...), n.tenant, n.app)
	args = append(append(args, actors...), filterArgs...)
	rows, err := tx.QueryContext(ctx, `SELECT d.actor_id, d.platform, d.app_id, d.installation_id, d.device_token_hash,
		IF(LENGTH(d.device_token) >= 12, RIGHT(CAST(d.device_token AS CHAR CHARACTER SET ascii), 4), NULL), `+condition+`
		FROM notify_devices d JOIN actors a ON a.tenant_id = d.tenant_id AND a.id = d.actor_id
		WHERE d.tenant_id = ? AND d.app_id = ? AND d.actor_id IN (?`+strings.Repeat(", ?", len(actors)-1)+`)
		AND d.expires_at > UTC_TIMESTAMP(6) AND a.enabled AND `+filter+` ORDER BY d.actor_id`, args...)
	if err != nil {
		return nil, err
	}
	optedOut := map[guid.ID]bool{}
	reached := map[guid.ID]bool{}
	for rows.Next() {
		var d delivery
		var ok bool
		if err := rows.Scan(&d.actor, &d.channel, &d.app, &d.installation, &d.hash, &d.hint, &ok); err != nil {
			rows.Close()
			return nil, err
		}
		if !ok {
			optedOut[d.actor] = true
			continue
		}
		d.state = "queued"
		reached[d.actor] = true
		for _, index := range indexes[d.actor] {
			d.index = index
			out = append(out, d)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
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
		for _, index := range indexes[actor] {
			out = append(out, delivery{actor: actor, index: index, state: "skipped", reason: reason})
		}
	}
	return out, nil
}

// permits evaluates allowed for one person.
func (s *Service) permits(ctx context.Context, q execer, c Category, family string, tenant, actor guid.ID, app string) (bool, error) {
	condition, args := allowed(c, family, "?", "?", "?")
	// allowed's placeholders run: person, key, default, then person again for marketing.
	var full []any
	if !c.Locked {
		full = append([]any{tenant, actor, app}, args...)
		if c.Kind == "marketing" {
			full = append(full, tenant, actor, app)
		}
	}
	var ok bool
	err := q.QueryRowContext(ctx, `SELECT `+condition+` FROM actors WHERE tenant_id = ? AND id = ? AND enabled`,
		append(full, tenant, actor)...).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

func (s *Service) inboxDeliveries(ctx context.Context, tx *sql.Tx, n *notification, people []person) ([]delivery, error) {
	var out []delivery
	body, err := json.Marshal(n.payload)
	if err != nil {
		return nil, err
	}
	done := map[guid.ID]bool{}
	for _, p := range people {
		d := delivery{actor: p.actor, index: p.index, channel: "inbox", app: n.app, state: "skipped", reason: "no_endpoint"}
		if !p.actor.Zero() {
			ok, err := s.permits(ctx, tx, n.category, "inbox", n.tenant, p.actor, n.app)
			if err != nil {
				return nil, err
			}
			d.reason = "opted_out"
			if ok {
				d.state, d.reason = "delivered", ""
				if !done[p.actor] {
					done[p.actor] = true
					if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO notify_inbox (tenant_id, actor_id, notification_id, app_id,
						category_key, payload) VALUES (?, ?, ?, ?, ?, ?)`, n.tenant, p.actor, n.id, n.app, n.category.Key, string(body)); err != nil {
						return nil, err
					}
					if err := bumpUsage(ctx, tx, n.tenant, "inbox", "", "", "delivered", 0); err != nil {
						return nil, err
					}
				}
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// addressDeliveries queues SMS, email or WhatsApp to a target's own address
// or the contact the platform registered for the person.
func (s *Service) addressDeliveries(ctx context.Context, tx *sql.Tx, n *notification, people []person, channel string, policy Policy) ([]delivery, error) {
	kind := "phone"
	if channel == "email" {
		kind = "email"
	}
	var out []delivery
	counted := map[string]int{}
	smsLeft := -1
	if channel == "sms" && policy.SMSDaily != nil {
		var today int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM notify_deliveries WHERE tenant_id = ? AND created_at >= UTC_DATE()
			AND channel = 'sms' AND state <> 'skipped'`, n.tenant).Scan(&today); err != nil {
			return nil, err
		}
		smsLeft = max(*policy.SMSDaily-today, 0)
	}
	for _, p := range people {
		d := delivery{actor: p.actor, index: p.index, channel: channel, state: "skipped", reason: "no_endpoint"}
		address, locale := p.phone, n.payload.Locale
		if kind == "email" {
			address = p.email
		}
		if !p.actor.Zero() {
			var contact, contactLocale sql.NullString
			err := tx.QueryRowContext(ctx, `SELECT c.address, c.locale FROM notify_contacts c JOIN actors a ON a.tenant_id = c.tenant_id
				AND a.id = c.actor_id WHERE c.tenant_id = ? AND c.actor_id = ? AND c.kind = ? AND a.enabled`, n.tenant, p.actor, kind).
				Scan(&contact, &contactLocale)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			address = contact.String
			if contactLocale.Valid {
				locale = contactLocale.String
			}
		}
		if address == "" {
			out = append(out, d)
			continue
		}
		hash := addressHash(address)
		d.hash, d.hint = hash, sql.NullString{String: addressHint(address), Valid: addressHint(address) != ""}
		if !p.actor.Zero() {
			ok, err := s.permits(ctx, tx, n.category, channel, n.tenant, p.actor, n.app)
			if err != nil {
				return nil, err
			}
			if !ok {
				d.reason = "opted_out"
				out = append(out, d)
				continue
			}
		}
		condition, args := suppressedSQL("?", channel, n.category.Kind)
		var suppressed bool
		if err := tx.QueryRowContext(ctx, `SELECT `+condition, append([]any{n.tenant}, append(args, hash)...)...).Scan(&suppressed); err != nil {
			return nil, err
		}
		if suppressed {
			d.reason = "suppressed"
			out = append(out, d)
			continue
		}
		var recent int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM notify_deliveries WHERE endpoint_hash = ? AND channel = ?
			AND created_at > UTC_TIMESTAMP(6) - INTERVAL 1 HOUR AND state <> 'skipped'`, hash, channel).Scan(&recent); err != nil {
			return nil, err
		}
		key := channel + string(hash)
		if recent+counted[key] >= s.limits().AddressHourly {
			d.reason = "rate_limited"
			out = append(out, d)
			continue
		}
		if channel == "sms" {
			d.provider, d.region = s.route(address)
			if d.provider == "" {
				d.reason = "no_route"
				out = append(out, d)
				continue
			}
			if smsLeft == 0 {
				d.reason = "tenant_cap"
				out = append(out, d)
				continue
			}
			smsLeft--
		}
		counted[key]++
		d.state, d.reason, d.endpoint, d.locale = "queued", "", address, locale
		out = append(out, d)
	}
	return out, nil
}

func insertDeliveries(ctx context.Context, tx *sql.Tx, n *notification, rows []delivery) error {
	for start := 0; start < len(rows); start += 200 {
		batch := rows[start:min(start+200, len(rows))]
		var sqlText strings.Builder
		values := make([]any, 0, 19*len(batch))
		sqlText.WriteString(`INSERT INTO notify_deliveries (tenant_id, actor_id, channel, app_id, installation_id, endpoint_hash,
			endpoint_hint, notification_id, target_index, step, endpoint, locale, provider, region, state, reason, expires_at,
			available_at, finished_at) VALUES `)
		for i, d := range batch {
			if i > 0 {
				sqlText.WriteString(", ")
			}
			sqlText.WriteString(`(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, IF(? = 'queued', UTC_TIMESTAMP(6), NULL),
				IF(? = 'queued', NULL, UTC_TIMESTAMP(6)))`)
			var actor, index any
			if !d.actor.Zero() {
				actor = d.actor
			}
			if d.index >= 0 {
				index = d.index
			}
			endpoint := any(nil)
			if d.state == "queued" {
				endpoint = nullable(d.endpoint)
			}
			values = append(values, n.tenant, actor, nullable(d.channel), nullable(d.app), nullable(d.installation), d.hash, d.hint,
				n.id, index, d.step, endpoint, nullable(d.locale), nullable(d.provider), nullable(d.region), d.state,
				nullable(d.reason), n.expires, d.state, d.state)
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
	err := s.db.QueryRowContext(ctx, `SELECT n.id, COALESCE(SUM(d.state <> 'skipped'), 0), COALESCE(SUM(d.state = 'skipped'), 0)
		FROM notify_notifications n LEFT JOIN notify_deliveries d ON d.tenant_id = n.tenant_id AND d.notification_id = n.id
		WHERE n.tenant_id = ? AND n.client_ref = ? GROUP BY n.id`, tenant, ref).Scan(&sent.ID, &sent.Queued, &sent.Skipped)
	if errors.Is(err, sql.ErrNoRows) {
		return Sent{}, ErrConflict
	}
	return sent, err
}
