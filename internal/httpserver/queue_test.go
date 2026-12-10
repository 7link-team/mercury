package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/centrifugal/centrifuge"
	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestQueuesMySQL(t *testing.T) {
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
	svc := support.New(db)
	svc.SetIDSource(runtime.IDs)
	tenant := strings.ToLower(rand.Text())
	other := strings.ToLower(rand.Text())
	const passwd = "sample secure test password"
	for _, slug := range []string{tenant, other} {
		if err := svc.BootstrapAdmin(ctx, slug, slug, "owner", passwd); err != nil {
			t.Fatal(err)
		}
	}
	var ready atomic.Bool
	api := handler(&ready, svc)
	check := func(method, path, token string, body any, want int, result any) {
		t.Helper()
		var raw []byte
		if body != nil {
			raw, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		resp := chatRequest(api, method, path, token, string(raw))
		if resp.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, resp.Code, want, resp.Body)
		}
		if result != nil {
			if err := json.Unmarshal(resp.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	login := func(slug string) support.Session {
		t.Helper()
		var a support.Session
		check("POST", "/v1/staff/login", "", map[string]string{"tenant": slug, "login": "owner", "password": passwd}, 200, &a)
		return a
	}
	owner, outsider := login(tenant), login(other)
	guest, err := svc.OpenGuest(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	var ownerQueue string
	for _, session := range []support.Session{guest, owner, outsider} {
		identity, err := svc.RealtimeIdentity(ctx, session.Token)
		if err != nil || !identity.ExpiresAt.Equal(session.ExpiresAt.Truncate(time.Microsecond)) {
			t.Fatalf("unexpected realtime identity expiry: %+v, %v", identity, err)
		}
		wantChannels := 2
		if session.ActorID == guest.ActorID {
			wantChannels = 1
		}
		if len(identity.Channels) != wantChannels || identity.Channels[0] != identity.UserID ||
			!strings.HasSuffix(identity.UserID, ":"+session.ActorID.String()) {
			t.Fatalf("unexpected realtime identity channels: %+v", identity)
		}
		if session.ActorID == owner.ActorID {
			ownerQueue = identity.Channels[1]
		}
		if session.ActorID == outsider.ActorID && identity.Channels[1] == ownerQueue {
			t.Fatal("tenant queues share a realtime channel")
		}
	}
	agent, err := svc.Provision(ctx, tenant, tenant)
	if err != nil {
		t.Fatal(err)
	}
	var billing, foreign support.Queue
	check("POST", "/v1/queues", owner.Token, map[string]string{"name": "Billing"}, 200, &billing)
	check("POST", "/v1/queues", outsider.Token, map[string]string{"name": "Foreign"}, 200, &foreign)
	check("POST", "/v1/queues", agent.Token, map[string]string{"name": "Extra"}, 403, nil)
	var queues support.QueuePage
	check("GET", "/v1/queues", guest.Token, nil, 200, &queues)
	if len(queues.Items) != 1 || queues.Items[0].ID != billing.ID || queues.NextCursor != "" {
		t.Fatalf("tenant queues: %+v", queues)
	}
	path := "/v1/queues/" + billing.ID.String() + "/members/"
	membersURL := strings.TrimSuffix(path, "/")
	check("GET", membersURL, guest.Token, nil, 403, nil)
	check("GET", membersURL, agent.Token, nil, 403, nil)
	check("GET", membersURL, outsider.Token, nil, 404, nil)
	check("PUT", path+outsider.ActorID.String(), owner.Token, map[string]bool{"member": true}, 404, nil)

	var room support.Conversation
	payload := map[string]string{"request_key": "billing-conversation", "subject": "Private billing", "queue_id": foreign.ID.String()}
	check("POST", "/v1/conversations", guest.Token, payload, 404, nil)
	payload["queue_id"] = billing.ID.String()
	check("POST", "/v1/conversations", guest.Token, payload, 200, &room)
	if room.QueueID != billing.ID {
		t.Fatalf("queue missing: %+v", room)
	}
	var rooms []support.Conversation
	check("GET", "/v1/conversations", agent.Token, nil, 200, &rooms)
	if len(rooms) != 0 {
		t.Fatalf("nonmember can list queued room: %+v", rooms)
	}
	base := "/v1/conversations/" + room.ID.String()
	transferURL := "/v1/conversations/transfer-targets?conversation_id=" + room.ID.String()
	check("GET", transferURL, guest.Token, nil, 403, nil)
	check("GET", transferURL, agent.Token, nil, 404, nil)
	check("POST", base+"/claim", agent.Token, nil, 404, nil)
	check("PUT", path+agent.ActorID.String(), owner.Token, map[string]bool{"member": true}, 200, nil)
	check("GET", "/v1/conversations", agent.Token, nil, 200, &rooms)
	if len(rooms) != 1 || rooms[0].ID != room.ID {
		t.Fatalf("member cannot list queued room: %+v", rooms)
	}
	check("POST", base+"/claim", agent.Token, nil, 200, nil)
	var targets []support.TransferTarget
	check("GET", transferURL, agent.Token, nil, 200, &targets)
	if len(targets) != 0 {
		t.Fatalf("nonmember is offered as a transfer target: %+v", targets)
	}
	check("POST", base+"/transfer", agent.Token, map[string]string{"agent_id": owner.ActorID.String()}, 404, nil)
	check("PUT", path+agent.ActorID.String(), owner.Token, map[string]bool{"member": false}, 409, nil)
	check("PUT", path+owner.ActorID.String(), owner.Token, map[string]bool{"member": true}, 200, nil)
	check("GET", membersURL, owner.Token, nil, 200, &targets)
	if len(targets) != 1 || targets[0].ID != owner.ActorID || targets[0].Login != "owner" {
		t.Fatalf("queue directory returned unexpected named members: %+v", targets)
	}
	check("GET", membersURL+"?after=owner", owner.Token, nil, 200, &targets)
	if len(targets) != 0 {
		t.Fatalf("member cursor included the boundary: %+v", targets)
	}
	check("GET", transferURL, agent.Token, nil, 200, &targets)
	if len(targets) != 1 || targets[0].ID != owner.ActorID {
		t.Fatalf("expected the queue owner as the only transfer target: %+v", targets)
	}
	check("POST", base+"/transfer", agent.Token, map[string]string{"agent_id": owner.ActorID.String()}, 200, nil)
	check("GET", transferURL, agent.Token, nil, 404, nil)
	check("PUT", path+agent.ActorID.String(), owner.Token, map[string]bool{"member": false}, 200, nil)
	check("POST", base+"/close", owner.Token, nil, 200, nil)
	check("GET", transferURL, owner.Token, nil, 404, nil)
	check("PUT", path+owner.ActorID.String(), owner.Token, map[string]bool{"member": false}, 200, nil)
	check("GET", base+"/messages", owner.Token, nil, 200, nil)
	check("POST", "/v1/session/logout", owner.Token, nil, 200, nil)
	if _, err := svc.RealtimeIdentity(ctx, owner.Token); err != centrifuge.DisconnectInvalidToken {
		t.Fatalf("revoked session returned %v", err)
	}
}
