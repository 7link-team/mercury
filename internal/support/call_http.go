package support

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"sevenlink.im/internal/rtc"
	"sevenlink.im/pkg/guid"
)

type CallPath struct {
	ConversationPath
	CallID string `path:"call_id" maxLength:"36"`
}

func registerCalls(api huma.API, s *Service) {
	secured(api, "GET", "/v1/capabilities", "getCapabilities", func(ctx context.Context, caller actor, _ *struct{}) (Capabilities, error) {
		_, enabled, err := s.callProvider(ctx, s.db, caller.tenantID)
		if err != nil {
			return Capabilities{}, err
		}
		link, linked, err := s.platformLinkFor(ctx, caller)
		return Capabilities{Voice: enabled, Attachments: s.attachments != nil, PlatformSupport: linked, PlatformName: link.name}, err
	})
	secured(api, "GET", "/v1/calls", "listActiveCalls", func(ctx context.Context, caller actor, _ *struct{}) ([]Call, error) {
		return s.activeCalls(ctx, caller)
	})
	const parent = "/v1/conversations/{id}/calls"
	secured(api, "GET", parent+"/latest", "getLatestCall", func(ctx context.Context, caller actor, in *struct {
		ConversationPath
	}) (Call, error) {
		id, err := s.resolveConversationID(ctx, caller.tenantID, in.ID)
		if err != nil {
			return Call{}, err
		}
		return s.latestCall(ctx, caller, id)
	})
	secured(api, "POST", parent, "createCall", func(ctx context.Context, caller actor, in *struct {
		ConversationPath
		Body struct {
			RequestKey string `json:"request_key" maxLength:"36"`
		}
	}) (Call, error) {
		id, err := s.resolveConversationID(ctx, caller.tenantID, in.ID)
		if err != nil {
			return Call{}, err
		}
		return s.startCall(ctx, caller, id, in.Body.RequestKey)
	})
	secured(api, "POST", parent+"/{call_id}/state", "changeCallState", func(ctx context.Context, caller actor, in *struct {
		CallPath
		Body struct {
			Action string `json:"action" enum:"accept,decline,end"`
		}
	}) (Call, error) {
		id, err := s.resolveConversationID(ctx, caller.tenantID, in.ID)
		if err != nil {
			return Call{}, err
		}
		callID, err := s.resolveCallID(ctx, caller, id, in.CallID)
		if err != nil {
			return Call{}, err
		}
		return s.changeCall(ctx, caller, id, callID, in.Body.Action)
	})
	secured(api, "POST", parent+"/{call_id}/credentials", "issueCallCredentials",
		func(ctx context.Context, caller actor, in *CallPath) (rtc.Credentials, error) {
			id, err := s.resolveConversationID(ctx, caller.tenantID, in.ID)
			if err != nil {
				return rtc.Credentials{}, err
			}
			callID, err := s.resolveCallID(ctx, caller, id, in.CallID)
			if err != nil {
				return rtc.Credentials{}, err
			}
			return s.joinCall(ctx, caller, id, callID)
		})
}

func (s *Service) resolveCallID(ctx context.Context, caller actor, conversationID guid.ID, key string) (guid.ID, error) {
	id, err := guid.Parse(key)
	if err == nil && !id.Zero() && id.String() == key {
		return id, nil
	}
	if !keyPattern.MatchString(key) {
		return 0, ErrNotFound
	}
	err = s.db.QueryRowContext(ctx, `SELECT id FROM calls WHERE tenant_id = ? AND conversation_id = ?
		AND legacy_call_key = ? AND (caller_id = ? OR callee_id = ?)`,
		caller.tenantID, conversationID, key, caller.id, caller.id).Scan(&id)
	return id, lookupError(err)
}
