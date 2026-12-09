package geoip

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"time"
)

// Config selects the feeds to download. Credentials are optional; a feed
// whose credentials are missing is skipped.
type Config struct {
	// Sources lists feed families: geolite2, ip2location, dbip, ip2region.
	Sources []Kind
	// MaxMind account ID and license key for GeoLite2.
	MaxMindAccountID  string
	MaxMindLicenseKey string
	// IP2LocationToken is the download token of an ip2location.com account.
	IP2LocationToken string
	// URLs replace the default download address of a feed by name, for
	// example to use an internal mirror where the provider is unreachable.
	URLs map[string]string
}

var probeV4, probeV6 = netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("2001:4860:4860::8888")

// Feeds returns the configured feeds and the families skipped for missing credentials.
func Feeds(config Config) (feeds []Feed, skipped []Kind, err error) {
	for _, kind := range config.Sources {
		switch kind {
		case GeoLite2:
			if config.MaxMindAccountID == "" || config.MaxMindLicenseKey == "" {
				skipped = append(skipped, kind)
				continue
			}
			feeds = append(feeds, geoLite2Feed(config))
		case DBIP:
			feeds = append(feeds, dbipFeed(config))
		case IP2Location:
			if config.IP2LocationToken == "" {
				skipped = append(skipped, kind)
				continue
			}
			feeds = append(feeds, ip2locationFeed(config))
		case IP2Region:
			feeds = append(feeds, ip2regionFeeds(config)...)
		default:
			return nil, nil, fmt.Errorf("unknown GeoIP source %q", kind)
		}
	}
	return feeds, skipped, nil
}

// get builds a download request. A configured mirror URL replaces the default
// and keeps the archive type the mirror is expected to serve.
func get(ctx context.Context, config Config, name, address string, archive Archive, member func(string) bool) ([]Source, error) {
	if mirror := config.URLs[name]; mirror != "" {
		address = mirror
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "mercury-geoip-updater")
	return []Source{{Request: request, Archive: archive, Member: member}}, nil
}

func suffix(want string) func(string) bool {
	return func(name string) bool { return strings.EqualFold(path.Ext(name), want) }
}

func geoLite2Feed(config Config) Feed {
	return Feed{Name: "geolite2", Kind: GeoLite2, Ext: ".mmdb", Open: OpenMMDB, Probe: probeV4, HeadFirst: true,
		Sources: func(ctx context.Context, _ time.Time) ([]Source, error) {
			sources, err := get(ctx, config, "geolite2",
				"https://download.maxmind.com/geoip/databases/GeoLite2-City/download?suffix=tar.gz", TarGzip, suffix(".mmdb"))
			if err == nil {
				sources[0].Request.SetBasicAuth(config.MaxMindAccountID, config.MaxMindLicenseKey)
			}
			return sources, err
		}}
}

// dbipFeed downloads the monthly DB-IP City Lite file. Early in a month the
// new file may not be published yet, so the previous month is tried next,
// then a public mirror for networks that cannot reach db-ip.com.
func dbipFeed(config Config) Feed {
	return Feed{Name: "dbip", Kind: DBIP, Ext: ".mmdb", Open: OpenMMDB, Probe: probeV4,
		Sources: func(ctx context.Context, now time.Time) ([]Source, error) {
			if config.URLs["dbip"] != "" {
				return get(ctx, config, "dbip", "", Gzip, nil)
			}
			var sources []Source
			for _, month := range []time.Time{now.UTC(), now.UTC().AddDate(0, 0, -now.UTC().Day())} {
				source, err := get(ctx, config, "", "https://download.db-ip.com/free/dbip-city-lite-"+month.Format("2006-01")+".mmdb.gz", Gzip, nil)
				if err != nil {
					return nil, err
				}
				sources = append(sources, source...)
			}
			// The dbip-city-lite package republishes the same file monthly.
			mirror, err := get(ctx, config, "", "https://cdn.jsdelivr.net/npm/dbip-city-lite/dbip-city-lite.mmdb.gz", Gzip, nil)
			return append(sources, mirror...), err
		}}
}

// ip2locationFeed downloads DB11 LITE in its IPv6 edition, which also covers
// IPv4. Releases come out on the 1st and 15th, so a check only downloads when
// a release has appeared since the stored copy; the download quota is small.
func ip2locationFeed(config Config) Feed {
	return Feed{Name: "ip2location", Kind: IP2Location, Ext: ".bin", Open: OpenBIN, Probe: probeV4, Due: afterRelease,
		Sources: func(ctx context.Context, _ time.Time) ([]Source, error) {
			return get(ctx, config, "ip2location",
				"https://www.ip2location.com/download?token="+url.QueryEscape(config.IP2LocationToken)+"&file=DB11LITEBINIPV6", Zip, suffix(".bin"))
		}}
}

// afterRelease reports whether an IP2Location release (the 1st and 15th, from
// 00:15 UTC; one more hour is allowed for publishing) followed the last update.
func afterRelease(updated, now time.Time) bool {
	if updated.IsZero() {
		return true
	}
	now = now.UTC()
	for _, day := range []int{15, 1} {
		release := time.Date(now.Year(), now.Month(), day, 1, 15, 0, 0, time.UTC)
		if !release.After(now) {
			return updated.Before(release)
		}
	}
	previous := time.Date(now.Year(), now.Month(), 1, 1, 15, 0, 0, time.UTC).AddDate(0, -1, 14)
	return updated.Before(previous)
}

// ip2regionFeeds downloads the IPv4 and IPv6 xdb files from the project's
// repository; GitHub answers conditional requests, so unchanged files are not
// downloaded again.
func ip2regionFeeds(config Config) []Feed {
	feed := func(name, file string, probe netip.Addr) Feed {
		return Feed{Name: name, Kind: IP2Region, Ext: ".xdb", Open: OpenXDB, Probe: probe,
			Sources: func(ctx context.Context, _ time.Time) ([]Source, error) {
				return get(ctx, config, name, "https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/"+file, Raw, nil)
			}}
	}
	return []Feed{feed("ip2region-v4", "ip2region_v4.xdb", probeV4), feed("ip2region-v6", "ip2region_v6.xdb", probeV6)}
}
