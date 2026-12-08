package storage

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMigrateRejectsMissingDatabase(t *testing.T) {
	for _, test := range []struct {
		dsn  string
		want string
	}{
		{"", "is required"},
		{"user:password@tcp(127.0.0.1:3306)/", "must name a database"},
		{"invalid-dsn", "not a valid"},
	} {
		err := Migrate(context.Background(), test.dsn)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("got error %v, want substring %q", err, test.want)
		}
	}
}

func TestMigrateMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	for range 2 {
		if err := Migrate(ctx, dsn); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var tableCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'tenants'").Scan(&tableCount); err != nil {
		t.Fatal(err)
	}
	if tableCount != 1 {
		t.Fatalf("found %d tenants tables, want 1", tableCount)
	}
}
