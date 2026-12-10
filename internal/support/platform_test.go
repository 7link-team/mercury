package support

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/platformauth"
	"sevenlink.im/internal/platformauth/platformtest"
	"sevenlink.im/internal/storage"
	"sevenlink.im/pkg/guid"
)

func TestPlatformAssertionsMySQL(t *testing.T) {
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
	service := New(db)
	service.SetIDSource(runtime.IDs)

	signer := platformtest.New()
	defer signer.Close()
	if _, err := service.platformSession(ctx, signer.Sign(map[string]any{"act": "requester"})); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unconfigured platform: %v", err)
	}
	verifier, err := platformauth.NewVerifier(signer.URL())
	if err != nil {
		t.Fatal(err)
	}
	service.ConfigurePlatform(verifier)
	// The operator is claimed once per database; start this test without one.
	if _, err := db.ExecContext(ctx, `UPDATE tenants SET operator_at = NULL, operator_by = 0 WHERE operator_at IS NOT NULL`); err != nil {
		t.Fatal(err)
	}

	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	id := func(name string) string { return name + "-" + hex.EncodeToString(suffix) }
	root := map[string]any{"id": id("mall"), "name": "Mall", "type": "platform"}
	merchant := map[string]any{"id": id("shop"), "name": "Shop", "type": "merchant", "parent": root}
	tenantID := func(slug string) guid.ID {
		t.Helper()
		row, err := readOrg(ctx, db, slug)
		if err != nil {
			t.Fatal(slug, err)
		}
		return row.id
	}
	signIn := func(token string) (actor, error) {
		session, err := service.platformSession(ctx, token)
		if err != nil {
			return actor{}, err
		}
		return service.authenticate(ctx, "Bearer "+session.Token)
	}

	t.Run("requester creates the chain and the queue", func(t *testing.T) {
		token := signer.Sign(map[string]any{"act": "requester", "tenant": merchant, "sub": "u1", "kind": "resident",
			"name": "Ana", "queue": "After-sales"})
		caller, err := signIn(token)
		if err != nil {
			t.Fatal(err)
		}
		shop, mall := tenantID(id("shop")), tenantID(id("mall"))
		if caller.tenantID != shop || caller.role != "guest" || caller.requesterQueueID.Zero() {
			t.Fatalf("unexpected requester %+v", caller)
		}
		row, _ := readOrg(ctx, db, id("shop"))
		if guid.ID(row.parent.Int64) != mall || row.kind.String != "merchant" || row.origin != "platform" {
			t.Fatalf("unexpected organization %+v", row)
		}
		var label string
		if err := db.QueryRowContext(ctx, `SELECT kind_label FROM requester_identities WHERE tenant_id = ? AND actor_id = ?`,
			shop, caller.id).Scan(&label); err != nil || label != "resident" {
			t.Fatalf("kind label %q: %v", label, err)
		}
		if _, err := service.platformSession(ctx, token); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("replayed assertion: %v", err)
		}
	})

	t.Run("concurrent first assertions create one of each", func(t *testing.T) {
		fresh := map[string]any{"id": id("race"), "name": "Race", "parent": root}
		var wait sync.WaitGroup
		errs := make(chan error, 20)
		for range 20 {
			token := signer.Sign(map[string]any{"act": "requester", "tenant": fresh, "sub": "same", "queue": "Sales"})
			wait.Add(1)
			go func() {
				defer wait.Done()
				_, err := service.platformSession(ctx, token)
				errs <- err
			}()
		}
		wait.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		race := tenantID(id("race"))
		var queues, identities int
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM support_queues WHERE tenant_id = ?`, race).Scan(&queues)
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM requester_identities WHERE tenant_id = ?`, race).Scan(&identities)
		if queues != 1 || identities != 1 {
			t.Fatalf("queues %d identities %d", queues, identities)
		}
	})

	t.Run("one assertion used concurrently succeeds once", func(t *testing.T) {
		token := signer.Sign(map[string]any{"act": "requester", "tenant": merchant, "sub": "concurrent"})
		var wait sync.WaitGroup
		errs := make(chan error, 16)
		for range 16 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				_, err := service.platformSession(ctx, token)
				errs <- err
			}()
		}
		wait.Wait()
		close(errs)
		successes := 0
		for err := range errs {
			switch {
			case err == nil:
				successes++
			case !errors.Is(err, ErrUnauthorized):
				t.Errorf("concurrent use: %v", err)
			}
		}
		if successes != 1 {
			t.Fatalf("%d of 16 concurrent uses succeeded", successes)
		}
		if _, err := service.platformSession(ctx, token); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("assertion reused after success: %v", err)
		}
	})

	t.Run("a failed use leaves the assertion for the retry", func(t *testing.T) {
		org := map[string]any{"id": id("retry")}
		if _, err := signIn(signer.Sign(map[string]any{"act": "requester", "tenant": org, "sub": "r0"})); err != nil {
			t.Fatal(err)
		}
		state := func(disabled bool) {
			t.Helper()
			if err := service.platformTenantState(ctx, signer.Sign(map[string]any{"act": "tenant", "tenant": org, "disabled": disabled})); err != nil {
				t.Fatal(err)
			}
		}
		// The first attempt fails after the assertion was accepted.
		state(true)
		token := signer.Sign(map[string]any{"act": "requester", "tenant": org, "sub": "r1"})
		if _, err := service.platformSession(ctx, token); !errors.Is(err, ErrForbidden) {
			t.Fatalf("session in a disabled organization: %v", err)
		}
		state(false)
		// The platform's retry of the same assertion does the work once.
		session, err := service.platformSession(ctx, token)
		if err != nil {
			t.Fatalf("retry after a failed attempt: %v", err)
		}
		if session.Handoff == nil {
			t.Fatal("platform session without a hand-off code")
		}
		if _, err := service.platformSession(ctx, token); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("assertion reused after the successful retry: %v", err)
		}
		// A canceled request releases the assertion too.
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		token = signer.Sign(map[string]any{"act": "revoke", "tenant": org, "target": "requester", "sub": "r1"})
		claims, settle, err := service.accept(ctx, token, "revoke")
		if err != nil || claims.Target != "requester" {
			t.Fatalf("accept: %+v %v", claims, err)
		}
		_, failed := service.db.ExecContext(canceled, `SELECT 1`)
		if failed == nil {
			t.Fatal("canceled context did not fail")
		}
		settle(&failed)
		if err := service.platformRevoke(ctx, token); err != nil {
			t.Fatalf("revocation retried after a canceled attempt: %v", err)
		}
		if err := service.platformRevoke(ctx, token); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("revocation replayed: %v", err)
		}
	})

	t.Run("a cycle is refused", func(t *testing.T) {
		loop := map[string]any{"id": id("mall"), "parent": map[string]any{"id": id("shop")}}
		_, err := service.platformSession(ctx, signer.Sign(map[string]any{"act": "requester", "tenant": loop, "sub": "u1"}))
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("cycle: %v", err)
		}
		repeated := map[string]any{"id": id("shop"), "parent": map[string]any{"id": id("shop")}}
		_, err = service.platformSession(ctx, signer.Sign(map[string]any{"act": "requester", "tenant": repeated, "sub": "u1"}))
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("repeated organization: %v", err)
		}
	})

	t.Run("invalid claims are refused", func(t *testing.T) {
		for name, claims := range map[string]map[string]any{
			"unknown act":     {"act": "admin", "tenant": merchant, "sub": "u1"},
			"no tenant":       {"act": "requester", "sub": "u1"},
			"bad tenant id":   {"act": "requester", "tenant": map[string]any{"id": "Bad ID"}, "sub": "u1"},
			"bad kind":        {"act": "requester", "tenant": merchant, "sub": "u1", "kind": "Resident"},
			"bad role":        {"act": "staff", "tenant": merchant, "sub": "s1", "role": "owner"},
			"too many queues": {"act": "staff", "tenant": merchant, "sub": "s1", "queues": make([]string, 21)},
		} {
			if _, err := service.platformSession(ctx, signer.Sign(claims)); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: %v", name, err)
			}
		}
	})

	t.Run("staff are created, updated, revoked and restored", func(t *testing.T) {
		staff := func(queues ...string) string {
			return signer.Sign(map[string]any{"act": "staff", "tenant": merchant, "sub": "s1", "name": "Bo",
				"role": "admin", "position": "物业管家", "queues": queues})
		}
		caller, err := signIn(staff("Sales", "After-sales"))
		if err != nil {
			t.Fatal(err)
		}
		if caller.role != "agent" || !caller.admin {
			t.Fatalf("unexpected staff %+v", caller)
		}
		members := func() int {
			var count int
			_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM support_queue_members WHERE tenant_id = ? AND agent_id = ?`,
				caller.tenantID, caller.id).Scan(&count)
			return count
		}
		if members() != 2 {
			t.Fatalf("memberships %d", members())
		}
		again, err := signIn(staff("Sales"))
		if err != nil || again.id != caller.id || members() != 1 {
			t.Fatalf("second sign-in %+v %v memberships %d", again, err, members())
		}
		var name, position string
		_ = db.QueryRowContext(ctx, `SELECT sa.display_name, a.position FROM staff_accounts sa JOIN actors a
			ON a.tenant_id = sa.tenant_id AND a.id = sa.actor_id WHERE sa.tenant_id = ? AND sa.actor_id = ?`,
			caller.tenantID, caller.id).Scan(&name, &position)
		if name != "Bo" || position != "物业管家" {
			t.Fatalf("name %q position %q", name, position)
		}
		session, err := service.platformSession(ctx, staff("Sales"))
		if err != nil {
			t.Fatal(err)
		}
		if err := service.platformRevoke(ctx, signer.Sign(map[string]any{"act": "revoke", "tenant": merchant, "target": "staff", "sub": "s1"})); err != nil {
			t.Fatal(err)
		}
		if _, err := service.authenticate(ctx, "Bearer "+session.Token); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("revoked staff: %v", err)
		}
		if _, err := signIn(staff()); err != nil {
			t.Fatalf("restored staff: %v", err)
		}
	})

	t.Run("staff contact the parent organization", func(t *testing.T) {
		caller, err := signIn(signer.Sign(map[string]any{"act": "staff", "tenant": merchant, "sub": "s2", "name": "Cy"}))
		if err != nil {
			t.Fatal(err)
		}
		link, linked, err := service.platformLinkFor(ctx, caller)
		if err != nil || !linked || link.name != "Mall" || link.platform != id("mall") {
			t.Fatalf("link %+v %v %v", link, linked, err)
		}
		session, err := service.openPlatformSupport(ctx, caller)
		if err != nil {
			t.Fatal(err)
		}
		requester, err := service.authenticate(ctx, "Bearer "+session.Token)
		if err != nil || requester.tenantID != tenantID(id("mall")) {
			t.Fatalf("requester %+v %v", requester, err)
		}
		var shop, label string
		if err := db.QueryRowContext(ctx, `SELECT shop, kind_label FROM requester_identities WHERE tenant_id = ? AND actor_id = ?`,
			requester.tenantID, requester.id).Scan(&shop, &label); err != nil || shop != id("shop") || label != "merchant" {
			t.Fatalf("identity %q %q %v", shop, label, err)
		}
		top, err := signIn(signer.Sign(map[string]any{"act": "staff", "tenant": root, "sub": "s3"}))
		if err != nil {
			t.Fatal(err)
		}
		if _, linked, err := service.platformLinkFor(ctx, top); linked || err != nil {
			t.Fatalf("top organization has a parent link: %v", err)
		}
	})

	t.Run("parent administrators see direct children only", func(t *testing.T) {
		admin := func(org map[string]any, sub string) actor {
			caller, err := signIn(signer.Sign(map[string]any{"act": "staff", "tenant": org, "sub": sub, "role": "admin"}))
			if err != nil {
				t.Fatal(err)
			}
			return caller
		}
		mallAdmin, shopAdmin := admin(root, "a1"), admin(merchant, "a2")
		other := admin(map[string]any{"id": id("other")}, "a3")
		if operator, err := service.isOperator(ctx, mallAdmin); err != nil || !operator {
			t.Fatalf("top platform administrator is not an operator: %v", err)
		}
		if operator, _ := service.isOperator(ctx, shopAdmin); operator {
			t.Fatal("child administrator is an operator")
		}
		// A merchant first named without its parent is top-level, but it is not
		// declared as the platform, so it must not operate the deployment.
		if operator, _ := service.isOperator(ctx, other); operator {
			t.Fatal("top-level organization without type platform is an operator")
		}
		// Only the first organization declared as platform holds the role.
		rival := admin(map[string]any{"id": id("rival"), "type": "platform"}, "a4")
		if operator, _ := service.isOperator(ctx, rival); operator {
			t.Fatal("a second platform organization became an operator")
		}
		service.ConfigureConsole(ConsoleConfig{OperatorTenant: "ops-elsewhere"})
		defer service.ConfigureConsole(ConsoleConfig{})
		if operator, _ := service.isOperator(ctx, mallAdmin); operator {
			t.Fatal("IM_OPERATOR_TENANT did not take precedence")
		}
		if _, tenant, err := service.consoleScope(ctx, mallAdmin, id("shop")); err != nil || tenant.Slug != id("shop") {
			t.Fatalf("parent reading a child: %v", err)
		}
		if _, _, err := service.consoleScope(ctx, mallAdmin, "*"); !errors.Is(err, ErrForbidden) {
			t.Errorf("all tenants: %v", err)
		}
		// Another organization answers like one that does not exist, so a
		// tenant administrator cannot tell which slugs are taken.
		for name, check := range map[string]struct {
			caller actor
			slug   string
		}{"child reading its parent": {shopAdmin, id("mall")}, "unrelated organization": {mallAdmin, id("other")},
			"sibling root": {other, id("shop")}, "unknown organization": {shopAdmin, id("nobody")}} {
			if _, _, err := service.consoleScope(ctx, check.caller, check.slug); !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: %v", name, err)
			}
		}
		children, err := service.consoleChildren(ctx, mallAdmin, ChildTenantQuery{})
		if err != nil || len(children.Items) != 2 || children.Items[0].Slug != id("race") || children.Items[1].Kind != "merchant" {
			t.Fatalf("children %+v %v", children, err)
		}
		if page, err := service.consoleChildren(ctx, mallAdmin, ChildTenantQuery{Query: "%"}); err != nil || len(page.Items) != 0 {
			t.Fatalf("a wildcard is matched literally: %+v %v", page, err)
		}
		if _, err := service.consoleChildren(ctx, mallAdmin, ChildTenantQuery{Cursor: "%%"}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("broken cursor: %v", err)
		}
	})

	t.Run("requester revocation ends sessions", func(t *testing.T) {
		session, err := service.platformSession(ctx, signer.Sign(map[string]any{"act": "requester", "tenant": merchant, "sub": "u2", "org": "acme"}))
		if err != nil {
			t.Fatal(err)
		}
		err = service.platformRevoke(ctx, signer.Sign(map[string]any{"act": "revoke", "tenant": merchant, "target": "requester", "sub": "u2", "org": "acme"}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.authenticate(ctx, "Bearer "+session.Token); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("revoked requester: %v", err)
		}
		absent := map[string]any{"id": id("never")}
		if err := service.platformRevoke(ctx, signer.Sign(map[string]any{"act": "revoke", "tenant": absent, "target": "requester", "sub": "u2"})); err != nil {
			t.Fatalf("revocation in an unknown organization: %v", err)
		}
	})

	t.Run("staff an administrator disabled stay disabled", func(t *testing.T) {
		boss, err := signIn(signer.Sign(map[string]any{"act": "staff", "tenant": merchant, "sub": "boss", "role": "admin"}))
		if err != nil {
			t.Fatal(err)
		}
		member, err := signIn(signer.Sign(map[string]any{"act": "staff", "tenant": merchant, "sub": "member"}))
		if err != nil {
			t.Fatal(err)
		}
		if err := service.disableStaff(ctx, boss, member.id); err != nil {
			t.Fatal(err)
		}
		if _, err := signIn(signer.Sign(map[string]any{"act": "staff", "tenant": merchant, "sub": "member"})); !errors.Is(err, ErrForbidden) {
			t.Fatalf("platform sign-in re-enabled a member the administrator disabled: %v", err)
		}
	})

	t.Run("a disabled ancestor refuses sessions", func(t *testing.T) {
		session, err := service.platformSession(ctx, signer.Sign(map[string]any{"act": "requester", "tenant": merchant, "sub": "u3"}))
		if err != nil {
			t.Fatal(err)
		}
		state := func(disabled bool) error {
			return service.platformTenantState(ctx, signer.Sign(map[string]any{"act": "tenant", "tenant": root, "disabled": disabled}))
		}
		if err := state(true); err != nil {
			t.Fatal(err)
		}
		if _, err := service.authenticate(ctx, "Bearer "+session.Token); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("session under a disabled ancestor: %v", err)
		}
		if _, err := service.platformSession(ctx, signer.Sign(map[string]any{"act": "requester", "tenant": merchant, "sub": "u3"})); !errors.Is(err, ErrForbidden) {
			t.Fatalf("new session under a disabled ancestor: %v", err)
		}
		// Paths that do not go through the platform refuse too.
		if _, err := service.OpenGuest(ctx, id("shop")); !errors.Is(err, ErrNotFound) {
			t.Fatalf("guest session under a disabled ancestor: %v", err)
		}
		if blocked, err := tenantBlocked(ctx, db, tenantID(id("shop"))); err != nil || !blocked {
			t.Fatalf("child of a disabled organization not blocked: %v %v", blocked, err)
		}
		if err := state(false); err != nil {
			t.Fatal(err)
		}
		if _, err := signIn(signer.Sign(map[string]any{"act": "requester", "tenant": merchant, "sub": "u3"})); err != nil {
			t.Fatalf("restored organization: %v", err)
		}
		// With a platform, anonymous chat stays closed until an administrator opens it.
		if _, err := service.OpenGuest(ctx, id("shop")); !errors.Is(err, ErrNotFound) {
			t.Fatalf("anonymous guest before the organization opened it: %v", err)
		}
		shopAdmin, err := signIn(signer.Sign(map[string]any{"act": "staff", "tenant": merchant, "sub": "guest-admin", "role": "admin"}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `UPDATE tenants SET guests_open_at = CURRENT_TIMESTAMP(6), guests_open_by = ? WHERE id = ?`,
			shopAdmin.id, shopAdmin.tenantID); err != nil {
			t.Fatal(err)
		}
		if access, err := service.guestAccess(ctx, shopAdmin); err != nil || !access.Open || !access.Applies {
			t.Fatalf("guest access %+v: %v", access, err)
		}
		if _, err := service.OpenGuest(ctx, id("shop")); err != nil {
			t.Fatalf("guest session after opening anonymous chat: %v", err)
		}
		if _, err := service.OpenGuest(ctx, id("missing")); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown organization: %v", err)
		}
		err = service.platformTenantState(ctx, signer.Sign(map[string]any{"act": "tenant", "tenant": root}))
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("state without disabled: %v", err)
		}
	})

	t.Run("a disabled ancestor at any depth blocks the leaf", func(t *testing.T) {
		// The platform may nest organizations deeper than any fixed bound.
		const levels = 40
		deepRoot := map[string]any{"id": id("deep0")}
		org := deepRoot
		for level := 1; level < levels; level++ {
			org = map[string]any{"id": id(fmt.Sprintf("deep%d", level)), "parent": org}
		}
		leafSlug := org["id"].(string)
		if _, err := signIn(signer.Sign(map[string]any{"act": "requester", "tenant": org, "sub": "deep"})); err != nil {
			t.Fatal(err)
		}
		leaf := tenantID(leafSlug)
		if _, err := db.ExecContext(ctx, `UPDATE tenants SET guests_open_at = CURRENT_TIMESTAMP(6), guests_open_by = 0 WHERE id = ?`, leaf); err != nil {
			t.Fatal(err)
		}
		guest, err := service.OpenGuest(ctx, leafSlug)
		if err != nil {
			t.Fatal(err)
		}
		if err := service.platformTenantState(ctx, signer.Sign(map[string]any{"act": "tenant", "tenant": deepRoot, "disabled": true})); err != nil {
			t.Fatal(err)
		}
		if blocked, err := tenantBlocked(ctx, db, leaf); err != nil || !blocked {
			t.Fatalf("leaf %d levels below a disabled root: blocked %v %v", levels, blocked, err)
		}
		if _, err := service.OpenGuest(ctx, leafSlug); !errors.Is(err, ErrNotFound) {
			t.Fatalf("new guest session %d levels below a disabled root: %v", levels, err)
		}
		if _, err := service.authenticate(ctx, "Bearer "+guest.Token); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("guest session %d levels below a disabled root: %v", levels, err)
		}
		if err := service.platformTenantState(ctx, signer.Sign(map[string]any{"act": "tenant", "tenant": deepRoot, "disabled": false})); err != nil {
			t.Fatal(err)
		}
		if _, err := service.OpenGuest(ctx, leafSlug); err != nil {
			t.Fatalf("guest session after the root was enabled again: %v", err)
		}
		// A cycle in stored data ends the walk instead of looping.
		a, b := tenantID(id("deep1")), tenantID(id("deep2"))
		if _, err := db.ExecContext(ctx, `UPDATE tenants SET parent_id = ? WHERE id = ?`, b, a); err != nil {
			t.Fatal(err)
		}
		blocked, err := tenantBlocked(ctx, db, leaf)
		if _, restoreErr := db.ExecContext(ctx, `UPDATE tenants SET parent_id = ? WHERE id = ?`, tenantID(id("deep0")), a); restoreErr != nil {
			t.Fatal(restoreErr)
		}
		if err != nil || blocked {
			t.Fatalf("cycle: blocked %v %v", blocked, err)
		}
	})
}
