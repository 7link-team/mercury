package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestInboxMySQL(t *testing.T) {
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
	chat := newMySQLSupport(t, db)
	tenant := strings.ToLower(rand.Text())
	seed := func(slug string) support.Session {
		t.Helper()
		session, err := chat.Provision(ctx, slug, slug)
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	agent, next, other := seed(tenant), seed(tenant), seed(strings.ToLower(rand.Text()))
	guest, err := chat.OpenGuest(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	var ready atomic.Bool
	api := handler(&ready, chat)
	check := func(method, path, token, body string, want int, out any) {
		t.Helper()
		got := chatRequest(api, method, path, token, body)
		if got.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, got.Code, want, got.Body)
		}
		if out != nil {
			if err := json.Unmarshal(got.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	makeRoom := func(key string) support.Conversation {
		t.Helper()
		var room support.Conversation
		check("POST", "/v1/conversations", guest.Token, `{"request_key":"`+key+`","subject":"Support `+key+`"}`, 200, &room)
		return room
	}
	room := makeRoom("first")
	second := makeRoom("second")
	third := makeRoom("third")
	const pagePath = "/v1/conversations/page"
	base := "/v1/conversations/" + room.ID.String()
	check("POST", base+"/messages", guest.Token, `{"request_key":"msg1","body":"Secret invoice 宁"}`, 200, nil)
	var page support.InboxPage
	check("GET", pagePath+"?q="+url.QueryEscape("宁"), agent.Token, "", 200, &page)
	if len(page.Items) != 0 {
		t.Fatal("unassigned message text returned in search")
	}
	check("GET", pagePath+"?limit=2", guest.Token, "", 200, &page)
	if len(page.Items) != 2 || page.Items[0].ID != third.ID || page.Items[1].ID != second.ID || page.NextCursor == "" {
		t.Fatalf("first page: %+v", page)
	}
	cursor := page.NextCursor
	page = support.InboxPage{}
	check("GET", pagePath+"?limit=2&cursor="+url.QueryEscape(cursor), guest.Token, "", 200, &page)
	if len(page.Items) != 1 || page.Items[0].ID != room.ID || page.NextCursor != "" || page.Items[0].Unread != 0 {
		t.Fatalf("tail page: %+v", page)
	}
	check("GET", pagePath+"?cursor=garbage!", guest.Token, "", 400, nil)
	check("POST", base+"/claim", agent.Token, "", 200, nil)

	check("GET", pagePath+"?q="+url.QueryEscape("宁"), agent.Token, "", 200, &page)
	if len(page.Items) != 1 || page.Items[0].Unread != 1 {
		t.Fatalf("unread match: %+v", page)
	}
	check("PUT", base+"/read", other.Token, `{"sequence":1}`, 404, nil)
	check("PUT", base+"/read", agent.Token, `{"sequence":2}`, 400, nil)
	check("PUT", base+"/read", agent.Token, `{"sequence":1}`, 200, nil)
	check("GET", pagePath+"?q=first", guest.Token, "", 200, &page)
	if len(page.Items) != 1 || page.Items[0].PeerReadSequence != 1 {
		t.Fatalf("peer read receipt: %+v", page)
	}
	check("POST", base+"/messages", guest.Token, `{"request_key":"msg2","body":"second"}`, 200, nil)
	check("PUT", base+"/read", agent.Token, `{"sequence":2}`, 200, nil)
	check("PUT", base+"/read", agent.Token, `{"sequence":1}`, 200, nil)
	check("GET", pagePath+"?q=first", agent.Token, "", 200, &page)
	if len(page.Items) != 1 || page.Items[0].ReadSequence != 2 || page.Items[0].Unread != 0 {
		t.Fatalf("read marker regressed: %+v", page)
	}
	check("POST", base+"/transfer", agent.Token, `{"agent_id":"`+next.ActorID.String()+`"}`, 200, nil)
	check("GET", pagePath+"?q="+url.QueryEscape("宁"), agent.Token, "", 200, &page)
	if len(page.Items) != 0 {
		t.Fatal("former assignee can search body")
	}
	check("GET", pagePath+"?q="+url.QueryEscape("宁"), next.Token, "", 200, &page)
	if len(page.Items) != 1 || page.Items[0].Unread != 2 {
		t.Fatalf("new assignee inherits wrong read marker: %+v", page)
	}

	// One conversation at its address has the inbox's visibility.
	var item support.InboxItem
	check("GET", base, guest.Token, "", 200, &item)
	if item.ID != room.ID || item.Subject != "Support first" || item.Channel != "chat" {
		t.Fatalf("requester's own conversation: %+v", item)
	}
	item = support.InboxItem{}
	check("GET", base, next.Token, "", 200, &item)
	if item.ID != room.ID || item.Unread != 2 || item.Requester == nil {
		t.Fatalf("assignee's conversation: %+v", item)
	}
	check("GET", "/v1/conversations/"+second.ID.String(), agent.Token, "", 200, &item)
	if item.ID != second.ID || item.AgentID != 0 {
		t.Fatalf("waiting conversation in the agent's queues: %+v", item)
	}
	check("GET", base, agent.Token, "", 404, nil)
	check("GET", base, other.Token, "", 404, nil)
	check("GET", "/v1/conversations/not-a-conversation", guest.Token, "", 404, nil)
}
