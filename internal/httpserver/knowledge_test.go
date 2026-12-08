package httpserver

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestKnowledgeMySQL(t *testing.T) {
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
	api := handler(&atomic.Bool{}, service)
	tenant := strings.ToLower(rand.Text())
	const password = "knowledge test secure password"
	if err := service.BootstrapAdmin(ctx, tenant, "Support", "owner", password); err != nil {
		t.Fatal(err)
	}
	agent, err := service.Provision(ctx, tenant, "Support")
	if err != nil {
		t.Fatal(err)
	}
	outside, err := service.Provision(ctx, strings.ToLower(rand.Text()), "Outside")
	if err != nil {
		t.Fatal(err)
	}

	request := func(method, path, token, body string, want int, result any) {
		t.Helper()
		reply := chatRequest(api, method, path, token, body)
		if reply.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, reply.Code, want, reply.Body)
		}
		if result != nil {
			if err := json.Unmarshal(reply.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	var owner support.Session
	request("POST", "/v1/staff/login", "", `{"tenant":"`+tenant+`","login":"owner","password":"`+password+`"}`, 200, &owner)

	const base = "/v1/knowledge/articles"
	const initial = `{"title":"退款说明","body":"原始答复"}`
	var draft, live support.Article
	request("POST", base, agent.Token, initial, 403, nil)
	request("POST", base, owner.Token, initial, 200, &draft)
	path := base + "/" + draft.ID.String()
	if draft.ID.Zero() || draft.Revision != 1 || draft.Published {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	request("GET", path, agent.Token, "", 404, nil)
	request("GET", path+"?draft=true", agent.Token, "", 403, nil)
	request("GET", base+"?drafts=true", agent.Token, "", 403, nil)
	request("PUT", path+"/publication", owner.Token, `{"revision":1,"published":true}`, 200, &draft)
	request("GET", path, outside.Token, "", 404, nil)
	request("GET", path, agent.Token, "", 200, &live)
	if live.Body != "原始答复" || !live.Published {
		t.Fatalf("unexpected published article: %+v", live)
	}
	request("PUT", path, owner.Token, `{"revision":2,"title":"退款说明","body":"新版答复"}`, 200, &draft)
	request("PUT", path+"/publication", owner.Token, `{"revision":2,"published":false}`, 409, nil)
	request("GET", path, agent.Token, "", 200, &live)
	if live.Body != "原始答复" {
		t.Fatalf("draft change leaked: %+v", live)
	}
	var articles []support.Article
	request("GET", base+"?q=新版", agent.Token, "", 200, &articles)
	if len(articles) != 0 {
		t.Fatalf("draft search leaked: %+v", articles)
	}
	request("PUT", path+"/publication", owner.Token, `{"revision":3,"published":true}`, 200, nil)
	request("GET", base+"?q=新版", agent.Token, "", 200, &articles)
	if len(articles) != 1 || articles[0].ID != draft.ID {
		t.Fatalf("published search missed article: %+v", articles)
	}
	request("GET", base+"?after="+draft.ID.String(), agent.Token, "", 200, &articles)
	if len(articles) != 0 {
		t.Fatalf("cursor returned the cursor article: %+v", articles)
	}
	request("GET", path+"bogus", agent.Token, "", 404, nil)
	request("PUT", path+"/publication", owner.Token, `{"revision":4,"published":false}`, 200, nil)
	request("GET", path, agent.Token, "", 404, nil)
	request("GET", path+"?draft=true", owner.Token, "", 200, &draft)
	if draft.Published || draft.Body != "新版答复" || draft.Revision != 5 {
		t.Fatalf("withdrawal changed the draft: %+v", draft)
	}
}
