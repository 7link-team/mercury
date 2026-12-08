package httpserver

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestRequesterSessionsMySQL(t *testing.T) {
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
	defer db.Close()
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	service := support.New(db)
	service.SetIDSource(runtime.IDs)
	merchantTenant, platformTenant := strings.ToLower(rand.Text()), strings.ToLower(rand.Text())
	merchantKey, platformKey := rand.Text()+rand.Text(), rand.Text()+rand.Text()
	for _, tenant := range []string{merchantTenant, platformTenant} {
		if _, err := service.Provision(ctx, tenant, "Requester test"); err != nil {
			t.Fatal(err)
		}
	}
	keys, err := json.Marshal(map[string]string{merchantTenant: merchantKey, platformTenant: platformKey})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ConfigureRequesterSessions(strings.NewReader(string(keys))); err != nil {
		t.Fatal(err)
	}
	var ready atomic.Bool
	api := handler(&ready, service)
	check := func(method, path, token, body string, status int, out any) {
		t.Helper()
		resp := chatRequest(api, method, path, token, body)
		if resp.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, resp.Code, status, resp.Body)
		}
		if out != nil {
			if err := json.Unmarshal(resp.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	exchange := func(tenant, secret, body string, status int) support.Session {
		t.Helper()
		var session support.Session
		var output any
		if status == 200 {
			output = &session
		}
		check("POST", "/v1/tenants/"+tenant+"/requester-sessions", secret, body, status, output)
		return session
	}
	const customer = `{"kind":"customer","subject":"customer-14"}`
	const merchant = `{"kind":"merchant","subject":"customer-14","shop":"shop-7"}`
	exchange(merchantTenant, "", customer, 401)
	exchange(platformTenant, merchantKey, customer, 401)
	exchange(platformTenant, platformKey, `{"kind":"merchant","subject":"customer-14"}`, 400)
	exchange(platformTenant, platformKey, `{"kind":"customer","subject":"customer-14","shop":"shop-7"}`, 400)
	first := exchange(merchantTenant, merchantKey, customer, 200)
	var identity support.SessionInfo
	check("GET", "/v1/session", first.Token, "", 200, &identity)
	if identity.ActorID != first.ActorID || identity.Role != "guest" || !identity.ExpiresAt.Equal(first.ExpiresAt) {
		t.Fatalf("unexpected requester identity: %+v", identity)
	}
	concurrent := make([]*support.Session, 4)
	var writes sync.WaitGroup
	for index := range concurrent {
		writes.Go(func() {
			resp := chatRequest(api, "POST", "/v1/tenants/"+merchantTenant+"/requester-sessions", merchantKey, customer)
			if resp.Code != 200 {
				t.Errorf("concurrent exchange returned %d: %s", resp.Code, resp.Body)
				return
			}
			var session support.Session
			if err := json.Unmarshal(resp.Body.Bytes(), &session); err != nil {
				t.Error(err)
				return
			}
			concurrent[index] = &session
		})
	}
	writes.Wait()
	tokens := map[string]bool{first.Token: true}
	for _, session := range concurrent {
		if session == nil || session.ActorID != first.ActorID || tokens[session.Token] {
			t.Fatalf("concurrent exchange must reuse the actor and issue a unique token: %+v", session)
		}
		tokens[session.Token] = true
	}
	check("GET", "/v1/session", merchantKey, "", 401, nil)
	var room support.Conversation
	check("POST", "/v1/conversations", first.Token, `{"request_key":"merchant-request","subject":"Shop support"}`, 200, &room)
	next := exchange(merchantTenant, merchantKey, customer, 200)
	if next.ActorID != first.ActorID || next.Token == first.Token {
		t.Fatal("persistent requester and a new token are required")
	}
	var conversations []support.Conversation
	check("GET", "/v1/conversations", next.Token, "", 200, &conversations)
	if len(conversations) != 1 || conversations[0].ID != room.ID {
		t.Fatalf("requester lost existing conversation: %+v", conversations)
	}
	platformCustomer := exchange(platformTenant, platformKey, customer, 200)
	platformMerchant := exchange(platformTenant, platformKey, merchant, 200)
	otherShop := exchange(platformTenant, platformKey, `{"kind":"merchant","subject":"customer-14","shop":"shop-8"}`, 200)
	if platformCustomer.ActorID == first.ActorID || platformMerchant.ActorID == platformCustomer.ActorID || otherShop.ActorID == platformMerchant.ActorID {
		t.Fatal("tenant, requester type and shop must isolate identities")
	}
	check("POST", "/v1/conversations", platformMerchant.Token, `{"request_key":"platform-request","subject":"Merchant support"}`, 200, &room)
	check("GET", "/v1/conversations/"+room.ID.String()+"/messages", platformCustomer.Token, "", 404, nil)
	check("GET", "/v1/conversations/"+room.ID.String()+"/messages", otherShop.Token, "", 404, nil)
	check("GET", "/v1/conversations/"+room.ID.String()+"/messages", first.Token, "", 404, nil)

	nextQueueID := func() string {
		id, err := runtime.IDs.Next()
		if err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(id, 10)
	}
	shopQueue, customerQueue, merchantQueue := nextQueueID(), nextQueueID(), nextQueueID()
	var oldGuest support.Session
	check("POST", "/v1/tenants/"+platformTenant+"/guest-sessions", "", "", 200, &oldGuest)
	policies, err := json.Marshal(map[string]map[string]any{
		merchantTenant: {"secret": merchantKey, "require_routed_requesters": true},
		platformTenant: {"secret": platformKey, "require_routed_requesters": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ConfigureRequesterSessions(strings.NewReader(string(policies))); err != nil {
		t.Fatal(err)
	}
	check("POST", "/v1/tenants/"+platformTenant+"/guest-sessions", "", "", 403, nil)
	exchange(platformTenant, platformKey, customer, 400)
	for _, fixture := range []struct{ tenant, id, name string }{
		{merchantTenant, shopQueue, "Shop support"},
		{platformTenant, customerQueue, "Customer support"},
		{platformTenant, merchantQueue, "Merchant support"},
	} {
		if _, err := db.ExecContext(ctx, `INSERT INTO support_queues (tenant_id, id, name)
			SELECT id, ?, ? FROM tenants WHERE slug = ?`, fixture.id, fixture.name, fixture.tenant); err != nil {
			t.Fatal(err)
		}
	}
	withQueue := func(body, queue string) string {
		return strings.TrimSuffix(body, "}") + `,"queue_id":"` + queue + `"}`
	}
	check("POST", "/v1/conversations", oldGuest.Token, withQueue(`{"request_key":"old-guest","subject":"Old guest"}`, customerQueue), 403, nil)
	check("POST", "/v1/conversations", platformCustomer.Token, withQueue(`{"request_key":"old-session","subject":"Old requester"}`, customerQueue), 403, nil)
	exchange(platformTenant, platformKey, withQueue(customer, shopQueue), 404)
	for _, route := range []struct{ name, tenant, key, identity, queue, denied string }{
		{"customer to shop", merchantTenant, merchantKey, customer, shopQueue, customerQueue},
		{"customer to platform", platformTenant, platformKey, customer, customerQueue, merchantQueue},
		{"merchant to platform", platformTenant, platformKey, merchant, merchantQueue, customerQueue},
	} {
		t.Log(route.name)
		requester := exchange(route.tenant, route.key, withQueue(route.identity, route.queue), 200)
		var queues []support.Queue
		check("GET", "/v1/queues", requester.Token, "", 200, &queues)
		if len(queues) != 1 || queues[0].ID.String() != route.queue {
			t.Fatalf("authorized queues = %+v", queues)
		}
		const creation = `{"request_key":"routed-request","subject":"Queue routing"}`
		check("POST", "/v1/conversations", requester.Token, withQueue(creation, route.denied), 403, nil)
		var routed support.Conversation
		check("POST", "/v1/conversations", requester.Token, creation, 200, &routed)
		if routed.QueueID.String() != route.queue {
			t.Fatalf("created queue = %s, want %s", routed.QueueID, route.queue)
		}
		agent, err := service.Provision(ctx, route.tenant, "Queue test")
		if err != nil {
			t.Fatal(err)
		}
		claim := "/v1/conversations/" + routed.ID.String() + "/claim"
		check("POST", claim, agent.Token, "", 404, nil)
		if _, err := db.ExecContext(ctx, `INSERT INTO support_queue_members (tenant_id, queue_id, agent_id)
			SELECT id, ?, ? FROM tenants WHERE slug = ?`, route.queue, agent.ActorID, route.tenant); err != nil {
			t.Fatal(err)
		}
		check("POST", claim, agent.Token, "", 200, nil)
		messages := "/v1/conversations/" + routed.ID.String() + "/messages"
		check("POST", messages, requester.Token, `{"request_key":"customer","body":"I need help"}`, 200, nil)
		check("POST", messages, agent.Token, `{"request_key":"agent","body":"How can I help?"}`, 200, nil)
		var history []support.Message
		check("GET", messages, requester.Token, "", 200, &history)
		if len(history) != 2 || history[0].AuthorID != requester.ActorID || history[1].AuthorID != agent.ActorID {
			t.Fatalf("unexpected message history: %+v", history)
		}
	}
	revoke := "/v1/tenants/" + platformTenant + "/requester-sessions/revoke"
	anotherDevice := exchange(platformTenant, platformKey, withQueue(merchant, merchantQueue), 200)
	check("POST", revoke, merchantKey, merchant, 401, nil)
	check("POST", revoke, platformMerchant.Token, merchant, 401, nil)
	check("POST", revoke, platformKey, withQueue(merchant, merchantQueue), 400, nil)
	check("GET", "/v1/session", anotherDevice.Token, "", 200, nil)
	check("POST", revoke, platformKey, merchant, 200, nil)
	check("POST", revoke, platformKey, merchant, 200, nil)
	check("POST", revoke, platformKey, `{"kind":"customer","subject":"unseen"}`, 200, nil)
	check("GET", "/v1/session", platformMerchant.Token, "", 401, nil)
	check("GET", "/v1/session", anotherDevice.Token, "", 401, nil)
	check("GET", "/v1/session", otherShop.Token, "", 200, nil)
	check("GET", "/v1/session", platformCustomer.Token, "", 200, nil)
	restored := exchange(platformTenant, platformKey, withQueue(merchant, merchantQueue), 200)
	check("GET", "/v1/conversations", restored.Token, "", 200, &conversations)
	if restored.ActorID != platformMerchant.ActorID || len(conversations) != 2 {
		t.Fatalf("restored member has unexpected conversation history: %+v", conversations)
	}
}
