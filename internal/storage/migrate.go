package storage

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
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
	config, err := connectionConfig(dsn)
	if err != nil {
		return nil, err
	}
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, errors.New("unable to configure MySQL connection")
	}
	return pool(connector), nil
}

func pool(connector driver.Connector) *sql.DB {
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(32)
	db.SetMaxIdleConns(8)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db
}

func connectionConfig(dsn string) (*mysql.Config, error) {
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
	return config, nil
}

// Migration statements wait at most migrationLockWait for a table lock, then
// retry after migrationLockPause, up to migrationLockAttempts times. A pending
// ALTER makes every later query on its table wait behind it, so a long wait
// would stall normal traffic while an old transaction stays open; short waits
// with pauses let that traffic through between attempts. All attempts take
// about three and a half minutes, inside the five minutes a migration has.
var (
	migrationLockWait     = 5 * time.Second
	migrationLockPause    = 2 * time.Second
	migrationLockAttempts = 30
)

// openMigration opens the pool Migrate uses: every connection sets a short
// lock_wait_timeout, and statements that time out waiting for a lock retry.
func openMigration(dsn string) (*sql.DB, error) {
	config, err := connectionConfig(dsn)
	if err != nil {
		return nil, err
	}
	config.Params["lock_wait_timeout"] = strconv.Itoa(max(1, int(migrationLockWait/time.Second)))
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, errors.New("unable to configure MySQL connection")
	}
	return pool(lockRetryConnector{connector}), nil
}

func Migrate(ctx context.Context, dsn string) error {
	db, err := openMigration(dsn)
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

// lockRetryConnector runs a migration statement again when MySQL ends it with
// error 1205, a lock wait timeout. The statement changed nothing. It is run
// again outside a transaction, and for schema changes, which commit any open
// transaction before they wait; inside a transaction InnoDB may have rolled
// the whole transaction back, so the error is returned instead.
type lockRetryConnector struct{ driver.Connector }

func (c lockRetryConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &lockRetryConn{Conn: conn}, nil
}

// lockRetryConn forwards every interface the MySQL driver's connection has.
type lockRetryConn struct {
	driver.Conn
	inTx bool
}

func (c *lockRetryConn) retry(ctx context.Context, query string, run func() error) error {
	for attempt := 1; ; attempt++ {
		err := run()
		var mysqlErr *mysql.MySQLError
		if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1205 {
			return err
		}
		if c.inTx && !schemaChange(query) {
			return fmt.Errorf("a migration statement waited %s for a lock inside a transaction; end long-running transactions and migrate again: %w", migrationLockWait, err)
		}
		if attempt >= migrationLockAttempts {
			return fmt.Errorf("a migration statement waited %s for a table lock %d times; a long-running transaction holds the table, so end it and migrate again: %w",
				migrationLockWait, attempt, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(migrationLockPause):
		}
	}
}

func schemaChange(query string) bool {
	verb, _, _ := strings.Cut(strings.TrimSpace(query), " ")
	switch strings.ToUpper(verb) {
	case "ALTER", "CREATE", "DROP", "RENAME", "TRUNCATE":
		return true
	}
	return false
}

func (c *lockRetryConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (result driver.Result, err error) {
	execer, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	err = c.retry(ctx, query, func() (err error) {
		result, err = execer.ExecContext(ctx, query, args)
		return err
	})
	return result, err
}

func (c *lockRetryConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (rows driver.Rows, err error) {
	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	err = c.retry(ctx, query, func() (err error) {
		rows, err = queryer.QueryContext(ctx, query, args)
		return err
	})
	return rows, err
}

func (c *lockRetryConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	var stmt driver.Stmt
	err := c.retry(ctx, query, func() (err error) {
		if preparer, ok := c.Conn.(driver.ConnPrepareContext); ok {
			stmt, err = preparer.PrepareContext(ctx, query)
		} else {
			stmt, err = c.Conn.Prepare(query)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &lockRetryStmt{Stmt: stmt, conn: c, query: query}, nil
}

func (c *lockRetryConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	beginner, ok := c.Conn.(driver.ConnBeginTx)
	if !ok {
		return nil, errors.New("the MySQL driver does not support BeginTx")
	}
	tx, err := beginner.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	c.inTx = true
	return lockRetryTx{Tx: tx, conn: c}, nil
}

func (c *lockRetryConn) Ping(ctx context.Context) error {
	if pinger, ok := c.Conn.(driver.Pinger); ok {
		return pinger.Ping(ctx)
	}
	return nil
}

func (c *lockRetryConn) ResetSession(ctx context.Context) error {
	if resetter, ok := c.Conn.(driver.SessionResetter); ok {
		return resetter.ResetSession(ctx)
	}
	return nil
}

func (c *lockRetryConn) IsValid() bool {
	validator, ok := c.Conn.(driver.Validator)
	return !ok || validator.IsValid()
}

func (c *lockRetryConn) CheckNamedValue(value *driver.NamedValue) error {
	if checker, ok := c.Conn.(driver.NamedValueChecker); ok {
		return checker.CheckNamedValue(value)
	}
	return driver.ErrSkip
}

type lockRetryTx struct {
	driver.Tx
	conn *lockRetryConn
}

func (t lockRetryTx) Commit() error {
	t.conn.inTx = false
	return t.Tx.Commit()
}

func (t lockRetryTx) Rollback() error {
	t.conn.inTx = false
	return t.Tx.Rollback()
}

type lockRetryStmt struct {
	driver.Stmt
	conn  *lockRetryConn
	query string
}

func (s *lockRetryStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (result driver.Result, err error) {
	execer, ok := s.Stmt.(driver.StmtExecContext)
	if !ok {
		return nil, errors.New("the MySQL driver does not support StmtExecContext")
	}
	err = s.conn.retry(ctx, s.query, func() (err error) {
		result, err = execer.ExecContext(ctx, args)
		return err
	})
	return result, err
}

func (s *lockRetryStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (rows driver.Rows, err error) {
	queryer, ok := s.Stmt.(driver.StmtQueryContext)
	if !ok {
		return nil, errors.New("the MySQL driver does not support StmtQueryContext")
	}
	err = s.conn.retry(ctx, s.query, func() (err error) {
		rows, err = queryer.QueryContext(ctx, args)
		return err
	})
	return rows, err
}
