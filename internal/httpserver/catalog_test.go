package httpserver

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/platformauth"
	"sevenlink.im/internal/settings"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

// catalogCall is one request the test platform received from IM.
type catalogCall struct {
	path, language, query string
	claims                map[string]any
}

// TestProductCatalogMySQL covers the live product catalog: IM's signing key
// and JWKS, the token the platform verifies, search and lookup with
// normalization, failures, who may look up what, and product cards that the
// server builds from the catalog.
func TestProductCatalogMySQL(t *testing.T) {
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
	// Each run uses a new IM_SETTINGS_KEY, which cannot open a key an earlier run sealed.
	if _, err := db.ExecContext(ctx, `DELETE FROM platform_signing_keys`); err != nil {
		t.Fatal(err)
	}
	settingsKey := make([]byte, 32)
	rand.Read(settingsKey)
	store, err := settings.NewStore(db, base64.StdEncoding.EncodeToString(settingsKey), runtime.IDs.Next)
	if err != nil {
		t.Fatal(err)
	}

	service := support.New(db)
	service.SetIDSource(runtime.IDs)
	signer := testPlatform(t, service)
	api := handler(&atomic.Bool{}, service)
	im := httptest.NewServer(api)
	defer im.Close()

	// The platform verifies every call against IM's published keys.
	var mu sync.Mutex
	var calls []catalogCall
	var platformURL string
	verify := func(r *http.Request) (map[string]any, error) {
		parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
		if len(parts) != 3 {
			return nil, errors.New("no bearer JWT")
		}
		var header struct{ Alg, Kid, Typ string }
		raw, _ := base64.RawURLEncoding.DecodeString(parts[0])
		if json.Unmarshal(raw, &header) != nil || header.Alg != "EdDSA" || header.Typ != "JWT" {
			return nil, fmt.Errorf("header %s", raw)
		}
		response, err := http.Get(im.URL + "/v1/platform/jwks.json")
		if err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		keys, err := platformauth.ParseJWKS(body)
		if err != nil {
			return nil, err
		}
		key, ok := keys[header.Kid].(ed25519.PublicKey)
		signature, _ := base64.RawURLEncoding.DecodeString(parts[2])
		if !ok || !ed25519.Verify(key, []byte(parts[0]+"."+parts[1]), signature) {
			return nil, errors.New("bad signature")
		}
		payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
		claims := map[string]any{}
		return claims, json.Unmarshal(payload, &claims)
	}
	variants := make([]string, 101)
	for i := range variants {
		variants[i] = fmt.Sprintf(`{"id":"many-%d","options":{},"available":true}`, i)
	}
	products := map[string]string{
		"lamp": `{"id":"lamp","title":"Desk lamp","price":"RM 59.00","image":"https://cdn.example.com/lamp.jpg","url":"https://shop.example.com/p/lamp",
			"options":[{"name":"Colour","values":["Black","White"]},{"name":"Size","values":["S","M"]}],
			"variants":[
				{"id":"lamp-bs","options":{"Colour":"Black","Size":"S"},"available":true},
				{"id":"lamp-ws","options":{"Colour":"White","Size":"S"},"available":false,"image":"https://cdn.example.com/lamp-white.jpg"},
				{"id":"lamp-http","options":{"Colour":"Black","Size":"M"},"url":"http://shop.example.com/p/lamp-m","available":true},
				{"id":"lamp-bidi","title":"Black ‮M","options":{"Colour":"Black","Size":"M"},"available":true}]}`,
		"mug":  `{"id":"mug","title":"Mug","price":"RM 10.00"}`,
		"many": `{"id":"many","title":"Many","variants":[` + strings.Join(variants, ",") + `]}`,
	}
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := verify(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		mu.Lock()
		calls = append(calls, catalogCall{path: r.URL.Path, language: r.Header.Get("Accept-Language"), query: r.URL.RawQuery, claims: claims})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		id, lookup := strings.CutPrefix(r.URL.Path, "/catalog/products/")
		switch {
		case r.URL.Path == "/catalog/products" && r.URL.Query().Get("q") == "broken":
			io.WriteString(w, `{"items":`)
		case r.URL.Path == "/catalog/products":
			io.WriteString(w, `{"items":[`+products["lamp"]+`,`+products["many"]+`,
				{"id":"bad-image","title":"Bad image","image":"http://cdn.example.com/a.jpg"},
				{"id":"bidi","title":"Lamp ⁧x"},`+products["mug"]+`,42],"next_cursor":"page-2"}`)
		case lookup && id == "slow":
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
		case lookup && id == "redirect":
			http.Redirect(w, r, "https://elsewhere.example.com/products/lamp", http.StatusFound)
		case lookup && products[id] != "":
			io.WriteString(w, products[id])
		default:
			http.NotFound(w, r)
		}
	}))
	defer catalog.Close()
	platformURL = catalog.URL
	callsTo := func(path string) []catalogCall {
		mu.Lock()
		defer mu.Unlock()
		var matched []catalogCall
		for _, call := range calls {
			if call.path == path {
				matched = append(matched, call)
			}
		}
		return matched
	}

	// Configuration is refused unless it is safe.
	for _, bad := range []string{"ftp://shop.example.com", "http://shop.example.com/catalog", "https://user:pass@shop.example.com",
		"https://shop.example.com/catalog?x=1", "https://shop.example.com/#x", "/catalog"} {
		if err := support.New(db).ConfigureCatalog(bad, store); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	keyless, _ := settings.NewStore(db, "", runtime.IDs.Next)
	if err := support.New(db).ConfigureCatalog(catalog.URL+"/catalog", keyless); err == nil {
		t.Error("a catalog without IM_SETTINGS_KEY was accepted")
	}
	if err := service.ConfigureCatalog(catalog.URL+"/catalog/", store); err != nil {
		t.Fatal(err)
	}
	second := support.New(db)
	second.SetIDSource(runtime.IDs)
	if err := second.ConfigureCatalog(catalog.URL+"/catalog", store); err != nil {
		t.Fatal(err)
	}
	secondAPI := handler(&atomic.Bool{}, second)
	off := support.New(db)
	off.SetIDSource(runtime.IDs)
	offAPI := handler(&atomic.Bool{}, off)

	// Two replicas asked at once create exactly one key and publish it.
	var wait sync.WaitGroup
	documents := make([]support.JWKS, 16)
	for i := range documents {
		wait.Add(1)
		go func() {
			defer wait.Done()
			target := api
			if i%2 == 1 {
				target = secondAPI
			}
			reply := chatRequest(target, "GET", "/v1/platform/jwks.json", "", "")
			if reply.Code != 200 || reply.Header().Get("Cache-Control") != "public, max-age=300" {
				t.Errorf("JWKS: %d %q %s", reply.Code, reply.Header().Get("Cache-Control"), reply.Body)
			}
			json.Unmarshal(reply.Body.Bytes(), &documents[i])
		}()
	}
	wait.Wait()
	for _, document := range documents {
		if len(document.Keys) != 1 || document.Keys[0] != documents[0].Keys[0] || document.Keys[0].Crv != "Ed25519" || document.Keys[0].Alg != "EdDSA" {
			t.Fatalf("JWKS documents differ: %+v and %+v", documents[0], document)
		}
	}
	var stored, active int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(active) FROM platform_signing_keys`).Scan(&stored, &active); err != nil || stored != 1 || active != 1 {
		t.Fatalf("stored keys: %d active %d (%v)", stored, active, err)
	}
	var sealed string
	db.QueryRowContext(ctx, `SELECT private_key FROM platform_signing_keys`).Scan(&sealed)
	if !strings.Contains(sealed, `"sealed"`) {
		t.Fatalf("the private key is not sealed: %s", sealed)
	}

	type request struct {
		api      http.Handler
		method   string
		path     string
		token    string
		body     string
		language string
	}
	send := func(r request, want int, out any) string {
		t.Helper()
		if r.api == nil {
			r.api = api
		}
		message := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
		message.RemoteAddr = "192.0.2.10:1234"
		if r.body != "" {
			message.Header.Set("Content-Type", "application/json")
		}
		if r.token != "" {
			message.Header.Set("Authorization", "Bearer "+r.token)
		}
		if r.language != "" {
			message.Header.Set("Accept-Language", r.language)
		}
		reply := httptest.NewRecorder()
		r.api.ServeHTTP(reply, message)
		if reply.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", r.method, r.path, reply.Code, want, reply.Body)
		}
		if out != nil {
			reflect.ValueOf(out).Elem().SetZero()
			if err := json.Unmarshal(reply.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		var problem struct{ Detail string }
		json.Unmarshal(reply.Body.Bytes(), &problem)
		return problem.Detail
	}

	tenant, other := strings.ToLower(rand.Text()), strings.ToLower(rand.Text())
	staff := func(org, subject string) support.Session {
		t.Helper()
		var session support.Session
		send(request{method: "POST", path: "/v1/platform/sessions", body: assertion(signer, map[string]any{"act": "staff",
			"tenant": map[string]any{"id": org}, "sub": subject, "name": subject, "role": "agent", "queues": []string{"Sales"}})}, 200, &session)
		return session
	}
	agentA, agentB, outsider := staff(tenant, "agent-a"), staff(tenant, "agent-b"), staff(other, "outside-agent")
	customer := func(subject, item string) (support.Session, string) {
		t.Helper()
		var session support.Session
		send(request{method: "POST", path: "/v1/platform/sessions", body: assertion(signer, requesterClaims(tenant, subject,
			map[string]any{"queue": "Sales"}))}, 200, &session)
		var room support.Conversation
		send(request{method: "POST", path: "/v1/conversations", token: session.Token, body: `{"request_key":"catalog-` + subject +
			`","subject":"About a product","context":{"locale":"zh-CN","item":{"type":"product","id":"` + item + `","variant_id":"lamp-bs"}}}`}, 200, &room)
		return session, room.ID.String()
	}
	buyer, lampRoom := customer("buyer", "lamp")
	mugBuyer, mugRoom := customer("mug-buyer", "mug")

	// With the URL unset the feature is off.
	var capabilities support.Capabilities
	send(request{api: offAPI, method: "GET", path: "/v1/capabilities", token: agentA.Token}, 200, &capabilities)
	if capabilities.Catalog {
		t.Fatal("catalog reported without IM_PLATFORM_CATALOG_URL")
	}
	send(request{api: offAPI, method: "GET", path: "/v1/platform/jwks.json"}, 404, nil)
	send(request{api: offAPI, method: "GET", path: "/v1/catalog/products", token: agentA.Token}, 404, nil)
	send(request{api: offAPI, method: "GET", path: "/v1/catalog/products/lamp", token: agentA.Token}, 404, nil)
	send(request{api: offAPI, method: "POST", path: "/v1/conversations/" + lampRoom + "/catalog-cards", token: agentA.Token,
		body: `{"request_key":"off","product_id":"lamp"}`}, 404, nil)
	for _, session := range []support.Session{agentA, buyer} {
		send(request{method: "GET", path: "/v1/capabilities", token: session.Token}, 200, &capabilities)
		if !capabilities.Catalog {
			t.Fatal("catalog not reported")
		}
	}

	// Search: the platform sees a valid token for the agent, the agent's language
	// and the query; invalid products are left out.
	var page support.CatalogPage
	send(request{method: "GET", path: "/v1/catalog/products?q=lamp", token: agentA.Token, language: "ms-MY,en;q=0.8"}, 200, &page)
	if len(page.Items) != 2 || page.Items[0].ID != "lamp" || page.Items[1].ID != "mug" || page.NextCursor != "page-2" {
		t.Fatalf("search page: %+v", page)
	}
	lamp := page.Items[0]
	if len(lamp.Variants) != 2 || lamp.Variants[0].ID != "lamp-bs" || lamp.Variants[1].ID != "lamp-ws" || lamp.Variants[1].Available ||
		len(lamp.Options) != 2 || lamp.Options[0].Name != "Colour" {
		t.Fatalf("lamp from search: %+v", lamp)
	}
	searches := callsTo("/catalog/products")
	search := searches[len(searches)-1]
	claims := search.claims
	if claims["iss"] != "7link-im" || claims["aud"] != platformURL || claims["tenant"] != tenant || claims["sub"] != agentA.ActorID.String() ||
		claims["role"] != "agent" || claims["exp"].(float64)-claims["iat"].(float64) != 60 || len(claims["jti"].(string)) < 16 {
		t.Fatalf("search claims: %v", claims)
	}
	if search.language != "ms-MY" || search.query != "limit=20&q=lamp" {
		t.Fatalf("search request: %+v", search)
	}
	send(request{method: "GET", path: "/v1/catalog/products?cursor=page-2&limit=1", token: agentA.Token}, 200, &page)
	if len(page.Items) != 1 {
		t.Fatalf("limit: %+v", page)
	}
	searches = callsTo("/catalog/products")
	if search = searches[len(searches)-1]; search.query != "cursor=page-2&limit=1" || searches[0].claims["jti"] == search.claims["jti"] {
		t.Fatalf("second search: %+v", search)
	}
	if detail := send(request{method: "GET", path: "/v1/catalog/products?q=broken", token: agentA.Token}, 503, nil); detail != "catalog_unavailable" {
		t.Fatalf("broken page: %q", detail)
	}
	send(request{method: "GET", path: "/v1/catalog/products", token: buyer.Token}, 403, nil)
	send(request{method: "GET", path: "/v1/catalog/products"}, 401, nil)
	// Another organization's agent searches its own organization.
	send(request{method: "GET", path: "/v1/catalog/products", token: outsider.Token}, 200, &page)
	if searches = callsTo("/catalog/products"); searches[len(searches)-1].claims["tenant"] != other {
		t.Fatalf("outsider search claims: %v", searches[len(searches)-1].claims)
	}

	// Lookup.
	var product support.CatalogProduct
	send(request{method: "GET", path: "/v1/catalog/products/lamp", token: agentA.Token}, 200, &product)
	if !reflect.DeepEqual(product, lamp) {
		t.Fatalf("lookup differs from search: %+v", product)
	}
	send(request{method: "GET", path: "/v1/catalog/products/missing", token: agentA.Token}, 404, nil)
	for _, broken := range []string{"many", "redirect"} {
		if detail := send(request{method: "GET", path: "/v1/catalog/products/" + broken, token: agentA.Token}, 503, nil); detail != "catalog_unavailable" {
			t.Fatalf("%s: %q", broken, detail)
		}
	}
	started := time.Now()
	if detail := send(request{method: "GET", path: "/v1/catalog/products/slow", token: agentA.Token}, 503, nil); detail != "catalog_unavailable" {
		t.Fatalf("slow: %q", detail)
	}
	if elapsed := time.Since(started); elapsed < 3*time.Second || elapsed > 6*time.Second {
		t.Fatalf("timeout after %s", elapsed)
	}
	// An agent's lookup for a conversation uses the conversation's language.
	send(request{method: "GET", path: "/v1/catalog/products/mug?conversation_id=" + lampRoom, token: agentA.Token, language: "en-US"}, 200, &product)
	if lookups := callsTo("/catalog/products/mug"); lookups[len(lookups)-1].language != "zh-CN" {
		t.Fatalf("conversation language: %+v", lookups[len(lookups)-1])
	}
	send(request{method: "GET", path: "/v1/catalog/products/lamp?conversation_id=" + lampRoom, token: outsider.Token}, 404, nil)

	// A requester looks up only the product of their own conversation.
	send(request{method: "GET", path: "/v1/catalog/products/lamp?conversation_id=" + lampRoom, token: buyer.Token}, 200, &product)
	if product.ID != "lamp" || len(product.Variants) != 2 {
		t.Fatalf("requester lookup: %+v", product)
	}
	lookups := callsTo("/catalog/products/lamp")
	if last := lookups[len(lookups)-1]; last.claims["role"] != "requester" || last.claims["sub"] != buyer.ActorID.String() || last.language != "zh-CN" {
		t.Fatalf("requester lookup call: %+v", last)
	}
	send(request{method: "GET", path: "/v1/catalog/products/lamp?conversation_id=" + lampRoom, token: buyer.Token}, 200, &product)
	if len(callsTo("/catalog/products/lamp")) != len(lookups) {
		t.Fatal("a repeated lookup within 30 seconds asked the platform again")
	}
	send(request{method: "GET", path: "/v1/catalog/products/lamp", token: buyer.Token}, 404, nil)
	send(request{method: "GET", path: "/v1/catalog/products/mug?conversation_id=" + lampRoom, token: buyer.Token}, 404, nil)
	send(request{method: "GET", path: "/v1/catalog/products/lamp?conversation_id=" + mugRoom, token: buyer.Token}, 404, nil)
	send(request{method: "GET", path: "/v1/catalog/products/mug?conversation_id=" + mugRoom, token: mugBuyer.Token}, 200, &product)

	// Agent cards come from the catalog.
	send(request{method: "POST", path: "/v1/conversations/" + lampRoom + "/claim", token: agentA.Token}, 200, nil)
	cards := "/v1/conversations/" + lampRoom + "/catalog-cards"
	send(request{method: "POST", path: cards, token: agentB.Token, body: `{"request_key":"card-1","product_id":"lamp","variant_id":"lamp-ws"}`}, 404, nil)
	send(request{method: "POST", path: cards, token: outsider.Token, body: `{"request_key":"card-1","product_id":"lamp","variant_id":"lamp-ws"}`}, 404, nil)
	send(request{method: "POST", path: cards, token: buyer.Token, body: `{"request_key":"card-1","product_id":"lamp","variant_id":"lamp-ws"}`}, 403, nil)
	if detail := send(request{method: "POST", path: cards, token: agentA.Token, body: `{"request_key":"card-1","product_id":"lamp"}`}, 400, nil); detail != "variant_required" {
		t.Fatalf("no variant: %q", detail)
	}
	for _, variant := range []string{"nope", "lamp-http"} {
		if detail := send(request{method: "POST", path: cards, token: agentA.Token,
			body: `{"request_key":"card-1","product_id":"lamp","variant_id":"` + variant + `"}`}, 400, nil); detail != "unknown_variant" {
			t.Fatalf("variant %s: %q", variant, detail)
		}
	}
	send(request{method: "POST", path: cards, token: agentA.Token, body: `{"request_key":"card-1","product_id":"missing"}`}, 404, nil)
	var sent, again support.Message
	send(request{method: "POST", path: cards, token: agentA.Token, body: `{"request_key":"card-1","product_id":"lamp","variant_id":"lamp-ws"}`}, 200, &sent)
	card := sent.Card
	if sent.Kind != "card" || card == nil || card.Source != "catalog" || card.ID != "lamp" || card.VariantID != "lamp-ws" || card.Title != "Desk lamp" ||
		card.Price != "RM 59.00" || card.Image != "https://cdn.example.com/lamp-white.jpg" || card.URL != "https://shop.example.com/p/lamp" ||
		card.Available == nil || *card.Available ||
		!reflect.DeepEqual(card.Fields, []support.CardField{{Label: "Colour", Value: "White"}, {Label: "Size", Value: "S"}}) {
		t.Fatalf("catalog card: %+v %+v", sent, card)
	}
	if sent.Body != "Desk lamp\nRM 59.00\nColour: White\nSize: S\nhttps://shop.example.com/p/lamp" {
		t.Fatalf("card text: %q", sent.Body)
	}
	send(request{method: "POST", path: cards, token: agentA.Token, body: `{"request_key":"card-1","product_id":"lamp","variant_id":"lamp-ws"}`}, 200, &again)
	if again.ID != sent.ID || !reflect.DeepEqual(again.Card, sent.Card) {
		t.Fatalf("retry: %+v", again)
	}
	send(request{method: "POST", path: cards, token: agentA.Token, body: `{"request_key":"card-1","product_id":"lamp","variant_id":"lamp-bs"}`}, 409, nil)
	send(request{method: "POST", path: cards, token: agentA.Token, body: `{"request_key":"card-2","product_id":"lamp","variant_id":"lamp-bs"}`}, 200, &sent)
	if sent.Card.Available == nil || !*sent.Card.Available {
		t.Fatalf("available variant: %+v", sent.Card)
	}
	send(request{method: "POST", path: cards, token: agentA.Token, body: `{"request_key":"card-3","product_id":"mug"}`}, 200, &sent)
	if sent.Card.Available != nil || len(sent.Card.Fields) != 0 || sent.Card.Price != "RM 10.00" || sent.Card.Source != "catalog" {
		t.Fatalf("card without variants: %+v", sent.Card)
	}
	if detail := send(request{method: "POST", path: cards, token: agentA.Token,
		body: `{"request_key":"card-4","product_id":"mug","variant_id":"mug-1"}`}, 400, nil); detail != "unknown_variant" {
		t.Fatalf("variant of a product without variants: %q", detail)
	}
	var history []support.Message
	send(request{method: "GET", path: "/v1/conversations/" + lampRoom + "/messages", token: buyer.Token}, 200, &history)
	catalogCards := 0
	for _, message := range history {
		if message.Card != nil && message.Card.Source == "catalog" {
			catalogCards++
		}
	}
	if catalogCards != 3 {
		t.Fatalf("the requester sees %d catalog cards: %+v", catalogCards, history)
	}

	// A requester's card stays unverified; its variant must exist in the catalog.
	requesterCard := func(key, product, variant string) string {
		return `{"request_key":"` + key + `","card":{"template":"product","id":"` + product + `","variant_id":"` + variant +
			`","title":"Desk lamp","source":"catalog","available":true,"fields":[{"label":"Colour","value":"Black"}]}}`
	}
	send(request{method: "POST", path: "/v1/conversations/" + lampRoom + "/cards", token: buyer.Token, body: requesterCard("mine-1", "lamp", "lamp-bs")}, 200, &sent)
	if sent.Card.Source != "" || sent.Card.Available != nil || sent.Card.VariantID != "lamp-bs" {
		t.Fatalf("requester card: %+v", sent.Card)
	}
	for _, bad := range [][2]string{{"lamp", "nope"}, {"missing", "x"}} {
		if detail := send(request{method: "POST", path: "/v1/conversations/" + lampRoom + "/cards", token: buyer.Token,
			body: requesterCard("mine-2", bad[0], bad[1])}, 400, nil); detail != "unknown_variant" {
			t.Fatalf("requester variant %v: %q", bad, detail)
		}
	}
	send(request{method: "POST", path: "/v1/conversations/" + lampRoom + "/cards", token: buyer.Token, body: requesterCard("mine-3", "", "lamp-bs")}, 400, nil)
	send(request{method: "POST", path: "/v1/conversations/" + mugRoom + "/cards", token: buyer.Token, body: requesterCard("mine-4", "lamp", "lamp-bs")}, 404, nil)
	// Without the catalog any variant is accepted, as before.
	send(request{api: offAPI, method: "POST", path: "/v1/conversations/" + lampRoom + "/cards", token: buyer.Token, body: requesterCard("mine-5", "lamp", "nope")}, 200, &sent)
	if sent.Card.VariantID != "nope" || sent.Card.Source != "" {
		t.Fatalf("card without the catalog: %+v", sent.Card)
	}
}
