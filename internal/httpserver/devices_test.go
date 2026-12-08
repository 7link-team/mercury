package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

type testPushProvider func(string, support.PushNotification) support.PushResult

func (p testPushProvider) Send(_ context.Context, token string, notice support.PushNotification) support.PushResult {
	return p(token, notice)
}

func TestPushDevicesMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx := t.Context()
	if err := storage.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	service := newMySQLSupport(t, db)
	slug := strings.ToLower(rand.Text())
	a, err := service.Provision(ctx, slug, "First tenant")
	if err != nil {
		t.Fatal(err)
	}
	b, err := service.Provision(ctx, strings.ToLower(rand.Text()), "Second tenant")
	if err != nil {
		t.Fatal(err)
	}
	api := handler(&atomic.Bool{}, service)
	request := func(method, path, session, body string, want int) {
		t.Helper()
		response := chatRequest(api, method, path, session, body)
		if response.Code != want || strings.Contains(response.Body.String(), "SensitiveTestToken") {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body)
		}
	}
	const path = "/v1/devices/test-device/fcm"
	token := "SensitiveTestToken" + rand.Text()
	body := `{"token":"` + token + `"}`
	request("PUT", path, "", body, 401)
	request("PUT", path, a.Token, body, 200)
	request("PUT", path, a.Token, body, 200)
	request("PUT", path, b.Token, body, 409)
	request("DELETE", path, b.Token, "", 200)
	request("PUT", path, b.Token, body, 409)
	request("PUT", "/v1/devices/test-device/apns", a.Token, `{"token":"non-hexadecimal"}`, 400)
	guest, err := service.OpenGuest(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	var room support.Conversation
	created := chatRequest(api, "POST", "/v1/conversations", guest.Token, `{"request_key":"push-room","subject":"Push test"}`)
	if created.Code != 200 {
		t.Fatal(created.Body.String())
	}
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}
	roomPath := "/v1/conversations/" + room.ID.String()
	request("POST", roomPath+"/claim", a.Token, "", 200)
	type delivery struct {
		token  string
		notice support.PushNotification
	}
	notifications := make(chan delivery, 4)
	var attempts atomic.Int32
	invalidToken := "Invalid" + rand.Text()
	previousToken := "Previous" + rand.Text()
	rotatedToken := "Rotated" + rand.Text()
	const invalidPath = "/v1/devices/invalid-device/fcm"
	const rotatedPath = "/v1/devices/rotated-device/fcm"
	rotationStatus := make(chan int, 1)
	provider := testPushProvider(func(token string, notice support.PushNotification) support.PushResult {
		notifications <- delivery{token, notice}
		switch token {
		case invalidToken:
			return support.PushInvalidToken
		case previousToken:
			response := chatRequest(api, "PUT", rotatedPath, a.Token, `{"token":"`+rotatedToken+`"}`)
			rotationStatus <- response.Code
			return support.PushInvalidToken
		}
		if attempts.Add(1) == 1 {
			return support.PushRetry
		}
		return support.PushAccepted
	})
	service.ConfigurePush(nil, provider)
	for range 2 {
		request("POST", roomPath+"/messages", guest.Token, `{"request_key":"push-message","body":"private body"}`, 200)
	}
	request("PUT", path, a.Token, body, 200)
	otherWorker := support.New(db)
	otherWorker.ConfigurePush(nil, provider)
	work, stop := context.WithCancel(ctx)
	done := make(chan struct{}, 2)
	for _, worker := range []*support.Service{service, otherWorker} {
		go func() { worker.DeliverPush(work, slog.Default()); done <- struct{}{} }()
	}
	defer func() { stop(); <-done; <-done }()
	for range 2 {
		select {
		case got := <-notifications:
			if got.token != token || got.notice.ConversationID != room.ID ||
				got.notice.Sequence != 1 || got.notice.ExpiresAt.Before(time.Now()) {
				t.Fatalf("unexpected push: %+v", got.notice)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("push attempt timed out")
		}
	}
	request("DELETE", path, a.Token, "", 200)
	request("PUT", invalidPath, a.Token, `{"token":"`+invalidToken+`"}`, 200)
	request("PUT", rotatedPath, a.Token, `{"token":"`+previousToken+`"}`, 200)
	request("POST", roomPath+"/messages", guest.Token, `{"request_key":"invalid-devices","body":"Check device cleanup"}`, 200)
	seen := make(map[string]bool)
	for range 2 {
		select {
		case got := <-notifications:
			if got.notice.Sequence != 2 || seen[got.token] {
				t.Fatalf("unexpected provider attempt for sequence %d", got.notice.Sequence)
			}
			seen[got.token] = true
		case <-time.After(10 * time.Second):
			t.Fatal("device cleanup attempt timed out")
		}
	}
	if !seen[invalidToken] || !seen[previousToken] {
		t.Fatal("provider did not receive both original tokens")
	}
	select {
	case status := <-rotationStatus:
		if status != 200 {
			t.Fatalf("token rotation returned HTTP %d", status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("token rotation timed out")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var pending int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM push_outbox WHERE conversation_id = ? AND message_seq = 2", room.ID).Scan(&pending); err != nil {
			t.Fatal(err)
		}
		if pending == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("invalid-token deliveries left %d queued rows", pending)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, check := range []struct {
		token string
		want  int
	}{{invalidToken, 0}, {previousToken, 0}, {rotatedToken, 1}} {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM push_devices WHERE device_token = ?", check.token).Scan(&count); err != nil || count != check.want {
			t.Fatalf("device count %d, want %d: %v", count, check.want, err)
		}
	}
	request("POST", "/v1/session/logout", a.Token, "", 200)
	request("PUT", path, a.Token, body, 401)
	request("PUT", path, b.Token, body, 200)
	request("DELETE", path, b.Token, "", 200)

	var remaining int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM push_devices WHERE device_token = ?", token).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("removed token remains stored: %d, %v", remaining, err)
	}
}
