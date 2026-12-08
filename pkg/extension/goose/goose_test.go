package goosex

import (
	"context"
	"database/sql"
	"testing"
	"testing/fstest"

	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
)

var testMigrations = fstest.MapFS{
	"sql/mysql/00001_widgets.sql": {Data: []byte(`-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE goose_fixture_widgets (
    id   INTEGER NOT NULL PRIMARY KEY,
    name TEXT    NOT NULL
);

-- +goose Down
DROP TABLE goose_fixture_widgets;
`)},
}

func openMySQL(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	cfg, err := mysql.ParseDSN(dsn)
	require.NoError(t, err)
	cfg.ParseTime = true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestMigrationsMySQL(t *testing.T) {
	ctx := t.Context()
	db := openMySQL(t)
	root := testMigrations
	const versionTable = "goose_widgets_mysql"
	resetMigrationsFixture(t, db, versionTable)
	source := Source{FS: root, TableName: versionTable}
	status, err := Inspect(ctx, db, source, "mysql")
	require.NoError(t, err)
	assert.Equal(t, Status{
		Target:   1,
		State:    StatePending,
		Embedded: []int64{1},
		Applied:  []int64{},
		Pending:  []int64{1},
		Unknown:  []int64{},
	}, status)

	upToDate, err := UpToDate(ctx, db, source, "mysql")
	require.NoError(t, err)
	assert.False(t, upToDate, "fresh database must not be up to date")

	require.NoError(t, Migrate(ctx, db, source, "mysql"))
	status, err = Inspect(ctx, db, source, "mysql")
	require.NoError(t, err)
	assert.Equal(t, StateClean, status.State)
	assert.Equal(t, int64(1), status.Current)
	assert.Equal(t, []int64{1}, status.Applied)
	_, err = db.ExecContext(ctx, `INSERT INTO goose_fixture_widgets (id, name) VALUES (1, 'first')`)
	require.NoError(t, err)
	assert.Equal(t, 1, widgetCount(t, ctx, db))

	// A second run must preserve both the schema and existing data.
	require.NoError(t, Migrate(ctx, db, source, "mysql"))
	assert.Equal(t, 1, widgetCount(t, ctx, db))
	upToDate, err = UpToDate(ctx, db, source, "mysql")
	require.NoError(t, err)
	assert.True(t, upToDate)

	require.NoError(t, MigrateDown(ctx, db, source, "mysql"))
	assertWidgetsTableMissing(t, ctx, db)
	upToDate, err = UpToDate(ctx, db, source, "mysql")
	require.NoError(t, err)
	assert.False(t, upToDate)

	require.NoError(t, MigrateUpTo(ctx, db, source, "mysql", 1))
	require.NoError(t, MigrateDownTo(ctx, db, source, "mysql", 0))
	require.NoError(t, MigrateDownTo(ctx, db, source, "mysql", 0))
	assertWidgetsTableMissing(t, ctx, db)

	require.NoError(t, MigrateUp(ctx, db, source, "mysql"))
	assert.ErrorContains(t, MigrateUpTo(ctx, db, source, "mysql", 0), "lower version")
	assert.ErrorContains(t, MigrateUpTo(ctx, db, source, "mysql", 2), "exceeds embedded")
	assert.ErrorContains(t, MigrateDownTo(ctx, db, source, "mysql", 2), "higher version")
	assert.ErrorContains(t, MigrateDownTo(ctx, db, source, "mysql", -1), "cannot be negative")
}

func TestInspectDetectsDatabaseAheadOfEmbeddedMigrations(t *testing.T) {
	db := openMySQL(t)
	root := testMigrations
	const versionTable = "goose_widgets_ahead"
	resetMigrationsFixture(t, db, versionTable)
	source := Source{FS: root, TableName: versionTable}
	require.NoError(t, Migrate(t.Context(), db, source, "mysql"))
	_, err := db.ExecContext(t.Context(),
		"INSERT INTO "+versionTable+" (version_id, is_applied) VALUES (?, ?)", 2, true,
	)
	require.NoError(t, err)

	status, err := Inspect(t.Context(), db, source, "mysql")
	require.NoError(t, err)
	assert.Equal(t, StateAhead, status.State)
	assert.Equal(t, int64(2), status.Current)
	assert.Equal(t, int64(1), status.Target)
	assert.Equal(t, []int64{2}, status.Unknown)
	assert.ErrorContains(t, Migrate(t.Context(), db, source, "mysql"), "unavailable in embedded SQL")

	upToDate, err := UpToDate(t.Context(), db, source, "mysql")
	require.NoError(t, err)
	assert.False(t, upToDate)
}

func resetMigrationsFixture(t *testing.T, db *sql.DB, versionTable string) {
	t.Helper()
	query := "DROP TABLE IF EXISTS goose_fixture_widgets, " + versionTable
	_, err := db.ExecContext(t.Context(), query)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.ExecContext(context.Background(), query)
		require.NoError(t, err)
	})
}

func widgetCount(t *testing.T, ctx context.Context, db *sql.DB) int {
	t.Helper()
	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM goose_fixture_widgets`).Scan(&count))
	return count
}

func assertWidgetsTableMissing(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	_, err := db.ExecContext(ctx, `INSERT INTO goose_fixture_widgets (id, name) VALUES (2, 'missing')`)
	assert.Error(t, err)
}

func TestMigrateRejectsUnsupportedDialect(t *testing.T) {
	err := Migrate(t.Context(), nil, Source{FS: testMigrations, TableName: "goose_bad_dialect"}, "oracle")
	assert.Error(t, err)
}

func TestResolveDialect(t *testing.T) {
	for _, dialect := range []string{"mysql", " MYSQL "} {
		_, subdir, err := ResolveDialect(dialect)
		require.NoError(t, err, "dialect %q", dialect)
		assert.NotEmpty(t, subdir)
	}
	for _, dialect := range []string{"sqlite", "postgres", "oracle"} {
		_, _, err := ResolveDialect(dialect)
		assert.Error(t, err)
	}
}

func TestMigrationFailuresArePropagated(t *testing.T) {
	db := openMySQL(t)
	require.NoError(t, db.Close())
	root := testMigrations

	assert.Error(t, Migrate(t.Context(), db, Source{FS: root, TableName: "goose_closed_migrate"}, "mysql"))
	assert.Error(t, MigrateUp(t.Context(), db, Source{FS: root, TableName: "goose_closed_up"}, "mysql"))
	assert.Error(t, MigrateUpTo(t.Context(), db, Source{FS: root, TableName: "goose_closed_up_to"}, "mysql", 1))
	assert.Error(t, MigrateDown(t.Context(), db, Source{FS: root, TableName: "goose_closed_down"}, "mysql"))
	assert.Error(t, MigrateDownTo(t.Context(), db, Source{FS: root, TableName: "goose_closed_down_to"}, "mysql", 0))

	empty := fstest.MapFS{"unrelated.txt": {Data: []byte("value")}}
	_, err := newProvider(db, Source{FS: empty, TableName: "goose_missing_fs"}, "mysql")
	assert.ErrorContains(t, err, "create provider")
}

func TestValidateStatusRejectsDivergedHistory(t *testing.T) {
	err := ValidateStatus(Status{
		Current: 2,
		Target:  2,
		Pending: []int64{1},
	})
	assert.ErrorContains(t, err, "embedded and applied migrations diverge")
	assert.NoError(t, ValidateStatus(Status{Current: 1, Target: 2, Pending: []int64{2}}))
}
