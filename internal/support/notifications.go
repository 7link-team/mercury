package support

// Notifications: IM's side of the notification module (internal/notify).
// IM queues its own alerts, answers whether they are still worth sending,
// and carries the HTTP operations for people, the platform and the console.
// See docs/notifications.md.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/internal/notify"
	"sevenlink.im/pkg/guid"
)

// Notifier exposes the notification module, for wiring and tests.
func (s *Service) Notifier() *notify.Service { return s.notifier }

// ConfigurePush gives the app "default" these providers; either may be nil.
func (s *Service) ConfigurePush(apns, fcm notify.Provider) {
	s.notifier.Configure(map[string]notify.App{"default": {APNs: apns, FCM: fcm}})
}

// LoadPushConfig reads IM_PUSH_CONFIG; see notify.Service.LoadConfig.
func (s *Service) LoadPushConfig(ctx context.Context, source io.Reader) error {
	return s.notifier.LoadConfig(ctx, source)
}

// DeliverPush runs the notification delivery loop until ctx ends.
func (s *Service) DeliverPush(ctx context.Context, logger *slog.Logger) {
	s.notifier.Deliver(ctx, logger)
}

// ConfigureNotifyRetention applies the runtime settings notify.record_days,
// notify.im_record_days, notify.audit_days, notify.inbox_days and
// notify.usage_days.
func (s *Service) ConfigureNotifyRetention(retention notify.Retention) {
	s.notifyRetention.Store(&retention)
}

// ConfigureNotifyLimits applies the runtime setting notify.address_hourly.
func (s *Service) ConfigureNotifyLimits(limits notify.Limits) {
	s.notifier.SetLimits(limits)
}

func (s *Service) notifyRetentionPolicy() notify.Retention {
	if r := s.notifyRetention.Load(); r != nil {
		return *r
	}
	return notify.DefaultRetention
}

// stillWanted tells the delivery worker whether an IM alert still matters:
// the message is unread by its recipient, or the call is still ringing.
func (s *Service) stillWanted(ctx context.Context, tenant, person, conversation guid.ID, sequence int64, call guid.ID) (string, error) {
	if !call.Zero() {
		var ringing bool
		err := s.db.QueryRowContext(ctx, `SELECT ca.state = 'ringing' AND ca.deadline > UTC_TIMESTAMP(6) AND ca.callee_id = ?
			AND origin.expires_at > UTC_TIMESTAMP() AND c.closed_at IS NULL
			FROM calls ca JOIN conversations c ON c.tenant_id = ca.tenant_id AND c.id = ca.conversation_id
			LEFT JOIN chat_sessions origin ON origin.token_hash = ca.caller_session_hash AND origin.tenant_id = ca.tenant_id
			WHERE ca.tenant_id = ? AND ca.id = ? AND ca.conversation_id = ?`, person, tenant, call, conversation).Scan(&ringing)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !ringing) {
			return "not_ringing", nil
		}
		return "", err
	}
	var participant, unread bool
	err := s.db.QueryRowContext(ctx, `SELECT c.requester_id = ? OR c.agent_id = ?, ? > COALESCE(r.last_read_seq, 0)
		FROM conversations c LEFT JOIN conversation_reads r ON r.tenant_id = c.tenant_id AND r.conversation_id = c.id AND r.actor_id = ?
		WHERE c.tenant_id = ? AND c.id = ?`, person, person, sequence, person, tenant, conversation).Scan(&participant, &unread)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "conversation_removed", nil
	case err != nil:
		return "", err
	case !participant:
		return "not_participant", nil
	case !unread:
		return "read", nil
	}
	return "", nil
}

// queueMessagePush alerts the other side of a conversation about a message.
func (s *Service) queueMessagePush(ctx context.Context, tx *sql.Tx, a actor, room Conversation, seq int64) error {
	recipient := room.RequesterID
	if a.role == "guest" {
		recipient = room.AgentID
	}
	return s.notifier.QueueMessage(ctx, tx, a.tenantID, recipient, room.ID, seq)
}

func (s *Service) queueCallPush(ctx context.Context, tx *sql.Tx, tenant guid.ID, call Call) error {
	return s.notifier.QueueCall(ctx, tx, tenant, call.CalleeID, call.ConversationID, call.ID, call.Deadline)
}

// userOrigin describes a signed-in person's change for the audit trail.
func (s *Service) userOrigin(ctx context.Context, a actor, source string) notify.Origin {
	origin := notify.Origin{Source: source, By: a.id}
	if meta, ok := ctx.Value(requestMetaKey{}).(requestMeta); ok {
		if address, err := netip.ParseAddr(s.clientAddresses.source(meta.remote, meta.forwarded)); err == nil {
			origin.ClientIP = address
		}
	}
	return origin
}

func requestLocale(ctx context.Context, explicit string) string {
	if explicit != "" {
		return explicit
	}
	meta, _ := ctx.Value(requestMetaKey{}).(requestMeta)
	return headerLocale(meta.acceptLanguage)
}

// PreferencePath names one category of one app.
type PreferencePath struct {
	App      string `path:"app" maxLength:"64"`
	Category string `path:"category" maxLength:"64" doc:"A category key, or * for every marketing category"`
}

// PreferenceChange switches a category.
type PreferenceChange struct {
	Enabled bool   `json:"enabled"`
	Channel string `json:"channel,omitempty" enum:"*,push,sms,email,whatsapp" doc:"One channel, or * (default) for every channel"`
}

// NotificationQuery filters console records. Times are RFC 3339.
type NotificationQuery struct {
	Tenant   string `query:"tenant" maxLength:"63" doc:"Organization slug; * for every organization (operator only)"`
	From     string `query:"from" maxLength:"40"`
	To       string `query:"to" maxLength:"40"`
	Category string `query:"category" maxLength:"64"`
	State    string `query:"state" enum:"queued,accepted,delivered,rejected,invalid_endpoint,expired,skipped,canceled"`
	Channel  string `query:"channel" enum:"apns,pushkit,fcm,sms,email,whatsapp,inbox"`
	Source   string `query:"source" maxLength:"16" doc:"Deliveries: im_message, im_call or business. Audit: platform, user, console, worker or migration"`
	Entity   string `query:"entity" enum:"device,category,preference,notification,contact,template,suppression,policy,topic"`
	Cursor   string `query:"cursor" maxLength:"40"`
	Limit    int    `query:"limit" minimum:"0" maximum:"100"`

	Notification string `query:"notification" maxLength:"20" doc:"Deliveries of one business notification"`
	Actor        string `query:"actor" maxLength:"20" doc:"Deliveries to one person (actor ID)"`
}

func (q NotificationQuery) filter() (notify.Filter, error) {
	f := notify.Filter{Category: q.Category, State: q.State, Channel: q.Channel, Source: q.Source, Entity: q.Entity,
		Cursor: q.Cursor, Limit: q.Limit}
	for _, id := range []struct {
		text string
		into *guid.ID
	}{{q.Notification, &f.Notification}, {q.Actor, &f.Actor}} {
		if id.text == "" {
			continue
		}
		parsed, err := guid.Parse(id.text)
		if err != nil || parsed.Zero() {
			return notify.Filter{}, ErrInvalid
		}
		*id.into = parsed
	}
	for _, bound := range []struct {
		text string
		into *time.Time
	}{{q.From, &f.From}, {q.To, &f.To}} {
		if bound.text == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, bound.text)
		if err != nil {
			return notify.Filter{}, ErrInvalid
		}
		*bound.into = at
	}
	return f, nil
}

// recordScope lets an administrator read their own organization's records
// and the operator any organization's. Parents do not see their children's:
// records name people and carry content.
func (s *Service) recordScope(ctx context.Context, caller actor, slug string) (notify.Scope, error) {
	target, _, err := s.consoleScope(ctx, caller, slug)
	if err != nil {
		return notify.Scope{}, err
	}
	if target.all {
		return notify.Scope{All: true}, nil
	}
	if target.tenant != caller.tenantID {
		operator, err := s.isOperator(ctx, caller)
		if err != nil {
			return notify.Scope{}, err
		}
		if !operator {
			return notify.Scope{}, ErrNotFound
		}
	}
	return notify.Scope{Tenant: target.tenant}, nil
}

func registerNotifications(api huma.API, s *Service) {
	secured(api, "GET", "/v1/notification-preferences", "getNotificationPreferences", func(ctx context.Context, a actor, in *struct {
		App    string `query:"app" maxLength:"64" doc:"App ID; default when absent"`
		Locale string `query:"locale" maxLength:"35" doc:"Locale for names; Accept-Language when absent"`
	}) (notify.Preferences, error) {
		return s.notifier.Preferences(ctx, a.tenantID, a.id, in.App, requestLocale(ctx, in.Locale))
	})
	secured(api, "PUT", "/v1/notification-preferences/{app}/{category}", "putNotificationPreference", func(ctx context.Context, a actor, in *struct {
		PreferencePath
		Body PreferenceChange
	}) (completedAction, error) {
		err := s.notifier.SetPreference(ctx, a.tenantID, a.id, in.App, in.Category, in.Body.Channel, in.Body.Enabled, s.userOrigin(ctx, a, "user"))
		return completedAction{Completed: err == nil}, err
	})

	secured(api, "GET", "/v1/console/notifications", "listNotificationRecords", func(ctx context.Context, a actor, in *NotificationQuery) (notify.Page[notify.NotificationRecord], error) {
		scope, filter, err := s.recordQuery(ctx, a, in)
		if err != nil {
			return notify.Page[notify.NotificationRecord]{}, err
		}
		return s.notifier.Notifications(ctx, scope, filter)
	})
	secured(api, "GET", "/v1/console/notifications/{id}", "getNotificationRecord", func(ctx context.Context, a actor, in *struct {
		ID     string `path:"id" maxLength:"20"`
		Tenant string `query:"tenant" maxLength:"63"`
	}) (notify.NotificationDetail, error) {
		id, err := guid.Parse(in.ID)
		if err != nil || id.Zero() {
			return notify.NotificationDetail{}, ErrNotFound
		}
		scope, err := s.recordScope(ctx, a, in.Tenant)
		if err != nil {
			return notify.NotificationDetail{}, err
		}
		return s.notifier.Notification(ctx, scope, id, "")
	})
	secured(api, "GET", "/v1/console/notification-deliveries", "listNotificationDeliveries", func(ctx context.Context, a actor, in *NotificationQuery) (notify.Page[notify.DeliveryRecord], error) {
		scope, filter, err := s.recordQuery(ctx, a, in)
		if err != nil {
			return notify.Page[notify.DeliveryRecord]{}, err
		}
		return s.notifier.Deliveries(ctx, scope, filter)
	})
	secured(api, "GET", "/v1/console/notification-deliveries/{id}", "getNotificationDelivery", func(ctx context.Context, a actor, in *struct {
		ID     int64  `path:"id" minimum:"1"`
		Tenant string `query:"tenant" maxLength:"63"`
	}) (notify.DeliveryDetail, error) {
		scope, err := s.recordScope(ctx, a, in.Tenant)
		if err != nil {
			return notify.DeliveryDetail{}, err
		}
		return s.notifier.Delivery(ctx, scope, in.ID)
	})
	secured(api, "GET", "/v1/console/notification-audit", "listNotificationAudit", func(ctx context.Context, a actor, in *NotificationQuery) (notify.Page[notify.AuditRecord], error) {
		scope, filter, err := s.recordQuery(ctx, a, in)
		if err != nil {
			return notify.Page[notify.AuditRecord]{}, err
		}
		return s.notifier.Audit(ctx, scope, filter)
	})

	platformOperation(api, "/v1/platform/notifications", "sendPlatformNotification", s.platformNotify)
	platformOperation(api, "/v1/platform/notification-queries", "queryPlatformNotification", s.platformNotificationQuery)
	platformOperation(api, "/v1/platform/notification-categories", "putPlatformNotificationCategory",
		func(ctx context.Context, token string) (completedAction, error) {
			err := s.platformCategory(ctx, token)
			return completedAction{Completed: err == nil}, err
		})
	platformOperation(api, "/v1/platform/notification-preferences", "putPlatformNotificationPreference",
		func(ctx context.Context, token string) (completedAction, error) {
			err := s.platformPreference(ctx, token)
			return completedAction{Completed: err == nil}, err
		})
	registerNotifyChannels(api, s)
	registerNotifyScheduling(api, s)
}

// platformOperation registers a POST that takes one platform assertion.
func platformOperation[O any](api huma.API, path, id string, handler func(context.Context, string) (O, error)) {
	huma.Register(api, huma.Operation{Method: http.MethodPost, Path: path, OperationID: id,
		MaxBodyBytes: 20 << 10, Errors: []int{400, 401, 403, 404, 409, 429, 503}},
		func(ctx context.Context, in *platformInput) (*response[O], error) {
			return respond(handler(ctx, in.Body.Assertion))
		})
}

func (s *Service) recordQuery(ctx context.Context, a actor, in *NotificationQuery) (notify.Scope, notify.Filter, error) {
	scope, err := s.recordScope(ctx, a, in.Tenant)
	if err != nil {
		return notify.Scope{}, notify.Filter{}, err
	}
	filter, err := in.filter()
	return scope, filter, err
}

// Claims of the notification acts; see docs/notifications.md.
type notificationClaims struct {
	ClientRef   string              `json:"client_ref"`
	App         string              `json:"app"`
	Category    string              `json:"category"`
	Priority    string              `json:"priority"`
	CollapseKey string              `json:"collapse_key"`
	TTLSeconds  *int                `json:"ttl_seconds"`
	Targets     []notify.Target     `json:"targets"`
	Content     notify.Content      `json:"content"`
	Channels    []string            `json:"channels"`
	Fallback    []string            `json:"fallback"`
	Template    *notify.TemplateRef `json:"template"`
	Locale      string              `json:"locale"`
	Topic       string              `json:"topic"`
	Audience    string              `json:"audience"`
	SendAt      string              `json:"send_at"`
}

// NotificationSent answers a platform send.
type NotificationSent struct {
	notify.Sent
	Unknown []notify.Target `json:"unknown" doc:"Targets IM has never seen; nothing was sent to them"`
}

func platformOrigin(claims platformClaims) notify.Origin {
	return notify.Origin{Source: "platform", Assertion: claims.digest[:]}
}

// resolveTarget finds the person a platform subject names, or zero.
func (s *Service) resolveTarget(ctx context.Context, tenant guid.ID, target notify.Target) (guid.ID, error) {
	var actor guid.ID
	var err error
	if target.Staff {
		if target.Org != "" {
			return 0, ErrInvalid
		}
		key, keyErr := staffSubjectKey(target.Sub)
		if keyErr != nil {
			return 0, keyErr
		}
		err = s.db.QueryRowContext(ctx, `SELECT actor_id FROM staff_identities WHERE tenant_id = ? AND subject_key = ?`, tenant, key[:]).Scan(&actor)
	} else {
		identity := requesterIdentity{Kind: "customer", Subject: target.Sub, Shop: target.Org}
		if target.Org != "" {
			identity.Kind = "merchant"
		}
		key, keyErr := identity.subjectKey()
		if keyErr != nil {
			return 0, keyErr
		}
		err = s.db.QueryRowContext(ctx, `SELECT actor_id FROM requester_identities WHERE tenant_id = ? AND kind = ? AND subject_key = ?`,
			tenant, identity.Kind, key[:]).Scan(&actor)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return actor, err
}

func (s *Service) platformNotify(ctx context.Context, token string) (result NotificationSent, err error) {
	claims, settle, err := s.accept(ctx, token, "notify")
	if err != nil {
		return NotificationSent{}, err
	}
	defer settle(&err)
	var n notificationClaims
	if len(claims.Notification) == 0 || json.Unmarshal(claims.Notification, &n) != nil || len(n.Targets) > 100 {
		return NotificationSent{}, ErrInvalid
	}
	var sendAt time.Time
	if n.SendAt != "" {
		if sendAt, err = time.Parse(time.RFC3339, n.SendAt); err != nil {
			return NotificationSent{}, ErrInvalid
		}
	}
	tenant, err := s.ensureOrgs(ctx, claims.Tenant)
	if err != nil {
		return NotificationSent{}, err
	}
	result.Unknown = []notify.Target{}
	for i := range n.Targets {
		n.Targets[i].Actor = 0
		if n.Targets[i].Sub == "" {
			continue // a bare phone number or email address
		}
		actor, err := s.resolveTarget(ctx, tenant, n.Targets[i])
		if err != nil {
			return NotificationSent{}, err
		}
		n.Targets[i].Actor = actor
		if actor.Zero() {
			result.Unknown = append(result.Unknown, notify.Target{Sub: n.Targets[i].Sub, Org: n.Targets[i].Org, Staff: n.Targets[i].Staff})
		}
	}
	result.Sent, err = s.notifier.Send(ctx, notify.Request{Tenant: tenant, ClientRef: n.ClientRef, App: n.App, Category: n.Category,
		Priority: n.Priority, CollapseKey: n.CollapseKey, TTLSeconds: n.TTLSeconds, Content: n.Content, Targets: n.Targets,
		Channels: n.Channels, Fallback: n.Fallback, Template: n.Template, Locale: n.Locale, Topic: n.Topic, Audience: n.Audience,
		SendAt: sendAt}, platformOrigin(claims))
	if errors.Is(err, notify.ErrRateLimited) {
		return NotificationSent{}, RetryAfter(60)
	}
	return result, err
}

func (s *Service) platformNotificationQuery(ctx context.Context, token string) (detail notify.NotificationDetail, err error) {
	claims, settle, err := s.accept(ctx, token, "notify.read")
	if err != nil {
		return notify.NotificationDetail{}, err
	}
	defer settle(&err)
	var query struct {
		ID        guid.ID `json:"id"`
		ClientRef string  `json:"client_ref"`
	}
	if len(claims.Query) == 0 || json.Unmarshal(claims.Query, &query) != nil || (query.ID.Zero() == (query.ClientRef == "")) {
		return notify.NotificationDetail{}, ErrInvalid
	}
	if _, err := claims.Tenant.chain(); err != nil {
		return notify.NotificationDetail{}, err
	}
	row, err := readOrg(ctx, s.db, claims.Tenant.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return notify.NotificationDetail{}, ErrNotFound
	}
	if err != nil {
		return notify.NotificationDetail{}, err
	}
	return s.notifier.Notification(ctx, notify.Scope{Tenant: row.id}, query.ID, query.ClientRef)
}

// operatorTenant reports whether an organization is the platform operator.
func (s *Service) operatorTenant(ctx context.Context, tenant guid.ID) (bool, error) {
	var slug string
	var marked bool
	if err := s.db.QueryRowContext(ctx, "SELECT slug, operator_at IS NOT NULL FROM tenants WHERE id = ?", tenant).Scan(&slug, &marked); err != nil {
		return false, lookupError(err)
	}
	if operator := s.console.config.OperatorTenant; operator != "" {
		return slug == operator, nil
	}
	return marked, nil
}

func (s *Service) platformCategory(ctx context.Context, token string) (err error) {
	claims, settle, err := s.accept(ctx, token, "notify.category")
	if err != nil {
		return err
	}
	defer settle(&err)
	var c struct {
		notify.Category
		Shared bool `json:"shared"`
		// Absent means on: a category is opt-out unless the platform says otherwise.
		DefaultEnabled *bool `json:"default_enabled"`
	}
	if len(claims.Category) == 0 || json.Unmarshal(claims.Category, &c) != nil {
		return ErrInvalid
	}
	c.Category.DefaultEnabled = c.DefaultEnabled == nil || *c.DefaultEnabled
	tenant, err := s.ensureOrgs(ctx, claims.Tenant)
	if err != nil {
		return err
	}
	c.Category.Tenant = tenant
	if c.Shared {
		operator, err := s.operatorTenant(ctx, tenant)
		if err != nil {
			return err
		}
		if !operator {
			return ErrForbidden
		}
		c.Category.Tenant = 0
	}
	return s.notifier.PutCategory(ctx, c.Category, platformOrigin(claims))
}

func (s *Service) platformPreference(ctx context.Context, token string) (err error) {
	claims, settle, err := s.accept(ctx, token, "notify.preference")
	if err != nil {
		return err
	}
	defer settle(&err)
	var p struct {
		Target   notify.Target `json:"target"`
		App      string        `json:"app"`
		Category string        `json:"category"`
		Channel  string        `json:"channel"`
		Enabled  *bool         `json:"enabled"`
	}
	if len(claims.Preference) == 0 || json.Unmarshal(claims.Preference, &p) != nil || p.Enabled == nil {
		return ErrInvalid
	}
	if _, err := claims.Tenant.chain(); err != nil {
		return err
	}
	row, err := readOrg(ctx, s.db, claims.Tenant.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	actor, err := s.resolveTarget(ctx, row.id, p.Target)
	if err != nil {
		return err
	}
	if actor.Zero() {
		return ErrNotFound
	}
	return s.notifier.SetPreference(ctx, row.id, actor, p.App, p.Category, p.Channel, *p.Enabled, platformOrigin(claims))
}

// assertionDigest identifies an assertion in the audit trail without the ID.
func assertionDigest(id string) [32]byte { return sha256.Sum256([]byte("notify-audit\x00" + id)) }
