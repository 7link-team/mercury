package storage

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
	"sevenlink.im/internal/infra/dlock"
	"sevenlink.im/internal/infra/wuid"
	goosex "sevenlink.im/pkg/extension/goose"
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
	} else if err := requireTLS(config, os.Getenv("IM_MYSQL_TLS")); err != nil {
		return nil, err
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

	// Hold one connection for the MySQL lock until all migration streams finish.
	connection, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open migration lock connection: %w", err)
	}
	defer connection.Close()
	const lockName = "CONCAT('mercury:', LEFT(SHA2(DATABASE(), 256), 48))"
	var acquired sql.NullInt64
	if err := connection.QueryRowContext(ctx, "SELECT GET_LOCK("+lockName+", 300)").Scan(&acquired); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	if acquired.Int64 != 1 {
		return errors.New("unable to acquire MySQL migration lock")
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = connection.ExecContext(unlockCtx, "DO RELEASE_LOCK("+lockName+")")
	}()

	for _, source := range []goosex.Source{new(dlock.Module).MigrationSource(), new(wuid.Module).MigrationSource()} {
		if err := goosex.MigrateUp(ctx, db, source, "mysql"); err != nil {
			return fmt.Errorf("apply platform migrations for %s: %w", source.TableName, err)
		}
	}

	provider, err := migrationProvider(db)
	if err != nil {
		return fmt.Errorf("initialize MySQL migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply MySQL migrations: %w", err)
	}
	return nil
}

func migrationProvider(db *sql.DB) (*goose.Provider, error) {
	return goose.NewProvider(goose.DialectMySQL, db, migrations, goose.WithGoMigrations(
		knowledgeArticleIDMigration(), attachmentIDMigration(), callIDMigration(), ticketIDMigration(),
		queueIDMigration(), tenantIDMigration(), conversationIDMigration(), actorIDMigration(), messageIDMigration(), messageStorageMigration(),
	))
}

// CheckSchema verifies the installed business schema without applying migrations.
func CheckSchema(ctx context.Context, db *sql.DB) error {
	provider, err := migrationProvider(db)
	if err != nil {
		return err
	}
	store, err := database.NewStore(goose.DialectMySQL, goose.DefaultTablename)
	if err != nil {
		return err
	}
	rows, err := store.ListMigrations(ctx, db)
	if err != nil {
		var sqlErr *mysql.MySQLError
		if errors.As(err, &sqlErr) && sqlErr.Number == 1146 {
			return errors.New("MySQL schema is missing, run 7link-im migrate")
		}
		return fmt.Errorf("read MySQL migration history: %w", err)
	}
	sources := provider.ListSources()
	target := sources[len(sources)-1].Version
	applied := make(map[int64]bool, len(rows))
	for _, row := range rows {
		if _, seen := applied[row.Version]; !seen {
			applied[row.Version] = row.IsApplied
		}
		if applied[row.Version] && row.Version > target {
			return fmt.Errorf("MySQL schema version %d is newer than this binary supports (%d)", row.Version, target)
		}
	}
	for _, source := range sources {
		if !applied[source.Version] {
			return fmt.Errorf("MySQL migration %d is pending, run 7link-im migrate", source.Version)
		}
	}
	return nil
}

// requireTLS encrypts and verifies connections to a MySQL server on another
// host unless the DSN chooses a tls mode itself or IM_MYSQL_TLS is "off".
// Credentials and conversations must not cross a network in clear text.
// Loopback and socket connections stay as they are.
func requireTLS(config *mysql.Config, mode string) error {
	switch mode {
	case "", "verify":
	case "off":
		return nil
	default:
		return errors.New("IM_MYSQL_TLS must be verify or off")
	}
	if config.TLSConfig != "" || config.TLS != nil || config.Net != "tcp" {
		remote := config.Net == "tcp" && !loopback(config.Addr)
		// "preferred" falls back to clear text, so an attacker on the path can force it.
		if (config.TLSConfig == "false" || config.TLSConfig == "preferred") && remote {
			return errors.New("IM_MYSQL_DSN allows clear text to a remote server; set IM_MYSQL_TLS=off to accept that")
		}
		// "skip-verify" encrypts to whoever answers, so the same attacker can read it.
		if (config.TLSConfig == "skip-verify" || config.TLS != nil && config.TLS.InsecureSkipVerify) && remote {
			return errors.New("IM_MYSQL_DSN skips verifying the remote server's certificate; set IM_MYSQL_TLS=off to accept that")
		}
		return nil
	}
	if loopback(config.Addr) {
		return nil
	}
	host, _, err := net.SplitHostPort(config.Addr)
	if err != nil {
		host = config.Addr
	}
	config.TLS = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	config.AllowFallbackToPlaintext = false
	return nil
}

func loopback(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
