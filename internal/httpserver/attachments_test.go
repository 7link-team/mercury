package httpserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"mime"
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

type memoryAttachments struct {
	sync.Mutex
	objects map[string][]byte
}

func (s *memoryAttachments) Put(_ context.Context, id string, data []byte) error {
	s.Lock()
	defer s.Unlock()
	s.objects[id] = bytes.Clone(data)
	return nil
}

func (s *memoryAttachments) Open(_ context.Context, id string, _ int) (io.ReadCloser, error) {
	s.Lock()
	defer s.Unlock()
	data, ok := s.objects[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *memoryAttachments) Delete(_ context.Context, id string) error {
	s.Lock()
	defer s.Unlock()
	delete(s.objects, id)
	return nil
}

func TestAttachmentsMySQL(t *testing.T) {
	testAttachments(t, &memoryAttachments{objects: make(map[string][]byte)})
}

func TestAttachmentsS3MySQL(t *testing.T) {
	endpoint := os.Getenv("IM_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("IM_TEST_S3_ENDPOINT is unset")
	}
	objects, err := storage.OpenObjects(endpoint, os.Getenv("IM_TEST_S3_BUCKET"), os.Getenv("IM_TEST_S3_REGION"),
		os.Getenv("IM_TEST_S3_ACCESS_KEY"), os.Getenv("IM_TEST_S3_SECRET_KEY"), "")
	if err != nil {
		t.Fatal(err)
	}
	testAttachments(t, objects)
}

func testAttachments(t *testing.T, objects support.AttachmentStore) {
	t.Helper()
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
	chat := support.New(db)
	chat.SetIDSource(runtime.IDs)
	chat.ConfigureAttachments(objects)
	tenant := strings.ToLower(rand.Text())
	provision := func(tenant string) support.Session {
		t.Helper()
		session, err := chat.Provision(ctx, tenant, "Attachment test")
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	owner, target, outside := provision(tenant), provision(tenant), provision(strings.ToLower(rand.Text()))
	guest, err := chat.OpenGuest(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	api := handler(&atomic.Bool{}, chat)
	check := func(result *httptest.ResponseRecorder, status int, out any) {
		t.Helper()
		if result.Code != status {
			t.Fatalf("got HTTP %d, want %d: %s", result.Code, status, result.Body.String()[:min(result.Body.Len(), 500)])
		}
		if out != nil {
			if err := json.Unmarshal(result.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	request := func(method, path, token, body string, status int, out any) {
		t.Helper()
		check(chatRequest(api, method, path, token, body), status, out)
	}
	var room support.Conversation
	request("POST", "/v1/conversations", guest.Token, `{"request_key":"room","subject":"Attachments"}`, 200, &room)
	base := "/v1/conversations/" + room.ID.String()
	t.Cleanup(func() {
		// Integration tests use a dedicated bucket and database. Remove this room's objects.
		cleanupDB, err := storage.Open(dsn)
		if err != nil {
			t.Error(err)
			return
		}
		defer cleanupDB.Close()
		rows, err := cleanupDB.QueryContext(ctx, "SELECT object_id FROM conversation_attachments WHERE conversation_id = ?", room.ID)
		if err != nil {
			t.Error(err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var objectID string
			if err := rows.Scan(&objectID); err != nil {
				t.Error(err)
				break
			}
			if err := objects.Delete(ctx, objectID); err != nil {
				t.Error(err)
			}
		}
		if err := rows.Err(); err != nil {
			t.Error(err)
		}
		if _, err := cleanupDB.ExecContext(ctx, "DELETE FROM conversation_attachments WHERE conversation_id = ?", room.ID); err != nil {
			t.Error(err)
		}
	})

	upload := func(token, key, name, kind string, data []byte) *httptest.ResponseRecorder {
		query := url.Values{"name": {name}, "kind": {kind}}
		req := httptest.NewRequest(http.MethodPost, base+"/attachments?"+query.Encode(), bytes.NewReader(data))
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/octet-stream")
		result := httptest.NewRecorder()
		api.ServeHTTP(result, req)
		return result
	}
	request("POST", base+"/messages", guest.Token, `{"request_key":"text-only","body":"Existing text"}`, 200, nil)
	bytesToSend := []byte("example file contents")
	const name = "资料-é.txt"
	check(upload(outside.Token, "x", name, "file", bytesToSend), 404, nil)
	check(upload(owner.Token, "x", name, "file", bytesToSend), 404, nil)
	check(upload(guest.Token, "x", "../file.txt", "file", bytesToSend), 400, nil)
	check(upload(guest.Token, "x", name, "voice", bytesToSend), 400, nil)
	check(upload(guest.Token, "x", name, "file", make([]byte, support.MaxAttachmentBytes+1)), 413, nil)
	request("POST", base+"/claim", owner.Token, "", 200, nil)

	var first, second support.Message
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- upload(guest.Token, "file", name, "file", bytesToSend) }()
	}
	check(<-results, 200, &first)
	check(<-results, 200, &second)
	if first.Sequence != 2 || second.Sequence != first.Sequence || first.Attachment == nil || first.Attachment.Name != name {
		t.Fatalf("unexpected idempotent responses: %+v %+v", first, second)
	}
	check(upload(guest.Token, "file", name, "file", []byte("different")), 409, nil)
	request("POST", base+"/messages", guest.Token, `{"request_key":"file","body":"Type changed"}`, 409, nil)
	voice := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x86, 0x81, 0x01}
	check(upload(owner.Token, "voice", "voice.webm", "voice", voice), 200, nil)

	download := func(token, sequence string, want []byte, disposition, mediaType, fileName string) {
		t.Helper()
		result := chatRequest(api, "GET", base+"/attachments/"+sequence, token, "")
		check(result, 200, nil)
		header, params, err := mime.ParseMediaType(result.Header().Get("Content-Disposition"))
		if err != nil || header != disposition || params["filename"] != fileName ||
			result.Header().Get("Cache-Control") != "no-store" ||
			result.Header().Get("X-Content-Type-Options") != "nosniff" ||
			result.Header().Get("Content-Type") != mediaType || !bytes.Equal(result.Body.Bytes(), want) {
			t.Fatalf("unexpected attachment response: %v %q", result.Header(), result.Body.Bytes())
		}
	}
	request("GET", base+"/attachments/2", "", "", 401, nil)
	request("GET", base+"/attachments/2", outside.Token, "", 404, nil)
	request("GET", base+"/attachments/1", owner.Token, "", 404, nil)
	download(owner.Token, "2", bytesToSend, "attachment", "application/octet-stream", name)
	download(guest.Token, "3", voice, "inline", "audio/webm", "voice.webm")
	var messages []support.Message
	request("GET", base+"/messages", guest.Token, "", 200, &messages)
	if len(messages) != 3 || messages[0].Body != "Existing text" || messages[0].Attachment != nil ||
		messages[1].Attachment == nil || messages[2].Attachment == nil || messages[2].Attachment.Kind != "voice" {
		t.Fatalf("unexpected message history: %+v", messages)
	}

	request("POST", base+"/transfer", owner.Token, `{"agent_id":"`+target.ActorID.String()+`"}`, 200, nil)
	request("GET", base+"/attachments/2", owner.Token, "", 404, nil)
	check(upload(owner.Token, "new", name, "file", bytesToSend), 404, nil)
	download(target.Token, "2", bytesToSend, "attachment", "application/octet-stream", name)
	request("POST", base+"/close", target.Token, "", 200, nil)
	check(upload(guest.Token, "closed", name, "file", bytesToSend), 409, nil)
	check(upload(guest.Token, "file", name, "file", bytesToSend), 200, nil)
	download(guest.Token, "2", bytesToSend, "attachment", "application/octet-stream", name)
}
