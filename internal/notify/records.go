package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"sevenlink.im/pkg/guid"
)

// Scope limits records to one organization, or every one for the operator.
type Scope struct {
	Tenant guid.ID
	All    bool
}

func (s Scope) where(column string) (string, []any) {
	if s.All {
		return "TRUE", nil
	}
	return column + " = ?", []any{s.Tenant}
}

// Filter narrows a record list. Zero values do not filter.
type Filter struct {
	From, To     time.Time
	Category     string
	State        string
	Channel      string
	Source       string
	Entity       string
	Actor        guid.ID
	Notification guid.ID
	Cursor       string
	Limit        int
}

// Page is one page of records, newest first; Next continues it.
type Page[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next,omitempty"`
}

func (f *Filter) limit() int {
	if f.Limit <= 0 || f.Limit > 100 {
		return 50
	}
	return f.Limit
}

// cursor parses "<unix microseconds>.<id>" from a previous page.
func (f *Filter) cursor() (time.Time, int64, bool, error) {
	if f.Cursor == "" {
		return time.Time{}, 0, false, nil
	}
	at, id, ok := strings.Cut(f.Cursor, ".")
	micros, err1 := strconv.ParseInt(at, 10, 64)
	number, err2 := strconv.ParseInt(id, 10, 64)
	if !ok || err1 != nil || err2 != nil || micros < 0 || number < 0 {
		return time.Time{}, 0, false, ErrInvalid
	}
	return time.UnixMicro(micros).UTC(), number, true, nil
}

func nextCursor(at time.Time, id int64) string {
	return strconv.FormatInt(at.UnixMicro(), 10) + "." + strconv.FormatInt(id, 10)
}

// conditions renders the shared time and cursor conditions on a table alias.
func (f *Filter) conditions(alias, timeColumn string) ([]string, []any, error) {
	var where []string
	var args []any
	if !f.From.IsZero() {
		where, args = append(where, alias+"."+timeColumn+" >= ?"), append(args, f.From.UTC())
	}
	if !f.To.IsZero() {
		where, args = append(where, alias+"."+timeColumn+" < ?"), append(args, f.To.UTC())
	}
	at, id, ok, err := f.cursor()
	if err != nil {
		return nil, nil, err
	}
	if ok {
		where = append(where, "("+alias+"."+timeColumn+", "+alias+".id) < (?, ?)")
		args = append(args, at, id)
	}
	return where, args, nil
}

// DeliveryRecord is one delivery to one device, or a skipped recipient.
type DeliveryRecord struct {
	ID             int64      `json:"id"`
	Tenant         string     `json:"tenant"`
	Source         string     `json:"source" enum:"im_message,im_call,business"`
	NotificationID guid.ID    `json:"notification_id,omitempty"`
	ConversationID guid.ID    `json:"conversation_id,omitempty"`
	Sequence       int64      `json:"sequence,omitempty"`
	CallID         guid.ID    `json:"call_id,omitempty"`
	ActorID        guid.ID    `json:"actor_id,omitempty"`
	Channel        string     `json:"channel,omitempty"`
	App            string     `json:"app,omitempty"`
	Installation   string     `json:"installation_id,omitempty"`
	EndpointHint   string     `json:"endpoint_hint,omitempty" doc:"Last four characters of the device token or phone number, or the email domain"`
	TargetIndex    *int       `json:"target_index,omitempty" doc:"Position of the target in the notification's list"`
	Step           int        `json:"step" doc:"0 for the notification's channels, n for its nth fallback channel"`
	Provider       string     `json:"provider,omitempty" doc:"SMS provider name from the configuration"`
	Region         string     `json:"region,omitempty" doc:"Dialing prefix the SMS route matched"`
	Segments       int        `json:"segments,omitempty" doc:"SMS parts sent"`
	State          string     `json:"state" enum:"queued,accepted,delivered,rejected,invalid_endpoint,expired,skipped,canceled"`
	Reason         string     `json:"reason,omitempty"`
	Attempts       int        `json:"attempts"`
	CreatedAt      time.Time  `json:"created_at"`
	ExpiresAt      time.Time  `json:"expires_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

const deliverySelect = `SELECT j.id, COALESCE(t.slug, ''), CASE WHEN j.notification_id IS NOT NULL THEN 'business'
	WHEN j.call_id IS NOT NULL THEN 'im_call' ELSE 'im_message' END, COALESCE(j.notification_id, 0), COALESCE(j.conversation_id, 0),
	COALESCE(j.message_seq, 0), COALESCE(j.call_id, 0), COALESCE(j.actor_id, 0), COALESCE(j.channel, ''), COALESCE(j.app_id, ''),
	COALESCE(j.installation_id, ''), COALESCE(j.endpoint_hint, ''), j.target_index, j.step, COALESCE(j.provider, ''),
	COALESCE(j.region, ''), COALESCE(j.segments, 0), j.state, COALESCE(j.reason, ''), j.attempts, j.created_at,
	j.expires_at, j.finished_at FROM notify_deliveries j LEFT JOIN tenants t ON t.id = j.tenant_id`

func scanDeliveries(rows *sql.Rows) ([]DeliveryRecord, error) {
	defer rows.Close()
	list := []DeliveryRecord{}
	for rows.Next() {
		var d DeliveryRecord
		var finished sql.NullTime
		var index sql.NullInt64
		if err := rows.Scan(&d.ID, &d.Tenant, &d.Source, &d.NotificationID, &d.ConversationID, &d.Sequence, &d.CallID, &d.ActorID,
			&d.Channel, &d.App, &d.Installation, &d.EndpointHint, &index, &d.Step, &d.Provider, &d.Region, &d.Segments, &d.State, &d.Reason, &d.Attempts, &d.CreatedAt, &d.ExpiresAt,
			&finished); err != nil {
			return nil, err
		}
		if finished.Valid {
			d.FinishedAt = &finished.Time
		}
		if index.Valid {
			i := int(index.Int64)
			d.TargetIndex = &i
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// Deliveries lists deliveries of every source, newest first.
func (s *Service) Deliveries(ctx context.Context, scope Scope, f Filter) (Page[DeliveryRecord], error) {
	where, args, err := f.conditions("j", "created_at")
	if err != nil {
		return Page[DeliveryRecord]{}, err
	}
	tenant, tenantArgs := scope.where("j.tenant_id")
	where, args = append([]string{tenant}, where...), append(tenantArgs, args...)
	switch f.Source {
	case "":
	case "business":
		where = append(where, "j.notification_id IS NOT NULL")
	case "im_message":
		where = append(where, "j.message_seq IS NOT NULL")
	case "im_call":
		where = append(where, "j.call_id IS NOT NULL")
	default:
		return Page[DeliveryRecord]{}, ErrInvalid
	}
	if f.State != "" {
		where, args = append(where, "j.state = ?"), append(args, f.State)
	}
	if f.Channel != "" {
		where, args = append(where, "j.channel = ?"), append(args, f.Channel)
	}
	if !f.Actor.Zero() {
		where, args = append(where, "j.actor_id = ?"), append(args, f.Actor)
	}
	if !f.Notification.Zero() {
		where, args = append(where, "j.notification_id = ?"), append(args, f.Notification)
	}
	limit := f.limit()
	rows, err := s.db.QueryContext(ctx, deliverySelect+` WHERE `+strings.Join(where, " AND ")+
		` ORDER BY j.created_at DESC, j.id DESC LIMIT `+strconv.Itoa(limit+1), args...)
	if err != nil {
		return Page[DeliveryRecord]{}, err
	}
	list, err := scanDeliveries(rows)
	if err != nil {
		return Page[DeliveryRecord]{}, err
	}
	page := Page[DeliveryRecord]{Items: list}
	if len(list) > limit {
		page.Items = list[:limit]
		last := page.Items[limit-1]
		page.Next = nextCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

// AttemptRecord is one provider call, or a decision not to call.
type AttemptRecord struct {
	Attempt    int       `json:"attempt"`
	StartedAt  time.Time `json:"started_at"`
	DurationMS int64     `json:"duration_ms"`
	Outcome    string    `json:"outcome" enum:"accepted,retry,rejected,invalid_endpoint,skipped"`
	HTTPStatus int       `json:"http_status,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Replica    string    `json:"replica,omitempty"`
}

// DeliveryDetail is one delivery with its attempts.
type DeliveryDetail struct {
	DeliveryRecord
	History []AttemptRecord `json:"history"`
}

func (s *Service) Delivery(ctx context.Context, scope Scope, id int64) (DeliveryDetail, error) {
	tenant, args := scope.where("j.tenant_id")
	rows, err := s.db.QueryContext(ctx, deliverySelect+` WHERE `+tenant+` AND j.id = ?`, append(args, id)...)
	if err != nil {
		return DeliveryDetail{}, err
	}
	list, err := scanDeliveries(rows)
	if err != nil {
		return DeliveryDetail{}, err
	}
	if len(list) == 0 {
		return DeliveryDetail{}, ErrNotFound
	}
	detail := DeliveryDetail{DeliveryRecord: list[0], History: []AttemptRecord{}}
	attempts, err := s.db.QueryContext(ctx, `SELECT attempt, started_at, duration_ms, outcome, COALESCE(http_status, 0),
		COALESCE(reason, ''), replica FROM notify_delivery_attempts WHERE delivery_id = ? ORDER BY attempt`, id)
	if err != nil {
		return DeliveryDetail{}, err
	}
	defer attempts.Close()
	for attempts.Next() {
		var a AttemptRecord
		if err := attempts.Scan(&a.Attempt, &a.StartedAt, &a.DurationMS, &a.Outcome, &a.HTTPStatus, &a.Reason, &a.Replica); err != nil {
			return DeliveryDetail{}, err
		}
		detail.History = append(detail.History, a)
	}
	return detail, attempts.Err()
}

// NotificationRecord is a business notification with its delivery counts.
type NotificationRecord struct {
	ID          guid.ID        `json:"id"`
	Tenant      string         `json:"tenant"`
	ClientRef   string         `json:"client_ref"`
	App         string         `json:"app"`
	Category    string         `json:"category"`
	Kind        string         `json:"kind" enum:"transactional,marketing"`
	Priority    string         `json:"priority" enum:"normal,high"`
	TargetCount int            `json:"target_count"`
	CreatedAt   time.Time      `json:"created_at"`
	ExpiresAt   time.Time      `json:"expires_at"`
	CanceledAt  *time.Time     `json:"canceled_at,omitempty"`
	Counts      map[string]int `json:"counts" doc:"Deliveries per state"`
}

// TargetResult is how one person of a notification fared.
type TargetResult struct {
	Target
	Known      bool             `json:"known" doc:"False when the platform named someone IM has never seen"`
	Deliveries []DeliveryRecord `json:"deliveries"`
}

// NotificationDetail adds the content and per-person results.
type NotificationDetail struct {
	NotificationRecord
	Content Content        `json:"content"`
	Targets []TargetResult `json:"targets"`
}

const notificationSelect = `SELECT n.tenant_id, COALESCE(t.slug, ''), n.id, n.client_ref, n.app_id, n.category_key, n.kind,
	n.priority, n.target_count, n.created_at, n.expires_at, n.canceled_at FROM notify_notifications n
	LEFT JOIN tenants t ON t.id = n.tenant_id`

type keyed struct {
	tenant guid.ID
	record NotificationRecord
}

func (s *Service) scanNotifications(ctx context.Context, rows *sql.Rows) ([]keyed, error) {
	defer rows.Close()
	var list []keyed
	for rows.Next() {
		var k keyed
		var canceled sql.NullTime
		r := &k.record
		if err := rows.Scan(&k.tenant, &r.Tenant, &r.ID, &r.ClientRef, &r.App, &r.Category, &r.Kind, &r.Priority, &r.TargetCount,
			&r.CreatedAt, &r.ExpiresAt, &canceled); err != nil {
			return nil, err
		}
		if canceled.Valid {
			r.CanceledAt = &canceled.Time
		}
		r.Counts = map[string]int{}
		list = append(list, k)
	}
	if err := rows.Err(); err != nil || len(list) == 0 {
		return list, err
	}
	var pairs strings.Builder
	args := make([]any, 0, 2*len(list))
	index := make(map[[2]guid.ID]*NotificationRecord, len(list))
	for i := range list {
		if i > 0 {
			pairs.WriteString(", ")
		}
		pairs.WriteString("(?, ?)")
		args = append(args, list[i].tenant, list[i].record.ID)
		index[[2]guid.ID{list[i].tenant, list[i].record.ID}] = &list[i].record
	}
	counts, err := s.db.QueryContext(ctx, `SELECT tenant_id, notification_id, state, COUNT(*) FROM notify_deliveries
		WHERE (tenant_id, notification_id) IN (`+pairs.String()+`) GROUP BY tenant_id, notification_id, state`, args...)
	if err != nil {
		return nil, err
	}
	defer counts.Close()
	for counts.Next() {
		var tenant, id guid.ID
		var state string
		var n int
		if err := counts.Scan(&tenant, &id, &state, &n); err != nil {
			return nil, err
		}
		if r := index[[2]guid.ID{tenant, id}]; r != nil {
			r.Counts[state] = n
		}
	}
	return list, counts.Err()
}

// Notifications lists business notifications, newest first.
func (s *Service) Notifications(ctx context.Context, scope Scope, f Filter) (Page[NotificationRecord], error) {
	where, args, err := f.conditions("n", "created_at")
	if err != nil {
		return Page[NotificationRecord]{}, err
	}
	tenant, tenantArgs := scope.where("n.tenant_id")
	where, args = append([]string{tenant}, where...), append(tenantArgs, args...)
	if f.Category != "" {
		where, args = append(where, "n.category_key = ?"), append(args, f.Category)
	}
	limit := f.limit()
	rows, err := s.db.QueryContext(ctx, notificationSelect+` WHERE `+strings.Join(where, " AND ")+
		` ORDER BY n.created_at DESC, n.id DESC LIMIT `+strconv.Itoa(limit+1), args...)
	if err != nil {
		return Page[NotificationRecord]{}, err
	}
	list, err := s.scanNotifications(ctx, rows)
	if err != nil {
		return Page[NotificationRecord]{}, err
	}
	page := Page[NotificationRecord]{Items: []NotificationRecord{}}
	for i, k := range list {
		if i == limit {
			last := page.Items[limit-1]
			page.Next = nextCursor(last.CreatedAt, int64(last.ID))
			break
		}
		page.Items = append(page.Items, k.record)
	}
	return page, nil
}

// Notification finds one notification by ID or client_ref.
func (s *Service) Notification(ctx context.Context, scope Scope, id guid.ID, ref string) (NotificationDetail, error) {
	tenant, args := scope.where("n.tenant_id")
	condition := "n.id = ?"
	args = append(args, id)
	if id.Zero() {
		if !validRef(ref) || scope.All {
			return NotificationDetail{}, ErrInvalid
		}
		condition, args[len(args)-1] = "n.client_ref = ?", ref
	}
	rows, err := s.db.QueryContext(ctx, notificationSelect+` WHERE `+tenant+` AND `+condition, args...)
	if err != nil {
		return NotificationDetail{}, err
	}
	list, err := s.scanNotifications(ctx, rows)
	if err != nil {
		return NotificationDetail{}, err
	}
	if len(list) == 0 {
		return NotificationDetail{}, ErrNotFound
	}
	found := list[0]
	detail := NotificationDetail{NotificationRecord: found.record, Targets: []TargetResult{}}
	var payload, targets []byte
	if err := s.db.QueryRowContext(ctx, `SELECT payload, targets FROM notify_notifications WHERE tenant_id = ? AND id = ?`,
		found.tenant, found.record.ID).Scan(&payload, &targets); err != nil {
		return NotificationDetail{}, err
	}
	if err := json.Unmarshal(payload, &detail.Content); err != nil {
		return NotificationDetail{}, err
	}
	var named []Target
	if len(targets) > 0 {
		if err := json.Unmarshal(targets, &named); err != nil {
			return NotificationDetail{}, err
		}
	}
	rows, err = s.db.QueryContext(ctx, deliverySelect+` WHERE j.tenant_id = ? AND j.notification_id = ? ORDER BY j.id`,
		found.tenant, found.record.ID)
	if err != nil {
		return NotificationDetail{}, err
	}
	deliveries, err := scanDeliveries(rows)
	if err != nil {
		return NotificationDetail{}, err
	}
	byActor := map[guid.ID][]DeliveryRecord{}
	for _, d := range deliveries {
		byActor[d.ActorID] = append(byActor[d.ActorID], d)
	}
	for _, target := range named {
		result := TargetResult{Target: target, Known: !target.Actor.Zero(), Deliveries: []DeliveryRecord{}}
		if result.Known {
			result.Deliveries = append(result.Deliveries, byActor[target.Actor]...)
		}
		detail.Targets = append(detail.Targets, result)
	}
	return detail, nil
}

// AuditRecord is one recorded change.
type AuditRecord struct {
	ID         int64           `json:"id"`
	Tenant     string          `json:"tenant" doc:"Empty for changes shared by every organization"`
	OccurredAt time.Time       `json:"occurred_at"`
	OccurredBy guid.ID         `json:"occurred_by,omitempty" doc:"The person, or absent for the platform and the system"`
	Source     string          `json:"source" enum:"platform,user,console,worker,migration"`
	Entity     string          `json:"entity" enum:"device,category,preference,notification,contact,policy,topic"`
	Key        string          `json:"key"`
	Action     string          `json:"action"`
	Before     json.RawMessage `json:"before,omitempty"`
	After      json.RawMessage `json:"after,omitempty"`
	ClientIP   string          `json:"client_ip,omitempty"`
	Platform   bool            `json:"platform_assertion,omitempty" doc:"The change came with a platform assertion"`
	Reason     string          `json:"reason,omitempty" doc:"Why an operator made a console change"`
}

// Audit lists recorded changes, newest first. Organization-wide changes
// (organization 0) show up for the operator only.
func (s *Service) Audit(ctx context.Context, scope Scope, f Filter) (Page[AuditRecord], error) {
	where, args, err := f.conditions("e", "occurred_at")
	if err != nil {
		return Page[AuditRecord]{}, err
	}
	tenant, tenantArgs := scope.where("e.tenant_id")
	where, args = append([]string{tenant}, where...), append(tenantArgs, args...)
	if f.Entity != "" {
		where, args = append(where, "e.entity = ?"), append(args, f.Entity)
	}
	if f.Source != "" {
		where, args = append(where, "e.source = ?"), append(args, f.Source)
	}
	limit := f.limit()
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, COALESCE(t.slug, ''), e.occurred_at, e.occurred_by, e.source, e.entity,
		e.entity_key, e.action, e.before_value, e.after_value, e.client_ip, e.assertion_hash IS NOT NULL, COALESCE(e.reason, '')
		FROM notify_audit_events e LEFT JOIN tenants t ON t.id = e.tenant_id WHERE `+strings.Join(where, " AND ")+`
		ORDER BY e.occurred_at DESC, e.id DESC LIMIT `+strconv.Itoa(limit+1), args...)
	if err != nil {
		return Page[AuditRecord]{}, err
	}
	defer rows.Close()
	page := Page[AuditRecord]{Items: []AuditRecord{}}
	for rows.Next() {
		var r AuditRecord
		var before, after, ip []byte
		if err := rows.Scan(&r.ID, &r.Tenant, &r.OccurredAt, &r.OccurredBy, &r.Source, &r.Entity, &r.Key, &r.Action,
			&before, &after, &ip, &r.Platform, &r.Reason); err != nil {
			return Page[AuditRecord]{}, err
		}
		if len(page.Items) == limit {
			last := page.Items[limit-1]
			page.Next = nextCursor(last.OccurredAt, last.ID)
			break
		}
		r.Before, r.After = json.RawMessage(before), json.RawMessage(after)
		if address, ok := netip.AddrFromSlice(ip); ok {
			r.ClientIP = address.String()
		}
		page.Items = append(page.Items, r)
	}
	return page, rows.Err()
}

// Retention holds the runtime settings notify.record_days,
// notify.im_record_days and notify.audit_days; 0 keeps records forever.
type Retention struct {
	RecordDays, IMRecordDays, AuditDays, InboxDays, UsageDays int
}

var DefaultRetention = Retention{RecordDays: 30, IMRecordDays: 7, AuditDays: 180, InboxDays: 90, UsageDays: 400}

// Purge deletes expired records and devices in small batches and reports
// how many rows went. Each statement runs at most 20 batches per round.
func (s *Service) Purge(ctx context.Context, r Retention) (int, error) {
	type step struct {
		days      int
		statement string
	}
	steps := []step{
		{r.IMRecordDays, `DELETE FROM notify_deliveries WHERE notification_id IS NULL AND state <> 'queued'
			AND created_at < UTC_TIMESTAMP(6) - INTERVAL ? DAY ORDER BY created_at LIMIT 500`},
		{r.RecordDays, `DELETE FROM notify_notifications WHERE created_at < UTC_TIMESTAMP(6) - INTERVAL ? DAY AND fanout_at IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM notify_deliveries d WHERE d.tenant_id = notify_notifications.tenant_id
				AND d.notification_id = notify_notifications.id AND d.state = 'queued') ORDER BY created_at LIMIT 100`},
		{r.InboxDays, `DELETE FROM notify_inbox WHERE created_at < UTC_TIMESTAMP(6) - INTERVAL ? DAY ORDER BY created_at LIMIT 500`},
		{r.UsageDays, `DELETE FROM notify_usage_daily WHERE day < UTC_DATE() - INTERVAL ? DAY ORDER BY day LIMIT 500`},
		{r.AuditDays, `DELETE FROM notify_audit_events WHERE occurred_at < UTC_TIMESTAMP(6) - INTERVAL ? DAY ORDER BY occurred_at LIMIT 500`},
	}
	total, err := s.purgeDevices(ctx)
	errs := []error{err}
	for _, st := range steps {
		if st.days <= 0 {
			continue
		}
		for range 20 {
			result, err := s.db.ExecContext(ctx, st.statement, st.days)
			if err != nil {
				errs = append(errs, err)
				break
			}
			n, _ := result.RowsAffected()
			total += int(n)
			if n == 0 || ctx.Err() != nil {
				break
			}
		}
	}
	return total, errors.Join(errs...)
}

// purgeDevices deletes devices a day past expiry, auditing each, so the
// record says why a person stopped getting pushes.
func (s *Service) purgeDevices(ctx context.Context) (int, error) {
	const expired = ` FROM notify_devices WHERE expires_at < UTC_TIMESTAMP(6) - INTERVAL 1 DAY
		ORDER BY expires_at, tenant_id, app_id, actor_id, installation_id, platform LIMIT 500`
	total := 0
	for range 20 {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return total, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO notify_audit_events (tenant_id, source, entity, entity_key, action, before_value)
			SELECT tenant_id, 'worker', 'device', CONCAT(actor_id, ':', app_id, ':', installation_id, ':', platform), 'expire',
				JSON_OBJECT('app', app_id, 'platform', platform)`+expired); err != nil {
			tx.Rollback()
			return total, err
		}
		result, err := tx.ExecContext(ctx, `DELETE`+expired)
		if err != nil {
			tx.Rollback()
			return total, err
		}
		if err := tx.Commit(); err != nil {
			return total, err
		}
		n, _ := result.RowsAffected()
		total += int(n)
		if n < 500 || ctx.Err() != nil {
			return total, nil
		}
	}
	return total, nil
}

// UsageRow is one day of sends for an organization, channel, provider and
// dialing region.
type UsageRow struct {
	Day       string `json:"day" doc:"UTC date, YYYY-MM-DD"`
	Tenant    string `json:"tenant"`
	Channel   string `json:"channel"`
	Provider  string `json:"provider,omitempty"`
	Region    string `json:"region,omitempty"`
	Accepted  int    `json:"accepted"`
	Delivered int    `json:"delivered"`
	Failed    int    `json:"failed"`
	Segments  int    `json:"segments"`
}

// Usage lists daily usage between two dates (inclusive), up to 2000 rows.
func (s *Service) Usage(ctx context.Context, scope Scope, from, to time.Time, channel string) ([]UsageRow, error) {
	where, args := scope.where("u.tenant_id")
	conditions := []string{where, "u.day BETWEEN ? AND ?"}
	args = append(args, from.UTC().Format(time.DateOnly), to.UTC().Format(time.DateOnly))
	if channel != "" {
		conditions = append(conditions, "u.channel = ?")
		args = append(args, channel)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DATE_FORMAT(u.day, '%Y-%m-%d'), COALESCE(t.slug, ''), u.channel, u.provider, u.region,
		u.accepted, u.delivered, u.failed, u.segments FROM notify_usage_daily u LEFT JOIN tenants t ON t.id = u.tenant_id
		WHERE `+strings.Join(conditions, " AND ")+` ORDER BY u.day DESC, t.slug, u.channel, u.provider, u.region LIMIT 2000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []UsageRow{}
	for rows.Next() {
		var u UsageRow
		if err := rows.Scan(&u.Day, &u.Tenant, &u.Channel, &u.Provider, &u.Region, &u.Accepted, &u.Delivered, &u.Failed, &u.Segments); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}
