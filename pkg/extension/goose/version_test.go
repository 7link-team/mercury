package goosex

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var versionMigrations = fstest.MapFS{
	"sql/mysql/00001_widgets.sql": {Data: []byte(`-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE version_fixture_widgets (id INTEGER NOT NULL PRIMARY KEY);

-- +goose Down
DROP TABLE version_fixture_widgets;
`)},
	"sql/mysql/00002_gadgets.sql": {Data: []byte(`-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE version_fixture_gadgets (id INTEGER NOT NULL PRIMARY KEY);

-- +goose Down
DROP TABLE version_fixture_gadgets;
`)},
}

func openVersionDB(t *testing.T) *gorm.DB {
	t.Helper()
	pool := openMySQL(t)
	const cleanup = "DROP TABLE IF EXISTS version_fixture_widgets, version_fixture_gadgets, version_fixture_after_probe, goose_version_fixture, test_goose_version_fixture"
	_, err := pool.ExecContext(t.Context(), cleanup)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := pool.ExecContext(context.Background(), cleanup)
		if err != nil && err.Error() != "sql: database is closed" {
			t.Error(err)
		}
	})
	gormDB, err := gorm.Open(mysql.New(mysql.Config{Conn: pool}), &gorm.Config{})
	require.NoError(t, err)
	db, err := gormDB.DB()
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return gormDB
}

func TestCurrentVersionFollowsThePrefixedStream(t *testing.T) {
	gormDB := openVersionDB(t)
	db, err := gormDB.DB()
	require.NoError(t, err)
	source := Source{FS: versionMigrations, TableName: "goose_version_fixture", Prefix: "test_"}

	version, err := CurrentVersion(t.Context(), gormDB, source)
	require.NoError(t, err)
	assert.Zero(t, version, "a stream without a version table was never installed")

	require.NoError(t, MigrateUpTo(t.Context(), db, source, "mysql", 1))
	version, err = CurrentVersion(t.Context(), gormDB, source)
	require.NoError(t, err)
	assert.Equal(t, int64(1), version)

	require.NoError(t, Migrate(t.Context(), db, source, "mysql"))
	version, err = CurrentVersion(t.Context(), gormDB, source)
	require.NoError(t, err)
	assert.Equal(t, int64(2), version)

	require.NoError(t, MigrateDownTo(t.Context(), db, source, "mysql", 0))
	version, err = CurrentVersion(t.Context(), gormDB, source)
	require.NoError(t, err)
	assert.Zero(t, version, "an installed stream rolled back to nothing reports 0")

	other, err := CurrentVersion(t.Context(), gormDB, Source{TableName: "goose_version_fixture"})
	require.NoError(t, err)
	assert.Zero(t, other, "the unprefixed stream is a different table")
}

func TestCurrentVersionSkipsVersionsWhoseLatestRowIsARollback(t *testing.T) {
	gormDB := openVersionDB(t)
	db, err := gormDB.DB()
	require.NoError(t, err)
	source := Source{FS: versionMigrations, TableName: "goose_version_fixture"}
	require.NoError(t, Migrate(t.Context(), db, source, "mysql"))

	// Older goose recorded a rollback as a new row rather than deleting one.
	require.NoError(t, gormDB.Exec("INSERT INTO goose_version_fixture (version_id, is_applied) VALUES (?, ?)", 2, false).Error)
	version, err := CurrentVersion(t.Context(), gormDB, source)
	require.NoError(t, err)
	assert.Equal(t, int64(1), version)
}

func TestCurrentVersionReadsInsideTheCallersTransaction(t *testing.T) {
	gormDB := openVersionDB(t)
	source := Source{FS: versionMigrations, TableName: "goose_version_fixture"}
	require.NoError(t, gormDB.Transaction(func(tx *gorm.DB) error {
		version, err := CurrentVersion(t.Context(), tx, source)
		require.NoError(t, err)
		assert.Zero(t, version)
		// The transaction must still be usable after probing a missing table.
		return tx.Exec("CREATE TABLE version_fixture_after_probe (id INTEGER)").Error
	}))
}

func TestCurrentVersionPropagatesFailures(t *testing.T) {
	source := Source{TableName: "goose_version_fixture"}
	_, err := CurrentVersion(t.Context(), nil, source)
	assert.ErrorContains(t, err, "nil database")
	_, err = CurrentVersion(t.Context(), openVersionDB(t), Source{TableName: "goose;drop"})
	assert.ErrorContains(t, err, "invalid version table")
	_, err = CurrentVersion(t.Context(), openVersionDB(t), Source{TableName: "goose_version_fixture", Prefix: "Bad-"})
	assert.Error(t, err)

	closed := openVersionDB(t)
	db, err := closed.DB()
	require.NoError(t, err)
	require.NoError(t, db.Close())
	_, err = CurrentVersion(t.Context(), closed, source)
	assert.ErrorContains(t, err, "list tables", "a failed lookup must not read as a never-installed stream")
}
