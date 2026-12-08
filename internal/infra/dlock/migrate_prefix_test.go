package dlock

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	goosex "sevenlink.im/pkg/extension/goose"
	gormx "sevenlink.im/pkg/extension/gorm"
)

const testPrefix = "dlock_fixture_"

// newPrefixedDB isolates migration fixtures from the service tables.
func newPrefixedDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	db, err := (gormx.Datasource{Type: "mysql", DSN: dsn}).Open(t.Context())
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	const cleanup = "DROP TABLE IF EXISTS dlock_fixture_dlocks, dlock_fixture_goose_dlock"
	_, err = sqlDB.ExecContext(t.Context(), cleanup)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := sqlDB.ExecContext(context.Background(), cleanup)
		require.NoError(t, err)
	})

	source := (&Module{}).MigrationSource()
	source.Prefix = testPrefix
	require.NoError(t, goosex.Migrate(t.Context(), sqlDB, source, db.Dialector.Name()))
	return db
}

func TestMigrationCreatesPrefixedTables(t *testing.T) {
	db := newPrefixedDB(t)
	assert.True(t, db.Migrator().HasTable(testPrefix+"dlocks"), "prefixed table must exist")
	assert.True(t, db.Migrator().HasTable(testPrefix+"goose_dlock"), "version table must be prefixed too")
}

func TestLockLifecycleAgainstPrefixedSchema(t *testing.T) {
	db := newPrefixedDB(t)
	locker := NewLocker(db, WithTablePrefix(testPrefix))

	// Every statement the locker issues runs here: acquire, contend, refresh,
	// release.
	first, err := locker.TryLock(t.Context(), "job")
	require.NoError(t, err)

	_, err = locker.TryLock(t.Context(), "job")
	require.ErrorIs(t, err, ErrNotAcquired)

	require.NoError(t, first.Refresh(t.Context()))
	require.NoError(t, first.Unlock(context.Background()))

	second, err := locker.TryLock(t.Context(), "job")
	require.NoError(t, err)
	require.NoError(t, second.Unlock(context.Background()))
}

func TestInvalidPrefixIsRejectedBeforeReachingDDL(t *testing.T) {
	for _, prefix := range []string{"WP_", "wp-", "1wp", "wp_;drop table x;--", "wp_'"} {
		assert.Error(t, goosex.ValidatePrefix(prefix), "must reject %q", prefix)
	}
	for _, prefix := range []string{"", "wp_", "tenant_a", "t1"} {
		assert.NoError(t, goosex.ValidatePrefix(prefix), "must accept %q", prefix)
	}
}
