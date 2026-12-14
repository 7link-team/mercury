// Package providers keeps the provider configuration edited in the console:
// one document per kind and name, secret fields sealed one by one with
// IM_SETTINGS_KEY, and every save, reset and test audited. The environment
// (IM_PUSH_CONFIG) gives each item its starting value; a console value
// replaces it and a reset returns to it. See docs/provider-config.md.
package providers

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/settings"
)

var (
	// ErrUnknownKind means the kind is not configurable in the console.
	ErrUnknownKind = errors.New("unknown integration kind")
	// ErrLocked means IM_CONSOLE_LOCK keeps the kind in the environment.
	ErrLocked = errors.New("this integration kind is locked by IM_CONSOLE_LOCK and is configured in the environment only")
	// ErrInvalid wraps the reason a document was refused.
	ErrInvalid = errors.New("invalid integration document")
	// ErrNotFound means the item has neither a console nor an environment value.
	ErrNotFound = errors.New("integration not found")
)

// lockNames are the IM_CONSOLE_LOCK entries and the kinds each one locks.
var lockNames = map[string][]string{
	"push": {notify.KindPushApp}, notify.KindPushApp: {notify.KindPushApp},
	"sms": {notify.KindSMS, notify.KindSMSRoutes}, notify.KindSMSRoutes: {notify.KindSMSRoutes},
	notify.KindEmail: {notify.KindEmail}, notify.KindWhatsApp: {notify.KindWhatsApp},
	"mailbox": {"mailbox"}, "storage": {"storage"}, "rtc": {"rtc"},
}

// ParseLock reads IM_CONSOLE_LOCK, a comma-separated list such as
// "push,storage": push, sms (with its routes), sms_routes, email, whatsapp,
// mailbox, storage, rtc.
func ParseLock(value string) (map[string]bool, error) {
	locked := map[string]bool{}
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		kinds, found := lockNames[entry]
		if !found {
			return nil, fmt.Errorf("IM_CONSOLE_LOCK: unknown kind %q", entry)
		}
		for _, kind := range kinds {
			locked[kind] = true
		}
	}
	return locked, nil
}

// Store reads and changes console provider configuration.
type Store struct {
	db       *sql.DB
	secrets  *settings.Store
	nextID   func() (int64, error)
	baseline notify.Items
	locked   map[string]bool
}

// New opens a store. secrets seals with IM_SETTINGS_KEY; baseline holds the
// items of IM_PUSH_CONFIG; locked the kinds of IM_CONSOLE_LOCK.
func New(db *sql.DB, secrets *settings.Store, nextID func() (int64, error), baseline notify.Items, locked map[string]bool) *Store {
	if baseline == nil {
		baseline = notify.Items{}
	}
	if locked == nil {
		locked = map[string]bool{}
	}
	return &Store{db: db, secrets: secrets, nextID: nextID, baseline: baseline, locked: locked}
}

// Integration is one configuration item with the value in effect.
type Integration struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Source is console when a console value is stored, else environment.
	Source string `json:"source" enum:"console,environment"`
	// Environment reports that IM_PUSH_CONFIG has this item; a reset returns to it.
	Environment bool `json:"environment"`
	Disabled    bool `json:"disabled"`
	// Document is the console value, else the environment's; secret fields read {"set": true|false}.
	Document json.RawMessage `json:"document"`
	// Revision is the one a save or reset sends back; "0" before any change.
	Revision  string     `json:"revision"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	UpdatedBy string     `json:"updated_by,omitempty"`
	// Problem says why a stored console value is not in effect: unreadable (it does not decrypt) or locked.
	Problem string `json:"problem,omitempty" enum:"unreadable,locked"`
	// ReportPath is the delivery report URL path, with its key, of an SMS
	// provider or the email gateway, for the operator to give the provider.
	ReportPath string `json:"report_path,omitempty" doc:"Delivery report URL path with its key, for SMS providers and the email gateway: prefix it with the public origin and give it to the provider"`
}

// IntegrationKind describes one configurable kind.
type IntegrationKind struct {
	Kind   string `json:"kind"`
	Locked bool   `json:"locked"`
	// Single kinds have one item, named default.
	Single  bool     `json:"single"`
	Secrets []string `json:"secrets"`
}

// Integrations is the whole provider configuration.
type Integrations struct {
	// Editable is false without IM_SETTINGS_KEY: nothing can be saved.
	Editable bool              `json:"editable"`
	Kinds    []IntegrationKind `json:"kinds"`
	Items    []Integration     `json:"items"`
}

type stored struct {
	kind, name string
	document   json.RawMessage
	disabled   bool
	updatedAt  time.Time
	updatedBy  int64
}

func known(kind string) bool { return slices.Contains(notify.Kinds, kind) }

func (s *Store) rows(ctx context.Context) ([]stored, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, name, document, disabled_at IS NOT NULL, updated_at, updated_by
		FROM provider_configs WHERE tenant_id = 0 AND kind <> 'secret' ORDER BY kind, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []stored
	for rows.Next() {
		var row stored
		if err := rows.Scan(&row.kind, &row.name, &row.document, &row.disabled, &row.updatedAt, &row.updatedBy); err != nil {
			return nil, err
		}
		if known(row.kind) {
			result = append(result, row)
		}
	}
	return result, rows.Err()
}

// Effective returns the items in effect: the environment's, replaced by the
// console values of unlocked kinds, without disabled items. A console value
// that does not decrypt is skipped, so the environment value stays, and reported.
func (s *Store) Effective(ctx context.Context) (notify.Items, []error, error) {
	rows, err := s.rows(ctx)
	if err != nil {
		return nil, nil, err
	}
	items := notify.Items{}
	for key, raw := range s.baseline {
		items[key] = raw
	}
	var problems []error
	for _, row := range rows {
		key := notify.ItemKey{Kind: row.kind, Name: row.name}
		if s.locked[row.kind] {
			continue
		}
		if row.disabled {
			delete(items, key)
			continue
		}
		plain, err := s.open(key, row.document)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s/%s: %w", key.Kind, key.Name, err))
			continue
		}
		items[key] = plain
	}
	return items, problems, nil
}

// List returns every kind and item. Secrets are never returned.
func (s *Store) List(ctx context.Context) (Integrations, error) {
	rows, err := s.rows(ctx)
	if err != nil {
		return Integrations{}, err
	}
	revisions, err := s.revisions(ctx)
	if err != nil {
		return Integrations{}, err
	}
	result := Integrations{Editable: s.secrets.CanSeal(), Kinds: []IntegrationKind{}, Items: []Integration{}}
	for _, kind := range notify.Kinds {
		result.Kinds = append(result.Kinds, IntegrationKind{Kind: kind, Locked: s.locked[kind], Single: notify.Singleton(kind), Secrets: notify.Secrets(kind)})
	}
	seen := map[notify.ItemKey]bool{}
	for _, row := range rows {
		key := notify.ItemKey{Kind: row.kind, Name: row.name}
		seen[key] = true
		_, environment := s.baseline[key]
		at := row.updatedAt.UTC()
		item := Integration{Kind: row.kind, Name: row.name, Source: "console", Environment: environment, Disabled: row.disabled,
			Document: redact(row.kind, row.document), Revision: strconv.FormatInt(revisions[key], 10), UpdatedAt: &at,
			UpdatedBy: strconv.FormatInt(row.updatedBy, 10)}
		if plain, err := s.open(key, row.document); err != nil {
			item.Problem = "unreadable"
		} else {
			item.ReportPath = reportPath(key, plain)
		}
		if s.locked[row.kind] {
			item.Problem = "locked"
		}
		result.Items = append(result.Items, item)
	}
	for key, raw := range s.baseline {
		if !seen[key] {
			result.Items = append(result.Items, Integration{Kind: key.Kind, Name: key.Name, Source: "environment", Environment: true,
				Document: redact(key.Kind, raw), Revision: strconv.FormatInt(revisions[key], 10), ReportPath: reportPath(key, raw)})
		}
	}
	slices.SortFunc(result.Items, func(a, b Integration) int {
		if a.Kind != b.Kind {
			return slices.Index(notify.Kinds, a.Kind) - slices.Index(notify.Kinds, b.Kind)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return result, nil
}

// generatedKey is the secret field the store creates for a kind: the key of
// the delivery report URL, made when a save has none and on {"rotate": true}.
var generatedKey = map[string]string{notify.KindSMS: "callback_key", notify.KindEmail: "callback_key"}

// reportPath is the delivery report URL path of an SMS provider or the email
// gateway, from its plain document; empty without a key.
func reportPath(key notify.ItemKey, plain json.RawMessage) string {
	if generatedKey[key.Kind] == "" {
		return ""
	}
	var document struct {
		CallbackKey string `json:"callback_key"`
	}
	if json.Unmarshal(plain, &document) != nil || document.CallbackKey == "" {
		return ""
	}
	if key.Kind == notify.KindEmail {
		return "/v1/notification-callbacks/email/" + url.PathEscape(document.CallbackKey)
	}
	return "/v1/notification-callbacks/sms/" + url.PathEscape(key.Name) + "/" + url.PathEscape(document.CallbackKey)
}

// newCallbackKey is 32 random bytes, base64url.
func newCallbackKey() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// revisions are the most recent change of each item, tests excluded.
func (s *Store) revisions(ctx context.Context) (map[notify.ItemKey]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, name, id FROM (SELECT kind, name, id,
		ROW_NUMBER() OVER (PARTITION BY kind, name ORDER BY changed_at DESC, id DESC) AS position
		FROM provider_config_changes WHERE tenant_id = 0 AND action <> 'test') AS ranked WHERE position = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	revisions := map[notify.ItemKey]int64{}
	for rows.Next() {
		var key notify.ItemKey
		var id int64
		if err := rows.Scan(&key.Kind, &key.Name, &id); err != nil {
			return nil, err
		}
		revisions[key] = id
	}
	return revisions, rows.Err()
}

func (s *Store) writable(kind string) error {
	switch {
	case !known(kind):
		return ErrUnknownKind
	case s.locked[kind]:
		return ErrLocked
	case !s.secrets.CanSeal():
		return settings.ErrNoKey
	}
	return nil
}

func invalid(err error) error { return fmt.Errorf("%w: %v", ErrInvalid, err) }

// prepare reads a submitted document and keeps the secrets it leaves out
// from the console value, else the environment's.
func (s *Store) prepare(ctx context.Context, key notify.ItemKey, document json.RawMessage) (json.RawMessage, error) {
	incoming, err := decode(document)
	if err != nil {
		return nil, invalid(err)
	}
	var previous map[string]any
	var row json.RawMessage
	err = s.db.QueryRowContext(ctx, "SELECT document FROM provider_configs WHERE tenant_id = 0 AND kind = ? AND name = ?",
		key.Kind, key.Name).Scan(&row)
	switch {
	case err == nil:
		plain, err := s.open(key, row)
		if err != nil {
			return nil, invalid(errors.New("the stored secrets do not decrypt; send every secret again"))
		}
		previous, _ = decode(plain)
	case errors.Is(err, sql.ErrNoRows):
		if raw, found := s.baseline[key]; found {
			previous, _ = decode(raw)
		}
	default:
		return nil, err
	}
	if err := completeSecrets(key.Kind, incoming, previous); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(incoming)
	if err := notify.ConsoleItem(key, raw); err != nil {
		return nil, invalid(err)
	}
	return raw, nil
}

// Put stores a console value. revision is the one List returned; secret
// fields left out (or sent as {"set": true}) keep their value, an empty
// string clears them. A disabled item is left out of the configuration.
// The callback_key of an SMS provider or the email gateway is generated
// when there is none, and replaced on {"rotate": true}.
func (s *Store) Put(ctx context.Context, kind, name string, document json.RawMessage, disabled bool, revision, reason string,
	by settings.Editor) error {
	if err := s.writable(kind); err != nil {
		return err
	}
	if !settings.ValidReason(reason) {
		return settings.ErrReason
	}
	key := notify.ItemKey{Kind: kind, Name: name}
	plain, err := s.prepare(ctx, key, document)
	if err != nil {
		return err
	}
	items, _, err := s.Effective(ctx)
	if err != nil {
		return err
	}
	items[key] = plain
	if err := notify.CheckItems(items); err != nil {
		return invalid(err)
	}
	action := "save"
	if disabled {
		action = "disable"
		delete(items, key)
		if err := notify.CheckItems(items); err != nil {
			return invalid(err)
		}
	}
	sealed, err := s.seal(key, plain)
	if err != nil {
		return err
	}
	return s.change(ctx, key, action, revision, reason, by, sealed, audit(kind, plain), disabled)
}

// Reset removes the console value so the environment's applies again, or
// the item goes when the environment has none.
func (s *Store) Reset(ctx context.Context, kind, name, revision, reason string, by settings.Editor) error {
	if err := s.writable(kind); err != nil {
		return err
	}
	if !settings.ValidReason(reason) {
		return settings.ErrReason
	}
	key := notify.ItemKey{Kind: kind, Name: name}
	items, _, err := s.Effective(ctx)
	if err != nil {
		return err
	}
	delete(items, key)
	if raw, found := s.baseline[key]; found {
		items[key] = raw
	}
	if err := notify.CheckItems(items); err != nil {
		return invalid(err)
	}
	return s.change(ctx, key, "reset", revision, reason, by, nil, nil, false)
}

func (s *Store) change(ctx context.Context, key notify.ItemKey, action, revision, reason string, by settings.Editor,
	document, audited json.RawMessage, disabled bool) error {
	expected, err := strconv.ParseInt(revision, 10, 64)
	if err != nil {
		return settings.ErrStale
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
	err = tx.QueryRowContext(ctx, `SELECT document FROM provider_configs WHERE tenant_id = 0 AND kind = ? AND name = ? FOR UPDATE`,
		key.Kind, key.Name).Scan(&old)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var latest int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM provider_config_changes WHERE tenant_id = 0 AND kind = ? AND name = ? AND action <> 'test'
		ORDER BY changed_at DESC, id DESC LIMIT 1`, key.Kind, key.Name).Scan(&latest)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if latest != expected {
		return settings.ErrStale
	}
	if document == nil && !exists {
		return settings.ErrStale // nothing to reset
	}
	var oldAudit json.RawMessage
	if exists {
		oldAudit = audit(key.Kind, old)
	}
	switch {
	case document == nil:
		_, err = tx.ExecContext(ctx, "DELETE FROM provider_configs WHERE tenant_id = 0 AND kind = ? AND name = ?", key.Kind, key.Name)
	case exists:
		// MySQL assigns in order: disabled_by reads disabled_at before it changes.
		_, err = tx.ExecContext(ctx, `UPDATE provider_configs SET document = ?, revision = ?,
			disabled_by = CASE WHEN ? THEN IF(disabled_at IS NULL, ?, disabled_by) ELSE 0 END,
			disabled_at = CASE WHEN ? THEN COALESCE(disabled_at, UTC_TIMESTAMP(6)) END,
			updated_at = UTC_TIMESTAMP(6), updated_by = ? WHERE tenant_id = 0 AND kind = ? AND name = ?`,
			string(document), id, disabled, by.ID, disabled, by.ID, key.Kind, key.Name)
	default:
		var disabledBy int64
		if disabled {
			disabledBy = by.ID
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO provider_configs (tenant_id, kind, name, document, revision, disabled_at, disabled_by,
			updated_at, updated_by) VALUES (0, ?, ?, ?, ?, IF(?, UTC_TIMESTAMP(6), NULL), ?, UTC_TIMESTAMP(6), ?)`,
			key.Kind, key.Name, string(document), id, disabled, disabledBy, by.ID)
	}
	if duplicate := new(mysql.MySQLError); errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return settings.ErrStale
	}
	if err != nil {
		return err
	}
	if err := s.record(ctx, tx, id, key, action, oldAudit, audited, nil, reason, by); err != nil {
		return err
	}
	return tx.Commit()
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (s *Store) record(ctx context.Context, q execer, id int64, key notify.ItemKey, action string, old, audited, result json.RawMessage,
	reason string, by settings.Editor) error {
	_, err := q.ExecContext(ctx, `INSERT INTO provider_config_changes (id, tenant_id, kind, name, action, old_document, new_document,
		result, reason, changed_at, changed_by, changed_by_login) VALUES (?, 0, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?, ?)`,
		id, key.Kind, key.Name, action, nullJSON(old), nullJSON(audited), nullJSON(result), strings.TrimSpace(reason), by.ID, by.Login)
	return err
}

func nullJSON(raw json.RawMessage) any {
	if raw == nil {
		return nil
	}
	return string(raw)
}

// IntegrationProbe is the target of a test.
type IntegrationProbe struct {
	// Channel picks the push provider: apns, pushkit or fcm.
	Channel string `json:"channel,omitempty" enum:"apns,pushkit,fcm"`
	// To is a device token, an E.164 phone number or an email address.
	To       string            `json:"to" minLength:"1" maxLength:"4096"`
	Subject  string            `json:"subject,omitempty" maxLength:"200"`
	Text     string            `json:"text,omitempty" maxLength:"1000"`
	Template string            `json:"template,omitempty" maxLength:"128" doc:"The provider's template: an Aliyun template code or a WhatsApp template name"`
	Locale   string            `json:"locale,omitempty" maxLength:"35"`
	Params   map[string]string `json:"params,omitempty" doc:"Template variables by name"`
}

// IntegrationResult is the provider's answer to a test.
type IntegrationResult struct {
	Outcome   string `json:"outcome" enum:"accepted,retry,rejected,invalid_endpoint"`
	Status    int    `json:"status" doc:"The provider's HTTP status; 0 when it was not reached"`
	Reason    string `json:"reason,omitempty"`
	MessageID string `json:"message_id,omitempty"`
}

// Test sends one message with a submitted, unsaved document, or with the
// item in effect when document is empty, and records the test without
// secrets or the full address. Nothing is saved.
func (s *Store) Test(ctx context.Context, kind, name string, document json.RawMessage, probe IntegrationProbe, reason string,
	by settings.Editor) (IntegrationResult, error) {
	if !known(kind) {
		return IntegrationResult{}, ErrUnknownKind
	}
	if reason != "" && !settings.ValidReason(reason) {
		return IntegrationResult{}, settings.ErrReason
	}
	key := notify.ItemKey{Kind: kind, Name: name}
	items, _, err := s.Effective(ctx)
	if err != nil {
		return IntegrationResult{}, err
	}
	if len(document) > 0 && string(document) != "null" {
		plain, err := s.prepare(ctx, key, document)
		if err != nil {
			return IntegrationResult{}, err
		}
		items[key] = plain
	} else if _, found := items[key]; !found {
		return IntegrationResult{}, ErrNotFound
	}
	testCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	result, err := notify.TestItem(testCtx, key, items, notify.Probe{Channel: probe.Channel, To: probe.To, Subject: probe.Subject,
		Text: probe.Text, Template: probe.Template, Locale: probe.Locale, Params: probe.Params})
	if err != nil {
		return IntegrationResult{}, invalid(err)
	}
	answer := IntegrationResult{Outcome: result.Outcome.String(), Status: result.Status, Reason: result.Reason, MessageID: result.MessageID}
	recorded, _ := json.Marshal(map[string]any{"to": hint(probe.To), "channel": probe.Channel, "outcome": answer.Outcome,
		"status": answer.Status, "reason": answer.Reason})
	id, err := s.nextID()
	if err != nil {
		return IntegrationResult{}, err
	}
	if err := s.record(ctx, s.db, id, key, "test", nil, audit(kind, items[key]), recorded, reason, by); err != nil {
		return IntegrationResult{}, err
	}
	return answer, nil
}

// hint keeps the domain of an address or the last four characters of a
// number or token.
func hint(to string) string {
	if at := strings.LastIndexByte(to, '@'); at >= 0 {
		return to[at:min(len(to), at+32)]
	}
	if len(to) < 8 {
		return ""
	}
	return "…" + to[len(to)-4:]
}

// IntegrationChange is one audited save, reset or test.
type IntegrationChange struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Action string `json:"action" enum:"save,disable,reset,test"`
	// OldDocument and NewDocument show secrets as "***".
	OldDocument json.RawMessage `json:"old_document"`
	NewDocument json.RawMessage `json:"new_document"`
	// Result of a test: the provider's answer and the end of the address.
	Result         json.RawMessage `json:"result"`
	Reason         string          `json:"reason"`
	ChangedAt      time.Time       `json:"changed_at"`
	ChangedBy      string          `json:"changed_by"`
	ChangedByLogin string          `json:"changed_by_login"`
}

// Changes lists changes newest first, of one kind or all. after is the ID
// of the last change of the previous page, or 0; an unknown ID gives an empty page.
func (s *Store) Changes(ctx context.Context, kind string, after int64, limit int) ([]IntegrationChange, error) {
	if kind != "" && !known(kind) {
		return nil, ErrUnknownKind
	}
	query := `SELECT c.id, c.kind, c.name, c.action, c.old_document, c.new_document, c.result, c.reason, c.changed_at, c.changed_by,
		c.changed_by_login FROM provider_config_changes AS c WHERE c.tenant_id = 0`
	args := []any{}
	if kind != "" {
		query += " AND c.kind = ?"
		args = append(args, kind)
	}
	if after > 0 {
		query += ` AND (c.changed_at, c.id) < (SELECT p.changed_at, p.id FROM provider_config_changes AS p WHERE p.id = ?)`
		args = append(args, after)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY c.changed_at DESC, c.id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	changes := []IntegrationChange{}
	for rows.Next() {
		var change IntegrationChange
		var id, by int64
		var old, value, result sql.NullString
		if err := rows.Scan(&id, &change.Kind, &change.Name, &change.Action, &old, &value, &result, &change.Reason,
			&change.ChangedAt, &by, &change.ChangedByLogin); err != nil {
			return nil, err
		}
		change.ID, change.ChangedBy = strconv.FormatInt(id, 10), strconv.FormatInt(by, 10)
		change.OldDocument, change.NewDocument, change.Result = rawOrNull(old), rawOrNull(value), rawOrNull(result)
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

// ---- applying ----

func (s *Store) version(ctx context.Context) (string, error) {
	var count, latest int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(id), 0) FROM provider_config_changes WHERE action <> 'test'`).
		Scan(&count, &latest)
	return strconv.FormatInt(count, 10) + "/" + strconv.FormatInt(latest, 10), err
}

// Watcher keeps a notification service on the providers in effect, for
// settings.Store.Watch: every replica rebuilds them after a change.
func (s *Store) Watcher(service *notify.Service, logger *slog.Logger) settings.Watcher {
	keyed := false
	return settings.Watcher{Name: "provider configuration", Version: s.version, Apply: func(ctx context.Context) error {
		items, problems, err := s.Effective(ctx)
		if err != nil {
			return err
		}
		for _, problem := range problems {
			logger.Error("console provider configuration ignored", "error", problem)
		}
		if err := service.ApplyConfig(items); err != nil {
			return err
		}
		names := make([]string, 0, len(items))
		for key := range items {
			names = append(names, key.Kind+"/"+key.Name)
		}
		slices.Sort(names)
		logger.Info("provider configuration applied", "items", names)
		if !keyed {
			// Without IM_SETTINGS_KEY, or until the key loads (tried again
			// with the next change), links stay signed with the key derived
			// from the email gateway token.
			key, since, err := s.UnsubscribeKey(ctx)
			switch {
			case err == nil:
				service.SetUnsubscribeKey(key, since)
				keyed = true
			case errors.Is(err, settings.ErrNoKey):
				keyed = true
			default:
				logger.Error("load the unsubscribe link key", "error", err)
			}
		}
		return nil
	}}
}

const unsubscribeName = "notify.unsubscribe_key"

// UnsubscribeKey returns the random key that signs unsubscribe links and
// when it was created, creating it on first use. It needs IM_SETTINGS_KEY.
func (s *Store) UnsubscribeKey(ctx context.Context) ([]byte, time.Time, error) {
	if !s.secrets.CanSeal() {
		return nil, time.Time{}, settings.ErrNoKey
	}
	label := "secret/" + unsubscribeName + "/key"
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return nil, time.Time{}, err
	}
	sealed, err := s.secrets.SealSecret(label, base64.StdEncoding.EncodeToString(fresh))
	if err != nil {
		return nil, time.Time{}, err
	}
	document, _ := json.Marshal(map[string]json.RawMessage{"key": sealed})
	if _, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO provider_configs (tenant_id, kind, name, document, updated_at, updated_by)
		VALUES (0, 'secret', ?, ?, UTC_TIMESTAMP(6), 0)`, unsubscribeName, string(document)); err != nil {
		return nil, time.Time{}, err
	}
	var raw json.RawMessage
	var since time.Time
	if err := s.db.QueryRowContext(ctx, `SELECT document, updated_at FROM provider_configs WHERE tenant_id = 0 AND kind = 'secret' AND name = ?`,
		unsubscribeName).Scan(&raw, &since); err != nil {
		return nil, time.Time{}, err
	}
	var box map[string]json.RawMessage
	if err := json.Unmarshal(raw, &box); err != nil {
		return nil, time.Time{}, err
	}
	encoded, err := s.secrets.OpenSecret(label, box["key"])
	if err != nil {
		return nil, time.Time{}, err
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return nil, time.Time{}, errors.New("the stored unsubscribe key is malformed")
	}
	return key, since.UTC(), nil
}

// ---- documents and secrets ----

func decode(raw json.RawMessage) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var document map[string]any
	if err := decoder.Decode(&document); err != nil || document == nil {
		return nil, errors.New("the document must be a JSON object")
	}
	return document, nil
}

// field finds the object holding a secret field ("apns.key" is key in apns).
func field(document map[string]any, path string) (map[string]any, string) {
	parent, name, nested := strings.Cut(path, ".")
	if !nested {
		return document, path
	}
	inner, _ := document[parent].(map[string]any)
	return inner, name
}

func label(key notify.ItemKey, path string) string { return key.Kind + "/" + key.Name + "/" + path }

// keepSecrets fills the secret fields a document leaves out, or sends as
// null or an object such as {"set": true}, from previous; an empty string
// clears one.
func keepSecrets(kind string, document, previous map[string]any) {
	for _, path := range notify.Secrets(kind) {
		parent, name := field(document, path)
		if parent == nil {
			continue
		}
		if text, ok := parent[name].(string); ok {
			if text == "" {
				delete(parent, name)
			}
			continue
		}
		delete(parent, name)
		if source, sourceName := field(previous, path); source != nil {
			if kept, ok := source[sourceName].(string); ok && kept != "" {
				parent[name] = kept
			}
		}
	}
}

// completeSecrets keeps secrets as keepSecrets does, then generates the
// report URL key of a kind that has one when it is missing or the document
// sends {"rotate": true} for it.
func completeSecrets(kind string, document, previous map[string]any) error {
	generated := generatedKey[kind]
	request, _ := document[generated].(map[string]any)
	rotate, _ := request["rotate"].(bool)
	keepSecrets(kind, document, previous)
	if generated == "" || (!rotate && document[generated] != nil) {
		return nil
	}
	key, err := newCallbackKey()
	document[generated] = key
	return err
}

// seal replaces each secret of a plain document by its sealed form.
func (s *Store) seal(key notify.ItemKey, plain json.RawMessage) (json.RawMessage, error) {
	document, err := decode(plain)
	if err != nil {
		return nil, err
	}
	for _, path := range notify.Secrets(key.Kind) {
		parent, name := field(document, path)
		if parent == nil {
			continue
		}
		if text, ok := parent[name].(string); ok && text != "" {
			box, err := s.secrets.SealSecret(label(key, path), text)
			if err != nil {
				return nil, err
			}
			parent[name] = box
		}
	}
	return json.Marshal(document)
}

// open returns a stored document with its secrets decrypted.
func (s *Store) open(key notify.ItemKey, raw json.RawMessage) (json.RawMessage, error) {
	document, err := decode(raw)
	if err != nil {
		return nil, err
	}
	for _, path := range notify.Secrets(key.Kind) {
		parent, name := field(document, path)
		if parent == nil {
			continue
		}
		if box, ok := parent[name].(map[string]any); ok {
			sealed, _ := json.Marshal(box)
			text, err := s.secrets.OpenSecret(label(key, path), sealed)
			if err != nil {
				return nil, err
			}
			parent[name] = text
		}
	}
	return json.Marshal(document)
}

// redact shows each secret field as {"set": true|false}.
func redact(kind string, raw json.RawMessage) json.RawMessage {
	document, err := decode(raw)
	if err != nil {
		return json.RawMessage("{}")
	}
	for _, path := range notify.Secrets(kind) {
		if parent, name := field(document, path); parent != nil {
			value, present := parent[name]
			text, isText := value.(string)
			parent[name] = map[string]bool{"set": present && (!isText || text != "")}
		}
	}
	out, _ := json.Marshal(document)
	return out
}

// audit shows each secret that is set as "***".
func audit(kind string, raw json.RawMessage) json.RawMessage {
	document, err := decode(raw)
	if err != nil {
		return nil
	}
	for _, path := range notify.Secrets(kind) {
		if parent, name := field(document, path); parent != nil {
			if value, present := parent[name]; present && value != "" {
				parent[name] = "***"
			}
		}
	}
	out, _ := json.Marshal(document)
	return out
}
