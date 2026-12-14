// Package settings stores runtime settings that operators change from the
// console. Each change is audited, and every replica applies it by polling.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Type is how a setting's value is written.
type Type string

const (
	Integer  Type = "integer"
	Number   Type = "number"
	Boolean  Type = "boolean"
	List     Type = "list"
	Duration Type = "duration"
	Text     Type = "text"
	Secret   Type = "secret"
	URL      Type = "url"
)

// Limits describe the accepted values for the console.
type Limits struct {
	// Min and Max bound numbers, and durations in seconds.
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
	// MinLength and MaxLength bound text in characters.
	MinLength int      `json:"min_length,omitempty"`
	MaxLength int      `json:"max_length,omitempty"`
	Values    []string `json:"values,omitempty"`
	Pattern   string   `json:"pattern,omitempty"`
}

// Definition is one entry of the catalog.
type Definition struct {
	Name    string
	Group   string
	Type    Type
	Env     string
	Default any
	Limits  Limits
	// Applies says when a change takes effect.
	Applies string
	// Parse reads an environment value; nil uses the type's parser.
	parseEnv func(string) (any, error)
}

func bound(value float64) *float64 { return &value }

// ReplyLocales are the languages of the automatic-reply settings.
var ReplyLocales = []string{"zh-CN", "en-US", "ms-MY"}

// directional reports text-direction marks, which can make a text read
// differently from what was stored.
func directional(r rune) bool {
	return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 || r == 0x200E || r == 0x200F || r == 0x061C
}

var digits = regexp.MustCompile(`^[0-9]{1,20}$`)

// Catalog lists every runtime setting in display order.
func Catalog() []Definition {
	definitions := []Definition{
		{Name: "realtime.max_user_connections", Group: "realtime", Type: Integer, Env: "IM_REALTIME_MAX_USER_CONNECTIONS",
			Default: int64(20), Limits: Limits{Min: bound(1), Max: bound(1000)}, Applies: "new_connections"},
		{Name: "realtime.command_rate", Group: "realtime", Type: Number, Env: "IM_REALTIME_COMMAND_RATE",
			Default: float64(10), Limits: Limits{Min: bound(0.1), Max: bound(1000)}, Applies: "new_connections"},
		{Name: "realtime.command_burst", Group: "realtime", Type: Integer, Env: "IM_REALTIME_COMMAND_BURST",
			Default: int64(40), Limits: Limits{Min: bound(1), Max: bound(10000)}, Applies: "new_connections"},
		{Name: "realtime.handshakes_per_minute", Group: "realtime", Type: Integer, Env: "IM_REALTIME_HANDSHAKES_PER_MINUTE",
			Default: int64(60), Limits: Limits{Min: bound(1), Max: bound(100000)}, Applies: "next_handshake"},
		{Name: "visitor.ip_capture", Group: "visitor", Type: Boolean, Env: "IM_VISITOR_IP", Default: true,
			Applies: "new_conversations", parseEnv: onOff},
		{Name: "geoip.sources", Group: "geoip", Type: List, Env: "IM_GEOIP_SOURCES", Default: []string{},
			Limits: Limits{Values: []string{"geolite2", "ip2location", "dbip", "ip2region"}}, Applies: "updater_restart"},
		{Name: "geoip.update_interval", Group: "geoip", Type: Duration, Env: "IM_GEOIP_UPDATE_INTERVAL", Default: "24h0m0s",
			Limits: Limits{Min: bound(3600), Max: bound(744 * 3600)}, Applies: "updater_restart"},
		{Name: "geoip.maxmind_account_id", Group: "geoip", Type: Text, Env: "IM_GEOIP_MAXMIND_ACCOUNT_ID", Default: "",
			Limits: Limits{MaxLength: 20, Pattern: digits.String()}, Applies: "updater_restart"},
		{Name: "geoip.maxmind_license_key", Group: "geoip", Type: Secret, Env: "IM_GEOIP_MAXMIND_LICENSE_KEY",
			Limits: Limits{MinLength: 1, MaxLength: 64}, Applies: "updater_restart"},
		{Name: "geoip.ip2location_token", Group: "geoip", Type: Secret, Env: "IM_GEOIP_IP2LOCATION_TOKEN",
			Limits: Limits{MinLength: 1, MaxLength: 128}, Applies: "updater_restart"},
	}
	for _, feed := range []string{"geolite2", "ip2location", "dbip", "ip2region_v4", "ip2region_v6"} {
		definitions = append(definitions, Definition{Name: "geoip.url." + feed, Group: "geoip", Type: URL,
			Env: "IM_GEOIP_URL_" + strings.ToUpper(feed), Default: "", Limits: Limits{MaxLength: 2048}, Applies: "updater_restart"})
	}
	definitions = append(definitions,
		Definition{Name: "queue.abandon_minutes", Group: "queue", Type: Integer, Env: "IM_QUEUE_ABANDON_MINUTES",
			Default: int64(10), Limits: Limits{Min: bound(0), Max: bound(1440)}, Applies: "next_check"},
		Definition{Name: "queue.message_minutes", Group: "queue", Type: Integer, Env: "IM_QUEUE_MESSAGE_MINUTES",
			Default: int64(15), Limits: Limits{Min: bound(0), Max: bound(1440)}, Applies: "next_check"},
		Definition{Name: "queue.bot", Group: "queue", Type: Boolean, Env: "IM_QUEUE_BOT",
			Default: true, Applies: "new_messages", parseEnv: onOff},
	)
	// System-wide automatic replies; organizations and queues can word their own.
	for _, reply := range []string{"welcome", "offline"} {
		for _, locale := range ReplyLocales {
			definitions = append(definitions, Definition{Name: "queue." + reply + "." + locale, Group: "queue", Type: Text,
				Env:     "IM_QUEUE_" + strings.ToUpper(reply) + "_" + strings.ToUpper(strings.ReplaceAll(locale, "-", "_")),
				Default: "", Limits: Limits{MaxLength: 500}, Applies: "new_conversations"})
		}
	}
	definitions = append(definitions,
		Definition{Name: "archive.hot_days", Group: "archive", Type: Integer, Env: "IM_ARCHIVE_HOT_DAYS",
			Default: int64(90), Limits: Limits{Min: bound(7), Max: bound(3650)}, Applies: "next_check"},
		Definition{Name: "archive.retention_months", Group: "archive", Type: Integer, Env: "IM_ARCHIVE_RETENTION_MONTHS",
			Default: int64(24), Limits: Limits{Min: bound(0), Max: bound(600)}, Applies: "next_check"},
		Definition{Name: "archive.client_ip_days", Group: "archive", Type: Integer, Env: "IM_ARCHIVE_CLIENT_IP_DAYS",
			Default: int64(90), Limits: Limits{Min: bound(0), Max: bound(3650)}, Applies: "next_check"},
		Definition{Name: "notify.record_days", Group: "notify", Type: Integer, Env: "IM_NOTIFY_RECORD_DAYS",
			Default: int64(30), Limits: Limits{Min: bound(0), Max: bound(3650)}, Applies: "next_check"},
		Definition{Name: "notify.im_record_days", Group: "notify", Type: Integer, Env: "IM_NOTIFY_IM_RECORD_DAYS",
			Default: int64(7), Limits: Limits{Min: bound(0), Max: bound(3650)}, Applies: "next_check"},
		Definition{Name: "notify.audit_days", Group: "notify", Type: Integer, Env: "IM_NOTIFY_AUDIT_DAYS",
			Default: int64(180), Limits: Limits{Min: bound(0), Max: bound(3650)}, Applies: "next_check"},
		Definition{Name: "notify.inbox_days", Group: "notify", Type: Integer, Env: "IM_NOTIFY_INBOX_DAYS",
			Default: int64(90), Limits: Limits{Min: bound(0), Max: bound(3650)}, Applies: "next_check"},
		Definition{Name: "notify.usage_days", Group: "notify", Type: Integer, Env: "IM_NOTIFY_USAGE_DAYS",
			Default: int64(400), Limits: Limits{Min: bound(0), Max: bound(3650)}, Applies: "next_check"},
		Definition{Name: "notify.address_hourly", Group: "notify", Type: Integer, Env: "IM_NOTIFY_ADDRESS_HOURLY",
			Default: int64(10), Limits: Limits{Min: bound(1), Max: bound(1000)}, Applies: "next_send"})
	return append(definitions, Definition{Name: "metrics.tenant_labels", Group: "metrics", Type: Boolean,
		Env: "IM_METRICS_TENANT_LABELS", Default: false, Applies: "next_scrape", parseEnv: onOff})
}

// Lookup finds a definition by name.
func Lookup(name string) (Definition, bool) {
	for _, definition := range Catalog() {
		if definition.Name == name {
			return definition, true
		}
	}
	return Definition{}, false
}

// ErrInvalid wraps a value the catalog refuses.
var ErrInvalid = errors.New("invalid setting value")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func onOff(value string) (any, error) {
	switch value {
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	return nil, invalid("use on or off")
}

// ParseEnv reads an environment value with the same limits as the console.
func (d Definition) ParseEnv(value string) (any, error) {
	if d.parseEnv != nil {
		return d.parseEnv(value)
	}
	var raw json.RawMessage
	switch d.Type {
	case Integer, Number:
		raw = json.RawMessage(value)
	case List:
		items := []string{}
		for item := range strings.SplitSeq(value, ",") {
			items = append(items, strings.TrimSpace(item))
		}
		raw, _ = json.Marshal(items)
	default:
		raw, _ = json.Marshal(value)
	}
	return d.Parse(raw)
}

// Parse validates a JSON value and returns it normalized: int64, float64,
// bool, []string, or string. Durations are normalized to Go syntax.
func (d Definition) Parse(raw json.RawMessage) (any, error) {
	switch d.Type {
	case Integer:
		var value json.Number
		if err := strict(raw, &value); err != nil || strings.HasPrefix(strings.TrimSpace(string(raw)), `"`) {
			return nil, invalid("expected a whole number")
		}
		parsed, err := strconv.ParseInt(value.String(), 10, 64)
		if err != nil {
			return nil, invalid("expected a whole number")
		}
		return parsed, d.inRange(float64(parsed))
	case Number:
		var value float64
		if err := strict(raw, &value); err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, invalid("expected a number")
		}
		return value, d.inRange(value)
	case Boolean:
		var value bool
		if err := strict(raw, &value); err != nil {
			return nil, invalid("expected true or false")
		}
		return value, nil
	case List:
		var values []string
		if err := strict(raw, &values); err != nil {
			return nil, invalid("expected a list of names")
		}
		result := []string{}
		for _, value := range values {
			value = strings.ToLower(strings.TrimSpace(value))
			if value == "" || slices.Contains(result, value) {
				continue
			}
			if !slices.Contains(d.Limits.Values, value) {
				return nil, invalid("unknown choice %q; use %s", value, strings.Join(d.Limits.Values, ", "))
			}
			result = append(result, value)
		}
		return result, nil
	}
	var value string
	if err := strict(raw, &value); err != nil {
		return nil, invalid("expected text")
	}
	value = strings.TrimSpace(value)
	if !utf8.ValidString(value) || strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return nil, invalid("control characters are not allowed")
	}
	switch d.Type {
	case Duration:
		parsed, err := time.ParseDuration(value)
		if err != nil {
			return nil, invalid("expected a duration such as 24h or 90m")
		}
		if err := d.inRange(parsed.Seconds()); err != nil {
			return nil, invalid("expected a duration from 1h to 744h")
		}
		return parsed.String(), nil
	case Text:
		if d.Limits.MaxLength > 0 && utf8.RuneCountInString(value) > d.Limits.MaxLength {
			return nil, invalid("expected at most %d characters", d.Limits.MaxLength)
		}
		if strings.ContainsFunc(value, directional) {
			return nil, invalid("text-direction characters are not allowed")
		}
		if value != "" && d.Limits.Pattern != "" && !regexp.MustCompile(d.Limits.Pattern).MatchString(value) {
			return nil, invalid("expected 1 to 20 digits")
		}
		return value, nil
	case Secret:
		if length := utf8.RuneCountInString(value); length < d.Limits.MinLength || length > d.Limits.MaxLength {
			return nil, invalid("expected %d to %d characters", d.Limits.MinLength, d.Limits.MaxLength)
		}
		return value, nil
	case URL:
		if value == "" {
			return value, nil
		}
		parsed, err := url.Parse(value)
		if len(value) > d.Limits.MaxLength || err != nil || parsed.Host == "" ||
			parsed.Scheme != "https" && parsed.Scheme != "http" {
			return nil, invalid("expected an http or https URL of at most %d characters", d.Limits.MaxLength)
		}
		return value, nil
	}
	return nil, invalid("unsupported type")
}

func strict(raw json.RawMessage, target any) error {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("trailing data")
	}
	return nil
}

func (d Definition) inRange(value float64) error {
	if d.Limits.Min != nil && value < *d.Limits.Min || d.Limits.Max != nil && value > *d.Limits.Max {
		return invalid("expected a value from %s to %s",
			strconv.FormatFloat(*d.Limits.Min, 'f', -1, 64), strconv.FormatFloat(*d.Limits.Max, 'f', -1, 64))
	}
	return nil
}
