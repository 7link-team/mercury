package wuid

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"sevenlink.im/internal/infra/dlock"
	goosex "sevenlink.im/pkg/extension/goose"
	gormx "sevenlink.im/pkg/extension/gorm"
)

const testPrefix = "wuid_fixture_"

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
	const cleanup = "DROP TABLE IF EXISTS wuid_fixture_worker_ids, wuid_fixture_goose_wuid, wuid_fixture_dlocks, wuid_fixture_goose_dlock"
	_, err = sqlDB.ExecContext(t.Context(), cleanup)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := sqlDB.ExecContext(context.Background(), cleanup)
		require.NoError(t, err)
	})

	for _, source := range []goosex.Source{
		(&dlock.Module{}).MigrationSource(),
		(&Module{}).MigrationSource(),
	} {
		source.Prefix = testPrefix
		require.NoError(t, goosex.Migrate(t.Context(), sqlDB, source, db.Dialector.Name()))
	}
	return db
}

func TestMigrationCreatesPrefixedTables(t *testing.T) {
	db := newPrefixedDB(t)
	for _, table := range []string{"worker_ids", "goose_wuid", "dlocks", "goose_dlock"} {
		assert.True(t, db.Migrator().HasTable(testPrefix+table), "%s must be prefixed", table)
	}
}

// TestWorkerLifecycleAgainstPrefixedSchema exercises the whole chain against a
// prefixed schema: the allocation lock, the reclaim scan, the insert, the
// deadline update, renewal, and release.
func TestWorkerLifecycleAgainstPrefixedSchema(t *testing.T) {
	t.Setenv(EnvKey, "")
	db := newPrefixedDB(t)

	first, err := Open(t.Context(), db, WithLease(time.Minute), WithTablePrefix(testPrefix))
	require.NoError(t, err)
	assert.Equal(t, uint16(0), first.ID())

	second, err := Open(t.Context(), db, WithLease(time.Minute), WithTablePrefix(testPrefix))
	require.NoError(t, err)
	assert.Equal(t, uint16(1), second.ID(), "allocation must see the first worker's row")

	require.NoError(t, first.renew(t.Context()))
	require.NoError(t, first.Close(context.Background()))
	require.NoError(t, second.Close(context.Background()))

	// The released ID is reusable, which only works if the reclaim scan also
	// reads the prefixed table.
	third, err := Open(t.Context(), db, WithLease(time.Minute), WithTablePrefix(testPrefix))
	require.NoError(t, err)
	assert.Equal(t, uint16(0), third.ID())
	require.NoError(t, third.Close(context.Background()))
}
