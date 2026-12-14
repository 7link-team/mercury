package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"sevenlink.im/pkg/guid"
)

// bumpUsage adds one outcome to the day's usage row.
func bumpUsage(ctx context.Context, q execer, tenant guid.ID, channel, provider, region, outcome string, segments int) error {
	column := map[string]string{"accepted": "accepted", "delivered": "delivered", "failed": "failed"}[outcome]
	if column == "" {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO notify_usage_daily (day, tenant_id, channel, provider, region, `+column+`, segments)
		VALUES (UTC_DATE(), ?, ?, ?, ?, 1, ?) ON DUPLICATE KEY UPDATE `+column+` = `+column+` + 1, segments = segments + VALUES(segments)`,
		tenant, channel, provider, region, max(segments, 0))
	return err
}

func usageOutcome(state string) string {
	switch state {
	case "accepted", "delivered":
		return state
	case "rejected", "invalid_endpoint", "expired":
		return "failed"
	}
	return ""
}

// settled runs after a delivery reaches a state: it counts usage and, when
// the person got nothing at this step, queues their next fallback channel.
func (s *Service) settled(ctx context.Context, tx *sql.Tx, id int64, state string, segments int) error {
	var tenant guid.ID
	var channel, provider, region sql.NullString
	var notification, index sql.NullInt64
	var actor sql.NullInt64
	var step int
	err := tx.QueryRowContext(ctx, `SELECT tenant_id, channel, provider, region, notification_id, target_index, step, actor_id
		FROM notify_deliveries WHERE id = ?`, id).Scan(&tenant, &channel, &provider, &region, &notification, &index, &step, &actor)
	if err != nil {
		return err
	}
	if channel.Valid {
		if err := bumpUsage(ctx, tx, tenant, channel.String, provider.String, region.String, usageOutcome(state), segments); err != nil {
			return err
		}
	}
	if state == "accepted" || state == "delivered" || !notification.Valid || (!index.Valid && !actor.Valid) {
		return nil
	}
	position := -1 // topics and broadcasts: the person is the actor
	if index.Valid {
		position = int(index.Int64)
	}
	return s.advance(ctx, tx, tenant, guid.ID(notification.Int64), position, step, guid.ID(actor.Int64))
}

// advance queues the next fallback step for one target when nothing at its
// current step is still pending or succeeded. Locking the notification row
// serializes the deliveries of one notification that finish together.
func (s *Service) advance(ctx context.Context, tx *sql.Tx, tenant, id guid.ID, index, step int, actor guid.ID) error {
	n, targets, canceled, err := s.stored(ctx, tx, tenant, id, true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if canceled || step >= len(n.fallback) || n.category.Disabled || !time.Now().Before(n.expires) || index >= len(targets) {
		return nil
	}
	who, whoArgs := "target_index = ?", []any{index}
	if index < 0 {
		who, whoArgs = "target_index IS NULL AND actor_id = ?", []any{actor}
	}
	var live int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM notify_deliveries WHERE tenant_id = ? AND notification_id = ? AND `+who+`
		AND (step > ? OR (step = ? AND channel <> 'inbox' AND state IN ('queued', 'accepted', 'delivered')))`,
		append(append([]any{tenant, id}, whoArgs...), step, step)...).Scan(&live); err != nil || live > 0 {
		return err
	}
	p := person{index: index, actor: actor}
	if index >= 0 {
		p.phone, p.email = targets[index].Phone, targets[index].Email
	}
	return s.queueStep(ctx, tx, n, []person{p}, step+1, &Sent{})
}

// Report is a provider's delivery report for one message.
type Report struct {
	Channel   string // sms, email, whatsapp
	Provider  string // the SMS provider name when the report URL names it; empty matches any
	MessageID string // the provider's message ID
	Delivery  int64  // or our delivery ID, when the provider echoes it
	Delivered bool
	Reason    string
}

// Apply records delivery reports. Only accepted deliveries change: a report
// cannot revive a failed one, and repeats are ignored.
func (s *Service) Apply(ctx context.Context, reports []Report) error {
	for _, r := range reports {
		if err := s.apply(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) apply(ctx context.Context, r Report) error {
	state, reason := "delivered", ""
	if !r.Delivered {
		state, reason = "rejected", reasonCode("", r.Reason)
		if reason == "" {
			reason = "undelivered"
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	var segments sql.NullInt64
	// Two accounts of one provider can issue the same message ID: a report
	// from a provider's own URL matches only that provider's deliveries.
	query, args := `SELECT id, segments FROM notify_deliveries WHERE channel = ? AND provider_message_id = ? AND state = 'accepted'`,
		[]any{r.Channel, r.MessageID}
	if r.Delivery > 0 {
		query, args = `SELECT id, segments FROM notify_deliveries WHERE id = ? AND channel = ? AND state = 'accepted'`,
			[]any{r.Delivery, r.Channel}
	}
	if r.Provider != "" {
		query, args = query+" AND provider = ?", append(args, r.Provider)
	}
	err = tx.QueryRowContext(ctx, query+" FOR UPDATE", args...).Scan(&id, &segments)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE notify_deliveries SET state = ?, reason = ? WHERE id = ?`, state, nullable(reason), id); err != nil {
		return err
	}
	if err := s.settled(ctx, tx, id, state, 0); err != nil {
		return err
	}
	if !r.Delivered && r.Channel == "email" && (r.Reason == "bounced" || r.Reason == "complained") {
		if err := s.suppressDelivery(ctx, tx, id, r.Reason); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// suppressDelivery blocks the address a delivery went to, found by digest
// among the organization's contacts or the notification's targets.
func (s *Service) suppressDelivery(ctx context.Context, tx *sql.Tx, id int64, reason string) error {
	var tenant guid.ID
	var hash []byte
	var hint sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT tenant_id, endpoint_hash, endpoint_hint FROM notify_deliveries WHERE id = ?`, id).
		Scan(&tenant, &hash, &hint); err != nil || len(hash) == 0 {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO notify_suppressions (tenant_id, channel, address_hash, address_hint, reason)
		VALUES (?, 'email', ?, ?, ?) ON DUPLICATE KEY UPDATE reason = IF(reason = 'unsubscribed', VALUES(reason), reason)`,
		tenant, hash, hint, reason)
	if err != nil {
		return err
	}
	return writeAudit(ctx, tx, tenant, Origin{Source: "worker"}, "suppression", "email:"+hint.String, "add", nil,
		map[string]string{"reason": reason, "delivery": strconv.FormatInt(id, 10)})
}

// SMSCallback checks the key in an SMS provider's own report URL and returns
// the provider's type (aliyun, onewaysms); ok is false for an unknown
// provider or a wrong key.
func (s *Service) SMSCallback(provider, key string) (kind string, ok bool) {
	p, found := s.current().sms[provider]
	if !found || p.key == "" || subtle.ConstantTimeCompare([]byte(p.key), []byte(key)) != 1 {
		return "", false
	}
	return p.kind, true
}

// CallbackKey checks the secret in a provider report URL: the email
// gateway's, or the shared SMS key of the v2.1.0 report URLs.
func (s *Service) CallbackKey(channel, key string) bool {
	keys := s.current().keys
	want := map[string]string{"sms": keys.sms, "email": keys.email}[channel]
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(key)) == 1
}

// WhatsAppVerify answers Meta's webhook subscription check.
func (s *Service) WhatsAppVerify(mode, token string) bool {
	verify := s.current().keys.whatsAppVerify
	return verify != "" && mode == "subscribe" && subtle.ConstantTimeCompare([]byte(verify), []byte(token)) == 1
}

// WhatsAppSigned checks X-Hub-Signature-256 over a webhook body.
func (s *Service) WhatsAppSigned(body []byte, signature string) bool {
	secret := s.current().keys.whatsAppSecret
	if secret == "" || !strings.HasPrefix(signature, "sha256=") {
		return false
	}
	given, err := hex.DecodeString(signature[len("sha256="):])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(given, mac.Sum(nil))
}

// OneWayReport reads a OneWaySMS delivery notification (mtid, status).
// Status 0 and 1 mean received by the handset, 100 handed to the operator,
// which is not final; anything else failed.
func OneWayReport(mtid, status string) (Report, bool) {
	if mtid == "" || len(mtid) > 128 || status == "" || status == "100" {
		return Report{}, false
	}
	return Report{Channel: "sms", MessageID: mtid, Delivered: status == "0" || status == "1", Reason: "oneway:" + status}, true
}

// AliyunReports reads an Aliyun SmsReport push, a JSON array.
func AliyunReports(body []byte) ([]Report, error) {
	var items []struct {
		Success bool   `json:"success"`
		ErrCode string `json:"err_code"`
		BizID   string `json:"biz_id"`
		OutID   string `json:"out_id"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, ErrInvalid
	}
	reports := make([]Report, 0, len(items))
	for _, item := range items {
		r := Report{Channel: "sms", MessageID: item.BizID, Delivered: item.Success, Reason: "aliyun:" + item.ErrCode}
		if id, err := strconv.ParseInt(item.OutID, 10, 64); err == nil && id > 0 {
			r.Delivery = id
		}
		if r.Delivery > 0 || (r.MessageID != "" && len(r.MessageID) <= 128) {
			reports = append(reports, r)
		}
	}
	return reports, nil
}

// WhatsAppReports reads message statuses from a WhatsApp webhook body.
func WhatsAppReports(body []byte) ([]Report, error) {
	var event struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Statuses []struct {
						ID     string `json:"id"`
						Status string `json:"status"`
						Errors []struct {
							Code int `json:"code"`
						} `json:"errors"`
					} `json:"statuses"`
				} `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, ErrInvalid
	}
	var reports []Report
	for _, entry := range event.Entry {
		for _, change := range entry.Changes {
			for _, status := range change.Value.Statuses {
				if status.ID == "" || len(status.ID) > 128 {
					continue
				}
				switch status.Status {
				case "delivered", "read":
					reports = append(reports, Report{Channel: "whatsapp", MessageID: status.ID, Delivered: true})
				case "failed":
					reason := "whatsapp:failed"
					if len(status.Errors) > 0 {
						reason = "whatsapp:" + strconv.Itoa(status.Errors[0].Code)
					}
					reports = append(reports, Report{Channel: "whatsapp", MessageID: status.ID, Reason: reason})
				}
			}
		}
	}
	return reports, nil
}

// EmailReport is what the mail gateway posts about a message it sent.
type EmailReport struct {
	MessageID string `json:"message_id" maxLength:"128"`
	Event     string `json:"event" enum:"delivered,bounced,complained,failed"`
}

func (r EmailReport) Report() Report {
	return Report{Channel: "email", MessageID: r.MessageID, Delivered: r.Event == "delivered", Reason: r.Event}
}

// ---- unsubscribe links ----

// unsubscribeURL is a one-click link that switches a marketing category off
// for email: tenant, actor, app and category, signed.
func (s *Service) unsubscribeURL(tenant, actor guid.ID, app, category string) string {
	publicURL := s.current().keys.publicURL
	if publicURL == "" {
		return ""
	}
	var ids [16]byte
	binary.BigEndian.PutUint64(ids[:8], uint64(tenant))
	binary.BigEndian.PutUint64(ids[8:], uint64(actor))
	body := base64.RawURLEncoding.EncodeToString(append(ids[:], []byte(app+"\x00"+category)...))
	mac := hmac.New(sha256.New, s.unsubscribeSigner())
	mac.Write([]byte(body))
	return publicURL + "/v1/notification-unsubscribe?token=" + body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

// Unsubscribe applies a link from unsubscribeURL. With apply false it only
// checks the token, for the confirmation page.
func (s *Service) Unsubscribe(ctx context.Context, token string, apply bool) error {
	body, signature, ok := strings.Cut(token, ".")
	if !ok || len(token) > 400 {
		return ErrInvalid
	}
	given, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return ErrInvalid
	}
	signed := false
	for _, key := range s.unsubscribeVerifiers(time.Now()) {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(body))
		signed = signed || hmac.Equal(given, mac.Sum(nil)[:16])
	}
	if !signed {
		return ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || len(raw) < 18 {
		return ErrInvalid
	}
	tenant, actor := guid.ID(binary.BigEndian.Uint64(raw[:8])), guid.ID(binary.BigEndian.Uint64(raw[8:16]))
	app, category, ok := strings.Cut(string(raw[16:]), "\x00")
	if !ok || !apply {
		return nil
	}
	err = s.SetPreference(ctx, tenant, actor, app, category, "email", false, Origin{Source: "user", By: actor})
	if errors.Is(err, ErrConflict) || errors.Is(err, ErrInvalid) {
		return nil // locked or removed since: nothing to switch off
	}
	return err
}
