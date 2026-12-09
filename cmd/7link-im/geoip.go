package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sevenlink.im/internal/geoip"
	"sevenlink.im/internal/support"
)

type geoLocator struct{ resolver *geoip.Resolver }

func (g geoLocator) Locate(ip netip.Addr) (support.Location, bool) {
	location, found := g.resolver.Locate(ip)
	return support.Location{CountryCode: location.CountryCode, Region: location.Region, City: location.City,
		Sources: location.Sources, Checked: location.Checked}, found
}

// startGeoIP loads static databases from IM_GEOIP_DB and, when IM_GEOIP_DIR is
// set, keeps downloaded databases current in the background. It returns a nil
// locator when neither is configured.
func startGeoIP(ctx context.Context, logger *slog.Logger) (support.GeoLocator, func(), error) {
	resolver := &geoip.Resolver{}
	stop := func() { _ = resolver.Close() }
	static := os.Getenv("IM_GEOIP_DB")
	for _, path := range strings.Split(static, ",") {
		if path = strings.TrimSpace(path); path == "" {
			continue
		}
		kind, db, err := geoip.OpenFile(path)
		if err != nil {
			stop()
			return nil, nil, fmt.Errorf("open GeoIP database %s: %w", path, err)
		}
		if err := resolver.Install("file:"+filepath.Base(path), kind, db); err != nil {
			stop()
			return nil, nil, err
		}
	}
	dir := os.Getenv("IM_GEOIP_DIR")
	if dir == "" {
		if static == "" {
			return nil, func() {}, nil
		}
		return geoLocator{resolver}, stop, nil
	}
	config, interval, err := geoIPConfig()
	if err != nil {
		stop()
		return nil, nil, err
	}
	feeds, skipped, err := geoip.Feeds(config)
	if err != nil {
		stop()
		return nil, nil, err
	}
	for _, kind := range skipped {
		logger.Warn("GeoIP source skipped for missing credentials", "source", kind)
	}
	if len(config.Sources) == 0 {
		// Keep using what earlier downloads stored, without contacting providers.
		feeds, _, _ = geoip.Feeds(geoip.Config{Sources: []geoip.Kind{geoip.GeoLite2, geoip.IP2Location, geoip.DBIP, geoip.IP2Region},
			MaxMindAccountID: "-", MaxMindLicenseKey: "-", IP2LocationToken: "-"})
		updater := &geoip.Updater{Dir: dir, Feeds: feeds, Resolver: resolver, Logger: logger}
		if err := updater.Load(); err != nil {
			stop()
			return nil, nil, fmt.Errorf("load GeoIP databases: %w", err)
		}
		logger.Info("GeoIP downloads are off; set IM_GEOIP_SOURCES to keep databases current")
		return geoLocator{resolver}, stop, nil
	}
	updater := &geoip.Updater{Dir: dir, Feeds: feeds, Resolver: resolver, Interval: interval, Logger: logger}
	if err := updater.Load(); err != nil {
		stop()
		return nil, nil, fmt.Errorf("load GeoIP databases: %w", err)
	}
	updateCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); updater.Run(updateCtx) }()
	return geoLocator{resolver}, func() { cancel(); <-done; stop() }, nil
}

// geoIPConfig reads the download settings. Downloads are opt-in: without
// IM_GEOIP_SOURCES only copies already stored in IM_GEOIP_DIR are loaded.
func geoIPConfig() (geoip.Config, time.Duration, error) {
	config := geoip.Config{
		MaxMindAccountID:  os.Getenv("IM_GEOIP_MAXMIND_ACCOUNT_ID"),
		MaxMindLicenseKey: os.Getenv("IM_GEOIP_MAXMIND_LICENSE_KEY"),
		IP2LocationToken:  os.Getenv("IM_GEOIP_IP2LOCATION_TOKEN"),
		URLs:              map[string]string{},
	}
	sources := os.Getenv("IM_GEOIP_SOURCES")
	seen := map[geoip.Kind]bool{}
	for _, source := range strings.Split(sources, ",") {
		if strings.TrimSpace(source) == "" && sources == "" {
			break
		}
		kind := geoip.Kind(strings.ToLower(strings.TrimSpace(source)))
		switch kind {
		case geoip.GeoLite2, geoip.IP2Location, geoip.DBIP, geoip.IP2Region:
		default:
			return config, 0, fmt.Errorf("IM_GEOIP_SOURCES has unknown source %q; use geolite2, ip2location, dbip, or ip2region", source)
		}
		if !seen[kind] {
			seen[kind] = true
			config.Sources = append(config.Sources, kind)
		}
	}
	for _, name := range []string{"geolite2", "ip2location", "dbip", "ip2region_v4", "ip2region_v6"} {
		if value := os.Getenv("IM_GEOIP_URL_" + strings.ToUpper(name)); value != "" {
			if !strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "http://") {
				return config, 0, fmt.Errorf("IM_GEOIP_URL_%s must be an http or https URL", strings.ToUpper(name))
			}
			config.URLs[strings.ReplaceAll(name, "_", "-")] = value
		}
	}
	interval := 24 * time.Hour
	if value := os.Getenv("IM_GEOIP_UPDATE_INTERVAL"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed < time.Hour || parsed > 31*24*time.Hour {
			return config, 0, fmt.Errorf("IM_GEOIP_UPDATE_INTERVAL must be a duration from 1h to 744h")
		}
		interval = parsed
	}
	return config, interval, nil
}
