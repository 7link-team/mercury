package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"sevenlink.im/internal/infra/dlock"
	"sevenlink.im/internal/infra/wuid"
	goosex "sevenlink.im/pkg/extension/goose"
)

// freshDatabase creates an empty database the test drops afterwards.
func freshDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	server, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	name := make([]byte, 4)
	_, _ = rand.Read(name)
	config.DBName = "im_setup_" + hex.EncodeToString(name)
	if _, err := server.ExecContext(t.Context(), "CREATE DATABASE "+config.DBName); err != nil {
		t.Fatalf("create %s (the test user needs GRANT ALL ON `im\\_setup\\_%%`.*): %v", config.DBName, err)
	}
	t.Cleanup(func() { _, _ = server.ExecContext(context.Background(), "DROP DATABASE "+config.DBName) })
	db, err := Open(config.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []goosex.Source{new(dlock.Module).MigrationSource(), new(wuid.Module).MigrationSource()} {
		if err := goosex.MigrateUp(t.Context(), db, source, "mysql"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// TestUpgradeKeepsDataMySQL checks migration 50: a database that already has
// conversations keeps deletion off and keeps its welcome text in every
// language; a new installation stores nothing and uses the new defaults.
func TestUpgradeKeepsDataMySQL(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	count := func(db *sql.DB, query string) int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	fresh := freshDatabase(t)
	provider, err := migrationProvider(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(fresh, "SELECT COUNT(*) FROM runtime_settings"); n != 0 {
		t.Fatalf("a new installation stored %d settings", n)
	}

	upgraded := freshDatabase(t)
	provider, err = migrationProvider(upgraded)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 49); err != nil {
		t.Fatal(err)
	}
	// One session, so FOREIGN_KEY_CHECKS applies to every statement.
	session, err := upgraded.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"SET FOREIGN_KEY_CHECKS = 0",
		`INSERT INTO conversations (tenant_id, id, requester_id, request_key, subject, created_at)
			VALUES (1, 1, 1, 'k', 'Old', UTC_TIMESTAMP(6) - INTERVAL 5 YEAR)`,
		"INSERT INTO queue_policies (tenant_id, queue_id, welcome, updated_at) VALUES (1, 0, 'Welcome back', UTC_TIMESTAMP(6))",
		"SET FOREIGN_KEY_CHECKS = 1",
	} {
		if _, err := session.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	session.Close()
	if _, err := provider.UpTo(ctx, 50); err != nil {
		t.Fatal(err)
	}
	if n := count(upgraded, `SELECT COUNT(*) FROM runtime_settings
		WHERE name IN ('archive.retention_months', 'archive.client_ip_days') AND CAST(value AS SIGNED) = 0`); n != 2 {
		t.Fatalf("upgrade kept deletion off for %d of 2 settings", n)
	}
	if n := count(upgraded, "SELECT COUNT(*) FROM runtime_setting_changes WHERE changed_by_login = 'upgrade'"); n != 2 {
		t.Fatalf("upgrade recorded %d of 2 changes", n)
	}
	var welcome string
	if err := upgraded.QueryRowContext(ctx, `SELECT CONCAT_WS('|', replies->>'$.welcome."zh-CN"', replies->>'$.welcome."en-US"',
		replies->>'$.welcome."ms-MY"') FROM queue_policies`).Scan(&welcome); err != nil {
		t.Fatal(err)
	}
	if welcome != "Welcome back|Welcome back|Welcome back" {
		t.Fatalf("welcome after upgrade: %q", welcome)
	}

	// Running it again changes nothing, and Down restores the earlier state.
	if _, err := provider.DownTo(ctx, 49); err != nil {
		t.Fatal(err)
	}
	if n := count(upgraded, "SELECT COUNT(*) FROM runtime_settings") + count(upgraded, "SELECT COUNT(*) FROM runtime_setting_changes"); n != 0 {
		t.Fatalf("down left %d setting rows", n)
	}
	if n := count(upgraded, "SELECT COUNT(*) FROM queue_policies WHERE welcome = 'Welcome back'"); n != 1 {
		t.Fatal("down lost the welcome")
	}
	if _, err := provider.UpTo(ctx, 50); err != nil {
		t.Fatal(err)
	}
	if n := count(upgraded, "SELECT COUNT(*) FROM runtime_setting_changes"); n != 2 {
		t.Fatalf("second upgrade recorded %d changes", n)
	}
}
