package httpserver

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestPublicRateMySQL(t *testing.T) {
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	if err := storage.Migrate(context.Background(), dsn); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var ready atomic.Bool
	first, second := handler(&ready, support.New(db)), handler(&ready, support.New(db))
	randomByte := make([]byte, 4)
	rand.Read(randomByte)
	source := fmt.Sprintf("[2001:db8::%x:%x]:1234", uint16(randomByte[0])<<8|uint16(randomByte[1]), uint16(randomByte[2])<<8|uint16(randomByte[3]))
	for i := range 31 {
		node := first
		if i%2 == 0 {
			node = second
		}
		request := httptest.NewRequest("POST", "/v1/tenants/missing-tenant-for-limit/guest-sessions", nil)
		request.RemoteAddr = source
		request.Header.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i+1))
		recorder := httptest.NewRecorder()
		node.ServeHTTP(recorder, request)
		if i < 30 && recorder.Code != 404 {
			t.Fatalf("attempt %d got %d: %s", i, recorder.Code, recorder.Body)
		}
		if i == 30 && (recorder.Code != 429 || recorder.Header().Get("Retry-After") == "") {
			t.Fatalf("shared limit result: %d %s", recorder.Code, recorder.Body)
		}
	}
}
