package notify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"

	"sevenlink.im/pkg/guid"
)

// DeviceLifetime is how long a registration lasts without being renewed.
const DeviceLifetime = 90 * 24 * time.Hour

var (
	installationPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,36}$`)
	localePattern       = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8}){0,4}$`)
)

// Device is one registration request from a signed-in person.
type Device struct {
	Tenant, Actor guid.ID
	Session       []byte
	App           string
	Installation  string
	Platform      string
	Token         string
	Locale        string
	TimeZone      string
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// NormalizeToken checks a provider token and returns its stored form.
func NormalizeToken(platform, token string) (string, error) {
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
	}
	return "", ErrInvalid
}

func (d *Device) validate(s *Service) error {
	if d.App == "" {
		d.App = "default"
	}
	if !appPattern.MatchString(d.App) || (d.App != "default" && !s.HasApp(d.App)) ||
		!installationPattern.MatchString(d.Installation) {
		return ErrInvalid
	}
	if d.Locale != "" && (len(d.Locale) > 35 || !localePattern.MatchString(d.Locale)) {
		return ErrInvalid
	}
	if d.TimeZone != "" {
		if len(d.TimeZone) > 64 || strings.ContainsAny(d.TimeZone, " \\") {
			return ErrInvalid
		}
		if _, err := time.LoadLocation(d.TimeZone); err != nil || d.TimeZone == "Local" {
			return ErrInvalid
		}
	}
	token, err := NormalizeToken(d.Platform, d.Token)
	d.Token = token
	return err
}

func deviceKey(actor guid.ID, app, installation, platform string) string {
	return actor.String() + ":" + app + ":" + installation + ":" + platform
}

// Register stores or renews a device for its owner inside the caller's
// transaction, which has already locked and checked the session. A token held
// by another person of the same organization in the same app moves here.
func (s *Service) Register(ctx context.Context, tx *sql.Tx, d Device, origin Origin) error {
	if err := d.validate(s); err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(d.Token))
	expires := time.Now().UTC().Add(DeviceLifetime)
	key := deviceKey(d.Actor, d.App, d.Installation, d.Platform)

	var holder guid.ID
	var holderInstallation string
	err := tx.QueryRowContext(ctx, `SELECT actor_id, installation_id FROM notify_devices
		WHERE tenant_id = ? AND app_id = ? AND platform = ? AND device_token_hash = ? FOR UPDATE`,
		d.Tenant, d.App, d.Platform, digest[:]).Scan(&holder, &holderInstallation)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && (holder != d.Actor || holderInstallation != d.Installation) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM notify_devices WHERE tenant_id = ? AND app_id = ? AND platform = ?
			AND device_token_hash = ?`, d.Tenant, d.App, d.Platform, digest[:]); err != nil {
			return err
		}
		if err := writeAudit(ctx, tx, d.Tenant, origin, "device", deviceKey(holder, d.App, holderInstallation, d.Platform), "move",
			nil, map[string]string{"to": key, "token_hint": hint(d.Token)}); err != nil {
			return err
		}
	}

	var stored []byte
	var locale, zone sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT device_token_hash, locale, time_zone FROM notify_devices
		WHERE tenant_id = ? AND app_id = ? AND actor_id = ? AND installation_id = ? AND platform = ? FOR UPDATE`,
		d.Tenant, d.App, d.Actor, d.Installation, d.Platform).Scan(&stored, &locale, &zone)
	after := map[string]string{"app": d.App, "platform": d.Platform, "token_hint": hint(d.Token), "locale": d.Locale, "time_zone": d.TimeZone}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx, `INSERT INTO notify_devices (tenant_id, actor_id, app_id, installation_id, platform,
			device_token, device_token_hash, session_hash, locale, time_zone, registered_by, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.Tenant, d.Actor, d.App, d.Installation, d.Platform,
			d.Token, digest[:], d.Session, nullable(d.Locale), nullable(d.TimeZone), origin.By, expires); err != nil {
			return err
		}
		return writeAudit(ctx, tx, d.Tenant, origin, "device", key, "register", nil, after)
	case err != nil:
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE notify_devices SET device_token = ?, device_token_hash = ?, session_hash = ?,
		locale = ?, time_zone = ?, registered_at = UTC_TIMESTAMP(6), registered_by = ?, expires_at = ?
		WHERE tenant_id = ? AND app_id = ? AND actor_id = ? AND installation_id = ? AND platform = ?`,
		d.Token, digest[:], d.Session, nullable(d.Locale), nullable(d.TimeZone), origin.By, expires,
		d.Tenant, d.App, d.Actor, d.Installation, d.Platform); err != nil {
		return err
	}
	// A renewal on every launch is not news; a new token, locale or zone is.
	if bytes.Equal(stored, digest[:]) && locale.String == d.Locale && zone.String == d.TimeZone {
		return nil
	}
	action := "update"
	if !bytes.Equal(stored, digest[:]) {
		action = "rotate"
	}
	return writeAudit(ctx, tx, d.Tenant, origin, "device", key, action,
		map[string]string{"locale": locale.String, "time_zone": zone.String}, after)
}

// Unregister removes one installation's device on every app.
func (s *Service) Unregister(ctx context.Context, tenant, actor guid.ID, installation, platform string, origin Origin) error {
	if !installationPattern.MatchString(installation) {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.remove(ctx, tx, origin, "unregister", `tenant_id = ? AND actor_id = ? AND installation_id = ? AND platform = ?`,
		tenant, actor, installation, platform); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveSession deletes the devices a session registered, when it signs out.
func (s *Service) RemoveSession(ctx context.Context, tx *sql.Tx, session []byte, origin Origin) error {
	return s.remove(ctx, tx, origin, "sign_out", `session_hash = ?`, session)
}

// RemoveActor deletes every device of a person who was revoked or disabled.
func (s *Service) RemoveActor(ctx context.Context, tx *sql.Tx, tenant, actor guid.ID, origin Origin) error {
	if err := s.remove(ctx, tx, origin, "revoke", `tenant_id = ? AND actor_id = ?`, tenant, actor); err != nil {
		return err
	}
	// Contacts and the inbox go too: the person can no longer sign in to read
	// them, and their phone and email are not kept without a reason.
	removed, err := tx.ExecContext(ctx, `DELETE FROM notify_contacts WHERE tenant_id = ? AND actor_id = ?`, tenant, actor)
	if err != nil {
		return err
	}
	if n, _ := removed.RowsAffected(); n > 0 {
		if err := writeAudit(ctx, tx, tenant, origin, "contact", actor.String()+":*", "revoke", nil, map[string]int64{"removed": n}); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM notify_inbox WHERE tenant_id = ? AND actor_id = ?`, tenant, actor)
	return err
}

// HasDevice reports whether a person can be reached by push.
func (s *Service) HasDevice(ctx context.Context, tenant, actor guid.ID) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notify_devices WHERE tenant_id = ? AND actor_id = ?
		AND expires_at > UTC_TIMESTAMP(6))`, tenant, actor).Scan(&found)
	return found, err
}

// remove deletes the matching devices and audits each one.
func (s *Service) remove(ctx context.Context, tx *sql.Tx, origin Origin, action, where string, args ...any) error {
	rows, err := tx.QueryContext(ctx, `SELECT tenant_id, actor_id, app_id, installation_id, platform,
		RIGHT(CAST(device_token AS CHAR CHARACTER SET ascii), 4) FROM notify_devices WHERE `+where+` FOR UPDATE`, args...)
	if err != nil {
		return err
	}
	type removed struct {
		tenant, actor                     guid.ID
		app, installation, platform, tail string
	}
	var found []removed
	for rows.Next() {
		var r removed
		if err := rows.Scan(&r.tenant, &r.actor, &r.app, &r.installation, &r.platform, &r.tail); err != nil {
			rows.Close()
			return err
		}
		found = append(found, r)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if len(found) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM notify_devices WHERE `+where, args...); err != nil {
		return err
	}
	for _, r := range found {
		if err := writeAudit(ctx, tx, r.tenant, origin, "device", deviceKey(r.actor, r.app, r.installation, r.platform), action,
			map[string]string{"app": r.app, "platform": r.platform, "token_hint": r.tail}, nil); err != nil {
			return err
		}
	}
	return nil
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// writeAudit records one change in the caller's transaction.
func writeAudit(ctx context.Context, q execer, tenant guid.ID, origin Origin, entity, key, action string, before, after any) error {
	encode := func(value any) (any, error) {
		if value == nil {
			return nil, nil
		}
		data, err := json.Marshal(value)
		return string(data), err
	}
	beforeJSON, err := encode(before)
	if err != nil {
		return err
	}
	afterJSON, err := encode(after)
	if err != nil {
		return err
	}
	if len(key) > 200 {
		key = key[:200]
	}
	source := origin.Source
	if source == "" {
		source = "worker"
	}
	var reason any
	if origin.Reason != "" {
		reason = origin.Reason
	}
	_, err = q.ExecContext(ctx, `INSERT INTO notify_audit_events (tenant_id, occurred_by, source, entity, entity_key, action,
		before_value, after_value, assertion_hash, client_ip, reason) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tenant, origin.By, source, entity, key, action, beforeJSON, afterJSON, origin.assertion(), origin.ip(), reason)
	return err
}
