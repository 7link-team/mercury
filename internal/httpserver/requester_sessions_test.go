package httpserver

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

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
	service := support.New(db)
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
	check("GET", "/v1/conversations/"+room.ID+"/messages", platformCustomer.Token, "", 404, nil)
	check("GET", "/v1/conversations/"+room.ID+"/messages", otherShop.Token, "", 404, nil)
	check("GET", "/v1/conversations/"+room.ID+"/messages", first.Token, "", 404, nil)
}
