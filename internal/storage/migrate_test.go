package storage

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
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
