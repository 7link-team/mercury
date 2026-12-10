package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

// TestAbuseLimitsMySQL covers limits an anonymous attacker meets: guest
// quotas per session and per address, and sign-in attempts per account.
func TestAbuseLimitsMySQL(t *testing.T) {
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
	t.Cleanup(func() { _ = db.Close() })
	service := newMySQLSupport(t, db)
	quotas := support.DefaultGuestQuotas
	quotas.Conversations, quotas.AddressConversations = 2, 3
	service.SetGuestQuotas(quotas)
	slug := strings.ToLower(rand.Text())
	if err := service.BootstrapAdmin(ctx, slug, slug, "owner", "a sample testing password"); err != nil {
		t.Fatal(err)
	}
	// Counters live in the shared database for a minute, so every run uses its
	// own documentation-range networks: a rerun must not inherit them.
	prefix := make([]byte, 2)
	if _, err := rand.Read(prefix); err != nil {
		t.Fatal(err)
	}
	network := func(group string) string { return "2001:" + hex.EncodeToString(prefix) + ":" + group }
	var ready atomic.Bool
	api := handler(&ready, service)
	// from sends a request from a fixed client address.
	from := func(address, method, path, token, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = address
		request.Header.Set("Content-Type", "application/json")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		result := httptest.NewRecorder()
		api.ServeHTTP(result, request)
		return result
	}
	guest := func(address string) string {
		t.Helper()
		result := from(address, "POST", "/v1/tenants/"+slug+"/guest-sessions", "", "")
		var session support.Session
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &session) != nil {
			t.Fatalf("guest session: %d %s", result.Code, result.Body)
		}
		return session.Token
	}
	open := func(address, token string) int {
		body := `{"request_key":"k-` + strings.ToLower(rand.Text())[:10] + `","subject":"Hello"}`
		return from(address, "POST", "/v1/conversations", token, body).Code
	}

	t.Run("conversations per session and per address", func(t *testing.T) {
		address := "[" + network("aa:1::1") + "]:1000"
		first := guest(address)
		for i := range 2 {
			if code := open(address, first); code != 200 {
				t.Fatalf("conversation %d: %d", i+1, code)
			}
		}
		if code := open(address, first); code != http.StatusTooManyRequests {
			t.Fatalf("third conversation in a minute: %d", code)
		}
		// A new session from a neighbouring address in the same /64 shares the address quota.
		second := guest("[" + network("aa:1::2") + "]:1000")
		if code := open("["+network("aa:1::2")+"]:1000", second); code != 200 {
			t.Fatalf("conversation from a new session: %d", code)
		}
		if code := open("["+network("aa:1:ffff::9")+"]:1000", second); code != http.StatusTooManyRequests {
			t.Fatalf("address quota escaped within the /64: %d", code)
		}
		// Another network is unaffected.
		if code := open("["+network("bb:1::1")+"]:1000", guest("["+network("bb:1::1")+"]:1000")); code != 200 {
			t.Fatalf("conversation from another network: %d", code)
		}
	})

	t.Run("sign-in attempts per account", func(t *testing.T) {
		wrong := `{"tenant":"` + slug + `","login":"owner","password":"not the right password"}`
		attacker := "[" + network("cc::1") + "]:1000"
		for i := range 10 {
			if code := from(attacker, "POST", "/v1/staff/login", "", wrong).Code; code != http.StatusUnauthorized {
				t.Fatalf("attempt %d: %d", i+1, code)
			}
		}
		blocked := from(attacker, "POST", "/v1/staff/login", "", wrong)
		if blocked.Code != http.StatusTooManyRequests || blocked.Header().Get("Retry-After") == "" {
			t.Fatalf("eleventh attempt from one address: %d, Retry-After %q", blocked.Code, blocked.Header().Get("Retry-After"))
		}
		// Guessing from one place does not lock the real person out from theirs.
		right := `{"tenant":"` + slug + `","login":"owner","password":"a sample testing password"}`
		if code := from("["+network("dd::1")+"]:1000", "POST", "/v1/staff/login", "", right).Code; code != http.StatusOK {
			t.Fatalf("the owner signing in from another address: %d", code)
		}
	})
}

// TestSessionHandoffMySQL: a hand-off code opens a session once, and only
// while the original session lasts.
func TestSessionHandoffMySQL(t *testing.T) {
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
	t.Cleanup(func() { _ = db.Close() })
	service := newMySQLSupport(t, db)
	slug := strings.ToLower(rand.Text())
	if err := service.BootstrapAdmin(context.Background(), slug, slug, "owner", "a sample testing password"); err != nil {
		t.Fatal(err)
	}
	var ready atomic.Bool
	api := handler(&ready, service)
	var guest support.Session
	if result := chatRequest(api, "POST", "/v1/tenants/"+slug+"/guest-sessions", "", ""); result.Code != 200 {
		t.Fatal(result.Body)
	} else {
		_ = json.Unmarshal(result.Body.Bytes(), &guest)
	}
	var handoff support.Handoff
	if result := chatRequest(api, "POST", "/v1/session/handoffs", guest.Token, ""); result.Code != 200 {
		t.Fatal(result.Code, result.Body)
	} else {
		_ = json.Unmarshal(result.Body.Bytes(), &handoff)
	}
	redeem := func() *httptest.ResponseRecorder {
		return chatRequest(api, "POST", "/v1/session/handoffs/redeem", "", `{"code":"`+handoff.Code+`"}`)
	}
	result := redeem()
	var opened support.Session
	if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &opened) != nil || opened.ActorID != guest.ActorID || opened.Token == guest.Token {
		t.Fatalf("redeem: %d %s", result.Code, result.Body)
	}
	if result := chatRequest(api, "GET", "/v1/session", opened.Token, ""); result.Code != 200 {
		t.Fatalf("redeemed session: %d", result.Code)
	}
	if code := redeem().Code; code != http.StatusUnauthorized {
		t.Fatalf("second use of a code: %d", code)
	}
	// A code dies with its session.
	if result := chatRequest(api, "POST", "/v1/session/handoffs", guest.Token, ""); result.Code == 200 {
		_ = json.Unmarshal(result.Body.Bytes(), &handoff)
	}
	if code := chatRequest(api, "POST", "/v1/session/logout", guest.Token, "").Code; code >= 300 {
		t.Fatalf("logout: %d", code)
	}
	if code := redeem().Code; code != http.StatusUnauthorized {
		t.Fatalf("code of an ended session: %d", code)
	}
}
