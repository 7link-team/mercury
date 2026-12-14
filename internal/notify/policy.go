package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"sevenlink.im/pkg/guid"
)

// ErrRateLimited answers a send over the organization's sends_per_minute.
var ErrRateLimited = errors.New("too many notifications this minute")

// Policy is an organization's sending policy; tenant 0 holds the default.
// Nil fields inherit the default; the default's nil fields mean no limit.
// Quiet hours and the per-person caps apply to marketing categories only;
// sms_daily counts every SMS of the organization.
type Policy struct {
	Tenant         guid.ID        `json:"-"`
	QuietStart     *int           `json:"quiet_start,omitempty" doc:"Start of quiet hours, minutes after local midnight (0–1439)"`
	QuietEnd       *int           `json:"quiet_end,omitempty" doc:"End of quiet hours, minutes after local midnight; may be before quiet_start to span midnight"`
	TimeZone       string         `json:"time_zone,omitempty" doc:"IANA zone for people whose device gave none"`
	MarketingDaily map[string]int `json:"marketing_daily,omitempty" doc:"Marketing notifications per person per UTC day, by channel: push, sms, email, whatsapp"`
	SMSDaily       *int           `json:"sms_daily,omitempty" doc:"SMS per organization per UTC day"`
	SendsPerMinute *int           `json:"sends_per_minute,omitempty" doc:"Platform sends per organization per minute"`
}

func (p Policy) validate() bool {
	if (p.QuietStart == nil) != (p.QuietEnd == nil) || (p.QuietStart != nil && (*p.QuietStart < 0 || *p.QuietStart > 1439 ||
		*p.QuietEnd < 0 || *p.QuietEnd > 1439 || *p.QuietStart == *p.QuietEnd)) {
		return false
	}
	if p.TimeZone != "" {
		if _, err := time.LoadLocation(p.TimeZone); err != nil || len(p.TimeZone) > 64 || p.TimeZone == "Local" {
			return false
		}
	}
	for channel, n := range p.MarketingDaily {
		if (channel != "push" && channel != "sms" && channel != "email" && channel != "whatsapp") || n < 0 || n > 1000 {
			return false
		}
	}
	for _, n := range []*int{p.SMSDaily, p.SendsPerMinute} {
		if n != nil && (*n < 0 || *n > 10_000_000) {
			return false
		}
	}
	return true
}

// PutPolicy replaces an organization's policy (tenant 0: the default).
func (s *Service) PutPolicy(ctx context.Context, p Policy, origin Origin) error {
	if !p.validate() {
		return ErrInvalid
	}
	var daily any
	if p.MarketingDaily != nil {
		raw, _ := json.Marshal(p.MarketingDaily)
		daily = string(raw)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	before, err := loadPolicy(ctx, tx, p.Tenant)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notify_policies (tenant_id, quiet_start, quiet_end, time_zone, marketing_daily, sms_daily,
		sends_per_minute, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?)
		ON DUPLICATE KEY UPDATE quiet_start = VALUES(quiet_start), quiet_end = VALUES(quiet_end), time_zone = VALUES(time_zone),
		marketing_daily = VALUES(marketing_daily), sms_daily = VALUES(sms_daily), sends_per_minute = VALUES(sends_per_minute),
		updated_at = VALUES(updated_at), updated_by = VALUES(updated_by)`, p.Tenant, p.QuietStart, p.QuietEnd, nullable(p.TimeZone),
		daily, p.SMSDaily, p.SendsPerMinute, origin.By); err != nil {
		return err
	}
	if err := writeAudit(ctx, tx, p.Tenant, origin, "policy", p.Tenant.String(), "set", before, p); err != nil {
		return err
	}
	return tx.Commit()
}

func loadPolicy(ctx context.Context, q execer, tenant guid.ID) (*Policy, error) {
	p := Policy{Tenant: tenant}
	var start, end, sms, rate sql.NullInt64
	var zone sql.NullString
	var daily []byte
	err := q.QueryRowContext(ctx, `SELECT quiet_start, quiet_end, time_zone, marketing_daily, sms_daily, sends_per_minute
		FROM notify_policies WHERE tenant_id = ?`, tenant).Scan(&start, &end, &zone, &daily, &sms, &rate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	set := func(v sql.NullInt64) *int {
		if !v.Valid {
			return nil
		}
		n := int(v.Int64)
		return &n
	}
	p.QuietStart, p.QuietEnd, p.SMSDaily, p.SendsPerMinute, p.TimeZone = set(start), set(end), set(sms), set(rate), zone.String
	if len(daily) > 0 {
		_ = json.Unmarshal(daily, &p.MarketingDaily)
	}
	return &p, nil
}

// PolicyFor is the effective policy: the organization's fields over the default's.
func (s *Service) PolicyFor(ctx context.Context, q execer, tenant guid.ID) (Policy, error) {
	base, err := loadPolicy(ctx, q, 0)
	if err != nil {
		return Policy{}, err
	}
	effective := Policy{Tenant: tenant}
	if base != nil {
		effective = *base
		effective.Tenant = tenant
	}
	if tenant.Zero() {
		return effective, nil
	}
	own, err := loadPolicy(ctx, q, tenant)
	if err != nil || own == nil {
		return effective, err
	}
	if own.QuietStart != nil {
		effective.QuietStart, effective.QuietEnd = own.QuietStart, own.QuietEnd
	}
	if own.TimeZone != "" {
		effective.TimeZone = own.TimeZone
	}
	if own.MarketingDaily != nil {
		merged := map[string]int{}
		for k, v := range effective.MarketingDaily {
			merged[k] = v
		}
		for k, v := range own.MarketingDaily {
			merged[k] = v
		}
		effective.MarketingDaily = merged
	}
	if own.SMSDaily != nil {
		effective.SMSDaily = own.SMSDaily
	}
	if own.SendsPerMinute != nil {
		effective.SendsPerMinute = own.SendsPerMinute
	}
	return effective, nil
}

// quietUntil reports when quiet hours end, if now falls inside them, in
// the person's zone (else the policy's, else UTC).
func (p Policy) quietUntil(now time.Time, zone string) (time.Time, bool) {
	if p.QuietStart == nil {
		return time.Time{}, false
	}
	location, err := time.LoadLocation(zone)
	if zone == "" || err != nil {
		location, err = time.LoadLocation(p.TimeZone)
		if p.TimeZone == "" || err != nil {
			location = time.UTC
		}
	}
	local := now.In(location)
	minute := local.Hour()*60 + local.Minute()
	start, end := *p.QuietStart, *p.QuietEnd
	inside := (start < end && minute >= start && minute < end) || (start > end && (minute >= start || minute < end))
	if !inside {
		return time.Time{}, false
	}
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	until := midnight.Add(time.Duration(end) * time.Minute)
	if !until.After(local) {
		until = until.AddDate(0, 0, 1)
	}
	return until.UTC(), true
}

// family is the preference channel of a delivery channel.
func family(channel string) string {
	switch channel {
	case "apns", "pushkit", "fcm":
		return "push"
	}
	return channel
}

// capped marks queued marketing deliveries of people over their daily cap
// per channel, counting notifications (not devices) already sent today.
func (s *Service) capped(ctx context.Context, tx *sql.Tx, n *notification, policy Policy, rows []delivery) error {
	if n.category.Kind != "marketing" || len(policy.MarketingDaily) == 0 {
		return nil
	}
	var actors []any
	seen := map[guid.ID]bool{}
	for _, d := range rows {
		if d.state == "queued" && !d.actor.Zero() && !seen[d.actor] {
			seen[d.actor] = true
			actors = append(actors, d.actor)
		}
	}
	if len(actors) == 0 {
		return nil
	}
	sent := map[guid.ID]map[string]int{}
	query := `SELECT d.actor_id, d.channel, COUNT(DISTINCT d.notification_id) FROM notify_deliveries d
		JOIN notify_notifications x ON x.tenant_id = d.tenant_id AND x.id = d.notification_id
		WHERE d.tenant_id = ? AND d.actor_id IN (?` + repeat(", ?", len(actors)-1) + `) AND d.created_at >= UTC_DATE()
		AND d.state IN ('queued', 'accepted', 'delivered') AND x.kind = 'marketing' AND d.notification_id <> ?
		GROUP BY d.actor_id, d.channel`
	result, err := tx.QueryContext(ctx, query, append(append([]any{n.tenant}, actors...), n.id)...)
	if err != nil {
		return err
	}
	for result.Next() {
		var actor guid.ID
		var channel string
		var count int
		if err := result.Scan(&actor, &channel, &count); err != nil {
			result.Close()
			return err
		}
		if sent[actor] == nil {
			sent[actor] = map[string]int{}
		}
		// Push counts once per notification however many devices it reached.
		if f := family(channel); count > sent[actor][f] {
			sent[actor][f] = count
		}
	}
	if err := errors.Join(result.Err(), result.Close()); err != nil {
		return err
	}
	for i := range rows {
		d := &rows[i]
		limit, ok := policy.MarketingDaily[family(d.channel)]
		if d.state == "queued" && ok && sent[d.actor][family(d.channel)] >= limit {
			d.state, d.reason, d.endpoint = "skipped", "capped", ""
		}
	}
	return nil
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

// OwnPolicy is an organization's own policy row, or nil.
func (s *Service) OwnPolicy(ctx context.Context, tenant guid.ID) (*Policy, error) {
	return loadPolicy(ctx, s.db, tenant)
}
