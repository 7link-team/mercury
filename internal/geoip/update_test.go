package geoip

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// textDB is a test database whose file holds "CC|Region|City".
type textDB struct {
	answer Answer
	path   string
}

func openText(path string) (Database, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.TrimSpace(string(data)), "|")
	if len(parts) != 3 {
		return nil, io.ErrUnexpectedEOF
	}
	return &textDB{Answer{parts[0], parts[1], parts[2], 0}, path}, nil
}

func (d *textDB) Lookup(netip.Addr) (Answer, bool) { return d.answer, d.answer.CountryCode != "" }
func (d *textDB) Close() error                     { return nil }

type origin struct {
	mu       sync.Mutex
	body     []byte
	etag     string
	status   int
	requests []*http.Request
}

func (o *origin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.requests = append(o.requests, r)
	if o.status != 0 {
		w.WriteHeader(o.status)
		return
	}
	if o.etag != "" && r.Header.Get("If-None-Match") == o.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("ETag", o.etag)
	w.Write(o.body)
}

func (o *origin) set(body []byte, etag string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.body, o.etag, o.status = body, etag, 0
}

func feedFor(server *httptest.Server, paths ...string) Feed {
	return feedPacked(server, Raw, paths...)
}

func feedPacked(server *httptest.Server, archive Archive, paths ...string) Feed {
	return Feed{
		Name: "test", Kind: DBIP, Ext: ".txt", Open: openText, Probe: netip.MustParseAddr("8.8.8.8"),
		Sources: func(ctx context.Context, _ time.Time) ([]Source, error) {
			var list []Source
			for _, path := range paths {
				request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+path+"?token=secret", nil)
				if err != nil {
					return nil, err
				}
				list = append(list, Source{Request: request, Archive: archive, Member: func(name string) bool { return strings.HasSuffix(name, "db.txt") }})
			}
			return list, nil
		},
	}
}

func newUpdater(t *testing.T, feed Feed) (*Updater, *time.Time) {
	now := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)
	u := &Updater{Dir: t.TempDir(), Feeds: []Feed{feed}, Resolver: &Resolver{}, Interval: 24 * time.Hour,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), now: func() time.Time { return now }}
	return u, &now
}

func files(t *testing.T, dir string) []string {
	matches, err := filepath.Glob(filepath.Join(dir, "test-*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func TestUpdaterDownloadsChecksAndReplaces(t *testing.T) {
	source := &origin{}
	source.set([]byte("MY|Penang|George Town"), `"v1"`)
	server := httptest.NewServer(source)
	defer server.Close()
	u, now := newUpdater(t, feedFor(server, "/db.txt"))
	ip := netip.MustParseAddr("115.133.240.20")
	ctx := context.Background()

	if err := u.Load(); err != nil {
		t.Fatal(err)
	}
	if err := u.Check(ctx, u.Feeds[0], u.Interval); err != nil {
		t.Fatal(err)
	}
	if got, _ := u.Resolver.Locate(ip); got.City != "George Town" {
		t.Fatalf("first download: %+v", got)
	}

	// Within the interval nothing is requested.
	if err := u.Check(ctx, u.Feeds[0], u.Interval); err != nil || len(source.requests) != 1 {
		t.Fatalf("checked too early: %v, %d requests", err, len(source.requests))
	}

	// After the interval a conditional request leaves the database in place.
	*now = now.Add(25 * time.Hour)
	if err := u.Check(ctx, u.Feeds[0], u.Interval); err != nil {
		t.Fatal(err)
	}
	if last := source.requests[len(source.requests)-1]; last.Header.Get("If-None-Match") != `"v1"` {
		t.Fatalf("expected a conditional request: %v", last.Header)
	}
	if len(files(t, u.Dir)) != 1 {
		t.Fatal("not modified must keep one file")
	}

	// A new version replaces the old file and database.
	source.set([]byte("MY|Penang|Kepala Batas"), `"v2"`)
	*now = now.Add(25 * time.Hour)
	if err := u.Check(ctx, u.Feeds[0], u.Interval); err != nil {
		t.Fatal(err)
	}
	if got, _ := u.Resolver.Locate(ip); got.City != "Kepala Batas" {
		t.Fatalf("second download: %+v", got)
	}
	if left := files(t, u.Dir); len(left) != 1 {
		t.Fatalf("old downloads must be removed: %v", left)
	}

	// A restart installs the stored copy without the network.
	server.Close()
	restarted := &Updater{Dir: u.Dir, Feeds: u.Feeds, Resolver: &Resolver{}, Logger: u.Logger}
	if err := restarted.Load(); err != nil {
		t.Fatal(err)
	}
	if got, _ := restarted.Resolver.Locate(ip); got.City != "Kepala Batas" {
		t.Fatalf("restart: %+v", got)
	}
}

func TestUpdaterKeepsWorkingCopyOnBadDownloads(t *testing.T) {
	source := &origin{}
	source.set([]byte("MY|Johor|Masai"), `"v1"`)
	server := httptest.NewServer(source)
	defer server.Close()
	u, now := newUpdater(t, feedFor(server, "/db.txt"))
	ip := netip.MustParseAddr("175.140.90.20")
	ctx := context.Background()
	if err := u.Check(ctx, u.Feeds[0], u.Interval); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(){
		"server error": func() { source.mu.Lock(); source.status = 503; source.mu.Unlock() },
		"corrupt file": func() { source.set([]byte("garbage"), `"v2"`) },
		"failed probe": func() { source.set([]byte("|Johor|Masai"), `"v3"`) },
		"too large":    func() { source.set(bytes.Repeat([]byte("x"), 200), `"v4"`) },
	} {
		change()
		u.MaxBytes = 100
		*now = now.Add(25 * time.Hour)
		err := u.Check(ctx, u.Feeds[0], u.Interval)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("%s: expected a redacted error, got %v", name, err)
		}
		if got, _ := u.Resolver.Locate(ip); got.City != "Masai" {
			t.Fatalf("%s replaced the working database: %+v", name, got)
		}
		if left := files(t, u.Dir); len(left) != 1 {
			t.Fatalf("%s left files: %v", name, left)
		}
	}
}

func TestUpdaterFallsBackToTheNextSource(t *testing.T) {
	source := &origin{}
	source.set([]byte("MY|Sabah|Inanam"), "")
	mux := http.NewServeMux()
	mux.HandleFunc("/missing.txt", http.NotFound)
	mux.Handle("/db.txt", source)
	server := httptest.NewServer(mux)
	defer server.Close()
	u, _ := newUpdater(t, feedFor(server, "/missing.txt", "/db.txt"))
	if err := u.Check(context.Background(), u.Feeds[0], u.Interval); err != nil {
		t.Fatal(err)
	}
	if got, _ := u.Resolver.Locate(netip.MustParseAddr("60.51.240.20")); got.City != "Inanam" {
		t.Fatalf("fallback: %+v", got)
	}
	u.Feeds[0] = feedFor(server, "/missing.txt")
	u.Resolver = &Resolver{}
	if err := u.Check(context.Background(), u.Feeds[0], u.Interval); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("expected 404, got %v", err)
	}
	u.Feeds[0] = feedFor(server)
	if err := u.Check(context.Background(), u.Feeds[0], u.Interval); err == nil {
		t.Fatal("a feed without sources must fail")
	}
}

func archive(t *testing.T, kind Archive, member string, content []byte) []byte {
	var buffer bytes.Buffer
	switch kind {
	case Gzip:
		w := gzip.NewWriter(&buffer)
		w.Write(content)
		w.Close()
	case TarGzip:
		g := gzip.NewWriter(&buffer)
		w := tar.NewWriter(g)
		w.WriteHeader(&tar.Header{Name: "GeoLite2-City_20261205/", Typeflag: tar.TypeDir, Mode: 0o755})
		w.WriteHeader(&tar.Header{Name: "GeoLite2-City_20261205/LICENSE.txt", Typeflag: tar.TypeReg, Size: 3, Mode: 0o644})
		w.Write([]byte("lic"))
		w.WriteHeader(&tar.Header{Name: "GeoLite2-City_20261205/" + member, Typeflag: tar.TypeReg, Size: int64(len(content)), Mode: 0o644})
		w.Write(content)
		w.Close()
		g.Close()
	case Zip:
		w := zip.NewWriter(&buffer)
		f, _ := w.Create("README_LITE.TXT")
		f.Write([]byte("readme"))
		f, _ = w.Create(member)
		f.Write(content)
		w.Close()
	}
	return buffer.Bytes()
}

func TestUpdaterExtractsArchives(t *testing.T) {
	for _, kind := range []Archive{Gzip, TarGzip, Zip} {
		for _, member := range []string{"db.txt", "other.bin"} {
			source := &origin{}
			source.set(archive(t, kind, member, []byte("MY|Kuala Lumpur|Seputeh")), "")
			server := httptest.NewServer(source)
			feed := feedPacked(server, kind, "/download")
			u, _ := newUpdater(t, feed)
			err := u.Check(context.Background(), feed, u.Interval)
			got, _ := u.Resolver.Locate(netip.MustParseAddr("1.32.10.20"))
			server.Close()
			wantOK := member == "db.txt" || kind == Gzip
			if wantOK && (err != nil || got.City != "Seputeh") {
				t.Fatalf("archive %d: %v %+v", kind, err, got)
			}
			if !wantOK && err == nil {
				t.Fatalf("archive %d without the database must fail", kind)
			}
			if leftovers, _ := filepath.Glob(filepath.Join(u.Dir, "*.zip")); len(leftovers) != 0 {
				t.Fatalf("spooled archive left behind: %v", leftovers)
			}
		}
	}
	source := &origin{}
	source.set([]byte("not gzip"), "")
	server := httptest.NewServer(source)
	defer server.Close()
	for _, kind := range []Archive{Gzip, TarGzip, Zip, Archive(9)} {
		feed := feedPacked(server, kind, "/download")
		u, _ := newUpdater(t, feed)
		if err := u.Check(context.Background(), feed, u.Interval); err == nil {
			t.Fatalf("archive %d accepted a corrupt download", kind)
		}
	}
}

func TestUpdaterRunStopsWithContext(t *testing.T) {
	source := &origin{}
	source.set([]byte("MY|Melaka|Nyalas"), "")
	server := httptest.NewServer(source)
	defer server.Close()
	u, _ := newUpdater(t, feedFor(server, "/db.txt"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); u.Run(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for !u.Resolver.Loaded("test") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	if !u.Resolver.Loaded("test") {
		t.Fatal("Run must check feeds immediately")
	}
}

func TestDownloadErrorsHideTheToken(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:1/download?token=secret-token&file=DB11", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = http.DefaultClient.Do(request)
	if err == nil {
		t.Skip("port 1 accepted a connection")
	}
	if text := withoutURL(err).Error(); strings.Contains(text, "secret-token") {
		t.Fatalf("error shows the token: %s", text)
	}
	if id := sourceID(request); strings.Contains(id, "secret-token") {
		t.Fatalf("state shows the token: %s", id)
	}
}
