package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/centrifugal/centrifuge"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/rtc"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestStaffMySQL(t *testing.T) {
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
	service := support.NewWithRealtime(db)
	service.SetIDSource(runtime.IDs)
	slug := strings.ToLower(rand.Text())
	provider := rtc.Ref{Provider: "staff-test", Version: "v1"}
	registry, err := rtc.NewRegistry(map[rtc.Ref]rtc.Adapter{provider: testRTC("staff-test")}, map[string]rtc.Ref{slug: provider})
	if err != nil {
		t.Fatal(err)
	}
	service.ConfigureRTC(registry)
	const password = "a sample testing password"
	if err := service.BootstrapAdmin(ctx, slug, slug, "owner", password); err != nil {
		t.Fatal(err)
	}
	if err := service.BootstrapAdmin(ctx, slug, slug, "another-admin", password); err != support.ErrConflict {
		t.Fatalf("second bootstrap: %v", err)
	}
	otherSlug := strings.ToLower(rand.Text())
	if err := service.BootstrapAdmin(ctx, otherSlug, otherSlug, "owner", password); err != nil {
		t.Fatal(err)
	}
	var ready atomic.Bool
	api := handler(&ready, service)
	check := func(method, path, token string, body any, status int, out any) {
		t.Helper()
		payload := []byte{}
		if body != nil {
			var err error
			payload, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		result := chatRequest(api, method, path, token, string(payload))
		if result.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, result.Code, status, result.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(result.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	login := func(tenant, username, pass string, status int, out any) {
		t.Helper()
		check(http.MethodPost, "/v1/staff/login", "", map[string]string{"tenant": tenant, "login": username, "password": pass}, status, out)
	}
	var owner, otherOwner, first, second, guest support.Session
	login(slug, "OWNER", password, 200, &owner)
	login(otherSlug, "OWNER", password, 200, &otherOwner)
	login(slug, "owner", "another wrong password", 401, nil)
	check("POST", "/v1/tenants/"+slug+"/guest-sessions", "", nil, 200, &guest)
	check("POST", "/v1/staff/invitations", guest.Token, map[string]string{"login": "member"}, 403, nil)
	var invite support.Invitation
	check("POST", "/v1/staff/invitations", owner.Token, map[string]string{"login": "member"}, 200, &invite)
	data := map[string]string{"password": password, "token": invite.Token}
	check("POST", "/v1/staff/invitations/accept", "", data, 200, nil)
	check("POST", "/v1/staff/invitations/accept", "", data, 404, nil)
	login(slug, "member", password, 200, &first)
	login(slug, "member", password, 200, &second)
	if first.ActorID != second.ActorID || first.Token == second.Token {
		t.Fatal("stable actor and distinct login tokens required")
	}
	var identity support.SessionInfo
	check("GET", "/v1/session", owner.Token, nil, 200, &identity)
	if !identity.Admin || identity.Name != "owner" {
		t.Fatalf("administrator capability or name missing: %+v", identity)
	}
	identity = support.SessionInfo{}
	check("GET", "/v1/session", first.Token, nil, 200, &identity)
	if identity.Admin || identity.Name != "member" {
		t.Fatalf("invite granted administrative capability or lost the name: %+v", identity)
	}
	var guestSession support.SessionInfo
	check("GET", "/v1/session", guest.Token, nil, 200, &guestSession)
	if guestSession.Name != "" {
		t.Fatalf("requesters have no agent name: %+v", guestSession)
	}
	var team []support.StaffMember
	check("GET", "/v1/staff", owner.Token, nil, 200, &team)
	if len(team) != 2 || team[0].ID != first.ActorID || !team[0].Enabled {
		t.Fatalf("unexpected member list: %+v", team)
	}
	check("GET", "/v1/staff", otherOwner.Token, nil, 200, &team)
	if len(team) != 1 || team[0].ID != otherOwner.ActorID {
		t.Fatalf("cross-tenant member list: %+v", team)
	}
	path := "/v1/staff/" + first.ActorID.String() + "/disable"
	check("POST", "/v1/staff/"+owner.ActorID.String()+"/disable", owner.Token, nil, 403, nil)
	check("POST", path, otherOwner.Token, nil, 404, nil)
	check("POST", path, first.Token, nil, 403, nil)
	check("POST", "/v1/session/logout", first.Token, nil, 200, nil)
	check("GET", "/v1/session", first.Token, nil, 401, nil)
	check("GET", "/v1/session", second.Token, nil, 200, nil)
	var room support.Conversation
	check("POST", "/v1/conversations", guest.Token, map[string]string{"request_key": "staff-room", "subject": "Test requeue"}, 200, &room)
	claimPath := "/v1/conversations/" + room.ID.String() + "/claim"
	check("POST", claimPath, second.Token, nil, 200, nil)
	callPath := "/v1/conversations/" + room.ID.String() + "/calls"
	var call support.Call
	check("POST", callPath, guest.Token, map[string]string{"request_key": "staff-call"}, 200, &call)
	if call.State != "ringing" {
		t.Fatalf("call state = %s, want ringing", call.State)
	}
	var before, after int
	guestIdentity, err := service.RealtimeIdentity(ctx, guest.Token)
	if err != nil {
		t.Fatal(err)
	}
	const notificationCount = "SELECT COUNT(*) FROM realtime_outbox WHERE channel_name = ?"
	if err := db.QueryRowContext(ctx, notificationCount, guestIdentity.UserID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	check("POST", path, owner.Token, nil, 200, nil)
	if err := db.QueryRowContext(ctx, notificationCount, guestIdentity.UserID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before+1 {
		t.Fatalf("guest notifications after disable = %d, want %d", after, before+1)
	}
	check("GET", callPath+"/latest", guest.Token, nil, 200, &call)
	if call.State != "ended" {
		t.Fatalf("call state after disable = %s, want ended", call.State)
	}
	if _, err := service.RealtimeIdentity(ctx, second.Token); err != centrifuge.DisconnectInvalidToken {
		t.Fatalf("realtime identity after disable = %v, want invalid token", err)
	}
	check("POST", claimPath, owner.Token, nil, 200, &room)
	if room.AgentID != owner.ActorID {
		t.Fatalf("conversation not requeued after disable: %+v", room)
	}
	check("GET", "/v1/session", second.Token, nil, 401, nil)
	login(slug, "member", password, 401, nil)
}
