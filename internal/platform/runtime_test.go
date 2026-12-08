package platform_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"sevenlink.im/internal/infra/dlock"
	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
)

func TestMySQLPlatformRuntime(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	t.Setenv("WUID", "")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err := storage.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	first, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	firstID, err := first.IDs.Next()
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := second.IDs.Next()
	if err != nil {
		t.Fatal(err)
	}
	if firstID <= 0 || secondID <= 0 || uint16(firstID) == uint16(secondID) {
		t.Fatal("two active Sonyflake generators must have distinct worker IDs")
	}

	gormDB, err := gorm.Open(mysql.New(mysql.Config{Conn: db}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	firstLocker := dlock.NewLocker(gormDB)
	secondLocker := dlock.NewLocker(gormDB)
	name := "mercury:test:" + time.Now().UTC().Format(time.RFC3339Nano)
	held, err := firstLocker.TryLock(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock(ctx)
	if _, err := secondLocker.TryLock(ctx, name); !errors.Is(err, dlock.ErrNotAcquired) {
		t.Fatalf("contended lock returned %v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE dlocks SET expires_at = 0 WHERE name = ?", name); err != nil {
		t.Fatal(err)
	}
	takeover, err := secondLocker.TryLock(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer takeover.Unlock(ctx)
	if err := held.Unlock(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := firstLocker.TryLock(ctx, name); !errors.Is(err, dlock.ErrNotAcquired) {
		t.Fatalf("stale unlock released the new owner's lease: %v", err)
	}
}
