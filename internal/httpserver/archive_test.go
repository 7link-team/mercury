package httpserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

type memoryArchives struct {
	sync.Mutex
	objects map[string][]byte
}

func (s *memoryArchives) PutArchive(_ context.Context, key string, data []byte) error {
	s.Lock()
	defer s.Unlock()
	s.objects[key] = bytes.Clone(data)
	return nil
}

func (s *memoryArchives) OpenArchive(_ context.Context, key string, _ int64) (io.ReadCloser, error) {
	s.Lock()
	defer s.Unlock()
	data, ok := s.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(bytes.Clone(data))), nil
}

func (s *memoryArchives) DeleteArchive(_ context.Context, key string) error {
	s.Lock()
	defer s.Unlock()
	delete(s.objects, key)
	return nil
}

// TestArchiveMySQL archives a closed conversation, reads it back through the
// API unchanged, refuses a damaged copy, and deletes it after retention.
func TestArchiveMySQL(t *testing.T) {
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
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	attachments := &memoryAttachments{objects: make(map[string][]byte)}
	archives := &memoryArchives{objects: make(map[string][]byte)}
	newService := func() *support.Service {
		chat := support.New(db)
		chat.SetIDSource(runtime.IDs)
		chat.ConfigureAttachments(attachments)
		chat.ConfigureArchive(archives)
		return chat
	}
	chat := newService()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	tenant := strings.ToLower(rand.Text())
	agent, err := chat.Provision(ctx, tenant, "Archive test")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := chat.OpenGuest(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	api := handler(&atomic.Bool{}, chat)
	request := func(api http.Handler, method, path, token, body string, status int) []byte {
		t.Helper()
		result := chatRequest(api, method, path, token, body)
		if result.Code != status {
			t.Fatalf("%s %s: got HTTP %d, want %d: %s", method, path, result.Code, status, result.Body.String())
		}
		return result.Body.Bytes()
	}
	var room support.Conversation
	if err := json.Unmarshal(request(api, "POST", "/v1/conversations", guest.Token, `{"request_key":"room","subject":"Archive me"}`, 200), &room); err != nil {
		t.Fatal(err)
	}
	base := "/v1/conversations/" + room.ID.String()
	request(api, "POST", base+"/messages", guest.Token, `{"request_key":"a","body":"Hello, I need help"}`, 200)
	request(api, "POST", base+"/claim", agent.Token, "", 200)
	request(api, "POST", base+"/messages", agent.Token, `{"request_key":"b","body":"Sure — what happened?"}`, 200)
	file := []byte("invoice contents")
	query := url.Values{"name": {"invoice.txt"}, "kind": {"file"}}
	upload := httptest.NewRequest(http.MethodPost, base+"/attachments?"+query.Encode(), bytes.NewReader(file))
	upload.Header.Set("Idempotency-Key", "file")
	upload.Header.Set("Authorization", "Bearer "+guest.Token)
	upload.Header.Set("Content-Type", "application/octet-stream")
	uploaded := httptest.NewRecorder()
	api.ServeHTTP(uploaded, upload)
	if uploaded.Code != 200 {
		t.Fatalf("upload: HTTP %d %s", uploaded.Code, uploaded.Body.String())
	}
	// A product card is message 4; replaying it is idempotent, changing it under the same key is not.
	card := `{"request_key":"card","card":{"template":"product","id":"sku-1","title":"Desk lamp","price":"RM 59.00",` +
		`"image":"https://cdn.example.com/lamp.jpg","url":"https://shop.example.com/p/1","fields":[{"label":"Colour","value":"Black"}]}}`
	var sent support.Message
	if err := json.Unmarshal(request(api, "POST", base+"/cards", guest.Token, card, 200), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Kind != "card" || sent.Card == nil || sent.Card.Title != "Desk lamp" || len(sent.Card.Fields) != 1 ||
		sent.Body != "Desk lamp\nRM 59.00\nColour: Black\nhttps://shop.example.com/p/1" {
		t.Fatalf("card message: %+v", sent)
	}
	request(api, "POST", base+"/cards", guest.Token, card, 200)
	request(api, "POST", base+"/cards", guest.Token, strings.Replace(card, "Desk lamp", "Floor lamp", 1), 409)
	for _, bad := range []string{
		strings.Replace(card, "https://cdn", "http://cdn", 1),
		strings.Replace(card, "https://shop", "javascript://shop", 1),
		strings.Replace(card, `"title":"Desk lamp"`, `"title":"Desk\u202elamp"`, 1),
		strings.Replace(card, `"template":"product"`, `"template":"order"`, 1),
	} {
		if code := chatRequest(api, "POST", base+"/cards", guest.Token, strings.Replace(bad, `"card","card"`, `"card-bad","card"`, 1)).Code; code < 400 || code >= 500 {
			t.Fatalf("invalid card accepted: %d %s", code, bad)
		}
	}
	request(api, "POST", base+"/close", agent.Token, "", 200)

	before := map[string][]byte{}
	pages := []string{base + "/messages", base + "/messages?after=1&limit=1", base + "/messages?after=3"}
	if page := request(api, "GET", base+"/messages?after=3", agent.Token, "", 200); !bytes.Contains(page, []byte(`"kind":"card"`)) {
		t.Fatalf("history without the card: %s", page)
	}
	for _, page := range pages {
		before[page+guest.Token] = request(api, "GET", page, guest.Token, "", 200)
		before[page+agent.Token] = request(api, "GET", page, agent.Token, "", 200)
	}

	// Make the conversation the oldest closed one so the first round takes it.
	if _, err := db.ExecContext(ctx, "UPDATE conversations SET closed_at = '1971-01-01' WHERE id = ?", room.ID); err != nil {
		t.Fatal(err)
	}
	archived := func() bool {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversation_archives WHERE conversation_id = ?", room.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count == 1
	}
	for round := 0; !archived(); round++ {
		done, err := chat.ArchiveRound(ctx, logger)
		if err != nil {
			t.Fatal(err)
		}
		if done == 0 || round > 50 {
			t.Fatal("the conversation was not archived")
		}
	}
	var rows int
	if err := db.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM messages WHERE conversation_id = ?) + (SELECT COUNT(*) FROM conversation_attachments WHERE conversation_id = ?)",
		room.ID, room.ID).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("archived rows remain: %d %v", rows, err)
	}

	for _, page := range pages {
		for _, token := range []string{guest.Token, agent.Token} {
			if got := request(api, "GET", page, token, "", 200); !bytes.Equal(got, before[page+token]) {
				t.Fatalf("%s changed after archiving:\n%s\n%s", page, before[page+token], got)
			}
		}
	}
	if got := request(api, "GET", base+"/attachments/3", guest.Token, "", 200); !bytes.Equal(got, file) {
		t.Fatalf("archived attachment: %q", got)
	}
	request(api, "GET", base+"/attachments/2", guest.Token, "", 404)
	// A closed conversation takes no new messages; a replay of an archived
	// message is refused too, since its row has left MySQL.
	request(api, "POST", base+"/messages", guest.Token, `{"request_key":"late","body":"Still there?"}`, 409)
	request(api, "POST", base+"/messages", guest.Token, `{"request_key":"a","body":"Hello, I need help"}`, 409)

	// A damaged copy is refused, never shown partly. A fresh service has no cache.
	key := tenantKey(t, db, room)
	archives.Lock()
	good := archives.objects[key]
	damaged := bytes.Clone(good)
	damaged[len(damaged)/2] ^= 0xff
	archives.objects[key] = damaged
	archives.Unlock()
	request(handler(&atomic.Bool{}, newService()), "GET", base+"/messages", guest.Token, "", 503)
	archives.Lock()
	archives.objects[key] = good
	archives.Unlock()

	// Retention off keeps everything; one month deletes the conversation,
	// its archive and its attachment objects.
	chat.ConfigureArchivePolicy(support.ArchivePolicy{HotDays: 90})
	if _, err := chat.RetentionRound(ctx, logger); err != nil {
		t.Fatal(err)
	}
	request(api, "GET", base+"/messages", guest.Token, "", 200)
	chat.ConfigureArchivePolicy(support.ArchivePolicy{HotDays: 90, RetentionMonths: 1})
	for round := 0; ; round++ {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversations WHERE id = ?", room.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == 0 {
			break
		}
		if round > 50 {
			t.Fatal("the conversation was not deleted")
		}
		if _, err := chat.RetentionRound(ctx, logger); err != nil {
			t.Fatal(err)
		}
	}
	request(api, "GET", base+"/messages", guest.Token, "", 404)
	archives.Lock()
	_, kept := archives.objects[key]
	archives.Unlock()
	attachments.Lock()
	leftover := len(attachments.objects)
	attachments.Unlock()
	var queued int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM object_deletions WHERE object_key = ?", key).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if kept || leftover != 0 || queued != 0 {
		t.Fatalf("objects remain after retention: archive %v, attachments %d, queued %d", kept, leftover, queued)
	}
	var run struct{ conversations, objects int }
	if err := db.QueryRowContext(ctx, "SELECT conversations, objects FROM retention_runs WHERE finished_at IS NOT NULL ORDER BY started_at DESC LIMIT 1").
		Scan(&run.conversations, &run.objects); err != nil {
		t.Fatal(err)
	}
	stats := chat.ArchiveStats()
	if stats.Archived < 1 || stats.PurgedConversations < 1 || stats.PurgedObjects < 2 {
		t.Fatalf("unexpected counters: %+v", stats)
	}
}

func tenantKey(t *testing.T, db *sql.DB, room support.Conversation) string {
	t.Helper()
	var key string
	if err := db.QueryRowContext(context.Background(), "SELECT object_key FROM conversation_archives WHERE conversation_id = ?", room.ID).Scan(&key); err != nil {
		t.Fatal(err)
	}
	return key
}
