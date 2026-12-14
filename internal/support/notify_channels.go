package support

// SMS, email, WhatsApp and the in-app inbox: the HTTP side of the
// notification module's messaging channels (docs/notifications.md, P2).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/internal/notify"
	"sevenlink.im/pkg/guid"
)

// NotificationInboxRead marks inbox items read.
type NotificationInboxRead struct {
	App string   `json:"app,omitempty" maxLength:"64" doc:"App ID; default when absent"`
	IDs []string `json:"ids,omitempty" maxItems:"100" doc:"Notification IDs to mark read"`
	All bool     `json:"all,omitempty" doc:"Mark every item of the app read instead"`
}

// InboxReadResult says how many items changed.
type InboxReadResult struct {
	Updated int `json:"updated"`
}

// UsageList is daily usage, newest first.
type UsageList struct {
	Items []notify.UsageRow `json:"items"`
}

// ContactsResult answers a contact update.
type ContactsResult struct {
	Updated int             `json:"updated"`
	Unknown []notify.Target `json:"unknown" doc:"Targets IM has never seen; their contacts were not stored"`
}

type aliyunReply struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

type rawPage struct {
	ContentType  string `header:"Content-Type"`
	CacheControl string `header:"Cache-Control"`
	Body         []byte
}

// SMSReportPath names an SMS provider's delivery report URL.
type SMSReportPath struct {
	Provider string `path:"provider" maxLength:"64" doc:"The SMS provider name"`
	Key      string `path:"key" maxLength:"256" doc:"The provider's callback_key"`
}

func registerNotifyChannels(api huma.API, s *Service) {
	secured(api, "GET", "/v1/notification-inbox", "listNotificationInbox", func(ctx context.Context, a actor, in *struct {
		App    string `query:"app" maxLength:"64" doc:"App ID; default when absent"`
		Locale string `query:"locale" maxLength:"35" doc:"Locale for text; Accept-Language when absent"`
		Cursor string `query:"cursor" maxLength:"40"`
		Limit  int    `query:"limit" minimum:"0" maximum:"100"`
		Unread bool   `query:"unread" doc:"Only unread items"`
	}) (notify.NotificationInbox, error) {
		return s.notifier.Inbox(ctx, a.tenantID, a.id, in.App, requestLocale(ctx, in.Locale), in.Cursor, in.Limit, in.Unread)
	})
	secured(api, "POST", "/v1/notification-inbox/read", "readNotificationInbox", func(ctx context.Context, a actor, in *struct {
		Body NotificationInboxRead
	}) (InboxReadResult, error) {
		ids := make([]guid.ID, 0, len(in.Body.IDs))
		for _, text := range in.Body.IDs {
			id, err := guid.Parse(text)
			if err != nil || id.Zero() {
				return InboxReadResult{}, ErrInvalid
			}
			ids = append(ids, id)
		}
		n, err := s.notifier.MarkRead(ctx, a.tenantID, a.id, in.Body.App, ids, in.Body.All)
		return InboxReadResult{Updated: n}, err
	})
	secured(api, "DELETE", "/v1/notification-inbox/{id}", "deleteNotificationInboxItem", func(ctx context.Context, a actor, in *struct {
		ID string `path:"id" maxLength:"20"`
	}) (completedAction, error) {
		id, err := guid.Parse(in.ID)
		if err != nil || id.Zero() {
			return completedAction{}, ErrNotFound
		}
		err = s.notifier.DeleteInbox(ctx, a.tenantID, a.id, id)
		return completedAction{Completed: err == nil}, err
	})

	secured(api, "GET", "/v1/console/notification-usage", "listNotificationUsage", func(ctx context.Context, a actor, in *struct {
		Tenant  string `query:"tenant" maxLength:"63" doc:"Organization slug; * for every organization (operator only)"`
		From    string `query:"from" maxLength:"10" doc:"First UTC day, YYYY-MM-DD; 30 days ago when absent"`
		To      string `query:"to" maxLength:"10" doc:"Last UTC day, YYYY-MM-DD; today when absent"`
		Channel string `query:"channel" enum:"apns,pushkit,fcm,sms,email,whatsapp,inbox"`
	}) (UsageList, error) {
		scope, err := s.recordScope(ctx, a, in.Tenant)
		if err != nil {
			return UsageList{}, err
		}
		to, from := time.Now().UTC(), time.Now().UTC().AddDate(0, 0, -30)
		for _, bound := range []struct {
			text string
			into *time.Time
		}{{in.From, &from}, {in.To, &to}} {
			if bound.text == "" {
				continue
			}
			day, err := time.Parse(time.DateOnly, bound.text)
			if err != nil {
				return UsageList{}, ErrInvalid
			}
			*bound.into = day
		}
		if to.Before(from) || to.Sub(from) > 400*24*time.Hour {
			return UsageList{}, ErrInvalid
		}
		items, err := s.notifier.Usage(ctx, scope, from, to, in.Channel)
		return UsageList{Items: items}, err
	})

	platformOperation(api, "/v1/platform/notification-contacts", "putPlatformNotificationContacts", s.platformContacts)
	platformOperation(api, "/v1/platform/notification-templates", "putPlatformNotificationTemplate",
		func(ctx context.Context, token string) (completedAction, error) {
			err := s.platformTemplate(ctx, token)
			return completedAction{Completed: err == nil}, err
		})
	platformOperation(api, "/v1/platform/notification-suppressions", "putPlatformNotificationSuppression",
		func(ctx context.Context, token string) (completedAction, error) {
			err := s.platformSuppression(ctx, token)
			return completedAction{Completed: err == nil}, err
		})

	// Provider delivery reports. Each SMS provider's URL names it and carries
	// its own callback_key, and the email URL the gateway's; the console
	// generates both. WhatsApp signs its body.
	callback := func(op huma.Operation) huma.Operation {
		op.MaxBodyBytes = 256 << 10
		op.SkipValidateBody = true // providers post their own formats; the handlers parse them
		op.Errors = []int{400, 401, 404}
		return op
	}
	huma.Register(api, callback(huma.Operation{Method: http.MethodGet, Path: "/v1/notification-callbacks/sms/{provider}/{key}",
		OperationID: "reportSMSProviderGet", Summary: "SMS delivery report (OneWaySMS)",
		Description: "The delivery report URL of one OneWaySMS provider, shown in the console. 404 for another type, an unknown provider or a wrong key."}),
		func(ctx context.Context, in *struct {
			SMSReportPath
			MTID   string `query:"mtid" maxLength:"128"`
			Status string `query:"status" maxLength:"16"`
		}) (*response[completedAction], error) {
			if kind, ok := s.notifier.SMSCallback(in.Provider, in.Key); !ok || kind != "onewaysms" {
				return nil, httpError(ErrNotFound)
			}
			if report, ok := notify.OneWayReport(in.MTID, in.Status); ok {
				report.Provider = in.Provider
				if err := s.notifier.Apply(ctx, []notify.Report{report}); err != nil {
					return nil, httpError(err)
				}
			}
			return &response[completedAction]{Body: completedAction{Completed: true}}, nil
		})
	huma.Register(api, callback(huma.Operation{Method: http.MethodPost, Path: "/v1/notification-callbacks/sms/{provider}/{key}",
		OperationID: "reportSMSProviderPost", Summary: "SMS delivery reports (Aliyun SmsReport)",
		Description: "The delivery report URL of one Aliyun provider, shown in the console. 404 for another type, an unknown provider or a wrong key."}),
		func(ctx context.Context, in *struct {
			SMSReportPath
			RawBody []byte `contentType:"application/json"`
		}) (*response[aliyunReply], error) {
			if kind, ok := s.notifier.SMSCallback(in.Provider, in.Key); !ok || kind != "aliyun" {
				return nil, httpError(ErrNotFound)
			}
			reports, err := notify.AliyunReports(in.RawBody)
			if err == nil {
				for i := range reports {
					reports[i].Provider = in.Provider
				}
				err = s.notifier.Apply(ctx, reports)
			}
			if err != nil {
				return nil, httpError(err)
			}
			return &response[aliyunReply]{Body: aliyunReply{Code: 0, Msg: "成功"}}, nil
		})
	// The v2.1.0 URLs with the shared sms.callback_key match reports by
	// message ID across every provider.
	huma.Register(api, callback(huma.Operation{Method: http.MethodGet, Path: "/v1/notification-callbacks/onewaysms/{key}",
		OperationID: "reportOneWaySMS", Summary: "OneWaySMS delivery report (deprecated)", Deprecated: true,
		Description: "Deprecated: use /v1/notification-callbacks/sms/{provider}/{key}. Accepts the shared sms.callback_key of IM_PUSH_CONFIG " +
			"and matches the report among every SMS provider's deliveries."}),
		func(ctx context.Context, in *struct {
			Key    string `path:"key" maxLength:"256"`
			MTID   string `query:"mtid" maxLength:"128"`
			Status string `query:"status" maxLength:"16"`
		}) (*response[completedAction], error) {
			if !s.notifier.CallbackKey("sms", in.Key) {
				return nil, httpError(ErrNotFound)
			}
			if report, ok := notify.OneWayReport(in.MTID, in.Status); ok {
				if err := s.notifier.Apply(ctx, []notify.Report{report}); err != nil {
					return nil, httpError(err)
				}
			}
			return &response[completedAction]{Body: completedAction{Completed: true}}, nil
		})
	huma.Register(api, callback(huma.Operation{Method: http.MethodPost, Path: "/v1/notification-callbacks/aliyun/{key}",
		OperationID: "reportAliyunSMS", Summary: "Aliyun SMS delivery reports (deprecated)", Deprecated: true,
		Description: "Deprecated: use /v1/notification-callbacks/sms/{provider}/{key}. Accepts the shared sms.callback_key of IM_PUSH_CONFIG " +
			"and matches the reports among every SMS provider's deliveries."}),
		func(ctx context.Context, in *struct {
			Key     string `path:"key" maxLength:"256"`
			RawBody []byte `contentType:"application/json"`
		}) (*response[aliyunReply], error) {
			if !s.notifier.CallbackKey("sms", in.Key) {
				return nil, httpError(ErrNotFound)
			}
			reports, err := notify.AliyunReports(in.RawBody)
			if err == nil {
				err = s.notifier.Apply(ctx, reports)
			}
			if err != nil {
				return nil, httpError(err)
			}
			return &response[aliyunReply]{Body: aliyunReply{Code: 0, Msg: "成功"}}, nil
		})
	huma.Register(api, callback(huma.Operation{Method: http.MethodGet, Path: "/v1/notification-callbacks/whatsapp",
		OperationID: "verifyWhatsAppWebhook", Summary: "WhatsApp webhook verification"}),
		func(ctx context.Context, in *struct {
			Mode      string `query:"hub.mode" maxLength:"32"`
			Token     string `query:"hub.verify_token" maxLength:"256"`
			Challenge string `query:"hub.challenge" maxLength:"256"`
		}) (*rawPage, error) {
			if !s.notifier.WhatsAppVerify(in.Mode, in.Token) {
				return nil, huma.Error401Unauthorized("verification failed")
			}
			return &rawPage{ContentType: "text/plain; charset=utf-8", CacheControl: "no-store", Body: []byte(in.Challenge)}, nil
		})
	huma.Register(api, callback(huma.Operation{Method: http.MethodPost, Path: "/v1/notification-callbacks/whatsapp",
		OperationID: "reportWhatsApp", Summary: "WhatsApp message statuses"}),
		func(ctx context.Context, in *struct {
			Signature string `header:"X-Hub-Signature-256" maxLength:"128"`
			RawBody   []byte `contentType:"application/json"`
		}) (*response[completedAction], error) {
			if !s.notifier.WhatsAppSigned(in.RawBody, in.Signature) {
				return nil, huma.Error401Unauthorized("bad signature")
			}
			reports, err := notify.WhatsAppReports(in.RawBody)
			if err == nil {
				err = s.notifier.Apply(ctx, reports)
			}
			if err != nil {
				return nil, httpError(err)
			}
			return &response[completedAction]{Body: completedAction{Completed: true}}, nil
		})
	huma.Register(api, callback(huma.Operation{Method: http.MethodPost, Path: "/v1/notification-callbacks/email/{key}",
		OperationID: "reportEmail", Summary: "Mail gateway delivery events",
		Description: "The URL carries the email gateway's callback_key; the console generates it and shows this URL."}),
		func(ctx context.Context, in *struct {
			Key  string `path:"key" maxLength:"256"`
			Body struct {
				Events []notify.EmailReport `json:"events" maxItems:"500"`
			}
		}) (*response[completedAction], error) {
			if !s.notifier.CallbackKey("email", in.Key) {
				return nil, httpError(ErrNotFound)
			}
			reports := make([]notify.Report, 0, len(in.Body.Events))
			for _, event := range in.Body.Events {
				reports = append(reports, event.Report())
			}
			if err := s.notifier.Apply(ctx, reports); err != nil {
				return nil, httpError(err)
			}
			return &response[completedAction]{Body: completedAction{Completed: true}}, nil
		})

	// One-click unsubscribe from marketing email (RFC 8058). GET only shows
	// a confirmation, so link scanners do not unsubscribe anyone.
	unsubscribe := func(apply bool) func(context.Context, *unsubscribeInput) (*rawPage, error) {
		return func(ctx context.Context, in *unsubscribeInput) (*rawPage, error) {
			locale := headerLocale(in.AcceptLanguage)
			err := s.notifier.Unsubscribe(ctx, in.Token, apply)
			state := "confirm"
			switch {
			case errors.Is(err, notify.ErrInvalid):
				state = "invalid"
			case err != nil:
				return nil, httpError(err)
			case apply:
				state = "done"
			}
			return &rawPage{ContentType: "text/html; charset=utf-8", CacheControl: "no-store",
				Body: []byte(unsubscribePage(locale, state, in.Token))}, nil
		}
	}
	huma.Register(api, huma.Operation{Method: http.MethodGet, Path: "/v1/notification-unsubscribe",
		OperationID: "showNotificationUnsubscribe", Summary: "Confirm unsubscribing from marketing email",
		Errors: []int{429}}, unsubscribe(false))
	apply := unsubscribe(true)
	huma.Register(api, huma.Operation{Method: http.MethodPost, Path: "/v1/notification-unsubscribe",
		OperationID: "applyNotificationUnsubscribe", Summary: "Unsubscribe from marketing email",
		MaxBodyBytes: 4096, SkipValidateBody: true, Errors: []int{429}}, func(ctx context.Context, in *struct {
		Token          string `query:"token" maxLength:"400"`
		AcceptLanguage string `header:"Accept-Language" maxLength:"256"`
		RawBody        []byte `contentType:"application/x-www-form-urlencoded"`
	}) (*rawPage, error) {
		return apply(ctx, &unsubscribeInput{Token: in.Token, AcceptLanguage: in.AcceptLanguage})
	})
}

type unsubscribeInput struct {
	Token          string `query:"token" maxLength:"400"`
	AcceptLanguage string `header:"Accept-Language" maxLength:"256"`
}

var unsubscribeText = map[string]map[string]string{
	"zh-CN": {"confirm": "确定不再接收这类营销邮件吗？", "button": "退订", "done": "已退订。你可以随时在应用的通知设置中重新开启。",
		"invalid": "这个退订链接无效或已过期。"},
	"en-US": {"confirm": "Stop receiving this kind of marketing email?", "button": "Unsubscribe",
		"done": "You are unsubscribed. You can turn it back on in the app's notification settings.", "invalid": "This unsubscribe link is not valid."},
	"ms-MY": {"confirm": "Berhenti menerima e-mel pemasaran jenis ini?", "button": "Berhenti langgan",
		"done":    "Anda telah berhenti melanggan. Anda boleh menghidupkannya semula dalam tetapan pemberitahuan aplikasi.",
		"invalid": "Pautan berhenti langgan ini tidak sah."},
}

func unsubscribePage(locale, state, token string) string {
	text, ok := unsubscribeText[locale]
	if !ok {
		text = unsubscribeText["en-US"]
		for key, value := range unsubscribeText {
			if strings.HasPrefix(locale, key[:2]) {
				text = value
			}
		}
	}
	body := "<p>" + html.EscapeString(text[state]) + "</p>"
	if state == "confirm" {
		body += `<form method="post" action="?token=` + html.EscapeString(token) + `"><input type="hidden" name="List-Unsubscribe" value="One-Click">` +
			`<button type="submit">` + html.EscapeString(text["button"]) + `</button></form>`
	}
	return `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<meta name="robots" content="noindex"><title>` + html.EscapeString(text["button"]) + `</title><style>body{font:16px/1.5 system-ui,sans-serif;` +
		`max-width:32rem;margin:15vh auto;padding:0 16px;color:#1f2328;background:#fff}button{font:inherit;padding:.5rem 1.25rem}` +
		`@media (prefers-color-scheme:dark){body{color:#e6edf3;background:#0d1117}}</style></head><body>` + body + `</body></html>`
}

// platformContacts sets the phone, email and locale of people the platform knows.
func (s *Service) platformContacts(ctx context.Context, token string) (result ContactsResult, err error) {
	claims, settle, err := s.accept(ctx, token, "notify.contact")
	if err != nil {
		return ContactsResult{}, err
	}
	defer settle(&err)
	var items []struct {
		Target notify.Target `json:"target"`
		Phone  *string       `json:"phone"`
		Email  *string       `json:"email"`
		Locale *string       `json:"locale"`
	}
	if len(claims.Contacts) == 0 || json.Unmarshal(claims.Contacts, &items) != nil || len(items) == 0 || len(items) > 100 {
		return ContactsResult{}, ErrInvalid
	}
	tenant, err := s.ensureOrgs(ctx, claims.Tenant)
	if err != nil {
		return ContactsResult{}, err
	}
	result.Unknown = []notify.Target{}
	contacts := make([]notify.Contact, 0, len(items))
	for _, item := range items {
		if item.Target.Sub == "" {
			return ContactsResult{}, ErrInvalid
		}
		actor, err := s.resolveTarget(ctx, tenant, item.Target)
		if err != nil {
			return ContactsResult{}, err
		}
		if actor.Zero() {
			result.Unknown = append(result.Unknown, notify.Target{Sub: item.Target.Sub, Org: item.Target.Org, Staff: item.Target.Staff})
			continue
		}
		contacts = append(contacts, notify.Contact{Actor: actor, Phone: item.Phone, Email: item.Email, Locale: item.Locale})
	}
	if err := s.notifier.SetContacts(ctx, tenant, contacts, platformOrigin(claims)); err != nil {
		return ContactsResult{}, err
	}
	result.Updated = len(contacts)
	return result, nil
}

// platformTemplate registers a template; shared ones only from the operator.
func (s *Service) platformTemplate(ctx context.Context, token string) (err error) {
	claims, settle, err := s.accept(ctx, token, "notify.template")
	if err != nil {
		return err
	}
	defer settle(&err)
	var t struct {
		notify.Template
		Shared bool `json:"shared"`
	}
	if len(claims.Template) == 0 || json.Unmarshal(claims.Template, &t) != nil {
		return ErrInvalid
	}
	tenant, err := s.ensureOrgs(ctx, claims.Tenant)
	if err != nil {
		return err
	}
	t.Template.Tenant = tenant
	if t.Shared {
		operator, err := s.operatorTenant(ctx, tenant)
		if err != nil {
			return err
		}
		if !operator {
			return ErrForbidden
		}
		t.Template.Tenant = 0
	}
	return s.notifier.PutTemplate(ctx, t.Template, platformOrigin(claims))
}

// platformSuppression blocks or unblocks an address for the organization.
func (s *Service) platformSuppression(ctx context.Context, token string) (err error) {
	claims, settle, err := s.accept(ctx, token, "notify.suppression")
	if err != nil {
		return err
	}
	defer settle(&err)
	var x struct {
		Channel string `json:"channel"`
		Address string `json:"address"`
		Reason  string `json:"reason"`
		Remove  bool   `json:"remove"`
	}
	if len(claims.Suppression) == 0 || json.Unmarshal(claims.Suppression, &x) != nil {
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
	return s.notifier.Suppress(ctx, notify.Suppression{Tenant: row.id, Channel: x.Channel, Address: x.Address, Reason: x.Reason,
		Remove: x.Remove}, platformOrigin(claims))
}

// TopicsResult answers a topic membership change.
type TopicsResult struct {
	Added   int             `json:"added"`
	Removed int             `json:"removed"`
	Unknown []notify.Target `json:"unknown" doc:"Targets IM has never seen; they were not added"`
}

// TopicList is the topics a person is in.
type TopicList struct {
	Topics []notify.TopicMembership `json:"topics"`
}

// PolicyView is an organization's own sending policy and the one in effect.
type PolicyView struct {
	Own       *notify.Policy `json:"own,omitempty" doc:"The organization's own settings; absent fields inherit the default"`
	Effective notify.Policy  `json:"effective"`
	Default   *notify.Policy `json:"default,omitempty" doc:"The platform default, which fills every field an organization leaves empty"`
}

func registerNotifyScheduling(api huma.API, s *Service) {
	secured(api, "GET", "/v1/notification-topics", "listNotificationTopics", func(ctx context.Context, a actor, in *struct {
		App string `query:"app" maxLength:"64" doc:"App ID; default when absent"`
	}) (TopicList, error) {
		topics, err := s.notifier.Topics(ctx, a.tenantID, a.id, in.App)
		return TopicList{Topics: topics}, err
	})
	secured(api, "DELETE", "/v1/notification-topics/{app}/{topic}", "leaveNotificationTopic", func(ctx context.Context, a actor, in *struct {
		App   string `path:"app" maxLength:"64"`
		Topic string `path:"topic" maxLength:"64"`
	}) (completedAction, error) {
		err := s.notifier.LeaveTopic(ctx, a.tenantID, a.id, in.App, in.Topic, s.userOrigin(ctx, a, "user"))
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "GET", "/v1/console/notification-policy", "getNotificationPolicy", func(ctx context.Context, a actor, in *struct {
		Tenant string `query:"tenant" maxLength:"63" doc:"Organization slug (operator only for others)"`
	}) (PolicyView, error) {
		scope, err := s.recordScope(ctx, a, in.Tenant)
		if err != nil || scope.All {
			if scope.All {
				err = ErrInvalid
			}
			return PolicyView{}, err
		}
		return s.notifyPolicy(ctx, scope.Tenant)
	})

	platformOperation(api, "/v1/platform/notification-cancellations", "cancelPlatformNotification", s.platformCancel)
	platformOperation(api, "/v1/platform/notification-topics", "changePlatformNotificationTopic", s.platformTopic)
	platformOperation(api, "/v1/platform/notification-policies", "putPlatformNotificationPolicy",
		func(ctx context.Context, token string) (completedAction, error) {
			err := s.platformPolicy(ctx, token)
			return completedAction{Completed: err == nil}, err
		})
}

func (s *Service) notifyPolicy(ctx context.Context, tenant guid.ID) (PolicyView, error) {
	effective, err := s.notifier.PolicyFor(ctx, s.db, tenant)
	if err != nil {
		return PolicyView{}, err
	}
	own, err := s.notifier.OwnPolicy(ctx, tenant)
	if err != nil {
		return PolicyView{}, err
	}
	shared, err := s.notifier.OwnPolicy(ctx, 0)
	return PolicyView{Own: own, Effective: effective, Default: shared}, err
}

// existingOrg reads the organization an assertion names, without creating it.
func (s *Service) existingOrg(ctx context.Context, claims platformClaims) (guid.ID, error) {
	if _, err := claims.Tenant.chain(); err != nil {
		return 0, err
	}
	row, err := readOrg(ctx, s.db, claims.Tenant.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return row.id, err
}

func (s *Service) platformCancel(ctx context.Context, token string) (result notify.Canceled, err error) {
	claims, settle, err := s.accept(ctx, token, "notify.cancel")
	if err != nil {
		return notify.Canceled{}, err
	}
	defer settle(&err)
	var query struct {
		ID        guid.ID `json:"id"`
		ClientRef string  `json:"client_ref"`
	}
	if len(claims.Query) == 0 || json.Unmarshal(claims.Query, &query) != nil || (query.ID.Zero() == (query.ClientRef == "")) {
		return notify.Canceled{}, ErrInvalid
	}
	tenant, err := s.existingOrg(ctx, claims)
	if err != nil {
		return notify.Canceled{}, err
	}
	return s.notifier.Cancel(ctx, tenant, query.ID, query.ClientRef, platformOrigin(claims))
}

func (s *Service) platformTopic(ctx context.Context, token string) (result TopicsResult, err error) {
	claims, settle, err := s.accept(ctx, token, "notify.topic")
	if err != nil {
		return TopicsResult{}, err
	}
	defer settle(&err)
	var change struct {
		App    string          `json:"app"`
		Topic  string          `json:"topic"`
		Add    []notify.Target `json:"add"`
		Remove []notify.Target `json:"remove"`
	}
	if len(claims.Topic) == 0 || json.Unmarshal(claims.Topic, &change) != nil || len(change.Add)+len(change.Remove) == 0 ||
		len(change.Add) > 100 || len(change.Remove) > 100 {
		return TopicsResult{}, ErrInvalid
	}
	tenant, err := s.ensureOrgs(ctx, claims.Tenant)
	if err != nil {
		return TopicsResult{}, err
	}
	result.Unknown = []notify.Target{}
	resolve := func(targets []notify.Target) ([]guid.ID, error) {
		var actors []guid.ID
		for _, target := range targets {
			if target.Sub == "" {
				return nil, ErrInvalid
			}
			actor, err := s.resolveTarget(ctx, tenant, target)
			if err != nil {
				return nil, err
			}
			if actor.Zero() {
				result.Unknown = append(result.Unknown, notify.Target{Sub: target.Sub, Org: target.Org, Staff: target.Staff})
				continue
			}
			actors = append(actors, actor)
		}
		return actors, nil
	}
	add, err := resolve(change.Add)
	if err != nil {
		return TopicsResult{}, err
	}
	remove, err := resolve(change.Remove)
	if err != nil {
		return TopicsResult{}, err
	}
	result.Added, result.Removed, err = s.notifier.ChangeTopic(ctx, notify.TopicChange{Tenant: tenant, App: change.App,
		Topic: change.Topic, Add: add, Remove: remove}, platformOrigin(claims))
	return result, err
}

func (s *Service) platformPolicy(ctx context.Context, token string) (err error) {
	claims, settle, err := s.accept(ctx, token, "notify.policy")
	if err != nil {
		return err
	}
	defer settle(&err)
	var p struct {
		notify.Policy
		Shared bool `json:"shared"`
	}
	if len(claims.Policy) == 0 || json.Unmarshal(claims.Policy, &p) != nil {
		return ErrInvalid
	}
	tenant, err := s.ensureOrgs(ctx, claims.Tenant)
	if err != nil {
		return err
	}
	p.Policy.Tenant = tenant
	if p.Shared {
		operator, err := s.operatorTenant(ctx, tenant)
		if err != nil {
			return err
		}
		if !operator {
			return ErrForbidden
		}
		p.Policy.Tenant = 0
	}
	return s.notifier.PutPolicy(ctx, p.Policy, platformOrigin(claims))
}
