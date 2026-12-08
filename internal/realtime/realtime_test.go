package realtime

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/centrifugal/centrifuge"
	"github.com/gorilla/websocket"
)

func TestRecheckAt(t *testing.T) {
	deadline := time.Now().Add(10 * time.Second)
	if got := recheckAt(deadline); got != deadline.Unix() {
		t.Fatalf("recheck at %d, want %d", got, deadline.Unix())
	}
	if got := recheckAt(time.Now().Add(time.Hour)); got > time.Now().Add(30*time.Second).Unix() {
		t.Fatalf("recheck scheduled too late: %d", got)
	}
}

func TestBrokerRejectsInvalidRedisAddress(t *testing.T) {
	broker, err := Open("redis://[", "test", nil)
	if err == nil {
		_ = broker.Close(t.Context())
		t.Fatal("invalid Redis address was accepted")
	}
}

func TestBrokerRedisDispatch(t *testing.T) {
	address := os.Getenv("IM_TEST_REDIS_URL")
	if address == "" {
		t.Skip("IM_TEST_REDIS_URL is unset")
	}
	broker, err := Open(address, "broker-test-"+time.Now().Format("20060102150405.000000000"), func(_ context.Context, token string) (Identity, error) {
		if token != "test-token" {
			return Identity{}, centrifuge.ErrorUnauthorized
		}
		return Identity{UserID: "visitor", ExpiresAt: time.Now().Add(time.Minute), Channels: []string{"test:room"}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close(context.Background())
	if err := broker.Probe(t.Context()); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := broker.Probe(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled probe returned %v", err)
	}

	server := httptest.NewServer(broker.Handler())
	defer server.Close()
	connect := func(token string) (*websocket.Conn, string) {
		t.Helper()
		client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
		if err := client.WriteJSON(map[string]any{"id": 1, "connect": map[string]string{"token": token}}); err != nil {
			t.Fatal(err)
		}
		_, reply, err := client.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		return client, string(reply)
	}
	denied, reply := connect("invalid")
	_ = denied.Close()
	if !strings.Contains(reply, `"error"`) {
		t.Fatalf("expected authorization error, got %s", reply)
	}
	client, reply := connect("test-token")
	defer client.Close()
	if !strings.Contains(reply, `"test:room"`) || broker.Connections() != 1 {
		t.Fatalf("missing server subscription or connection: %s", reply)
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	query := "SELECT id, channel_name FROM realtime_outbox"
	mock.ExpectBegin().WillReturnError(errors.New("cannot start transaction"))
	if found, err := broker.dispatchBatch(t.Context(), db); err == nil || found {
		t.Fatalf("failed begin got found=%v err=%v", found, err)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(query).WithArgs(32).WillReturnError(errors.New("cannot read outbox"))
	mock.ExpectRollback()
	if found, err := broker.dispatchBatch(t.Context(), db); err == nil || found {
		t.Fatalf("failed query got found=%v err=%v", found, err)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(query).WithArgs(32).WillReturnRows(sqlmock.NewRows([]string{"id", "channel_name"}).AddRow(1, "test:room").AddRow(4, "test:room"))
	mock.ExpectExec("DELETE FROM realtime_outbox").WithArgs(int64(1), int64(4)).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if found, err := broker.dispatchBatch(t.Context(), db); err != nil || !found {
		t.Fatalf("dispatch got found=%v err=%v", found, err)
	}
	received := 0
	for received < 2 {
		_, event, err := client.ReadMessage()
		if err != nil {
			t.Fatalf("client received %s, %v", event, err)
		}
		received += strings.Count(string(event), `"type":"sync"`)
	}
	if received != 2 {
		t.Fatalf("client received %d sync signals, want 2", received)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(query).WithArgs(32).WillReturnRows(sqlmock.NewRows([]string{"id", "channel_name"}))
	mock.ExpectRollback()
	if found, err := broker.dispatchBatch(t.Context(), db); err != nil || found {
		t.Fatalf("empty queue got found=%v err=%v", found, err)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(query).WithArgs(32).WillReturnRows(sqlmock.NewRows([]string{"id", "channel_name"}).AddRow(2, "test:room"))
	mock.ExpectExec("DELETE FROM realtime_outbox").WithArgs(int64(2)).WillReturnError(errors.New("database unavailable"))
	mock.ExpectRollback()
	if found, err := broker.dispatchBatch(t.Context(), db); err == nil || !found {
		t.Fatalf("failed delete got found=%v err=%v", found, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(query).WithArgs(32).WillReturnRows(sqlmock.NewRows([]string{"id", "channel_name"}).AddRow(3, "test:room"))
	mock.ExpectExec("DELETE FROM realtime_outbox").WithArgs(int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	workerCtx, stopWorker := context.WithTimeout(t.Context(), 5*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		broker.Dispatch(workerCtx, db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	defer func() {
		stopWorker()
		<-done
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for mock.ExpectationsWereMet() != nil {
		select {
		case <-ticker.C:
		case <-workerCtx.Done():
			t.Fatal("dispatch worker did not commit the outbox row")
		}
	}
}

func TestBrokerRedisRefresh(t *testing.T) {
	address := os.Getenv("IM_TEST_REDIS_URL")
	if address == "" {
		t.Skip("IM_TEST_REDIS_URL is unset")
	}
	var checks atomic.Int32
	renewed := make(chan struct{})
	broker, err := Open(address, "refresh-test-"+time.Now().Format("20060102150405.000000000"), func(_ context.Context, token string) (Identity, error) {
		if token != "original-token" {
			return Identity{}, centrifuge.ErrorUnauthorized
		}
		switch checks.Add(1) {
		case 2:
			close(renewed)
		case 3:
			return Identity{UserID: "different-visitor", ExpiresAt: time.Now().Add(time.Minute)}, nil
		}
		return Identity{UserID: "visitor", ExpiresAt: time.Now().Add(2 * time.Second)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close(context.Background())
	server := httptest.NewServer(broker.Handler())
	defer server.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetReadDeadline(time.Now().Add(12 * time.Second))
	if err := client.WriteJSON(map[string]any{"id": 1, "connect": map[string]string{"token": "original-token"}}); err != nil {
		t.Fatal(err)
	}
	_, reply, err := client.ReadMessage()
	if err != nil || !strings.Contains(string(reply), `"connect"`) {
		t.Fatalf("connection failed: %s, %v", reply, err)
	}
	select {
	case <-renewed:
	case <-time.After(8 * time.Second):
		t.Fatal("broker did not revalidate the original token")
	}
	for {
		_, _, err := client.ReadMessage()
		if err == nil {
			continue
		}
		var closed *websocket.CloseError
		if !errors.As(err, &closed) || closed.Code != int(centrifuge.DisconnectExpired.Code) {
			t.Fatalf("identity change closed connection with %v", err)
		}
		break
	}
	if got := checks.Load(); got != 3 {
		t.Fatalf("got %d identity checks, want 3", got)
	}
}
