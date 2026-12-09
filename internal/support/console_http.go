package support

import (
	"context"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"sevenlink.im/internal/settings"
)

// SettingPath names a runtime setting.
type SettingPath struct {
	Name string `path:"name" maxLength:"64"`
}

func registerConsole(api huma.API, s *Service) {
	secured(api, "GET", "/v1/console/live", "getConsoleLive", func(ctx context.Context, a actor, in *struct {
		Tenant string `query:"tenant" maxLength:"63"`
	}) (LiveDashboard, error) {
		return s.liveDashboard(ctx, a, in.Tenant)
	})
	secured(api, "GET", "/v1/console/trends", "getConsoleTrends", func(ctx context.Context, a actor, in *struct {
		Tenant string `query:"tenant" maxLength:"63"`
		Range  string `query:"range" enum:"1h,6h,24h"`
	}) (Trends, error) {
		return s.consoleTrends(ctx, a, in.Tenant, in.Range)
	})
	secured(api, "GET", "/v1/console/children", "listConsoleChildren", func(ctx context.Context, a actor, in *struct {
		Query string `query:"q" maxLength:"63"`
	}) ([]ChildTenant, error) {
		return s.consoleChildren(ctx, a, in.Query)
	})
	secured(api, "GET", "/v1/console/overview", "getConsoleOverview", func(ctx context.Context, a actor, in *struct {
		Query string `query:"q" maxLength:"64"`
	}) (PlatformOverview, error) {
		return s.platformOverview(ctx, a, in.Query)
	})
	secured(api, "GET", "/v1/console/settings", "listRuntimeSettings", func(ctx context.Context, a actor, _ *struct{}) ([]settings.Setting, error) {
		store, err := s.settingsStore(ctx, a)
		if err != nil {
			return nil, err
		}
		return store.List(ctx)
	})
	secured(api, "GET", "/v1/console/settings/changes", "listRuntimeSettingChanges", func(ctx context.Context, a actor, in *struct {
		After string `query:"after" maxLength:"20"`
	}) ([]settings.Change, error) {
		store, err := s.settingsStore(ctx, a)
		if err != nil {
			return nil, err
		}
		var after int64
		if in.After != "" {
			if after, err = strconv.ParseInt(in.After, 10, 64); err != nil || after < 1 {
				return nil, ErrInvalid
			}
		}
		return store.Changes(ctx, after, 50)
	})
	secured(api, "PUT", "/v1/console/settings/{name}", "putRuntimeSetting", func(ctx context.Context, a actor, in *struct {
		SettingPath
		Body SettingChange
	}) (completedAction, error) {
		store, err := s.settingsStore(ctx, a)
		if err != nil {
			return completedAction{}, err
		}
		if len(in.Body.Value) == 0 {
			return completedAction{}, settings.ErrInvalid
		}
		err = store.Put(ctx, in.Name, in.Body.Value, in.Body.Revision, in.Body.Reason, s.editor(ctx, a))
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "DELETE", "/v1/console/settings/{name}", "resetRuntimeSetting", func(ctx context.Context, a actor, in *struct {
		SettingPath
		Revision string `query:"revision" maxLength:"20"`
		Reason   string `query:"reason" maxLength:"200"`
	}) (completedAction, error) {
		store, err := s.settingsStore(ctx, a)
		if err != nil {
			return completedAction{}, err
		}
		err = store.Reset(ctx, in.Name, in.Revision, in.Reason, s.editor(ctx, a))
		return completedAction{Completed: err == nil}, err
	})
}
