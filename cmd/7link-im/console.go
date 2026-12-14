package main

import (
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"sevenlink.im/internal/geoip"
	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/realtime"
	runtimesettings "sevenlink.im/internal/settings"
	"sevenlink.im/internal/support"
)

var operatorSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// operatorTenant reads IM_OPERATOR_TENANT, the tenant whose administrators
// operate the platform. Empty turns the operator role off.
func operatorTenant() (string, error) {
	slug := os.Getenv("IM_OPERATOR_TENANT")
	if slug != "" && !operatorSlug.MatchString(slug) {
		return "", fmt.Errorf("IM_OPERATOR_TENANT must be a tenant slug")
	}
	return slug, nil
}

// tenantLabelsEnv reads IM_METRICS_TENANT_LABELS.
func tenantLabelsEnv() (bool, error) {
	switch os.Getenv("IM_METRICS_TENANT_LABELS") {
	case "", "off":
		return false, nil
	case "on":
		return true, nil
	}
	return false, fmt.Errorf("IM_METRICS_TENANT_LABELS must be on or off")
}

// baseline is the configuration from the environment. Console values replace
// parts of it while the server runs; removing a console value restores it.
type baseline struct {
	limits       realtime.Limits
	visitorIP    bool
	geo          geoip.Config
	geoInterval  time.Duration
	tenantLabels bool
	queue        support.QueueDefaults
	archive      support.ArchivePolicy
	notify       notify.Retention
	notifyLimits notify.Limits
}

// runtimeTargets are the components that take runtime settings.
type runtimeTargets struct {
	broker       *realtime.Broker
	chat         *support.Service
	geo          *geoManager
	tenantLabels *atomic.Bool
	logger       *slog.Logger
}

func (t runtimeTargets) apply(base baseline, values runtimesettings.Values) {
	if t.broker != nil {
		t.broker.SetLimits(realtime.Limits{
			MaxUserConnections:  values.Int("realtime.max_user_connections", base.limits.MaxUserConnections),
			CommandRate:         values.Float("realtime.command_rate", base.limits.CommandRate),
			CommandBurst:        values.Int("realtime.command_burst", base.limits.CommandBurst),
			HandshakesPerMinute: values.Int("realtime.handshakes_per_minute", base.limits.HandshakesPerMinute),
		})
	}
	t.chat.ConfigureVisitorIP(values.Bool("visitor.ip_capture", base.visitorIP))
	t.chat.ConfigureQueueDefaults(support.QueueDefaults{
		AbandonMinutes: values.Int("queue.abandon_minutes", base.queue.AbandonMinutes),
		MessageMinutes: values.Int("queue.message_minutes", base.queue.MessageMinutes),
		Bot:            values.Bool("queue.bot", base.queue.Bot),
		Replies:        replySettings(base.queue.Replies, values),
	})
	t.chat.ConfigureArchivePolicy(support.ArchivePolicy{
		HotDays:         values.Int("archive.hot_days", base.archive.HotDays),
		RetentionMonths: values.Int("archive.retention_months", base.archive.RetentionMonths),
		ClientIPDays:    values.Int("archive.client_ip_days", base.archive.ClientIPDays),
	})
	t.chat.ConfigureNotifyRetention(notify.Retention{
		RecordDays:   values.Int("notify.record_days", base.notify.RecordDays),
		IMRecordDays: values.Int("notify.im_record_days", base.notify.IMRecordDays),
		AuditDays:    values.Int("notify.audit_days", base.notify.AuditDays),
		InboxDays:    values.Int("notify.inbox_days", base.notify.InboxDays),
		UsageDays:    values.Int("notify.usage_days", base.notify.UsageDays),
	})
	t.chat.ConfigureNotifyLimits(notify.Limits{AddressHourly: values.Int("notify.address_hourly", base.notifyLimits.AddressHourly)})
	if t.tenantLabels != nil {
		t.tenantLabels.Store(values.Bool("metrics.tenant_labels", base.tenantLabels))
	}
	if t.geo != nil {
		config, interval := geoSettings(base, values)
		if err := t.geo.Apply(config, interval); err != nil {
			t.logger.Error("apply GeoIP settings", "error", err)
		}
	}
}

// geoSettings overlays console values on the environment's GeoIP settings.
func geoSettings(base baseline, values runtimesettings.Values) (geoip.Config, time.Duration) {
	config := geoip.Config{
		Sources:           base.geo.Sources,
		MaxMindAccountID:  values.String("geoip.maxmind_account_id", base.geo.MaxMindAccountID),
		MaxMindLicenseKey: values.String("geoip.maxmind_license_key", base.geo.MaxMindLicenseKey),
		IP2LocationToken:  values.String("geoip.ip2location_token", base.geo.IP2LocationToken),
		URLs:              map[string]string{},
	}
	if values.Has("geoip.sources") {
		config.Sources = nil
		for _, source := range values.Strings("geoip.sources", nil) {
			config.Sources = append(config.Sources, geoip.Kind(source))
		}
	}
	for feed, url := range base.geo.URLs {
		config.URLs[feed] = url
	}
	for _, name := range []string{"geolite2", "ip2location", "dbip", "ip2region_v4", "ip2region_v6"} {
		setting := "geoip.url." + name
		if values.Has(setting) {
			feed := strings.ReplaceAll(name, "_", "-")
			if url := values.String(setting, ""); url != "" {
				config.URLs[feed] = url
			} else {
				delete(config.URLs, feed)
			}
		}
	}
	interval := base.geoInterval
	if value := values.String("geoip.update_interval", ""); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil {
			interval = parsed
		}
	}
	return config, interval
}

// replySettings overlays console reply texts on the environment's.
func replySettings(base support.Replies, values runtimesettings.Values) support.Replies {
	replies := base
	for _, locale := range runtimesettings.ReplyLocales {
		replies.Welcome.Set(locale, values.String("queue.welcome."+locale, base.Welcome.Get(locale)))
		replies.Offline.Set(locale, values.String("queue.offline."+locale, base.Offline.Get(locale)))
	}
	return replies
}

// queueDefaultsEnv reads IM_QUEUE_ABANDON_MINUTES, IM_QUEUE_MESSAGE_MINUTES
// and IM_QUEUE_BOT, and the IM_QUEUE_WELCOME_* and IM_QUEUE_OFFLINE_* texts, with the same limits as the console.
func queueDefaultsEnv() (support.QueueDefaults, error) {
	defaults := support.QueueDefaults{AbandonMinutes: 10, MessageMinutes: 15, Bot: true}
	for _, name := range []string{"queue.abandon_minutes", "queue.message_minutes", "queue.bot"} {
		definition, _ := runtimesettings.Lookup(name)
		raw := os.Getenv(definition.Env)
		if raw == "" {
			continue
		}
		value, err := definition.ParseEnv(raw)
		if err != nil {
			return defaults, fmt.Errorf("%s: %w", definition.Env, err)
		}
		switch name {
		case "queue.abandon_minutes":
			defaults.AbandonMinutes = int(value.(int64))
		case "queue.message_minutes":
			defaults.MessageMinutes = int(value.(int64))
		case "queue.bot":
			defaults.Bot = value.(bool)
		}
	}
	for _, locale := range runtimesettings.ReplyLocales {
		for _, reply := range []*support.ReplyText{&defaults.Replies.Welcome, &defaults.Replies.Offline} {
			name := "queue.welcome." + locale
			if reply == &defaults.Replies.Offline {
				name = "queue.offline." + locale
			}
			definition, _ := runtimesettings.Lookup(name)
			raw := os.Getenv(definition.Env)
			if raw == "" {
				continue
			}
			value, err := definition.ParseEnv(raw)
			if err != nil {
				return defaults, fmt.Errorf("%s: %w", definition.Env, err)
			}
			reply.Set(locale, value.(string))
		}
	}
	return defaults, nil
}

// archivePolicyEnv reads IM_ARCHIVE_HOT_DAYS, IM_ARCHIVE_RETENTION_MONTHS and IM_ARCHIVE_CLIENT_IP_DAYS
// with the same limits as the console.
func archivePolicyEnv() (support.ArchivePolicy, error) {
	policy := support.DefaultArchivePolicy
	for _, name := range []string{"archive.hot_days", "archive.retention_months", "archive.client_ip_days"} {
		definition, _ := runtimesettings.Lookup(name)
		raw := os.Getenv(definition.Env)
		if raw == "" {
			continue
		}
		value, err := definition.ParseEnv(raw)
		if err != nil {
			return policy, fmt.Errorf("%s: %w", definition.Env, err)
		}
		switch name {
		case "archive.hot_days":
			policy.HotDays = int(value.(int64))
		case "archive.retention_months":
			policy.RetentionMonths = int(value.(int64))
		default:
			policy.ClientIPDays = int(value.(int64))
		}
	}
	return policy, nil
}

// notifyRetentionEnv reads the IM_NOTIFY_* settings with the same limits as
// the console.
func notifyRetentionEnv() (notify.Retention, notify.Limits, error) {
	retention, limits := notify.DefaultRetention, notify.DefaultLimits
	for name, into := range map[string]*int{"notify.record_days": &retention.RecordDays,
		"notify.im_record_days": &retention.IMRecordDays, "notify.audit_days": &retention.AuditDays,
		"notify.inbox_days": &retention.InboxDays, "notify.usage_days": &retention.UsageDays,
		"notify.address_hourly": &limits.AddressHourly} {
		definition, _ := runtimesettings.Lookup(name)
		raw := os.Getenv(definition.Env)
		if raw == "" {
			continue
		}
		value, err := definition.ParseEnv(raw)
		if err != nil {
			return retention, limits, fmt.Errorf("%s: %w", definition.Env, err)
		}
		*into = int(value.(int64))
	}
	return retention, limits, nil
}
