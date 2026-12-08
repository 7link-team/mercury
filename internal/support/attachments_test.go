package support

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/pkg/guid"
)

type failingCleanupStore struct {
	AttachmentStore
	deleted []string
	failure error
}

func (s *failingCleanupStore) Delete(_ context.Context, id string) error {
	if s.failure != nil {
		return s.failure
	}
	s.deleted = append(s.deleted, id)
	return nil
}

func TestAttachmentCleanupMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx := context.Background()
	if err := storage.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := New(db)
	objects := &failingCleanupStore{failure: errors.New("temporarily unavailable")}
	service.ConfigureAttachments(objects)
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	service.SetIDSource(runtime.IDs)
	first, err := service.nextBusinessID()
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.nextBusinessID()
	if err != nil {
		t.Fatal(err)
	}
	tenantID, err := service.nextBusinessID()
	if err != nil {
		t.Fatal(err)
	}
	legacyKey := rand.Text()
	for index, id := range []guid.ID{first, second} {
		var objectKey any
		if index == 0 {
			objectKey = legacyKey
		}
		_, err := db.ExecContext(ctx, `INSERT INTO conversation_attachments
			(object_id, legacy_object_key, tenant_id, conversation_id, file_name, kind, media_type, size_bytes, digest, created_at)
			VALUES (?, ?, ?, ?, 'pending', 'file', 'application/octet-stream', 1, UNHEX(REPEAT('00', 32)),
                TIMESTAMPADD(DAY, ?, '1971-01-01 00:00:00'))`, id, objectKey, tenantID, rand.Text(), index)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer db.ExecContext(ctx, "DELETE FROM conversation_attachments WHERE object_id IN (?, ?)", first, second)
	if found, err := service.cleanAttachment(ctx); !found || !errors.Is(err, objects.failure) {
		t.Fatalf("wanted retriable storage error, got %v, %v", found, err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var locked string
	if err := tx.QueryRowContext(ctx, "SELECT object_id FROM conversation_attachments WHERE object_id = ? FOR UPDATE", first).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	objects.failure = nil
	if found, err := service.cleanAttachment(ctx); !found || err != nil {
		t.Fatalf("wanted cleanup to skip the locked object, got %v, %v", found, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if found, err := service.cleanAttachment(ctx); !found || err != nil {
		t.Fatalf("wanted cleanup to retry the first object, got %v, %v", found, err)
	}
	if len(objects.deleted) != 2 || objects.deleted[0] != second.String() || objects.deleted[1] != legacyKey {
		t.Fatalf("unexpected deletion order: %v", objects.deleted)
	}
	var remaining int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversation_attachments WHERE object_id IN (?, ?)", first, second).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("staging rows after cleanup: %d, %v", remaining, err)
	}
}
