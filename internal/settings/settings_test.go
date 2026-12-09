package settings

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/storage"
)

func TestParse(t *testing.T) {
	cases := []struct {
		name, raw string
		want      any
		ok        bool
	}{
		{"realtime.max_user_connections", `25`, int64(25), true},
		{"realtime.max_user_connections", `0`, nil, false},
		{"realtime.max_user_connections", `2.5`, nil, false},
		{"realtime.max_user_connections", `"25"`, nil, false},
		{"realtime.command_rate", `0.5`, 0.5, true},
		{"realtime.command_rate", `0.01`, nil, false},
		{"visitor.ip_capture", `false`, false, true},
		{"visitor.ip_capture", `"off"`, nil, false},
		{"geoip.sources", `["DBIP"," ip2region ","dbip",""]`, []string{"dbip", "ip2region"}, true},
		{"geoip.sources", `["maxmind"]`, nil, false},
		{"geoip.update_interval", `"90m"`, "1h30m0s", true},
		{"geoip.update_interval", `"30m"`, nil, false},
		{"geoip.update_interval", `"745h"`, nil, false},
		{"geoip.maxmind_account_id", `"123456"`, "123456", true},
		{"geoip.maxmind_account_id", `"12a"`, nil, false},
		{"geoip.maxmind_license_key", `""`, nil, false},
		{"geoip.maxmind_license_key", `"abc_123"`, "abc_123", true},
		{"geoip.url.dbip", `"https://mirror.example/dbip.mmdb.gz"`, "https://mirror.example/dbip.mmdb.gz", true},
		{"geoip.url.dbip", `""`, "", true},
		{"geoip.url.dbip", `"ftp://mirror.example/x"`, nil, false},
		{"geoip.url.dbip", `"https://"`, nil, false},
		{"metrics.tenant_labels", `true`, true, true},
		{"metrics.tenant_labels", `true false`, nil, false},
		{"geoip.maxmind_account_id", `"12\n3"`, nil, false},
	}
	for _, c := range cases {
		definition, found := Lookup(c.name)
		if !found {
			t.Fatalf("%s is missing", c.name)
		}
		got, err := definition.Parse(json.RawMessage(c.raw))
		if c.ok != (err == nil) {
			t.Fatalf("%s %s: err = %v", c.name, c.raw, err)
		}
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s %s: error %v is not ErrInvalid", c.name, c.raw, err)
		}
		if c.ok {
			a, _ := json.Marshal(got)
			b, _ := json.Marshal(c.want)
			if string(a) != string(b) {
				t.Fatalf("%s %s = %s, want %s", c.name, c.raw, a, b)
			}
		}
	}
	if _, found := Lookup("database.dsn"); found {
		t.Fatal("unknown names must not resolve")
	}
	for env, want := range map[string]any{"on": true, "off": false} {
		definition, _ := Lookup("visitor.ip_capture")
		if got, err := definition.ParseEnv(env); err != nil || got != want {
			t.Fatalf("ParseEnv(%s) = %v, %v", env, got, err)
		}
	}
	definition, _ := Lookup("geoip.sources")
	if got, err := definition.ParseEnv("ip2region, dbip"); err != nil || strings.Join(got.([]string), ",") != "ip2region,dbip" {
		t.Fatalf("ParseEnv(list) = %v, %v", got, err)
	}
	definition, _ = Lookup("realtime.command_burst")
	if got, err := definition.ParseEnv("80"); err != nil || got != int64(80) {
		t.Fatalf("ParseEnv(int) = %v, %v", got, err)
	}
	if _, err := NewStore(nil, "short", nil); err == nil {
		t.Fatal("a short key must be refused")
	}
}

type counter struct{ next atomic.Int64 }

func (c *counter) Next() (int64, error) { return c.next.Add(1), nil }

func TestStoreMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx := t.Context()
	if err := storage.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "DELETE FROM runtime_settings"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM runtime_setting_changes"); err != nil {
		t.Fatal(err)
	}
	ids := &counter{}
	ids.next.Store(time.Now().UnixNano())
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	store, err := NewStore(db, key, ids.Next)
	if err != nil {
		t.Fatal(err)
	}
	store.getenv = func(name string) string {
		return map[string]string{"IM_REALTIME_COMMAND_BURST": "80", "IM_GEOIP_IP2LOCATION_TOKEN": "env-token"}[name]
	}
	find := func() map[string]Setting {
		list, err := store.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]Setting{}
		for _, setting := range list {
			found[setting.Name] = setting
		}
		return found
	}
	list := find()
	if s := list["realtime.command_burst"]; s.Source != "environment" || s.Value != int64(80) || s.Revision != "0" {
		t.Fatalf("environment setting = %+v", s)
	}
	if s := list["realtime.max_user_connections"]; s.Source != "default" || s.Value != int64(20) || s.Configured {
		t.Fatalf("default setting = %+v", s)
	}
	if s := list["geoip.ip2location_token"]; !s.Secret || s.Value != nil || !s.Configured || s.Source != "environment" {
		t.Fatalf("environment secret = %+v", s)
	}
	operator := Editor{ID: 42, Login: "ops"}
	if err := store.Put(ctx, "realtime.max_user_connections", json.RawMessage(`5`), "0", "", operator); !errors.Is(err, ErrReason) {
		t.Fatalf("missing reason: %v", err)
	}
	if err := store.Put(ctx, "realtime.max_user_connections", json.RawMessage(`5000`), "0", "flood", operator); !errors.Is(err, ErrInvalid) {
		t.Fatalf("out of range: %v", err)
	}
	if err := store.Put(ctx, "nope", json.RawMessage(`1`), "0", "x", operator); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown: %v", err)
	}
	if err := store.Put(ctx, "realtime.max_user_connections", json.RawMessage(`5`), "0", "Limit abuse", operator); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, "realtime.max_user_connections", json.RawMessage(`6`), "0", "second editor", operator); !errors.Is(err, ErrStale) {
		t.Fatalf("stale revision: %v", err)
	}
	list = find()
	setting := list["realtime.max_user_connections"]
	if setting.Source != "console" || setting.Value != int64(5) || setting.Revision == "0" {
		t.Fatalf("console setting = %+v", setting)
	}
	if err := store.Put(ctx, "realtime.max_user_connections", json.RawMessage(`8`), setting.Revision, "Raise it", operator); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, "geoip.ip2location_token", json.RawMessage(`"console-token"`), "0", "Rotate", operator); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := db.QueryRowContext(ctx, "SELECT value FROM runtime_settings WHERE name = 'geoip.ip2location_token'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "console-token") || !strings.Contains(raw, "sealed") {
		t.Fatalf("secret stored in clear: %s", raw)
	}
	values, problems, err := store.Overrides(ctx)
	if err != nil || len(problems) != 0 {
		t.Fatal(err, problems)
	}
	if values.Int("realtime.max_user_connections", 0) != 8 || values.String("geoip.ip2location_token", "") != "console-token" ||
		values.Has("realtime.command_burst") || values.Bool("metrics.tenant_labels", true) != true {
		t.Fatalf("values = %v", values)
	}
	wrongKey, _ := NewStore(db, base64.StdEncoding.EncodeToString([]byte("fedcba9876543210fedcba9876543210")), ids.Next)
	if _, problems, _ := wrongKey.Overrides(ctx); len(problems) != 1 {
		t.Fatalf("a wrong key must report the secret: %v", problems)
	}
	noKey, _ := NewStore(db, "", ids.Next)
	if err := noKey.Put(ctx, "geoip.maxmind_license_key", json.RawMessage(`"k"`), "0", "x", operator); !errors.Is(err, ErrNoKey) {
		t.Fatalf("secret without key: %v", err)
	}
	noKeyList, _ := noKey.List(ctx)
	for _, s := range noKeyList {
		if s.Secret && s.Editable {
			t.Fatalf("secrets are not editable without a key: %+v", s)
		}
	}
	list = find()
	if err := store.Reset(ctx, "realtime.max_user_connections", "1", "x", operator); !errors.Is(err, ErrStale) {
		t.Fatalf("reset stale: %v", err)
	}
	if err := store.Reset(ctx, "realtime.command_burst", "0", "nothing to reset", operator); !errors.Is(err, ErrStale) {
		t.Fatalf("reset unset: %v", err)
	}
	if err := store.Reset(ctx, "realtime.max_user_connections", list["realtime.max_user_connections"].Revision, "Back to default", operator); err != nil {
		t.Fatal(err)
	}
	if s := find()["realtime.max_user_connections"]; s.Source != "default" || s.Value != int64(20) {
		t.Fatalf("after reset = %+v", s)
	}
	changes, err := store.Changes(ctx, 0, 2)
	if err != nil || len(changes) != 2 {
		t.Fatal(err, changes)
	}
	if changes[0].Name != "realtime.max_user_connections" || string(changes[0].OldValue) != "8" || string(changes[0].NewValue) != "null" ||
		changes[0].Reason != "Back to default" || changes[0].ChangedBy != "42" || changes[0].ChangedByLogin != "ops" {
		t.Fatalf("latest change = %+v", changes[0])
	}
	if string(changes[1].NewValue) != `"***"` || string(changes[1].OldValue) != "null" {
		t.Fatalf("secret change = %+v", changes[1])
	}
	older, err := store.Changes(ctx, mustInt(changes[1].ID), 50)
	if err != nil || len(older) != 2 || string(older[1].OldValue) != "null" || string(older[1].NewValue) != "5" {
		t.Fatalf("older changes = %+v %v", older, err)
	}

	watchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	applied := make(chan Values, 4)
	go store.Watch(watchCtx, 20*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)), func(v Values) { applied <- v })
	if first := <-applied; first.Has("realtime.max_user_connections") || !first.Has("geoip.ip2location_token") {
		t.Fatalf("first apply = %v", first)
	}
	if err := store.Put(ctx, "metrics.tenant_labels", json.RawMessage(`true`), "0", "Need tenant series", operator); err != nil {
		t.Fatal(err)
	}
	select {
	case next := <-applied:
		if !next.Bool("metrics.tenant_labels", false) {
			t.Fatalf("second apply = %v", next)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the change was not applied")
	}
	select {
	case extra := <-applied:
		t.Fatalf("apply without a change: %v", extra)
	case <-time.After(100 * time.Millisecond):
	}
}

func mustInt(value string) int64 {
	var n int64
	for _, r := range value {
		n = n*10 + int64(r-'0')
	}
	return n
}
