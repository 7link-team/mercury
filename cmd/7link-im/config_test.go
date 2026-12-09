package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/geoip"
	"sevenlink.im/internal/realtime"
	runtimesettings "sevenlink.im/internal/settings"
	"sevenlink.im/internal/support"
)

func TestGeoIPConfig(t *testing.T) {
	t.Setenv("IM_GEOIP_SOURCES", "")
	config, interval, err := geoIPConfig()
	if err != nil || len(config.Sources) != 0 || interval != 24*time.Hour {
		t.Fatalf("defaults: %+v %v %v", config, interval, err)
	}
	t.Setenv("IM_GEOIP_SOURCES", " IP2Region, dbip,dbip ,geolite2")
	t.Setenv("IM_GEOIP_MAXMIND_ACCOUNT_ID", "42")
	t.Setenv("IM_GEOIP_URL_IP2REGION_V4", "https://mirror.example/v4.xdb")
	t.Setenv("IM_GEOIP_UPDATE_INTERVAL", "6h")
	config, interval, err = geoIPConfig()
	if err != nil || interval != 6*time.Hour || config.MaxMindAccountID != "42" || config.URLs["ip2region-v4"] != "https://mirror.example/v4.xdb" {
		t.Fatalf("configured: %+v %v %v", config, interval, err)
	}
	if want := []geoip.Kind{geoip.IP2Region, geoip.DBIP, geoip.GeoLite2}; len(config.Sources) != 3 || config.Sources[0] != want[0] || config.Sources[2] != want[2] {
		t.Fatalf("sources: %v", config.Sources)
	}
	for name, value := range map[string]string{
		"IM_GEOIP_SOURCES":         "maxmind",
		"IM_GEOIP_URL_DBIP":        "ftp://mirror.example/x",
		"IM_GEOIP_UPDATE_INTERVAL": "10m",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if _, _, err := geoIPConfig(); err == nil {
				t.Fatalf("%s=%s must be rejected", name, value)
			}
		})
	}
}

func TestStartGeoIPWithoutConfiguration(t *testing.T) {
	t.Setenv("IM_GEOIP_DB", "")
	t.Setenv("IM_GEOIP_DIR", "")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager, err := startGeoIP(context.Background(), logger, geoip.Config{}, time.Hour)
	if err != nil || manager != nil {
		t.Fatalf("nothing configured: %v %v", manager, err)
	}
	if err := manager.Apply(geoip.Config{}, time.Hour); err != nil {
		t.Fatal("a nil manager ignores settings")
	}
	t.Setenv("IM_GEOIP_DB", "missing.mmdb")
	if _, err := startGeoIP(context.Background(), logger, geoip.Config{}, time.Hour); err == nil {
		t.Fatal("a missing static file must fail")
	}
	t.Setenv("IM_GEOIP_DB", "")
	t.Setenv("IM_GEOIP_DIR", t.TempDir())
	manager, err = startGeoIP(context.Background(), logger, geoip.Config{}, time.Hour)
	if err != nil || manager == nil || manager.locator() == nil {
		t.Fatalf("stored copies without downloads: %v %v", manager, err)
	}
	if feeds := manager.Status(); len(feeds) != 5 || feeds[0].Loaded {
		t.Fatalf("status without downloads: %+v", feeds)
	}
	if manager.cancel != nil {
		t.Fatal("no updater runs without sources")
	}
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	config := geoip.Config{Sources: []geoip.Kind{geoip.IP2Region}, URLs: map[string]string{"ip2region-v4": server.URL + "/v4.xdb"}}
	if err := manager.Apply(config, 2*time.Hour); err != nil || manager.cancel == nil {
		t.Fatalf("enabling downloads starts the updater: %v", err)
	}
	first := manager.done
	if err := manager.Apply(config, 2*time.Hour); err != nil || manager.done != first {
		t.Fatal("the same settings keep the running updater")
	}
	if err := manager.Apply(config, 3*time.Hour); err != nil || manager.done == first {
		t.Fatal("changed settings restart the updater")
	}
	if feeds := manager.Status(); len(feeds) != 2 || feeds[0].Kind != "ip2region" {
		t.Fatalf("status with downloads: %+v", feeds)
	}
	if err := manager.Apply(geoip.Config{}, 3*time.Hour); err != nil || manager.cancel != nil {
		t.Fatalf("turning downloads off stops the updater: %v", err)
	}
	manager.Stop()
}

func TestConsoleEnvironment(t *testing.T) {
	t.Setenv("IM_OPERATOR_TENANT", "")
	if slug, err := operatorTenant(); err != nil || slug != "" {
		t.Fatalf("unset operator: %q %v", slug, err)
	}
	t.Setenv("IM_OPERATOR_TENANT", "platform")
	if slug, err := operatorTenant(); err != nil || slug != "platform" {
		t.Fatalf("operator: %q %v", slug, err)
	}
	t.Setenv("IM_OPERATOR_TENANT", "Not A Slug")
	if _, err := operatorTenant(); err == nil {
		t.Fatal("an invalid slug must fail")
	}
	for value, want := range map[string]bool{"": false, "off": false, "on": true} {
		t.Setenv("IM_METRICS_TENANT_LABELS", value)
		if got, err := tenantLabelsEnv(); err != nil || got != want {
			t.Fatalf("labels %q = %v %v", value, got, err)
		}
	}
	t.Setenv("IM_METRICS_TENANT_LABELS", "yes")
	if _, err := tenantLabelsEnv(); err == nil {
		t.Fatal("an invalid switch must fail")
	}
}

func TestRuntimeSettingsOverlay(t *testing.T) {
	base := baseline{
		limits:    realtime.Limits{MaxUserConnections: 20, CommandRate: 10, CommandBurst: 40, HandshakesPerMinute: 60},
		visitorIP: true,
		geo: geoip.Config{Sources: []geoip.Kind{geoip.DBIP}, MaxMindAccountID: "1", IP2LocationToken: "env",
			URLs: map[string]string{"dbip": "https://env.example/dbip", "ip2region-v4": "https://env.example/v4"}},
		geoInterval: 24 * time.Hour,
	}
	config, interval := geoSettings(base, runtimesettings.Values{})
	if interval != 24*time.Hour || len(config.Sources) != 1 || config.URLs["dbip"] != "https://env.example/dbip" || config.IP2LocationToken != "env" {
		t.Fatalf("environment only: %+v %v", config, interval)
	}
	config, interval = geoSettings(base, runtimesettings.Values{
		"geoip.sources": []string{"ip2region", "geolite2"}, "geoip.update_interval": "6h0m0s",
		"geoip.ip2location_token": "console", "geoip.url.dbip": "", "geoip.url.ip2region_v6": "https://console.example/v6",
	})
	if interval != 6*time.Hour || len(config.Sources) != 2 || config.Sources[0] != geoip.IP2Region || config.IP2LocationToken != "console" ||
		config.MaxMindAccountID != "1" || config.URLs["dbip"] != "" || config.URLs["ip2region-v6"] != "https://console.example/v6" ||
		config.URLs["ip2region-v4"] != "https://env.example/v4" {
		t.Fatalf("console values: %+v %v", config, interval)
	}
	if base.geo.URLs["dbip"] == "" {
		t.Fatal("the baseline must not change")
	}
	chat := support.New(nil)
	var labels atomic.Bool
	targets := runtimeTargets{chat: chat, tenantLabels: &labels, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	targets.apply(base, runtimesettings.Values{"metrics.tenant_labels": true})
	if !labels.Load() {
		t.Fatal("tenant labels follow the console")
	}
	targets.apply(base, runtimesettings.Values{})
	if labels.Load() {
		t.Fatal("removing the console value restores the environment")
	}
}

func TestRealtimeOptions(t *testing.T) {
	options, err := realtimeOptions()
	if err != nil || options.MaxUserConnections != 0 || options.CommandRate != 0 {
		t.Fatalf("defaults: %+v %v", options, err)
	}
	t.Setenv("IM_REALTIME_MAX_USER_CONNECTIONS", "5")
	t.Setenv("IM_REALTIME_COMMAND_RATE", "2.5")
	if options, err = realtimeOptions(); err != nil || options.MaxUserConnections != 5 || options.CommandRate != 2.5 {
		t.Fatalf("configured: %+v %v", options, err)
	}
	for name, value := range map[string]string{
		"IM_REALTIME_MAX_USER_CONNECTIONS":  "0",
		"IM_REALTIME_COMMAND_BURST":         "many",
		"IM_REALTIME_HANDSHAKES_PER_MINUTE": "1000000",
		"IM_REALTIME_COMMAND_RATE":          "0",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if _, err := realtimeOptions(); err == nil {
				t.Fatalf("%s=%s must be rejected", name, value)
			}
		})
	}
}
