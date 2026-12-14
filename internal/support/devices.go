package support

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/internal/notify"
)

type PushDevicePath struct {
	InstallationID string `path:"installation_id" maxLength:"36"`
	Platform       string `path:"platform" enum:"apns,pushkit,fcm"`
}

// PushDeviceRegistration is a device token with what the notification module
// needs to address its owner.
type PushDeviceRegistration struct {
	Token    string `json:"token" minLength:"1" maxLength:"4096"`
	App      string `json:"app_id,omitempty" maxLength:"64" doc:"App ID from the push configuration; default when absent"`
	Locale   string `json:"locale,omitempty" maxLength:"35" doc:"BCP 47 locale for notification text, such as ms-MY"`
	TimeZone string `json:"time_zone,omitempty" maxLength:"64" doc:"IANA time zone, such as Asia/Kuala_Lumpur"`
}

func registerDevices(api huma.API, s *Service) {
	const path = "/v1/devices/{installation_id}/{platform}"
	secured(api, "PUT", path, "registerPushDevice", func(ctx context.Context, caller actor, in *struct {
		PushDevicePath
		Body PushDeviceRegistration
	}) (completedAction, error) {
		err := s.registerDevice(ctx, caller, in.PushDevicePath, in.Body)
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "DELETE", path, "unregisterPushDevice", func(ctx context.Context, caller actor, in *PushDevicePath) (completedAction, error) {
		err := s.notifier.Unregister(ctx, caller.tenantID, caller.id, in.InstallationID, in.Platform, s.userOrigin(ctx, caller, "user"))
		return completedAction{Completed: err == nil}, err
	})
}

func (s *Service) registerDevice(ctx context.Context, caller actor, device PushDevicePath, body PushDeviceRegistration) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Lock the session, so a sign-out cannot slip between the check and the write.
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM chat_sessions WHERE token_hash = ?
		AND expires_at > UTC_TIMESTAMP() FOR UPDATE`, caller.tokenHash[:]).Scan(&active); err != nil {
		if lookupError(err) == ErrNotFound {
			return ErrUnauthorized
		}
		return err
	}
	if err := s.notifier.Register(ctx, tx, notify.Device{Tenant: caller.tenantID, Actor: caller.id, Session: caller.tokenHash[:],
		App: body.App, Installation: device.InstallationID, Platform: device.Platform, Token: body.Token,
		Locale: body.Locale, TimeZone: body.TimeZone}, s.userOrigin(ctx, caller, "user")); err != nil {
		return dbConflict(err)
	}
	return tx.Commit()
}
