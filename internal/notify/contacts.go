package notify

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"sevenlink.im/pkg/guid"
)

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

// NormalizePhone accepts an E.164 number such as +60123456789, allowing
// spaces, dashes and brackets between digits.
func NormalizePhone(value string) (string, bool) {
	cleaned := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '(' || r == ')' || r == '.' {
			return -1
		}
		return r
	}, strings.TrimSpace(value))
	return cleaned, phonePattern.MatchString(cleaned)
}

// NormalizeEmail accepts one bare address; the domain is lowercased.
func NormalizeEmail(value string) (string, bool) {
	value = strings.TrimSpace(value)
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Name != "" || parsed.Address != value || len(value) > 254 || strings.ContainsAny(value, "\r\n<>") {
		return "", false
	}
	at := strings.LastIndexByte(value, '@')
	if at < 1 || !strings.Contains(value[at:], ".") {
		return "", false
	}
	return value[:at] + strings.ToLower(value[at:]), true
}

// addressHash is the digest kept for suppressions and per-address limits.
func addressHash(address string) []byte {
	sum := sha256.Sum256([]byte(strings.ToLower(address)))
	return sum[:]
}

// addressHint keeps the last four digits of a phone or the domain of an email.
func addressHint(address string) string {
	if at := strings.LastIndexByte(address, '@'); at >= 0 {
		domain := address[at:]
		if len(domain) > 16 {
			domain = domain[:16]
		}
		return domain
	}
	if len(address) < 8 {
		return ""
	}
	return address[len(address)-4:]
}

// Contact sets or clears the phone, email and locale the platform holds for
// one person. A nil field is left as it is; an empty string removes it.
type Contact struct {
	Actor  guid.ID
	Phone  *string
	Email  *string
	Locale *string
}

// SetContacts applies contact changes for people of one organization.
func (s *Service) SetContacts(ctx context.Context, tenant guid.ID, contacts []Contact, origin Origin) error {
	type change struct {
		actor         guid.ID
		kind, address string
		locale        *string
	}
	var changes []change
	for _, c := range contacts {
		if c.Locale != nil && *c.Locale != "" && !localePattern.MatchString(*c.Locale) {
			return ErrInvalid
		}
		if c.Phone != nil {
			phone := *c.Phone
			if phone != "" {
				var ok bool
				if phone, ok = NormalizePhone(phone); !ok {
					return ErrInvalid
				}
			}
			changes = append(changes, change{c.Actor, "phone", phone, c.Locale})
		}
		if c.Email != nil {
			email := *c.Email
			if email != "" {
				var ok bool
				if email, ok = NormalizeEmail(email); !ok {
					return ErrInvalid
				}
			}
			changes = append(changes, change{c.Actor, "email", email, c.Locale})
		}
		if c.Phone == nil && c.Email == nil && c.Locale != nil {
			changes = append(changes, change{actor: c.Actor, locale: c.Locale})
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range changes {
		var locale any
		if c.locale != nil {
			locale = nullable(*c.locale)
		}
		if c.kind == "" {
			if _, err := tx.ExecContext(ctx, `UPDATE notify_contacts SET locale = ?, updated_at = UTC_TIMESTAMP(6), updated_by = ?
				WHERE tenant_id = ? AND actor_id = ?`, locale, origin.By, tenant, c.actor); err != nil {
				return err
			}
			continue
		}
		var before sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT address FROM notify_contacts WHERE tenant_id = ? AND actor_id = ? AND kind = ? FOR UPDATE`,
			tenant, c.actor, c.kind).Scan(&before); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		key := c.actor.String() + ":" + c.kind
		var beforeValue any
		if before.Valid {
			beforeValue = map[string]string{"hint": addressHint(before.String)}
		}
		switch {
		case c.address == "" && before.Valid:
			if _, err := tx.ExecContext(ctx, `DELETE FROM notify_contacts WHERE tenant_id = ? AND actor_id = ? AND kind = ?`,
				tenant, c.actor, c.kind); err != nil {
				return err
			}
			if err := writeAudit(ctx, tx, tenant, origin, "contact", key, "remove", beforeValue, nil); err != nil {
				return err
			}
		case c.address != "":
			if _, err := tx.ExecContext(ctx, `INSERT INTO notify_contacts (tenant_id, actor_id, kind, address, address_hash, locale,
				updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?)
				ON DUPLICATE KEY UPDATE address = VALUES(address), address_hash = VALUES(address_hash),
				locale = IF(? , VALUES(locale), locale), updated_at = VALUES(updated_at), updated_by = VALUES(updated_by)`,
				tenant, c.actor, c.kind, c.address, addressHash(c.address), locale, origin.By, c.locale != nil); err != nil {
				return err
			}
			if before.String != c.address {
				if err := writeAudit(ctx, tx, tenant, origin, "contact", key, "set", beforeValue,
					map[string]string{"hint": addressHint(c.address)}); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit()
}

// Suppression blocks, or with Remove unblocks, one address on one channel.
type Suppression struct {
	Tenant  guid.ID
	Channel string // sms, email, whatsapp
	Address string
	Reason  string // unsubscribed, bounced, complained, manual
	Remove  bool
}

var suppressionReasons = []string{"unsubscribed", "bounced", "complained", "manual"}

func normalizeAddress(channel, address string) (string, bool) {
	switch channel {
	case "sms", "whatsapp":
		return NormalizePhone(address)
	case "email":
		return NormalizeEmail(address)
	}
	return "", false
}

// Suppress adds or removes a suppression.
func (s *Service) Suppress(ctx context.Context, x Suppression, origin Origin) error {
	if x.Reason == "" {
		x.Reason = "manual"
	}
	address, ok := normalizeAddress(x.Channel, x.Address)
	if !ok || !slices.Contains(suppressionReasons, x.Reason) {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := suppress(ctx, tx, x.Tenant, x.Channel, address, x.Reason, x.Remove, origin); err != nil {
		return err
	}
	return tx.Commit()
}

func suppress(ctx context.Context, tx *sql.Tx, tenant guid.ID, channel, address, reason string, remove bool, origin Origin) error {
	hash := addressHash(address)
	key := channel + ":" + addressHint(address)
	var result sql.Result
	var err error
	if remove {
		result, err = tx.ExecContext(ctx, `DELETE FROM notify_suppressions WHERE tenant_id = ? AND channel = ? AND address_hash = ?`,
			tenant, channel, hash)
	} else {
		// A stronger reason replaces "unsubscribed"; nothing replaces the others.
		result, err = tx.ExecContext(ctx, `INSERT INTO notify_suppressions (tenant_id, channel, address_hash, address_hint, reason, created_by)
			VALUES (?, ?, ?, ?, ?, ?) ON DUPLICATE KEY UPDATE reason = IF(reason = 'unsubscribed', VALUES(reason), reason)`,
			tenant, channel, hash, nullable(addressHint(address)), reason, origin.By)
	}
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return nil
	}
	action := "add"
	if remove {
		action = "remove"
	}
	return writeAudit(ctx, tx, tenant, origin, "suppression", key, action, nil, map[string]string{"reason": reason})
}

// suppressedSQL renders a condition that is true when an address digest
// (an SQL expression) must not get a category of the given kind.
func suppressedSQL(hash, channel, kind string) (string, []any) {
	condition := `EXISTS (SELECT 1 FROM notify_suppressions x WHERE x.tenant_id = ? AND x.channel = ? AND x.address_hash = ` + hash
	if kind != "marketing" {
		condition += ` AND x.reason <> 'unsubscribed'`
	}
	return condition + ")", []any{channel}
}

// Template is message text for one channel and locale. Body may use
// {{name}} for each of Variables. ProviderRefs names a provider's own
// approved template, by provider name, for SMS through Aliyun and WhatsApp.
type Template struct {
	Tenant       guid.ID           `json:"-"`
	Key          string            `json:"key"`
	Channel      string            `json:"channel" enum:"push,inbox,sms,email,whatsapp"`
	Locale       string            `json:"locale"`
	Subject      string            `json:"subject,omitempty"`
	Body         string            `json:"body"`
	HTML         string            `json:"html,omitempty"`
	Variables    []string          `json:"variables"`
	ProviderRefs map[string]string `json:"provider_refs,omitempty"`
	Disabled     bool              `json:"disabled"`
}

var (
	templateChannels = []string{"push", "inbox", "sms", "email", "whatsapp"}
	placeholder      = regexp.MustCompile(`\{\{\s*([A-Za-z][A-Za-z0-9_]{0,31})\s*\}\}`)
	variablePattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`)
	providerRef      = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
)

func (t *Template) validate() bool {
	if t.Locale == "" {
		t.Locale = "*"
	}
	if !keyPattern.MatchString(t.Key) || !slices.Contains(templateChannels, t.Channel) ||
		(t.Locale != "*" && !localePattern.MatchString(t.Locale)) || len(t.Variables) > 20 || len(t.ProviderRefs) > 16 ||
		!utf8.ValidString(t.Body) || strings.TrimSpace(t.Body) == "" || utf8.RuneCountInString(t.Body) > 10000 ||
		(t.Subject != "" && !cleanText(t.Subject, 200)) || len(t.HTML) > 262144 || !utf8.ValidString(t.HTML) {
		return false
	}
	switch t.Channel {
	case "email":
		if strings.TrimSpace(t.Subject) == "" {
			return false
		}
	case "sms", "whatsapp":
		if t.Subject != "" || t.HTML != "" {
			return false
		}
	default:
		if t.HTML != "" {
			return false
		}
	}
	for _, name := range t.Variables {
		if !variablePattern.MatchString(name) {
			return false
		}
	}
	if len(dedupe(t.Variables)) != len(t.Variables) {
		return false
	}
	for _, text := range []string{t.Subject, t.Body, t.HTML} {
		for _, match := range placeholder.FindAllStringSubmatch(text, -1) {
			if !slices.Contains(t.Variables, match[1]) {
				return false
			}
		}
	}
	for name, ref := range t.ProviderRefs {
		if !appPattern.MatchString(name) || !providerRef.MatchString(ref) {
			return false
		}
	}
	return true
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// PutTemplate creates, replaces or disables a template. Tenant 0 holds
// templates shared by every organization.
func (s *Service) PutTemplate(ctx context.Context, t Template, origin Origin) error {
	if !t.validate() {
		return ErrInvalid
	}
	variables, _ := json.Marshal(t.Variables)
	var refs any
	if len(t.ProviderRefs) > 0 {
		raw, _ := json.Marshal(t.ProviderRefs)
		refs = string(raw)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existed, wasDisabled bool
	err = tx.QueryRowContext(ctx, `SELECT TRUE, disabled_at IS NOT NULL FROM notify_templates WHERE tenant_id = ? AND template_key = ?
		AND channel = ? AND locale = ? FOR UPDATE`, t.Tenant, t.Key, t.Channel, t.Locale).Scan(&existed, &wasDisabled)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notify_templates (tenant_id, template_key, channel, locale, subject, body, html,
		variables, provider_refs, created_by, disabled_at, disabled_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, IF(?, UTC_TIMESTAMP(6), NULL), IF(?, ?, 0))
		ON DUPLICATE KEY UPDATE subject = VALUES(subject), body = VALUES(body), html = VALUES(html), variables = VALUES(variables),
		provider_refs = VALUES(provider_refs), updated_at = UTC_TIMESTAMP(6), updated_by = VALUES(created_by),
		disabled_at = IF(VALUES(disabled_at) IS NULL, NULL, COALESCE(disabled_at, VALUES(disabled_at))),
		disabled_by = IF(VALUES(disabled_at) IS NULL, 0, IF(disabled_at IS NULL, VALUES(disabled_by), disabled_by))`,
		t.Tenant, t.Key, t.Channel, t.Locale, nullable(t.Subject), t.Body, nullable(t.HTML), string(variables), refs, origin.By,
		t.Disabled, t.Disabled, origin.By); err != nil {
		return err
	}
	action := "create"
	switch {
	case existed && t.Disabled && !wasDisabled:
		action = "disable"
	case existed && !t.Disabled && wasDisabled:
		action = "enable"
	case existed:
		action = "update"
	}
	if err := writeAudit(ctx, tx, t.Tenant, origin, "template", t.Key+":"+t.Channel+":"+t.Locale, action, nil,
		map[string]any{"variables": t.Variables, "provider_refs": t.ProviderRefs, "disabled": t.Disabled}); err != nil {
		return err
	}
	return tx.Commit()
}

// rendered is a template or inline content resolved for one channel and locale.
type rendered struct {
	Subject, Text, HTML string
	Refs                map[string]string
	Params              map[string]string
	Order               []string
	Locale              string // the template's locale; "*" or "" when not chosen by locale
}

// templateFor picks the template for a channel and locale: the
// organization's own before the shared one, then the exact locale, its
// language, "*", en-US, and finally any.
func (s *Service) templateFor(ctx context.Context, q execer, tenant guid.ID, key, channel, locale string) (*Template, error) {
	rows, err := q.QueryContext(ctx, `SELECT tenant_id, locale, COALESCE(subject, ''), body, COALESCE(html, ''), variables, provider_refs
		FROM notify_templates WHERE tenant_id IN (0, ?) AND template_key = ? AND channel = ? AND disabled_at IS NULL
		ORDER BY tenant_id DESC, locale`, tenant, key, channel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Template
	for rows.Next() {
		var t Template
		var variables, refs []byte
		if err := rows.Scan(&t.Tenant, &t.Locale, &t.Subject, &t.Body, &t.HTML, &variables, &refs); err != nil {
			return nil, err
		}
		if len(list) > 0 && list[0].Tenant != t.Tenant {
			break // shared templates apply only when the organization has none
		}
		_ = json.Unmarshal(variables, &t.Variables)
		if len(refs) > 0 {
			_ = json.Unmarshal(refs, &t.ProviderRefs)
		}
		t.Key, t.Channel = key, channel
		list = append(list, t)
	}
	if err := rows.Err(); err != nil || len(list) == 0 {
		return nil, err
	}
	language, _, _ := strings.Cut(locale, "-")
	for _, match := range []func(string) bool{
		func(l string) bool { return locale != "" && strings.EqualFold(l, locale) },
		func(l string) bool {
			p, _, _ := strings.Cut(l, "-")
			return language != "" && strings.EqualFold(p, language)
		},
		func(l string) bool { return l == "*" },
		func(l string) bool { return l == "en-US" },
	} {
		for i := range list {
			if match(list[i].Locale) {
				return &list[i], nil
			}
		}
	}
	return &list[0], nil
}

// fill replaces {{name}} with its value.
func fill(text string, vars map[string]string) string {
	return placeholder.ReplaceAllStringFunc(text, func(match string) string {
		return vars[placeholder.FindStringSubmatch(match)[1]]
	})
}

// render resolves what a channel shows from a stored payload. An inbox
// falls back to the push template.
func (s *Service) render(ctx context.Context, q execer, tenant guid.ID, p payload, channel, locale string) (rendered, bool, error) {
	if p.Template == "" {
		if channel == "sms" || channel == "whatsapp" {
			return rendered{}, false, nil
		}
		return rendered{Subject: pick(p.Title, locale), Text: pick(p.Body, locale)}, true, nil
	}
	t, err := s.templateFor(ctx, q, tenant, p.Template, channel, locale)
	if err == nil && t == nil && channel == "inbox" {
		t, err = s.templateFor(ctx, q, tenant, p.Template, "push", locale)
	}
	if err != nil || t == nil {
		return rendered{}, false, err
	}
	r := rendered{Subject: fill(t.Subject, p.Vars), Text: fill(t.Body, p.Vars),
		Refs: t.ProviderRefs, Params: map[string]string{}, Order: t.Variables, Locale: t.Locale}
	if t.HTML != "" {
		r.HTML = fill(t.HTML, htmlEscaped(p.Vars))
	}
	for _, name := range t.Variables {
		r.Params[name] = p.Vars[name]
	}
	return r, true, nil
}

func htmlEscaped(vars map[string]string) map[string]string {
	out := make(map[string]string, len(vars))
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;")
	for k, v := range vars {
		out[k] = replacer.Replace(v)
	}
	return out
}
