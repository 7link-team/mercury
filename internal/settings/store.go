package settings

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

var (
	// ErrUnknown means the name is not in the catalog.
	ErrUnknown = errors.New("unknown setting")
	// ErrStale means the setting changed since the caller read it.
	ErrStale = errors.New("the setting changed; reload and try again")
	// ErrNoKey means secrets cannot be stored without IM_SETTINGS_KEY.
	ErrNoKey = errors.New("IM_SETTINGS_KEY is required to store secrets")
	// ErrReason means the reason is missing or too long.
	ErrReason = errors.New("a reason of 1 to 200 characters is required")
)

// Store reads and changes runtime settings.
type Store struct {
	db     *sql.DB
	aead   cipher.AEAD
	nextID func() (int64, error)
	getenv func(string) string
}

// NewStore opens a store. key is the base64 IM_SETTINGS_KEY; empty disables secrets.
func NewStore(db *sql.DB, key string, nextID func() (int64, error)) (*Store, error) {
	store := &Store{db: db, nextID: nextID, getenv: os.Getenv}
	if key == "" {
		return store, nil
	}
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("IM_SETTINGS_KEY must be 32 bytes in base64")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	store.aead, err = cipher.NewGCM(block)
	return store, err
}

// Setting is a catalog entry with the value in effect.
type Setting struct {
	Name       string `json:"name"`
	Type       Type   `json:"type"`
	Group      string `json:"group"`
	Secret     bool   `json:"secret"`
	Value      any    `json:"value"`
	Configured bool   `json:"configured"`
	// Source is console, environment, or default.
	Source   string `json:"source" enum:"console,environment,default"`
	Revision string `json:"revision"`
	Limits   Limits `json:"limits"`
	Env      string `json:"env"`
	Applies  string `json:"applies"`
	Editable bool   `json:"editable"`
}

type sealed struct {
	Sealed string `json:"sealed"`
}

func (s *Store) seal(name, value string) (json.RawMessage, error) {
	if s.aead == nil {
		return nil, ErrNoKey
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	box := s.aead.Seal(nonce, nonce, []byte(value), []byte(name))
	return json.Marshal(sealed{Sealed: base64.StdEncoding.EncodeToString(box)})
}

func (s *Store) open(name string, raw json.RawMessage) (string, error) {
	if s.aead == nil {
		return "", ErrNoKey
	}
	var box sealed
	if err := json.Unmarshal(raw, &box); err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(box.Sealed)
	if err != nil || len(data) < s.aead.NonceSize() {
		return "", errors.New("sealed setting is malformed")
	}
	plain, err := s.aead.Open(nil, data[:s.aead.NonceSize()], data[s.aead.NonceSize():], []byte(name))
	if err != nil {
		return "", fmt.Errorf("open sealed setting %s: %w", name, err)
	}
	return string(plain), nil
}

// SealSecret encrypts value with IM_SETTINGS_KEY, bound to name, for a secret
// kept outside the settings catalog (such as IM's own signing key).
func (s *Store) SealSecret(name, value string) (json.RawMessage, error) { return s.seal(name, value) }

// OpenSecret decrypts what SealSecret returned for the same name.
func (s *Store) OpenSecret(name string, raw json.RawMessage) (string, error) {
	return s.open(name, raw)
}

// CanSeal reports whether IM_SETTINGS_KEY is configured.
func (s *Store) CanSeal() bool { return s.aead != nil }

// Values are console values by name, decoded and with secrets opened.
type Values map[string]any

// Overrides reads every console value. A value that no longer passes the
// catalog, or a secret that cannot be opened, is skipped and reported.
func (s *Store) Overrides(ctx context.Context) (Values, []error, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name, value FROM runtime_settings")
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	values := Values{}
	var problems []error
	for rows.Next() {
		var name string
		var raw json.RawMessage
		if err := rows.Scan(&name, &raw); err != nil {
			return nil, nil, err
		}
		value, err := s.decode(name, raw)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		values[name] = value
	}
	return values, problems, rows.Err()
}

func (s *Store) decode(name string, raw json.RawMessage) (any, error) {
	definition, found := Lookup(name)
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrUnknown, name)
	}
	if definition.Type == Secret {
		return s.open(name, raw)
	}
	return definition.Parse(raw)
}

// List returns the catalog with the values in effect. Secrets are never returned.
func (s *Store) List(ctx context.Context) ([]Setting, error) {
	values, _, err := s.Overrides(ctx)
	if err != nil {
		return nil, err
	}
	stored := map[string]bool{}
	rows, err := s.db.QueryContext(ctx, "SELECT name FROM runtime_settings")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		stored[name] = true
	}
	rows.Close()
	revisions, err := s.revisions(ctx)
	if err != nil {
		return nil, err
	}
	settings := []Setting{}
	for _, definition := range Catalog() {
		setting := Setting{Name: definition.Name, Type: definition.Type, Group: definition.Group,
			Secret: definition.Type == Secret, Source: "default", Value: definition.Default, Limits: definition.Limits,
			Env: definition.Env, Applies: definition.Applies, Revision: strconv.FormatInt(revisions[definition.Name], 10),
			Editable: definition.Type != Secret || s.aead != nil}
		if value, found := values[definition.Name]; found {
			setting.Value, setting.Source = value, "console"
		} else if stored[definition.Name] {
			setting.Source = "console" // stored but unreadable; the replica keeps its fallback
		} else if env := s.getenv(definition.Env); env != "" {
			if value, err := definition.ParseEnv(env); err == nil {
				setting.Value, setting.Source = value, "environment"
			}
		}
		setting.Configured = setting.Source != "default"
		if setting.Secret {
			setting.Value = nil
		}
		settings = append(settings, setting)
	}
	return settings, nil
}

func (s *Store) revisions(ctx context.Context) (map[string]int64, error) {
	// The revision is the most recent change. IDs from different replicas are
	// not strictly ordered, so the time decides and the ID breaks ties.
	rows, err := s.db.QueryContext(ctx, `SELECT name, id FROM (SELECT name, id,
		ROW_NUMBER() OVER (PARTITION BY name ORDER BY changed_at DESC, id DESC) AS position
		FROM runtime_setting_changes) AS ranked WHERE position = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	revisions := map[string]int64{}
	for rows.Next() {
		var name string
		var id int64
		if err := rows.Scan(&name, &id); err != nil {
			return nil, err
		}
		revisions[name] = id
	}
	return revisions, rows.Err()
}

// Editor identifies who changes a setting.
type Editor struct {
	ID    int64
	Login string
}

// validReason refuses U+FFFD too: JSON decoding turns bytes that are not
// UTF-8 (text a GBK terminal sent, for example) into it, and the audit log
// must not keep a reason nobody can read.
func validReason(reason string) bool {
	return utf8.ValidString(reason) && strings.TrimSpace(reason) != "" && utf8.RuneCountInString(reason) <= 200 &&
		!strings.ContainsFunc(reason, func(r rune) bool { return r < 0x20 || r == 0x7f || r == utf8.RuneError })
}

// ValidReason applies the rules of a change reason to other audited edits.
func ValidReason(reason string) bool { return validReason(reason) }

// Put stores a console value. revision is the one List returned.
func (s *Store) Put(ctx context.Context, name string, raw json.RawMessage, revision, reason string, by Editor) error {
	definition, found := Lookup(name)
	if !found {
		return ErrUnknown
	}
	if !validReason(reason) {
		return ErrReason
	}
	value, err := definition.Parse(raw)
	if err != nil {
		return err
	}
	var stored, audited json.RawMessage
	if definition.Type == Secret {
		if stored, err = s.seal(name, value.(string)); err != nil {
			return err
		}
		audited = json.RawMessage(`"***"`)
	} else {
		stored, _ = json.Marshal(value)
		audited = stored
	}
	return s.change(ctx, definition, revision, reason, by, stored, audited)
}

// Reset removes the console value so the environment value or default applies.
func (s *Store) Reset(ctx context.Context, name, revision, reason string, by Editor) error {
	definition, found := Lookup(name)
	if !found {
		return ErrUnknown
	}
	if !validReason(reason) {
		return ErrReason
	}
	return s.change(ctx, definition, revision, reason, by, nil, nil)
}

func (s *Store) change(ctx context.Context, definition Definition, revision, reason string, by Editor, stored, audited json.RawMessage) error {
	expected, err := strconv.ParseInt(revision, 10, 64)
	if err != nil {
		return ErrStale
	}
	id, err := s.nextID()
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old json.RawMessage
	err = tx.QueryRowContext(ctx, "SELECT value FROM runtime_settings WHERE name = ? FOR UPDATE", definition.Name).Scan(&old)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var latest int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM runtime_setting_changes WHERE name = ?
		ORDER BY changed_at DESC, id DESC LIMIT 1`, definition.Name).Scan(&latest)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if latest != expected {
		return ErrStale
	}
	if stored == nil && !exists {
		return ErrStale // nothing to reset
	}
	if exists && definition.Type == Secret {
		old = json.RawMessage(`"***"`)
	}
	switch {
	case stored == nil:
		_, err = tx.ExecContext(ctx, "DELETE FROM runtime_settings WHERE name = ?", definition.Name)
	case exists:
		_, err = tx.ExecContext(ctx, `UPDATE runtime_settings SET value = ?, updated_at = UTC_TIMESTAMP(6), updated_by = ?
			WHERE name = ?`, string(stored), by.ID, definition.Name)
	default:
		_, err = tx.ExecContext(ctx, `INSERT INTO runtime_settings (name, value, updated_at, updated_by)
			VALUES (?, ?, UTC_TIMESTAMP(6), ?)`, definition.Name, string(stored), by.ID)
	}
	if duplicate := new(mysql.MySQLError); errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return ErrStale
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO runtime_setting_changes
		(id, name, old_value, new_value, reason, changed_at, changed_by, changed_by_login)
		VALUES (?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?, ?)`, id, definition.Name, nullJSON(old), nullJSON(audited),
		strings.TrimSpace(reason), by.ID, by.Login); err != nil {
		return err
	}
	return tx.Commit()
}

func nullJSON(raw json.RawMessage) any {
	if raw == nil {
		return nil
	}
	return string(raw)
}

// Change is one audited edit.
type Change struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	OldValue       json.RawMessage `json:"old_value"`
	NewValue       json.RawMessage `json:"new_value"`
	Reason         string          `json:"reason"`
	ChangedAt      time.Time       `json:"changed_at"`
	ChangedBy      string          `json:"changed_by"`
	ChangedByLogin string          `json:"changed_by_login"`
}

// Changes lists edits newest first. after is the ID of the last change of the
// previous page, or 0 for the first page; an unknown ID gives an empty page.
func (s *Store) Changes(ctx context.Context, after int64, limit int) ([]Change, error) {
	query := `SELECT id, name, old_value, new_value, reason, changed_at, changed_by, changed_by_login
		FROM runtime_setting_changes`
	args := []any{}
	if after > 0 {
		query += ` AS c WHERE (c.changed_at, c.id) < (SELECT p.changed_at, p.id FROM runtime_setting_changes AS p WHERE p.id = ?)`
		args = append(args, after)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY changed_at DESC, id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	changes := []Change{}
	for rows.Next() {
		var change Change
		var id, by int64
		var old, value sql.NullString
		if err := rows.Scan(&id, &change.Name, &old, &value, &change.Reason, &change.ChangedAt, &by, &change.ChangedByLogin); err != nil {
			return nil, err
		}
		change.ID, change.ChangedBy = strconv.FormatInt(id, 10), strconv.FormatInt(by, 10)
		change.OldValue, change.NewValue = rawOrNull(old), rawOrNull(value)
		change.ChangedAt = change.ChangedAt.UTC()
		changes = append(changes, change)
	}
	return changes, rows.Err()
}

func rawOrNull(value sql.NullString) json.RawMessage {
	if !value.Valid {
		return json.RawMessage("null")
	}
	return json.RawMessage(value.String)
}

// Watcher is a further source the settings watcher polls, such as the
// provider configuration. Version identifies its state; Apply runs when the
// version changed and is retried on the next check when it fails.
type Watcher struct {
	Name    string
	Version func(context.Context) (string, error)
	Apply   func(context.Context) error
}

// Watch applies the console values now and again whenever a change is
// recorded, checking every interval, and does the same for each of others.
// apply runs on this goroutine.
func (s *Store) Watch(ctx context.Context, interval time.Duration, logger *slog.Logger, apply func(Values), others ...Watcher) {
	var seen string
	applied := make([]string, len(others))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		var count, latest int64
		err := s.db.QueryRowContext(ctx, "SELECT COUNT(*), COALESCE(MAX(id), 0) FROM runtime_setting_changes").Scan(&count, &latest)
		version := strconv.FormatInt(count, 10) + "/" + strconv.FormatInt(latest, 10)
		if err != nil {
			if ctx.Err() == nil {
				logger.Warn("check runtime settings", "error", err)
			}
		} else if version != seen {
			values, problems, err := s.Overrides(ctx)
			if err != nil {
				if ctx.Err() == nil {
					logger.Warn("load runtime settings", "error", err)
				}
			} else {
				for _, problem := range problems {
					logger.Error("runtime setting ignored", "error", problem)
				}
				apply(values)
				seen = version
			}
		}
		for i, other := range others {
			version, err := other.Version(ctx)
			if err == nil && version != applied[i] {
				if err = other.Apply(ctx); err == nil {
					applied[i] = version
				}
			}
			if err != nil && ctx.Err() == nil {
				logger.Error("apply "+other.Name, "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Int returns an integer value or the fallback.
func (v Values) Int(name string, fallback int) int {
	if value, ok := v[name].(int64); ok {
		return int(value)
	}
	return fallback
}

// Float returns a number or the fallback.
func (v Values) Float(name string, fallback float64) float64 {
	if value, ok := v[name].(float64); ok {
		return value
	}
	return fallback
}

// Bool returns a boolean or the fallback.
func (v Values) Bool(name string, fallback bool) bool {
	if value, ok := v[name].(bool); ok {
		return value
	}
	return fallback
}

// String returns text, a secret, a URL, or a duration, or the fallback.
func (v Values) String(name, fallback string) string {
	if value, ok := v[name].(string); ok {
		return value
	}
	return fallback
}

// Strings returns a list or the fallback.
func (v Values) Strings(name string, fallback []string) []string {
	if value, ok := v[name].([]string); ok {
		return value
	}
	return fallback
}

// Has reports whether the console set a value.
func (v Values) Has(name string) bool {
	_, found := v[name]
	return found
}
