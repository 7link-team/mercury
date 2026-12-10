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
		if _, err := service.setupFirstAdmin(ctx, attempt); !errors.Is(err, ErrForbidden) {
			t.Fatalf("setup with code %q: %v", wrong, err)
		}
	}
	signer := platformtest.New()
	defer signer.Close()
	verifier, _ := platformauth.NewVerifier(signer.URL())
	service.ConfigurePlatform(verifier)
	if available, _ := service.setupAvailable(ctx); available {
		t.Fatal("setup offered alongside a platform")
	}
	service.ConfigurePlatform(nil)
	if available, err := service.setupAvailable(ctx); err != nil || !available {
		t.Fatalf("setup not offered: %v", err)
	}

	var wait sync.WaitGroup
	results := make(chan error, 5)
	for i := range 5 {
		attempt := form
		attempt.Slug = "support-" + string(rune('a'+i))
		attempt.Code = code
		wait.Add(1)
		go func() {
			defer wait.Done()
			session, err := service.setupFirstAdmin(ctx, attempt)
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
	if available, _ := service.setupAvailable(ctx); available {
		t.Fatal("setup still offered after an administrator exists")
	}
	if code, err := service.PrepareSetup(ctx); err != nil || code != "" {
		t.Fatalf("setup code %q after setup: %v", code, err)
	}
}

func TestSetupWithCodeMySQL(t *testing.T) {
	service, ctx := setupDatabase(t)
	code, err := service.PrepareSetup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	form := SetupRequest{Name: "Support", Slug: "support", Login: "owner", Password: "correct horse battery", Code: " " + strings.ToLower(code) + " "}
	session, err := service.setupFirstAdmin(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	caller, err := service.authenticate(ctx, "Bearer "+session.Token)
	if err != nil || !caller.admin {
		t.Fatalf("administrator %+v: %v", caller, err)
	}
	// The organization set up first operates the deployment; later ones do not.
	if operator, err := service.isOperator(ctx, caller); err != nil || !operator {
		t.Fatalf("setup organization is not the operator: %v %v", operator, err)
	}
	if err := service.BootstrapAdmin(ctx, "second", "Second", "owner", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	other, err := service.loginStaff(ctx, "second", "owner", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if caller, err := service.authenticate(ctx, "Bearer "+other.Token); err != nil {
		t.Fatal(err)
	} else if operator, err := service.isOperator(ctx, caller); err != nil || operator {
		t.Fatalf("second organization is an operator: %v %v", operator, err)
	}
	var left int
	_ = service.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM setup_codes`).Scan(&left)
	if left != 0 {
		t.Fatal("setup code kept after use")
	}
}
