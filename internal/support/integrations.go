package support

// Provider configuration in the console (docs/provider-config.md): the
// operator edits, tests and resets the notification providers, and the
// platform's default sending policy.

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/providers"
	"sevenlink.im/internal/settings"
)

// IntegrationPath names one configuration item.
type IntegrationPath struct {
	Kind string `path:"kind" enum:"push_app,sms,sms_routes,email,whatsapp"`
	Name string `path:"name" maxLength:"64" doc:"The app ID, the SMS provider name, or default for single kinds"`
}

// IntegrationSave is the body of a save.
type IntegrationSave struct {
	// Document is the item's configuration; secret fields left out or sent as {"set": true} keep their value, "" clears one.
	// The callback_key of an SMS provider or the email gateway is generated when absent; {"rotate": true} replaces it.
	Document json.RawMessage `json:"document" doc:"Secret fields left out or sent as {\"set\": true} keep their value; \"\" clears one. The callback_key of an SMS provider or the email gateway is generated when absent and replaced on {\"rotate\": true}."`
	Disabled bool            `json:"disabled,omitempty" doc:"Keep the item but leave it out of the configuration"`
	Revision string          `json:"revision" maxLength:"20"`
	Reason   string          `json:"reason" maxLength:"200"`
}

// IntegrationTest is the body of a test.
type IntegrationTest struct {
	// Document is an unsaved configuration to test; absent tests the item in effect.
	Document json.RawMessage            `json:"document,omitempty"`
	Probe    providers.IntegrationProbe `json:"probe"`
	Reason   string                     `json:"reason,omitempty" maxLength:"200"`
}

func (s *Service) integrations(ctx context.Context, caller actor) (*providers.Store, error) {
	if err := s.requireOperator(ctx, caller); err != nil {
		return nil, err
	}
	if s.console.config.Integrations == nil {
		return nil, ErrSettingsUnavailable
	}
	return s.console.config.Integrations, nil
}

func registerIntegrations(api huma.API, s *Service) {
	secured(api, "GET", "/v1/console/integrations", "listIntegrations", func(ctx context.Context, a actor, _ *struct{}) (providers.Integrations, error) {
		store, err := s.integrations(ctx, a)
		if err != nil {
			return providers.Integrations{}, err
		}
		return store.List(ctx)
	})
	secured(api, "GET", "/v1/console/integrations/changes", "listIntegrationChanges", func(ctx context.Context, a actor, in *struct {
		Kind  string `query:"kind" enum:"push_app,sms,sms_routes,email,whatsapp"`
		After string `query:"after" maxLength:"20"`
	}) ([]providers.IntegrationChange, error) {
		store, err := s.integrations(ctx, a)
		if err != nil {
			return nil, err
		}
		var after int64
		if in.After != "" {
			if after, err = strconv.ParseInt(in.After, 10, 64); err != nil || after < 1 {
				return nil, ErrInvalid
			}
		}
		return store.Changes(ctx, in.Kind, after, 50)
	})
	securedBody(api, "PUT", "/v1/console/integrations/{kind}/{name}", "putIntegration", 256<<10, func(ctx context.Context, a actor, in *struct {
		IntegrationPath
		Body IntegrationSave
	}) (completedAction, error) {
		store, err := s.integrations(ctx, a)
		if err != nil {
			return completedAction{}, err
		}
		err = store.Put(ctx, in.Kind, in.Name, in.Body.Document, in.Body.Disabled, in.Body.Revision, in.Body.Reason, s.editor(ctx, a))
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "DELETE", "/v1/console/integrations/{kind}/{name}", "resetIntegration", func(ctx context.Context, a actor, in *struct {
		IntegrationPath
		Revision string `query:"revision" maxLength:"20"`
		Reason   string `query:"reason" maxLength:"200"`
	}) (completedAction, error) {
		store, err := s.integrations(ctx, a)
		if err != nil {
			return completedAction{}, err
		}
		err = store.Reset(ctx, in.Kind, in.Name, in.Revision, in.Reason, s.editor(ctx, a))
		return completedAction{Completed: err == nil}, err
	})
	securedBody(api, "POST", "/v1/console/integrations/{kind}/{name}/test", "testIntegration", 256<<10, func(ctx context.Context, a actor, in *struct {
		IntegrationPath
		Body IntegrationTest
	}) (providers.IntegrationResult, error) {
		store, err := s.integrations(ctx, a)
		if err != nil {
			return providers.IntegrationResult{}, err
		}
		return store.Test(ctx, in.Kind, in.Name, in.Body.Document, in.Body.Probe, in.Body.Reason, s.editor(ctx, a))
	})
	secured(api, "PUT", "/v1/console/notification-policy", "putNotificationPolicy", func(ctx context.Context, a actor, in *struct {
		Body struct {
			Policy notify.Policy `json:"policy" doc:"The platform default; absent fields mean no limit"`
			Reason string        `json:"reason" minLength:"1" maxLength:"200" doc:"Why, kept in the notification audit"`
		}
	}) (completedAction, error) {
		if err := s.requireOperator(ctx, a); err != nil {
			return completedAction{}, err
		}
		if !settings.ValidReason(in.Body.Reason) {
			return completedAction{}, settings.ErrReason
		}
		policy := in.Body.Policy
		policy.Tenant = 0
		origin := s.userOrigin(ctx, a, "console")
		origin.Reason = in.Body.Reason
		err := s.notifier.PutPolicy(ctx, policy, origin)
		return completedAction{Completed: err == nil}, err
	})
}
