package support

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"sevenlink.im/internal/rtc"
)

type CallPath struct {
	ConversationPath
	CallID string `path:"call_id" maxLength:"36"`
}

func registerCalls(api huma.API, s *Service) {
	secured(api, "GET", "/v1/capabilities", "getCapabilities", func(ctx context.Context, caller actor, _ *struct{}) (struct {
		Voice       bool `json:"voice"`
		Attachments bool `json:"attachments"`
	}, error) {
		_, enabled, err := s.callProvider(ctx, s.db, caller.tenantID)
		return struct {
			Voice       bool `json:"voice"`
			Attachments bool `json:"attachments"`
		}{Voice: enabled, Attachments: s.attachments != nil}, err
	})
	secured(api, "GET", "/v1/calls", "listActiveCalls", func(ctx context.Context, caller actor, _ *struct{}) ([]Call, error) {
		return s.activeCalls(ctx, caller)
	})
	const parent = "/v1/conversations/{id}/calls"
	secured(api, "GET", parent+"/latest", "getLatestCall", func(ctx context.Context, caller actor, in *struct {
		ConversationPath
	}) (Call, error) {
		return s.latestCall(ctx, caller, in.ID)
	})
	secured(api, "POST", parent, "createCall", func(ctx context.Context, caller actor, in *struct {
		ConversationPath
		Body struct {
			RequestKey string `json:"request_key" maxLength:"36"`
		}
	}) (Call, error) {
		return s.startCall(ctx, caller, in.ID, in.Body.RequestKey)
	})
	secured(api, "POST", parent+"/{call_id}/state", "changeCallState", func(ctx context.Context, caller actor, in *struct {
		CallPath
		Body struct {
			Action string `json:"action" enum:"accept,decline,end"`
		}
	}) (Call, error) {
		return s.changeCall(ctx, caller, in.ID, in.CallID, in.Body.Action)
	})
	secured(api, "POST", parent+"/{call_id}/credentials", "issueCallCredentials",
		func(ctx context.Context, caller actor, in *CallPath) (rtc.Credentials, error) {
			return s.joinCall(ctx, caller, in.ID, in.CallID)
		})
}
