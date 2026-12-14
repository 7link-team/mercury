package support

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/providers"
	"sevenlink.im/internal/rtc"
	"sevenlink.im/internal/settings"
)

type ConversationPath struct {
	ID string `path:"id" maxLength:"36"`
}
type response[T any] struct{ Body T }

func Register(api huma.API, s *Service) {
	authorize(api, s)
	s.protectPublicEndpoints(api)
	api.OpenAPI().Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearer": {Type: "http", Scheme: "bearer"},
	}
	s.registerPlatform(api)
	registerNotifications(api, s)
	s.registerSetup(api)
	huma.Register(api, huma.Operation{Method: http.MethodPost, Path: "/v1/tenants/{slug}/guest-sessions",
		OperationID: "openGuestSession", MaxBodyBytes: 1024, Errors: []int{400, 403, 404, 429, 503}}, func(ctx context.Context, in *struct {
		Slug string `path:"slug" maxLength:"63"`
	}) (*response[Session], error) {
		return respond(s.OpenGuest(ctx, in.Slug))
	})
	secured(api, "GET", "/v1/session", "getSession", func(ctx context.Context, a actor, _ *struct{}) (SessionInfo, error) {
		info := SessionInfo{ActorID: a.id, Role: a.role, Admin: a.admin, ExpiresAt: a.expiresAt}
		if !a.requesterQueueID.Zero() {
			info.QueueID = a.requesterQueueID.String()
		}
		err := s.db.QueryRowContext(ctx, "SELECT slug, display_name FROM tenants WHERE id = ?", a.tenantID).Scan(&info.Tenant.Slug, &info.Tenant.Name)
		if err != nil {
			return info, lookupError(err)
		}
		if a.role == "agent" {
			err = s.db.QueryRowContext(ctx, "SELECT COALESCE(NULLIF(display_name, ''), login_name) FROM staff_accounts WHERE tenant_id = ? AND actor_id = ?",
				a.tenantID, a.id).Scan(&info.Name)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return info, err
			}
		}
		info.Operator, err = s.isOperator(ctx, a)
		return info, err
	})
	secured(api, "GET", "/v1/conversations/{id}/context", "getConversationContext", func(ctx context.Context, a actor, in *struct {
		ConversationPath
	}) (ConversationContext, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return ConversationContext{}, err
		}
		return s.conversationContext(ctx, a, id)
	})
	// changeConversationItem lets the requester point their own open
	// conversation at the product they came back from. Agents see it as unverified.
	secured(api, "PUT", "/v1/conversations/{id}/context/item", "changeConversationItem", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		Body ContextItem
	}) (ContextItem, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return ContextItem{}, err
		}
		return s.changeContextItem(ctx, a, id, in.Body)
	})
	secured(api, "GET", "/v1/realtime/users", "listRealtimeUsers", func(ctx context.Context, a actor, _ *struct{}) (RealtimeUsers, error) {
		return s.realtimeUsers(ctx, a)
	})
	secured(api, "POST", "/v1/platform-support/sessions", "openPlatformSupportSession", func(ctx context.Context, a actor, _ *struct{}) (Session, error) {
		return s.openPlatformSupport(ctx, a)
	})
	secured(api, "GET", "/v1/conversations", "listConversations", func(ctx context.Context, a actor, _ *struct{}) ([]Conversation, error) {
		return s.list(ctx, a)
	})
	secured(api, "GET", "/v1/conversations/page", "browseConversations", func(ctx context.Context, a actor, in *struct {
		Query  string `query:"q" maxLength:"100"`
		Cursor string `query:"cursor" maxLength:"150"`
		Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"30"`
	}) (InboxPage, error) {
		return s.inbox(ctx, a, in.Query, in.Cursor, in.Limit)
	})
	secured(api, "GET", "/v1/conversations/{id}", "getConversation", func(ctx context.Context, a actor, in *struct {
		ConversationPath
	}) (InboxItem, error) {
		return s.inboxItem(ctx, a, in.ID)
	})
	secured(api, "PUT", "/v1/conversations/{id}/read", "markConversationRead", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		Body struct {
			Sequence int64 `json:"sequence" minimum:"1"`
		}
	}) (completedAction, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return completedAction{}, err
		}
		err = s.readThrough(ctx, a, id, in.Body.Sequence)
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "POST", "/v1/conversations", "createConversation", func(ctx context.Context, a actor, in *struct {
		Body struct {
			RequestKey string `json:"request_key" maxLength:"36"`
			Subject    string `json:"subject" maxLength:"160"`
			QueueID    string `json:"queue_id,omitempty" maxLength:"36"`
			// Context describes the client and the item being discussed. Agents see it as unverified.
			Context *ClientContext `json:"context,omitempty"`
		}
	}) (Conversation, error) {
		return s.create(ctx, a, in.Body.RequestKey, in.Body.Subject, in.Body.QueueID, in.Body.Context)
	})
	secured(api, "POST", "/v1/conversations/{id}/claim", "claimConversation", func(ctx context.Context, a actor, in *struct {
		ConversationPath
	}) (Conversation, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return Conversation{}, err
		}
		return s.claim(ctx, a, id)
	})
	secured(api, "POST", "/v1/conversations/{id}/messages", "sendMessage", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		Body struct {
			RequestKey string `json:"request_key" maxLength:"36"`
			Body       string `json:"body" maxLength:"4000"`
		}
	}) (Message, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return Message{}, err
		}
		return s.send(ctx, a, id, in.Body.RequestKey, in.Body.Body)
	})
	secured(api, "GET", "/v1/conversations/{id}/messages", "listMessages", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		After  int64 `query:"after" minimum:"0" doc:"Messages after this sequence, oldest first"`
		Before int64 `query:"before" minimum:"0" doc:"When set, the latest messages before this sequence instead, still oldest first; last_sequence + 1 opens a conversation at its newest page"`
		Limit  int   `query:"limit" minimum:"1" maximum:"100" default:"50"`
	}) ([]Message, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return nil, err
		}
		return s.history(ctx, a, id, in.After, in.Before, in.Limit)
	})
	registerAttachments(api, s)
	registerTickets(api, s)
	registerCalls(api, s)
	registerAccounts(api, s)
	s.registerHandoffs(api)
	s.registerCards(api)
	s.registerCatalog(api)
	s.registerGuestAccess(api)
	registerDevices(api, s)
	registerQueues(api, s)
	registerSchedules(api, s)
	registerReports(api, s)
	registerInboundEmail(api, s)
	registerKnowledge(api, s)
	registerQuickReplies(api, s)
	registerConsole(api, s)
	registerQueueExperience(api, s)
	secured(api, "GET", "/v1/routing", "getAgentRouting", func(ctx context.Context, caller actor, _ *struct{}) (AgentRouting, error) {
		return s.agentRouting(ctx, caller)
	})
	secured(api, "PUT", "/v1/routing/availability", "markAgentAvailability", func(ctx context.Context, caller actor, in *struct {
		Body struct {
			Available bool `json:"available"`
		}
	}) (AgentRouting, error) {
		return s.markAvailability(ctx, caller, in.Body.Available)
	})
	secured(api, "PUT", "/v1/staff/{id}/capacity", "setAgentCapacity", func(ctx context.Context, caller actor, in *struct {
		ID   string `path:"id" maxLength:"36"`
		Body struct {
			Capacity int `json:"capacity" minimum:"1" maximum:"100"`
		}
	}) (completedAction, error) {
		actorID, err := s.resolveActorID(ctx, caller.tenantID, in.ID)
		if err != nil {
			return completedAction{}, err
		}
		err = s.setAgentCapacity(ctx, caller, actorID, in.Body.Capacity)
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "GET", "/v1/conversations/transfer-targets", "listTransferTargets", func(ctx context.Context, a actor, in *struct {
		After string `query:"after" maxLength:"64"`
		Query string `query:"q" maxLength:"100" doc:"Matches logins and display names that contain it, ignoring case"`
		Room  string `query:"conversation_id" maxLength:"36"`
	}) ([]TransferTarget, error) {
		return s.transferTargets(ctx, a, in.After, in.Query, in.Room)
	})
	secured(api, "POST", "/v1/conversations/{id}/transfer", "transferConversation", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		Body struct {
			AgentID string `json:"agent_id" maxLength:"36"`
		}
	}) (Conversation, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return Conversation{}, err
		}
		if a.role != "agent" {
			return Conversation{}, ErrForbidden
		}
		actorID, err := s.resolveActorID(ctx, a.tenantID, in.Body.AgentID)
		if err != nil {
			return Conversation{}, err
		}
		return s.transfer(ctx, a, id, actorID)
	})
	secured(api, "POST", "/v1/conversations/{id}/close", "closeConversation", func(ctx context.Context, a actor, in *ConversationPath) (Conversation, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return Conversation{}, err
		}
		return s.closeConversation(ctx, a, id)
	})
}

func secured[I, O any](api huma.API, method, path, id string, handler func(context.Context, actor, *I) (O, error)) {
	securedBody(api, method, path, id, 32*1024, handler)
}

// securedBody is secured with another request body limit in bytes.
func securedBody[I, O any](api huma.API, method, path, id string, maxBody int64, handler func(context.Context, actor, *I) (O, error)) {
	huma.Register(api, huma.Operation{Method: method, Path: path, OperationID: id, MaxBodyBytes: maxBody,
		Security: []map[string][]string{{"bearer": {}}},
		// 429: guest sessions are held to per-minute quotas (see guestOverQuota).
		Errors: []int{400, 401, 403, 404, 409, 422, 429, 500, 503}},
		func(ctx context.Context, in *I) (*response[O], error) {
			caller, ok := ctx.Value(callerKey{}).(actor)
			if !ok {
				return nil, huma.Error401Unauthorized(ErrUnauthorized.Error())
			}
			return respond(handler(ctx, caller, in))
		})
}

type callerKey struct{}

func authorize(api huma.API, s *Service) {
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		if len(ctx.Operation().Security) == 0 {
			next(ctx)
			return
		}
		ctx.SetHeader("Cache-Control", "no-store")
		caller, err := s.authenticate(ctx.Context(), ctx.Header("Authorization"))
		if err != nil {
			failure := httpError(err)
			if failure.GetStatus() == 401 {
				ctx.SetHeader("WWW-Authenticate", "Bearer")
			}
			_ = huma.WriteErr(api, ctx, failure.GetStatus(), failure.Error())
			return
		}
		if caller.role == "guest" && s.guestOverQuota(api, ctx, caller) {
			return
		}
		value := context.WithValue(ctx.Context(), callerKey{}, caller)
		value = context.WithValue(value, requestMetaKey{}, requestMeta{
			remote: ctx.RemoteAddr(), forwarded: ctx.Header("X-Forwarded-For"), userAgent: ctx.Header("User-Agent"),
			acceptLanguage: ctx.Header("Accept-Language"),
		})
		next(huma.WithContext(ctx, value))
	})
}

func respond[T any](value T, err error) (*response[T], error) {
	var wait RetryAfter
	if errors.As(err, &wait) {
		return nil, huma.ErrorWithHeaders(httpError(err), http.Header{"Retry-After": {strconv.Itoa(int(wait))}})
	}
	if err != nil {
		return nil, httpError(err)
	}
	return &response[T]{Body: value}, nil
}

func httpError(err error) huma.StatusError {
	switch {
	case errors.Is(err, ErrVariantRequired), errors.Is(err, ErrUnknownVariant):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, ErrInvalid), errors.Is(err, notify.ErrInvalid):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, settings.ErrInvalid), errors.Is(err, settings.ErrReason), errors.Is(err, providers.ErrInvalid):
		return huma.Error422UnprocessableEntity(err.Error())
	case errors.Is(err, settings.ErrUnknown), errors.Is(err, providers.ErrUnknownKind), errors.Is(err, providers.ErrNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, settings.ErrStale), errors.Is(err, settings.ErrNoKey), errors.Is(err, providers.ErrLocked):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, ErrUnauthorized):
		return huma.Error401Unauthorized(err.Error())
	case errors.Is(err, ErrForbidden):
		return huma.Error403Forbidden(err.Error())
	case errors.Is(err, ErrNotFound), errors.Is(err, notify.ErrNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, rtc.ErrUnavailable), errors.Is(err, ErrAttachmentsUnavailable), errors.Is(err, ErrEmailReplyUnavailable),
		errors.Is(err, ErrRealtimeUnavailable), errors.Is(err, ErrSettingsUnavailable), errors.Is(err, ErrTrendsUnavailable),
		errors.Is(err, ErrArchiveUnavailable), errors.Is(err, ErrPlatformUnavailable), errors.Is(err, ErrCatalogUnavailable),
		errors.Is(err, notify.ErrUnavailable):
		return huma.Error503ServiceUnavailable(err.Error())
	case errors.Is(err, ErrTooManyRequests), errors.Is(err, notify.ErrRateLimited):
		return huma.NewError(http.StatusTooManyRequests, err.Error())
	case errors.Is(err, ErrAtCapacity):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, ErrConflict), errors.Is(err, notify.ErrConflict):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, ErrNotWaiting):
		return huma.Error409Conflict(err.Error())
	default:
		slog.Error("support request failed", "error", err)
		return huma.Error500InternalServerError("request failed")
	}
}
