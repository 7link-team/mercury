package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// geoManager owns the GeoIP resolver and restarts the updater when the
// download settings change. The resolver keeps its databases across restarts.
type geoManager struct {
	resolver *geoip.Resolver
	dir      string
	logger   *slog.Logger
	parent   context.Context

	mu          sync.Mutex
	fingerprint string
	updater     *geoip.Updater
	cancel      context.CancelFunc
	done        chan struct{}
}

// startGeoIP loads static databases from IM_GEOIP_DB and, when IM_GEOIP_DIR is
// set, the downloaded databases, keeping them current when downloads are on.
// It returns nil when neither is configured.
func startGeoIP(ctx context.Context, logger *slog.Logger, config geoip.Config, interval time.Duration) (*geoManager, error) {
	manager := &geoManager{resolver: &geoip.Resolver{}, dir: os.Getenv("IM_GEOIP_DIR"), logger: logger, parent: ctx}
	static := os.Getenv("IM_GEOIP_DB")
	for _, path := range strings.Split(static, ",") {
		if path = strings.TrimSpace(path); path == "" {
			continue
		}
		kind, db, err := geoip.OpenFile(path)
		if err != nil {
			manager.Stop()
			return nil, fmt.Errorf("open GeoIP database %s: %w", path, err)
		}
		if err := manager.resolver.Install("file:"+filepath.Base(path), kind, db); err != nil {
			manager.Stop()
			return nil, err
		}
	}
	if manager.dir == "" {
		if static == "" {
			return nil, nil
		}
		return manager, nil
	}
	if err := manager.Apply(config, interval); err != nil {
		manager.Stop()
		return nil, err
	}
	return manager, nil
}

// Apply starts the updater for the configuration, replacing a running one when
// the configuration changed. Without sources only stored copies are loaded.
func (g *geoManager) Apply(config geoip.Config, interval time.Duration) error {
	if g == nil || g.dir == "" {
		return nil
	}
	fingerprint, _ := json.Marshal(struct {
		Config   geoip.Config
		Interval time.Duration
	}{config, interval})
	g.mu.Lock()
	defer g.mu.Unlock()
	if string(fingerprint) == g.fingerprint {
		return nil
	}
	feeds, skipped, err := geoip.Feeds(config)
	if err != nil {
		return err
	}
	for _, kind := range skipped {
		g.logger.Warn("GeoIP source skipped for missing credentials", "source", kind)
	}
	download := len(config.Sources) > 0
	if !download {
		// Keep using what earlier downloads stored, without contacting providers.
		feeds, _, _ = geoip.Feeds(geoip.Config{Sources: []geoip.Kind{geoip.GeoLite2, geoip.IP2Location, geoip.DBIP, geoip.IP2Region},
			MaxMindAccountID: "-", MaxMindLicenseKey: "-", IP2LocationToken: "-"})
	}
	updater := &geoip.Updater{Dir: g.dir, Feeds: feeds, Resolver: g.resolver, Interval: interval, Logger: g.logger}
	if err := updater.Load(); err != nil {
		return fmt.Errorf("load GeoIP databases: %w", err)
	}
	g.stopUpdater()
	g.fingerprint, g.updater = string(fingerprint), updater
	if !download {
		g.logger.Info("GeoIP downloads are off; set IM_GEOIP_SOURCES or geoip.sources to keep databases current")
		return nil
	}
	ctx, cancel := context.WithCancel(g.parent)
	done := make(chan struct{})
	go func() { defer close(done); updater.Run(ctx) }()
	g.cancel, g.done = cancel, done
	g.logger.Info("GeoIP updater started", "sources", config.Sources, "interval", interval.String())
	return nil
}

func (g *geoManager) stopUpdater() {
	if g.cancel != nil {
		g.cancel()
		<-g.done
		g.cancel, g.done = nil, nil
	}
}

// Status reports each feed for the console.
func (g *geoManager) Status() []support.GeoFeed {
	g.mu.Lock()
	updater := g.updater
	g.mu.Unlock()
	feeds := []support.GeoFeed{}
	if updater == nil {
		return feeds
	}
	for _, status := range updater.Status() {
		feed := support.GeoFeed{Feed: status.Feed, Kind: string(status.Kind), Loaded: status.Loaded}
		if !status.UpdatedAt.IsZero() {
			feed.UpdatedAt = &status.UpdatedAt
		}
		if !status.CheckedAt.IsZero() {
			feed.CheckedAt = &status.CheckedAt
		}
		feeds = append(feeds, feed)
	}
	return feeds
}

// Stop ends the updater and closes the databases.
func (g *geoManager) Stop() {
	g.mu.Lock()
	g.stopUpdater()
	g.mu.Unlock()
	_ = g.resolver.Close()
}

func (g *geoManager) locator() support.GeoLocator { return geoLocator{g.resolver} }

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
