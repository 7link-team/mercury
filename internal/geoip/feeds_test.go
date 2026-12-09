package geoip

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestAfterRelease(t *testing.T) {
	at := func(value string) time.Time {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	cases := []struct {
		updated, now string
		due          bool
	}{
		{"2026-12-01T02:00:00Z", "2026-12-09T08:00:00Z", false},
		{"2026-12-01T02:00:00Z", "2026-12-15T01:00:00Z", false}, // release not yet published
		{"2026-12-01T02:00:00Z", "2026-12-15T02:00:00Z", true},
		{"2026-12-15T03:00:00Z", "2026-12-31T23:00:00Z", false},
		{"2026-11-20T00:00:00Z", "2026-12-01T00:30:00Z", false}, // November 15 is the latest release
		{"2026-11-10T00:00:00Z", "2026-12-01T00:30:00Z", true},
		{"2026-11-20T00:00:00Z", "2026-12-01T01:30:00Z", true},
		{"2026-12-20T00:00:00Z", "2027-01-01T00:00:00Z", false},
	}
	for _, c := range cases {
		if got := afterRelease(at(c.updated), at(c.now)); got != c.due {
			t.Errorf("updated %s, now %s: due %v, want %v", c.updated, c.now, got, c.due)
		}
	}
	if !afterRelease(time.Time{}, time.Now()) {
		t.Fatal("a missing copy is always due")
	}
}

func TestFeedsConfiguration(t *testing.T) {
	if _, _, err := Feeds(Config{Sources: []Kind{"other"}}); err == nil {
		t.Fatal("unknown sources must fail")
	}
	feeds, skipped, err := Feeds(Config{Sources: []Kind{GeoLite2, IP2Location, DBIP, IP2Region}})
	if err != nil || len(feeds) != 3 || len(skipped) != 2 {
		t.Fatalf("without credentials: %d feeds, skipped %v, %v", len(feeds), skipped, err)
	}
	config := Config{Sources: []Kind{GeoLite2, IP2Location, DBIP, IP2Region}, MaxMindAccountID: "42", MaxMindLicenseKey: "key",
		IP2LocationToken: "to&ken", URLs: map[string]string{"ip2region-v6": "https://mirror.example/v6.xdb"}}
	feeds, skipped, err = Feeds(config)
	if err != nil || len(feeds) != 5 || len(skipped) != 0 {
		t.Fatalf("with credentials: %d feeds, skipped %v, %v", len(feeds), skipped, err)
	}
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	urls := map[string][]string{}
	for _, feed := range feeds {
		sources, err := feed.Sources(context.Background(), now)
		if err != nil {
			t.Fatal(err)
		}
		for _, source := range sources {
			urls[feed.Name] = append(urls[feed.Name], source.Request.URL.String())
			if feed.Name == "geolite2" {
				if user, pass, ok := source.Request.BasicAuth(); !ok || user != "42" || pass != "key" {
					t.Fatal("GeoLite2 needs basic authentication")
				}
				if !source.Member("GeoLite2-City_20261205/GeoLite2-City.mmdb") || source.Member("GeoLite2-City_20261205/LICENSE.txt") {
					t.Fatal("GeoLite2 archive member selection")
				}
			}
		}
	}
	if got := urls["dbip"]; len(got) != 3 || !strings.HasSuffix(got[0], "2026-12.mmdb.gz") || !strings.HasSuffix(got[1], "2026-11.mmdb.gz") || !strings.Contains(got[2], "jsdelivr") {
		t.Fatalf("DB-IP sources: %v", got)
	}
	if got := urls["ip2location"]; len(got) != 1 || !strings.Contains(got[0], "token=to%26ken") || !strings.Contains(got[0], "DB11LITEBINIPV6") {
		t.Fatalf("IP2Location source: %v", got)
	}
	if urls["ip2region-v6"][0] != "https://mirror.example/v6.xdb" || !strings.Contains(urls["ip2region-v4"][0], "ip2region_v4.xdb") {
		t.Fatalf("ip2region sources: %v", urls)
	}
	feeds, _, _ = Feeds(Config{Sources: []Kind{DBIP}, URLs: map[string]string{"dbip": "https://mirror.example/dbip.mmdb.gz"}})
	sources, _ := feeds[0].Sources(context.Background(), now)
	if len(sources) != 1 || sources[0].Request.URL.Host != "mirror.example" || sources[0].Archive != Gzip {
		t.Fatalf("DB-IP mirror: %+v", sources)
	}
	feeds, _, _ = Feeds(Config{Sources: []Kind{DBIP}, URLs: map[string]string{"dbip": "://bad"}})
	if _, err := feeds[0].Sources(context.Background(), now); err == nil {
		t.Fatal("a malformed mirror URL must fail")
	}
}

func TestUpdaterHonorsDueAndHead(t *testing.T) {
	source := &origin{}
	source.set([]byte("MY|Penang|George Town"), `"v1"`)
	server := httptest.NewServer(source)
	defer server.Close()
	feed := feedFor(server, "/db.txt")
	feed.HeadFirst = true
	due := false
	feed.Due = func(updated, now time.Time) bool { return due }
	u, now := newUpdater(t, feed)
	ctx := context.Background()
	if err := u.Check(ctx, feed, u.Interval); err != nil || len(source.requests) != 1 {
		t.Fatalf("a missing copy downloads even when not due: %v", err)
	}
	*now = now.Add(48 * time.Hour)
	if err := u.Check(ctx, feed, u.Interval); err != nil || len(source.requests) != 1 {
		t.Fatalf("no release, no request: %v, %d", err, len(source.requests))
	}
	due = true
	*now = now.Add(48 * time.Hour)
	if err := u.Check(ctx, feed, u.Interval); err != nil {
		t.Fatal(err)
	}
	if methods := []string{source.requests[1].Method}; len(source.requests) != 2 || methods[0] != http.MethodHead {
		t.Fatalf("an unchanged file needs only HEAD: %d requests", len(source.requests))
	}
	source.set([]byte("MY|Penang|Balik Pulau"), `"v2"`)
	*now = now.Add(48 * time.Hour)
	if err := u.Check(ctx, feed, u.Interval); err != nil {
		t.Fatal(err)
	}
	if got, _ := u.Resolver.Locate(mustAddr("60.51.10.20")); got.City != "Balik Pulau" || source.requests[len(source.requests)-1].Method != http.MethodGet {
		t.Fatalf("a changed file is downloaded: %+v", got)
	}
}

func mustAddr(value string) netip.Addr { return netip.MustParseAddr(value) }
