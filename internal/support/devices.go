package support

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

type PushDevicePath struct {
	InstallationID string `path:"installation_id" maxLength:"36"`
	Platform       string `path:"platform" enum:"apns,pushkit,fcm"`
}

func registerDevices(api huma.API, s *Service) {
	const path = "/v1/devices/{installation_id}/{platform}"
	secured(api, "PUT", path, "registerPushDevice", func(ctx context.Context, caller actor, in *struct {
		PushDevicePath
		Body struct {
			Token string `json:"token" minLength:"1" maxLength:"4096"`
		}
	}) (completedAction, error) {
		err := s.registerDevice(ctx, caller, in.PushDevicePath, in.Body.Token)
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "DELETE", path, "unregisterPushDevice", func(ctx context.Context, caller actor, in *PushDevicePath) (completedAction, error) {
		if !keyPattern.MatchString(in.InstallationID) {
			return completedAction{}, ErrInvalid
		}
		_, err := s.db.ExecContext(ctx, `DELETE FROM push_devices WHERE session_hash = ? AND installation_id = ?
			AND platform = ?`, caller.tokenHash[:], in.InstallationID, in.Platform)
		return completedAction{Completed: err == nil}, err
	})
}

func normalizeDeviceToken(platform, token string) (string, error) {
	if token == "" || len(token) > 4096 {
		return "", ErrInvalid
	}
	switch platform {
	case "apns", "pushkit":
		if _, err := hex.DecodeString(token); err != nil {
			return "", ErrInvalid
		}
		return strings.ToLower(token), nil
	case "fcm":
		if strings.ContainsFunc(token, func(r rune) bool { return r < 33 || r > 126 }) {
			return "", ErrInvalid
		}
		return token, nil
	default:
		return "", ErrInvalid
	}
}

func (s *Service) registerDevice(ctx context.Context, caller actor, device PushDevicePath, token string) error {
	if !keyPattern.MatchString(device.InstallationID) {
		return ErrInvalid
	}
	token, err := normalizeDeviceToken(device.Platform, token)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(token))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var active int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM chat_sessions WHERE token_hash = ?
		AND expires_at > UTC_TIMESTAMP() FOR UPDATE`, caller.tokenHash[:]).Scan(&active); err != nil {
		if lookupError(err) == ErrNotFound {
			return ErrUnauthorized
		}
		return err
	}
	// A token from an expired session may be issued again by the OS.
	if _, err := tx.ExecContext(ctx, `DELETE d FROM push_devices d JOIN chat_sessions s ON s.token_hash = d.session_hash
		WHERE d.platform = ? AND d.device_token_hash = ? AND s.expires_at <= UTC_TIMESTAMP()`,
		device.Platform, digest[:]); err != nil {
		return err
	}
	var existing []byte
	err = tx.QueryRowContext(ctx, `SELECT device_token_hash FROM push_devices WHERE session_hash = ?
		AND installation_id = ? AND platform = ?`, caller.tokenHash[:], device.InstallationID, device.Platform).Scan(&existing)
	if err == nil {
		if bytes.Equal(existing, digest[:]) {
			return tx.Commit()
		}
		if _, err := tx.ExecContext(ctx, `UPDATE push_devices SET device_token = ?, device_token_hash = ?
			WHERE session_hash = ? AND installation_id = ? AND platform = ?`,
			token, digest[:], caller.tokenHash[:], device.InstallationID, device.Platform); err != nil {
			return dbConflict(err)
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO push_devices (session_hash, installation_id, platform, device_token, device_token_hash)
		VALUES (?, ?, ?, ?, ?)`, caller.tokenHash[:], device.InstallationID, device.Platform, token, digest[:]); err != nil {
		return dbConflict(err)
	}
	return tx.Commit()
}
