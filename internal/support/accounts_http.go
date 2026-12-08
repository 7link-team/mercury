package support

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type completedAction struct {
	Completed bool `json:"completed"`
}

func registerAccounts(api huma.API, s *Service) {
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/v1/staff/login", OperationID: "loginStaff",
		MaxBodyBytes: 4096, Errors: []int{401, 429, 500, 503},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Tenant   string `json:"tenant" maxLength:"63"`
			Login    string `json:"login" maxLength:"64"`
			Password string `json:"password" maxLength:"256"`
		}
	}) (*response[Session], error) {
		return respond(s.loginStaff(ctx, in.Body.Tenant, in.Body.Login, in.Body.Password))
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/v1/staff/invitations/accept", OperationID: "acceptStaffInvite",
		MaxBodyBytes: 4096, Errors: []int{400, 404, 409, 429, 500, 503},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Token    string `json:"token" maxLength:"43"`
			Password string `json:"password" maxLength:"256"`
		}
	}) (*response[completedAction], error) {
		err := s.acceptInvite(ctx, in.Body.Token, in.Body.Password)
		return respond(completedAction{Completed: err == nil}, err)
	})
	secured(api, "POST", "/v1/staff/invitations", "inviteStaff", func(ctx context.Context, caller actor, in *struct {
		Body struct {
			Login string `json:"login" maxLength:"64"`
		}
	}) (Invitation, error) {
		return s.inviteStaff(ctx, caller, in.Body.Login)
	})
	secured(api, "GET", "/v1/staff", "listStaff", func(ctx context.Context, caller actor, in *struct {
		After string `query:"after" maxLength:"64"`
	}) ([]StaffMember, error) {
		return s.staffMembers(ctx, caller, in.After)
	})
	secured(api, "POST", "/v1/staff/{id}/disable", "disableStaff", func(ctx context.Context, caller actor, in *struct {
		ID string `path:"id" maxLength:"36"`
	}) (completedAction, error) {
		actorID, err := s.resolveActorID(ctx, caller.tenantID, in.ID)
		if err != nil {
			return completedAction{}, err
		}
		err = s.disableStaff(ctx, caller, actorID)
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "POST", "/v1/session/logout", "logoutSession", func(ctx context.Context, caller actor, _ *struct{}) (completedAction, error) {
		err := s.logout(ctx, caller)
		return completedAction{Completed: err == nil}, err
	})
}
