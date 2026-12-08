package storage

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOpenRejectsInvalidMySQLCAConfiguration(t *testing.T) {
	const tcpDSN = "user@tcp(127.0.0.1:3306)/im"
	invalidPEM := filepath.Join(t.TempDir(), "invalid.pem")
	if err := os.WriteFile(invalidPEM, []byte("invalid certificate"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, dsn, caFile, want string
	}{
		{"Unix socket", "user@unix(/mysql.sock)/im", invalidPEM, "requires a TCP MySQL connection"},
		{"missing file", tcpDSN, invalidPEM + ".missing", "read MySQL CA file"},
		{"invalid PEM", tcpDSN, invalidPEM, "contains no PEM certificates"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("IM_MYSQL_TLS_CA_FILE", test.caFile)
			db, err := Open(test.dsn)
			if db != nil {
				db.Close()
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Open returned %v, want %q", err, test.want)
			}
		})
	}
}

func TestMigrateMySQLWithPrivateCA(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_TLS_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_TLS_DSN is unset")
	}
	caFile, unrelatedCA := os.Getenv("IM_TEST_MYSQL_TLS_CA_FILE"), os.Getenv("IM_TEST_MYSQL_UNRELATED_CA_FILE")
	if caFile == "" || unrelatedCA == "" {
		t.Fatal("TLS integration requires both the trusted and unrelated CA files")
	}
	t.Setenv("IM_MYSQL_TLS_CA_FILE", caFile)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err := Migrate(ctx, dsn); err != nil {
		t.Fatalf("migration with the trusted CA: %v", err)
	}
	db, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var status, cipher string
	if err := db.QueryRowContext(ctx, "SHOW SESSION STATUS LIKE 'Ssl_cipher'").Scan(&status, &cipher); err != nil || cipher == "" {
		t.Fatalf("query session TLS cipher: cipher=%q, err=%v", cipher, err)
	}
	t.Setenv("IM_MYSQL_TLS_CA_FILE", unrelatedCA)
	err = Migrate(ctx, dsn)
	var unknownAuthority x509.UnknownAuthorityError
	if !errors.As(err, &unknownAuthority) {
		t.Fatalf("migration with an unrelated CA returned %v, want an unknown authority error", err)
	}
	t.Run("reject mismatched hostname", func(t *testing.T) {
		mismatchedDSN := os.Getenv("IM_TEST_MYSQL_TLS_MISMATCH_DSN")
		if mismatchedDSN == "" {
			t.Skip("IM_TEST_MYSQL_TLS_MISMATCH_DSN is unset")
		}
		t.Setenv("IM_MYSQL_TLS_CA_FILE", caFile)
		err := Migrate(ctx, mismatchedDSN)
		var hostnameError x509.HostnameError
		if !errors.As(err, &hostnameError) {
			t.Fatalf("migration with a mismatched hostname returned %v, want a hostname error", err)
		}
	})
}

func TestMigrateRejectsMissingDatabase(t *testing.T) {
	for _, test := range []struct {
		dsn  string
		want string
	}{
		{"", "is required"},
		{"user:test-password@tcp(127.0.0.1:3306)/", "must name a database"},
		{"user:test-password@tcp(127.0.0.1:3306/im", "not a valid"},
	} {
		err := Migrate(context.Background(), test.dsn)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("got error %v, want substring %q", err, test.want)
		} else if strings.Contains(err.Error(), "test-password") {
			t.Error("invalid MySQL DSN error exposed the password")
		}
	}
}

func TestMigrateWithCanceledContext(t *testing.T) {
	t.Setenv("IM_MYSQL_TLS_CA_FILE", "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	const dsn = "user:user-test-secret@tcp(127.0.0.1:3306)/im"
	err := Migrate(ctx, dsn)
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "open migration lock connection") {
		t.Fatalf("migration error = %v, want canceled lock connection", err)
	}
	if strings.Contains(err.Error(), "user-test-secret") {
		t.Fatal("migration error exposed the DSN password")
	}
}

func TestMigrateMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	results := make(chan error, 2)
	for range cap(results) {
		go func() { results <- Migrate(ctx, dsn) }()
	}
	for range cap(results) {
		if err := <-results; err != nil {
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

func TestCheckSchemaMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	if err := Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Keep the temporary migration history on the session used by CheckSchema.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := CheckSchema(ctx, db); err != nil {
		t.Fatalf("checking the migrated schema: %v", err)
	}

	var sessionTimeZone string
	if err := db.QueryRowContext(ctx, "SELECT @@session.time_zone").Scan(&sessionTimeZone); err != nil {
		t.Fatal(err)
	}
	if sessionTimeZone != "+00:00" {
		t.Fatalf("MySQL session time zone = %q, want +00:00", sessionTimeZone)
	}

	provider, err := migrationProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	sources := provider.ListSources()
	firstVersion := sources[0].Version
	nextVersion := sources[len(sources)-1].Version + 1
	if _, err := db.ExecContext(ctx, `CREATE TEMPORARY TABLE goose_db_version (
		id BIGINT AUTO_INCREMENT PRIMARY KEY, version_id BIGINT NOT NULL, is_applied BOOLEAN NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("MySQL migration %d is pending", firstVersion)
	if err := CheckSchema(ctx, db); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("checking pending schema = %v, want %q", err, want)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, TRUE)", nextVersion); err != nil {
		t.Fatal(err)
	}
	want = fmt.Sprintf("MySQL schema version %d is newer", nextVersion)
	if err := CheckSchema(ctx, db); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("checking newer schema = %v, want %q", err, want)
	}
}
