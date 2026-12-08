package storage

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"
)

//go:embed *.sql
var migrations embed.FS

func Open(dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, errors.New("IM_MYSQL_DSN is required")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, errors.New("IM_MYSQL_DSN is not a valid MySQL DSN")
	}
	if config.DBName == "" {
		return nil, errors.New("IM_MYSQL_DSN must name a database")
	}
	config.ParseTime = true
	config.Loc = time.UTC
	if config.Params == nil {
		config.Params = make(map[string]string)
	}
	config.Params["time_zone"] = "'+00:00'"
	if caFile := os.Getenv("IM_MYSQL_TLS_CA_FILE"); caFile != "" {
		if config.Net != "tcp" {
			return nil, errors.New("IM_MYSQL_TLS_CA_FILE requires a TCP MySQL connection")
		}
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read MySQL CA file: %w", err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("IM_MYSQL_TLS_CA_FILE contains no PEM certificates")
		}
		config.TLS = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
		config.AllowFallbackToPlaintext = false
	}
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, errors.New("unable to configure MySQL connection")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(32)
	db.SetMaxIdleConns(8)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

func Migrate(ctx context.Context, dsn string) error {
	db, err := Open(dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	provider, err := goose.NewProvider(goose.DialectMySQL, db, migrations)
	if err != nil {
		return fmt.Errorf("initialize MySQL migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply MySQL migrations: %w", err)
	}
	return nil
}
