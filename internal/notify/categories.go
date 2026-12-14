package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"sevenlink.im/pkg/guid"
)

// IM's own categories; the platform cannot register keys under "im.".
const (
	CategoryMessage = "im.message"
	CategoryCall    = "im.call"
)

// Category is a kind of notification a person can switch on or off.
type Category struct {
	Tenant         guid.ID           `json:"-"`
	App            string            `json:"app"`
	Key            string            `json:"key"`
	Kind           string            `json:"kind" enum:"transactional,marketing"`
	Names          map[string]string `json:"names"`
	Descriptions   map[string]string `json:"descriptions,omitempty"`
	DefaultEnabled bool              `json:"default_enabled"`
	Locked         bool              `json:"locked"`
	Position       int               `json:"position"`
	Disabled       bool              `json:"disabled"`
}

// category returns the most specific category for an organization and app:
// the organization's own before the shared one, the app's own before "*".
func (s *Service) category(ctx context.Context, q execer, tenant guid.ID, app, key string) (Category, error) {
	var c Category
	var names, descriptions []byte
	var disabled sql.NullTime
	err := q.QueryRowContext(ctx, `SELECT tenant_id, app_id, category_key, kind, names, descriptions, default_enabled, locked,
		position, disabled_at FROM notify_categories WHERE tenant_id IN (0, ?) AND app_id IN ('*', ?) AND category_key = ?
		ORDER BY tenant_id DESC, app_id = '*' LIMIT 1`, tenant, app, key).
		Scan(&c.Tenant, &c.App, &c.Key, &c.Kind, &names, &descriptions, &c.DefaultEnabled, &c.Locked, &c.Position, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return Category{}, ErrInvalid
	}
	if err != nil {
		return Category{}, err
	}
	c.Disabled = disabled.Valid
	if err := json.Unmarshal(names, &c.Names); err != nil {
		return Category{}, err
	}
	if len(descriptions) > 0 {
		if err := json.Unmarshal(descriptions, &c.Descriptions); err != nil {
			return Category{}, err
		}
	}
	return c, nil
}

func validLocalized(values map[string]string, required bool, limit int) bool {
	if len(values) == 0 {
		return !required
	}
	if len(values) > 16 {
		return false
	}
	for locale, text := range values {
		if len(locale) > 35 || !localePattern.MatchString(locale) || !cleanText(text, limit) {
			return false
		}
	}
	return true
}

func cleanText(value string, limit int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) == value && value != "" &&
		utf8.RuneCountInString(value) <= limit && !strings.ContainsFunc(value, func(r rune) bool {
		return r < 32 || r == 0x7f || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
	})
}

// PutCategory creates, changes, disables or enables a category. Shared
// categories use organization 0; the caller decides who may write them.
func (s *Service) PutCategory(ctx context.Context, c Category, origin Origin) error {
	if c.App == "" {
		c.App = "*"
	}
	if (c.App != "*" && !appPattern.MatchString(c.App)) || !keyPattern.MatchString(c.Key) || strings.HasPrefix(c.Key, "im.") ||
		(c.Kind != "transactional" && c.Kind != "marketing") || !validLocalized(c.Names, true, 60) ||
		!validLocalized(c.Descriptions, false, 200) || (c.Locked && !c.DefaultEnabled) || c.Position < -1000 || c.Position > 1000 {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var before *Category
	var names, descriptions []byte
	var disabled sql.NullTime
	old := Category{Tenant: c.Tenant, App: c.App, Key: c.Key}
	err = tx.QueryRowContext(ctx, `SELECT kind, names, descriptions, default_enabled, locked, position, disabled_at
		FROM notify_categories WHERE tenant_id = ? AND app_id = ? AND category_key = ? FOR UPDATE`, c.Tenant, c.App, c.Key).
		Scan(&old.Kind, &names, &descriptions, &old.DefaultEnabled, &old.Locked, &old.Position, &disabled)
	switch {
	case err == nil:
		old.Disabled = disabled.Valid
		_ = json.Unmarshal(names, &old.Names)
		_ = json.Unmarshal(descriptions, &old.Descriptions)
		before = &old
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	encodedNames, _ := json.Marshal(c.Names)
	var encodedDescriptions any
	if len(c.Descriptions) > 0 {
		data, _ := json.Marshal(c.Descriptions)
		encodedDescriptions = string(data)
	}
	action := "create"
	if before != nil {
		action = "update"
		switch {
		case c.Disabled && !before.Disabled:
			action = "disable"
		case !c.Disabled && before.Disabled:
			action = "enable"
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notify_categories (tenant_id, app_id, category_key, kind, names, descriptions,
		default_enabled, locked, position, created_by, disabled_at, disabled_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, IF(?, UTC_TIMESTAMP(6), NULL), IF(?, ?, 0))
		ON DUPLICATE KEY UPDATE kind = VALUES(kind), names = VALUES(names), descriptions = VALUES(descriptions),
		default_enabled = VALUES(default_enabled), locked = VALUES(locked), position = VALUES(position),
		updated_at = UTC_TIMESTAMP(6), updated_by = ?,
		disabled_at = IF(?, COALESCE(disabled_at, UTC_TIMESTAMP(6)), NULL), disabled_by = IF(?, IF(disabled_at IS NULL, ?, disabled_by), 0)`,
		c.Tenant, c.App, c.Key, c.Kind, string(encodedNames), encodedDescriptions, c.DefaultEnabled, c.Locked, c.Position, origin.By,
		c.Disabled, c.Disabled, origin.By, origin.By, c.Disabled, c.Disabled, origin.By); err != nil {
		return err
	}
	var beforeValue any
	if before != nil {
		beforeValue = before
	}
	if err := writeAudit(ctx, tx, c.Tenant, origin, "category", c.App+":"+c.Key, action, beforeValue, c); err != nil {
		return err
	}
	return tx.Commit()
}

// Preference is one category as a person sees it in their settings.
type Preference struct {
	Key            string          `json:"key"`
	Kind           string          `json:"kind" enum:"transactional,marketing"`
	Name           string          `json:"name"`
	Description    string          `json:"description,omitempty"`
	Enabled        bool            `json:"enabled"`
	Locked         bool            `json:"locked"`
	DefaultEnabled bool            `json:"default_enabled"`
	Channels       map[string]bool `json:"channels" doc:"Whether each channel is on for this category: push, sms, email and whatsapp. A channel without its own choice follows the category."`
}

// prefChannels are the channels a person can switch separately.
var prefChannels = []string{"push", "sms", "email", "whatsapp"}

// Preferences lists the categories a person can see for an app, in order.
type Preferences struct {
	App        string       `json:"app"`
	Marketing  bool         `json:"marketing"`
	Categories []Preference `json:"categories"`
}

func (s *Service) Preferences(ctx context.Context, tenant, actor guid.ID, app, locale string) (Preferences, error) {
	if app == "" {
		app = "default"
	}
	if !appPattern.MatchString(app) {
		return Preferences{}, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.category_key, c.kind, c.names, c.descriptions, c.default_enabled, c.locked,
		c.disabled_at IS NOT NULL, (SELECT p.enabled FROM notify_preferences p WHERE p.tenant_id = ? AND p.actor_id = ?
			AND p.app_id = ? AND p.category_key = c.category_key AND p.channel IN ('push', '*') ORDER BY p.channel = 'push' DESC LIMIT 1)
		FROM notify_categories c WHERE c.tenant_id IN (0, ?) AND c.app_id IN ('*', ?)
		ORDER BY c.category_key, c.tenant_id DESC, c.app_id = '*', c.position`, tenant, actor, app, tenant, app)
	if err != nil {
		return Preferences{}, err
	}
	defer rows.Close()
	type entry struct {
		Preference
		position int
	}
	var list []entry
	seen := map[string]bool{}
	for rows.Next() {
		var p entry
		var names, descriptions []byte
		var disabled bool
		var chosen sql.NullBool
		if err := rows.Scan(&p.Key, &p.Kind, &names, &descriptions, &p.DefaultEnabled, &p.Locked, &disabled, &chosen); err != nil {
			return Preferences{}, err
		}
		if seen[p.Key] {
			continue // a less specific row of a category already listed
		}
		seen[p.Key] = true
		if disabled {
			continue
		}
		var localized, described map[string]string
		_ = json.Unmarshal(names, &localized)
		_ = json.Unmarshal(descriptions, &described)
		p.Name, p.Description = pick(localized, locale), pick(described, locale)
		p.Enabled = p.Locked || (chosen.Valid && chosen.Bool) || (!chosen.Valid && p.DefaultEnabled)
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return Preferences{}, err
	}
	result := Preferences{App: app, Marketing: true, Categories: []Preference{}}
	var master sql.NullBool
	if err := s.db.QueryRowContext(ctx, `SELECT enabled FROM notify_preferences WHERE tenant_id = ? AND actor_id = ? AND app_id = ?
		AND category_key = '*' AND channel = '*'`, tenant, actor, app).Scan(&master); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Preferences{}, err
	}
	if master.Valid {
		result.Marketing = master.Bool
	}
	chosen := map[string]map[string]bool{}
	rows, err = s.db.QueryContext(ctx, `SELECT category_key, channel, enabled FROM notify_preferences
		WHERE tenant_id = ? AND actor_id = ? AND app_id = ?`, tenant, actor, app)
	if err != nil {
		return Preferences{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, channel string
		var enabled bool
		if err := rows.Scan(&key, &channel, &enabled); err != nil {
			return Preferences{}, err
		}
		if chosen[key] == nil {
			chosen[key] = map[string]bool{}
		}
		chosen[key][channel] = enabled
	}
	if err := rows.Err(); err != nil {
		return Preferences{}, err
	}
	for i := range list {
		p := &list[i].Preference
		p.Channels = make(map[string]bool, len(prefChannels))
		for _, channel := range prefChannels {
			on, ok := chosen[p.Key][channel]
			if !ok {
				on, ok = chosen[p.Key]["*"]
			}
			if !ok {
				on = p.DefaultEnabled
			}
			p.Channels[channel] = p.Locked || on
		}
	}
	slices.SortStableFunc(list, func(a, b entry) int {
		if a.Kind != b.Kind {
			return strings.Compare(b.Kind, a.Kind) // transactional first
		}
		return 0
	})
	for _, p := range list {
		result.Categories = append(result.Categories, p.Preference)
	}
	return result, nil
}

// SetPreference switches one category, or with key "*" every marketing
// category, for one person and app.
func (s *Service) SetPreference(ctx context.Context, tenant, actor guid.ID, app, key, channel string, enabled bool, origin Origin) error {
	if app == "" {
		app = "default"
	}
	if channel == "" {
		channel = "*"
	}
	if !appPattern.MatchString(app) || (channel != "*" && !slices.Contains(prefChannels, channel)) || (key != "*" && !keyPattern.MatchString(key)) {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if key != "*" {
		c, err := s.category(ctx, tx, tenant, app, key)
		if err != nil {
			return err
		}
		if c.Disabled {
			return ErrInvalid
		}
		if c.Locked {
			return ErrConflict
		}
	}
	var before sql.NullBool
	if err := tx.QueryRowContext(ctx, `SELECT enabled FROM notify_preferences WHERE tenant_id = ? AND actor_id = ? AND app_id = ?
		AND category_key = ? AND channel = ? FOR UPDATE`, tenant, actor, app, key, channel).Scan(&before); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if before.Valid && before.Bool == enabled {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notify_preferences (tenant_id, actor_id, app_id, category_key, channel, enabled,
		updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?)
		ON DUPLICATE KEY UPDATE enabled = VALUES(enabled), updated_at = VALUES(updated_at), updated_by = VALUES(updated_by)`,
		tenant, actor, app, key, channel, enabled, origin.By); err != nil {
		return err
	}
	var beforeValue any
	if before.Valid {
		beforeValue = map[string]bool{"enabled": before.Bool}
	}
	if err := writeAudit(ctx, tx, tenant, origin, "preference", actor.String()+":"+app+":"+key+":"+channel, "set",
		beforeValue, map[string]bool{"enabled": enabled}); err != nil {
		return err
	}
	return tx.Commit()
}

// allowed renders the SQL condition under which a person may receive a
// category over a channel family (push, inbox, sms, email, whatsapp); tenant,
// actor and app are SQL expressions naming the person and app.
func allowed(c Category, family, tenant, actor, app string) (string, []any) {
	if c.Locked {
		return "TRUE", nil
	}
	channels := "'*'"
	if family != "inbox" {
		channels = "'" + family + "', '*'"
	}
	where := `p.tenant_id = ` + tenant + ` AND p.actor_id = ` + actor + ` AND p.app_id = ` + app
	condition := `COALESCE((SELECT p.enabled FROM notify_preferences p WHERE ` + where + ` AND p.category_key = ?
		AND p.channel IN (` + channels + `) ORDER BY p.channel = '*' LIMIT 1), ?)`
	args := []any{c.Key, c.DefaultEnabled}
	if c.Kind == "marketing" {
		condition += ` AND COALESCE((SELECT p.enabled FROM notify_preferences p WHERE ` + where + `
			AND p.category_key = '*' AND p.channel = '*'), TRUE)`
	}
	return "(" + condition + ")", args
}

// devicesAllowed is allowed for push to a device (alias d).
func devicesAllowed(c Category) (string, []any) {
	return allowed(c, "push", "d.tenant_id", "d.actor_id", "d.app_id")
}

// pick chooses text for a locale: the exact tag, then its language, then
// en-US, then the first tag in order.
func pick(values map[string]string, locale string) string {
	if len(values) == 0 {
		return ""
	}
	if text, ok := values[locale]; ok {
		return text
	}
	language, _, _ := strings.Cut(locale, "-")
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if prefix, _, _ := strings.Cut(key, "-"); language != "" && strings.EqualFold(prefix, language) {
			return values[key]
		}
	}
	if text, ok := values["en-US"]; ok {
		return text
	}
	return values[keys[0]]
}
