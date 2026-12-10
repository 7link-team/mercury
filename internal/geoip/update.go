package geoip

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Archive is how a download is packed.
type Archive int

const (
	Raw Archive = iota
	Gzip
	TarGzip
	Zip
)

// Source is one place to download a feed from.
type Source struct {
	Request *http.Request
	Archive Archive
	// Member selects the file inside a tar or zip archive.
	Member func(name string) bool
}

// Feed is a database that is downloaded and refreshed.
type Feed struct {
	// Name is unique per feed and names its files, for example "ip2region-v4".
	Name string
	Kind Kind
	// Sources returns the downloads to try in order; the first success wins.
	Sources func(ctx context.Context, now time.Time) ([]Source, error)
	// Ext is the extension of the stored database file, for example ".mmdb".
	Ext string
	// Open loads a stored file.
	Open func(path string) (Database, error)
	// Probe is an address the database must locate after a download.
	Probe netip.Addr
	// Due, when set, limits downloads to times a new release can exist.
	Due func(updated, now time.Time) bool
	// HeadFirst checks for a change with HEAD, which some providers do not
	// count against their download limits.
	HeadFirst bool
}

type feedState struct {
	File         string    `json:"file"`
	URL          string    `json:"url,omitempty"`
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"last_modified,omitempty"`
	CheckedAt    time.Time `json:"checked_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Updater keeps feeds current in a directory and installs them in a resolver.
type Updater struct {
	Dir      string
	Feeds    []Feed
	Resolver *Resolver
	Client   *http.Client
	// Interval between checks; each check sends a conditional request.
	Interval time.Duration
	// MaxBytes bounds a download and an extracted database.
	MaxBytes int64
	Logger   *slog.Logger
	now      func() time.Time
}

const defaultMaxBytes = 1 << 30

func (u *Updater) clock() time.Time {
	if u.now != nil {
		return u.now()
	}
	return time.Now()
}

func (u *Updater) maxBytes() int64 {
	if u.MaxBytes > 0 {
		return u.MaxBytes
	}
	return defaultMaxBytes
}

func (u *Updater) statePath(feed Feed) string { return filepath.Join(u.Dir, feed.Name+".json") }

func (u *Updater) readState(feed Feed) feedState {
	var state feedState
	if data, err := os.ReadFile(u.statePath(feed)); err == nil {
		_ = json.Unmarshal(data, &state)
	}
	return state
}

func (u *Updater) writeState(feed Feed, state feedState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	temp := u.statePath(feed) + ".tmp"
	if err := os.WriteFile(temp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, u.statePath(feed))
}

// FeedStatus is what an updater knows about one feed.
type FeedStatus struct {
	Feed      string
	Kind      Kind
	Loaded    bool
	UpdatedAt time.Time
	CheckedAt time.Time
}

// Status reports each feed's stored copy and last check.
func (u *Updater) Status() []FeedStatus {
	statuses := make([]FeedStatus, 0, len(u.Feeds))
	for _, feed := range u.Feeds {
		state := u.readState(feed)
		statuses = append(statuses, FeedStatus{Feed: feed.Name, Kind: feed.Kind, Loaded: u.Resolver.Loaded(feed.Name),
			UpdatedAt: state.UpdatedAt, CheckedAt: state.CheckedAt})
	}
	return statuses
}

// Load installs the stored copy of every feed so lookups work before the first
// check finishes, including when the download sites are unreachable.
func (u *Updater) Load() error {
	if err := os.MkdirAll(u.Dir, 0o755); err != nil {
		return err
	}
	for _, feed := range u.Feeds {
		state := u.readState(feed)
		if state.File == "" {
			continue
		}
		db, err := feed.Open(filepath.Join(u.Dir, state.File))
		if err != nil {
			u.Logger.Warn("stored GeoIP database is unusable", "feed", feed.Name, "file", state.File, "error", err)
			continue
		}
		if err := u.Resolver.Install(feed.Name, feed.Kind, db); err != nil {
			return err
		}
	}
	return nil
}

// Run checks every feed now and then once per interval, with jitter so that
// replicas spread their requests. Failures keep the installed copy.
func (u *Updater) Run(ctx context.Context) {
	interval := u.Interval
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	for {
		next := interval
		for _, feed := range u.Feeds {
			if ctx.Err() != nil {
				return
			}
			if err := u.Check(ctx, feed, interval); err != nil {
				u.Logger.Warn("GeoIP update failed", "feed", feed.Name, "error", err)
				next = min(next, time.Hour)
			}
		}
		jitter := time.Duration(rand.Int64N(int64(next/10) + 1))
		select {
		case <-ctx.Done():
			return
		case <-time.After(next - next/20 + jitter):
		}
	}
}

// Check downloads a feed when the stored copy is missing or older than the
// interval and the server reports a change.
func (u *Updater) Check(ctx context.Context, feed Feed, interval time.Duration) error {
	state := u.readState(feed)
	installed := u.Resolver.Loaded(feed.Name)
	if installed && u.clock().Sub(state.CheckedAt) < interval {
		return nil
	}
	if installed && feed.Due != nil && !feed.Due(state.UpdatedAt, u.clock()) {
		state.CheckedAt = u.clock().UTC()
		return u.writeState(feed, state)
	}
	sources, err := feed.Sources(ctx, u.clock())
	if err != nil {
		return err
	}
	var failures []error
	for _, source := range sources {
		request := source.Request
		conditional := installed && sourceID(request) == state.URL
		if conditional {
			if state.ETag != "" {
				request.Header.Set("If-None-Match", state.ETag)
			}
			if state.LastModified != "" {
				request.Header.Set("If-Modified-Since", state.LastModified)
			}
		}
		updated, err := u.fetch(ctx, feed, source, state, conditional)
		if err == nil {
			if updated {
				u.Logger.Info("GeoIP database updated", "feed", feed.Name, "url", redact(request))
			}
			return nil
		}
		failures = append(failures, fmt.Errorf("%s: %w", redact(request), err))
	}
	if len(failures) == 0 {
		return errors.New("no download source")
	}
	return errors.Join(failures...)
}

// withoutURL drops the address from a transport error: url.Error prints the
// full URL, and an IP2Location URL carries the account token.
func withoutURL(err error) error {
	var transport *url.Error
	if errors.As(err, &transport) {
		return fmt.Errorf("%s: %w", transport.Op, transport.Err)
	}
	return err
}

// sourceID identifies a download address in the state file without storing
// a token from its query: the redacted address and a digest of the full one.
func sourceID(request *http.Request) string {
	digest := sha256.Sum256([]byte(request.URL.String()))
	return redact(request) + "#" + hex.EncodeToString(digest[:8])
}

func redact(request *http.Request) string {
	copy := *request.URL
	copy.RawQuery, copy.User = "", nil
	return copy.String()
}

func (u *Updater) fetch(ctx context.Context, feed Feed, source Source, state feedState, conditional bool) (bool, error) {
	request := source.Request
	client := u.Client
	if client == nil {
		client = http.DefaultClient
	}
	now := u.clock().UTC()
	if conditional && feed.HeadFirst {
		head := request.Clone(ctx)
		head.Method = http.MethodHead
		if response, err := client.Do(head); err == nil {
			response.Body.Close()
			unchanged := response.StatusCode == http.StatusNotModified || response.StatusCode == http.StatusOK &&
				(state.ETag != "" && response.Header.Get("ETag") == state.ETag ||
					state.LastModified != "" && response.Header.Get("Last-Modified") == state.LastModified)
			if unchanged {
				state.CheckedAt = now
				return false, u.writeState(feed, state)
			}
		}
	}
	response, err := client.Do(request.WithContext(ctx))
	if err != nil {
		return false, withoutURL(err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified && conditional {
		state.CheckedAt = now
		return false, u.writeState(feed, state)
	}
	if response.StatusCode != http.StatusOK {
		return false, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	if response.ContentLength > u.maxBytes() {
		return false, fmt.Errorf("download of %d bytes exceeds the limit", response.ContentLength)
	}
	name := feed.Name + "-" + strconv.FormatInt(now.UnixNano(), 36) + feed.Ext
	path := filepath.Join(u.Dir, name)
	if err := u.extract(source, io.LimitReader(response.Body, u.maxBytes()+1), path); err != nil {
		os.Remove(path)
		return false, err
	}
	db, err := feed.Open(path)
	if err != nil {
		os.Remove(path)
		return false, fmt.Errorf("open download: %w", err)
	}
	if feed.Probe.IsValid() {
		if answer, found := db.Lookup(feed.Probe); !found || !validCountry(answer.CountryCode) {
			db.Close()
			os.Remove(path)
			return false, fmt.Errorf("download cannot locate %s", feed.Probe)
		}
	}
	if err := u.Resolver.Install(feed.Name, feed.Kind, db); err != nil {
		u.Logger.Warn("close replaced GeoIP database", "feed", feed.Name, "error", err)
	}
	previous := state.File
	state = feedState{File: name, URL: sourceID(request), ETag: response.Header.Get("ETag"),
		LastModified: response.Header.Get("Last-Modified"), CheckedAt: now, UpdatedAt: now}
	if err := u.writeState(feed, state); err != nil {
		return true, err
	}
	u.prune(feed, name, previous)
	return true, nil
}

// prune removes earlier downloads of a feed. A file still open on Windows is
// removed on a later update.
func (u *Updater) prune(feed Feed, keep, previous string) {
	matches, _ := filepath.Glob(filepath.Join(u.Dir, feed.Name+"-*"+feed.Ext))
	for _, match := range matches {
		base := filepath.Base(match)
		if base == keep || strings.Contains(strings.TrimPrefix(base, feed.Name+"-"), "-") {
			continue // another feed whose name extends this one
		}
		if err := os.Remove(match); err != nil && base != previous {
			u.Logger.Debug("remove old GeoIP database", "file", base, "error", err)
		}
	}
}

func (u *Updater) extract(feed Source, body io.Reader, path string) error {
	limit := u.maxBytes()
	write := func(source io.Reader) error {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		written, err := io.Copy(file, io.LimitReader(source, limit+1))
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err == nil && written > limit {
			err = errors.New("database exceeds the size limit")
		}
		return err
	}
	switch feed.Archive {
	case Raw:
		return write(body)
	case Gzip:
		reader, err := gzip.NewReader(body)
		if err != nil {
			return err
		}
		return write(reader)
	case TarGzip:
		reader, err := gzip.NewReader(body)
		if err != nil {
			return err
		}
		archive := tar.NewReader(reader)
		for {
			header, err := archive.Next()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return errors.New("archive has no database")
				}
				return err
			}
			if header.Typeflag == tar.TypeReg && feed.Member(header.Name) {
				return write(archive)
			}
		}
	case Zip:
		// Zip needs random access, so the archive is spooled to disk first.
		spool := path + ".zip"
		if err := write(body); err != nil {
			return err
		}
		if err := os.Rename(path, spool); err != nil {
			return err
		}
		defer os.Remove(spool)
		archive, err := zip.OpenReader(spool)
		if err != nil {
			return err
		}
		defer archive.Close()
		for _, file := range archive.File {
			if !file.FileInfo().IsDir() && feed.Member(file.Name) {
				if file.UncompressedSize64 > uint64(limit) {
					return errors.New("database exceeds the size limit")
				}
				reader, err := file.Open()
				if err != nil {
					return err
				}
				defer reader.Close()
				return write(reader)
			}
		}
		return errors.New("archive has no database")
	}
	return fmt.Errorf("unknown archive type %d", feed.Archive)
}
