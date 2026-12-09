package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"sevenlink.im/internal/geoip"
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
	locator, stop, err := startGeoIP(context.Background(), logger)
	if err != nil || locator != nil {
		t.Fatalf("nothing configured: %v %v", locator, err)
	}
	stop()
	t.Setenv("IM_GEOIP_DB", "missing.mmdb")
	if _, _, err := startGeoIP(context.Background(), logger); err == nil {
		t.Fatal("a missing static file must fail")
	}
	t.Setenv("IM_GEOIP_DB", "")
	t.Setenv("IM_GEOIP_DIR", t.TempDir())
	t.Setenv("IM_GEOIP_SOURCES", "")
	locator, stop, err = startGeoIP(context.Background(), logger)
	if err != nil || locator == nil {
		t.Fatalf("stored copies without downloads: %v %v", locator, err)
	}
	stop()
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
