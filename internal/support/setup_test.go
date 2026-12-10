package support

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/go-sql-driver/mysql"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/platformauth"
	"sevenlink.im/internal/platformauth/platformtest"
	"sevenlink.im/internal/storage"
)

func TestLocalRequest(t *testing.T) {
	none := func(string) string { return "" }
	for remote, want := range map[string]bool{
		"127.0.0.1:5000": true, "[::1]:5000": true, "127.0.0.1": true,
		"10.0.0.8:5000": false, "203.0.113.9:80": false, "garbage": false,
	} {
		if got := localRequest(remote, none); got != want {
			t.Errorf("%s: %v", remote, got)
		}
	}
	for _, name := range []string{"X-Forwarded-For", "Forwarded", "X-Real-IP"} {
		header := func(h string) string {
			if h == name {
				return "203.0.113.9"
			}
			return ""
		}
		if localRequest("127.0.0.1:5000", header) {
			t.Errorf("%s through a proxy counted as local", name)
		}
	}
}

// setupDatabase gives the test a database of its own, since setup needs one
// without administrators. It is dropped when the test ends.
func setupDatabase(t *testing.T) (*Service, context.Context) {
	t.Helper()
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	ctx := context.Background()
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	server, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	name := make([]byte, 4)
	_, _ = rand.Read(name)
	config.DBName = "im_setup_" + hex.EncodeToString(name)
	if _, err := server.ExecContext(ctx, "CREATE DATABASE "+config.DBName); err != nil {
		t.Fatalf("create %s (the test user needs GRANT ALL ON `im\\_setup\\_%%`.*): %v", config.DBName, err)
	}
	t.Cleanup(func() { _, _ = server.ExecContext(context.Background(), "DROP DATABASE "+config.DBName) })
	fresh := config.FormatDSN()
	if err := storage.Migrate(ctx, fresh); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(fresh)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	service := New(db)
	service.SetIDSource(runtime.IDs)
	return service, ctx
}

func TestSetupFirstAdminMySQL(t *testing.T) {
	service, ctx := setupDatabase(t)
	local := context.WithValue(ctx, localRequestKey{}, true)
	remote := context.WithValue(ctx, localRequestKey{}, false)
	form := SetupRequest{Name: "Support", Slug: "support", Login: "owner", Password: "correct horse battery"}
	code, err := service.PrepareSetup(ctx)
	if err != nil || len(code) != 12 {
		t.Fatalf("setup code %q: %v", code, err)
	}
	if again, _ := service.PrepareSetup(ctx); again != code {
		t.Fatal("replicas would print different setup codes")
	}
	for _, wrong := range []string{"", "AAAAAAAAAAAA", code[:11]} {
		attempt := form
		attempt.Code = wrong
		if _, err := service.setupFirstAdmin(remote, attempt); !errors.Is(err, ErrForbidden) {
			t.Fatalf("remote setup with code %q: %v", wrong, err)
		}
	}
	signer := platformtest.New()
	defer signer.Close()
	verifier, _ := platformauth.NewVerifier(signer.URL())
	service.ConfigurePlatform(verifier)
	if available, _ := service.setupAvailable(local); available {
		t.Fatal("setup offered alongside a platform")
	}
	service.ConfigurePlatform(nil)
	if available, err := service.setupAvailable(local); err != nil || !available {
		t.Fatalf("setup not offered: %v", err)
	}

	var wait sync.WaitGroup
	results := make(chan error, 5)
	for i := range 5 {
		attempt := form
		attempt.Slug = "support-" + string(rune('a'+i))
		wait.Add(1)
		go func() {
			defer wait.Done()
			session, err := service.setupFirstAdmin(local, attempt)
			if err == nil {
				_, err = service.authenticate(ctx, "Bearer "+session.Token)
			}
			results <- err
		}()
	}
	wait.Wait()
	close(results)
	succeeded := 0
	for err := range results {
		if err == nil {
			succeeded++
		} else if !errors.Is(err, ErrForbidden) {
			t.Fatal(err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("%d administrators created", succeeded)
	}
	if available, _ := service.setupAvailable(local); available {
		t.Fatal("setup still offered after an administrator exists")
	}
	if code, err := service.PrepareSetup(ctx); err != nil || code != "" {
		t.Fatalf("setup code %q after setup: %v", code, err)
	}
}

func TestRemoteSetupWithCodeMySQL(t *testing.T) {
	service, ctx := setupDatabase(t)
	code, err := service.PrepareSetup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote := context.WithValue(ctx, localRequestKey{}, false)
	form := SetupRequest{Name: "Support", Slug: "support", Login: "owner", Password: "correct horse battery", Code: " " + strings.ToLower(code) + " "}
	session, err := service.setupFirstAdmin(remote, form)
	if err != nil {
		t.Fatal(err)
	}
	if caller, err := service.authenticate(ctx, "Bearer "+session.Token); err != nil || !caller.admin {
		t.Fatalf("administrator %+v: %v", caller, err)
	}
	var left int
	_ = service.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM setup_codes`).Scan(&left)
	if left != 0 {
		t.Fatal("setup code kept after use")
	}
}
