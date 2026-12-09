package geoip

import (
	"io"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Set IM_TEST_GEOIP_FILES to comma-separated database files (.mmdb, .bin,
// .xdb) to check real lookups. Each must place 8.8.8.8 or its IPv6
// counterpart in the US and leave private addresses unlocated.
func TestOpenFiles(t *testing.T) {
	files := os.Getenv("IM_TEST_GEOIP_FILES")
	if files == "" {
		t.Skip("IM_TEST_GEOIP_FILES is unset")
	}
	for _, path := range strings.Split(files, ",") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			kind, db, err := OpenFile(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			v4, found4 := db.Lookup(netip.MustParseAddr("8.8.8.8"))
			v6, found6 := db.Lookup(netip.MustParseAddr("2001:4860:4860::8888"))
			// Providers disagree on where Google's IPv6 resolver is, so IPv6 needs only a country.
			if !(found4 && v4.CountryCode == "US") && !(found6 && validCountry(v6.CountryCode)) {
				t.Fatalf("%s: 8.8.8.8 %+v, 2001:4860:4860::8888 %+v", kind, v4, v6)
			}
			for _, field := range []string{v4.Region, v4.City, v6.Region, v6.City} {
				if strings.Contains(field, " ") && strings.HasSuffix(field, ".") {
					t.Fatalf("%s returned a library message as a value: %q", kind, field)
				}
			}
			if _, found := db.Lookup(netip.MustParseAddr("10.0.0.1")); found {
				t.Fatalf("%s located a private address", kind)
			}
			t.Logf("%s: %+v %+v", kind, v4, v6)
		})
	}
	if _, _, err := OpenFile("x.csv"); err == nil {
		t.Fatal("unknown extensions must fail")
	}
}

func TestParseRegion(t *testing.T) {
	cases := map[string]Answer{
		"中国|广东省|深圳市|中国电信|CN":                                {"CN", "广东省", "深圳市", 0},
		"中国|香港特别行政区|0|香港宽频|CN":                              {"HK", "", "0", 0},
		"中国|台湾省|台北市|中华电信|CN":                                {"TW", "", "台北市", 0},
		"中国|澳门特别行政区|澳门特别行政区|澳门电讯|CN":                        {"MO", "", "", 0},
		"Malaysia|Selangor|Bandar Kinrara|TM TECHNOLOGY|MY": {"MY", "Selangor", "Bandar Kinrara", 0},
		"中国|0|浙江省|杭州市|电信":                                   {"CN", "浙江省", "杭州市", 0},
	}
	for text, want := range cases {
		got, err := parseRegion(text)
		if err != nil || got != want {
			t.Errorf("%s: got %+v %v, want %+v", text, got, err, want)
		}
	}
	for _, text := range []string{"Reserved|Reserved|Reserved|0|0", "美国|0|0|0|0", "a|b"} {
		if _, err := parseRegion(text); err == nil {
			t.Errorf("%s must be rejected", text)
		}
	}
	if got := clean(Answer{"hk", "-", "0", 0}); got != (Answer{"HK", "", "", 0}) {
		t.Errorf("clean: %+v", got)
	}
	if got := clean(Answer{"Invalid IP address.", "x", "y", 0}); got.CountryCode != "" {
		t.Errorf("clean must drop invalid codes: %+v", got)
	}
	long := clean(Answer{"MY", strings.Repeat("é", 100), "", 0})
	if len(long.Region) > 128 || strings.ContainsRune(long.Region, '�') {
		t.Errorf("clean must bound names on a character boundary: %d bytes", len(long.Region))
	}
}

// Set IM_TEST_GEOIP_DOWNLOAD=1 to download the feeds that need no account
// (about 110 MB) and check that they install and agree on known addresses.
func TestDownloadPublicFeeds(t *testing.T) {
	if os.Getenv("IM_TEST_GEOIP_DOWNLOAD") == "" {
		t.Skip("IM_TEST_GEOIP_DOWNLOAD is unset")
	}
	feeds, skipped, err := Feeds(Config{Sources: []Kind{IP2Region, DBIP, GeoLite2, IP2Location}})
	if err != nil || len(feeds) != 3 || len(skipped) != 2 {
		t.Fatalf("feeds %d, skipped %v, %v", len(feeds), skipped, err)
	}
	resolver := &Resolver{}
	defer resolver.Close()
	u := &Updater{Dir: t.TempDir(), Feeds: feeds, Resolver: resolver, Interval: time.Hour,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, feed := range feeds {
		if err := u.Check(t.Context(), feed, u.Interval); err != nil {
			t.Fatalf("%s: %v", feed.Name, err)
		}
	}
	for ip, want := range map[string]string{"60.48.10.10": "MY", "115.133.240.20": "MY", "1.80.1.1": "CN", "8.8.8.8": "US", "2001:4860:4860::8888": ""} {
		got, found := resolver.Locate(netip.MustParseAddr(ip))
		t.Logf("%s: %+v", ip, got)
		if !found || want != "" && got.CountryCode != want || got.Checked < 2 {
			t.Errorf("%s: got %+v, want %s", ip, got, want)
		}
	}
	// A second check right away is skipped; after the interval it is conditional.
	for _, feed := range feeds {
		if err := u.Check(t.Context(), feed, u.Interval); err != nil {
			t.Fatalf("%s recheck: %v", feed.Name, err)
		}
	}
}
