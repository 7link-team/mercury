package httpserver

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/providers"
	"sevenlink.im/internal/settings"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

// appliedLog captures the JSON log of one replica to see when it applied
// a provider configuration.
type appliedLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *appliedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	scanner := bufio.NewScanner(strings.NewReader(string(p)))
	for scanner.Scan() {
		l.lines = append(l.lines, scanner.Text())
	}
	return len(p), nil
}

// applied returns how often the replica applied a provider configuration
// and the items of the latest one.
func (l *appliedLog) applied() (int, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	count, items := 0, []string(nil)
	for _, line := range l.lines {
		var entry struct {
			Msg   string   `json:"msg"`
			Items []string `json:"items"`
		}
		if json.Unmarshal([]byte(line), &entry) == nil && entry.Msg == "provider configuration applied" {
			count, items = count+1, entry.Items
		}
	}
	return count, items
}

// wait blocks until the replica applied a configuration after the first
// before ones whose items satisfy want.
func (l *appliedLog) wait(t *testing.T, name string, before int, want func(items []string) bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if count, items := l.applied(); count > before && want(items) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s did not apply the expected provider configuration", name)
}

// TestIntegrationsMySQL saves SMS providers in the console of one replica
// and sees another replica send with them through the settings watcher,
// then resets them to the environment, and covers redaction, audit, tests,
// the lock, the missing key and the platform default policy.
func TestIntegrationsMySQL(t *testing.T) {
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
	t.Cleanup(func() { _ = db.Close() })
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })

	// A fake OneWaySMS gateway; each request reports its sender ID and password.
	type gatewayCall struct{ sender, password, number string }
	calls := make(chan gatewayCall, 32)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		calls <- gatewayCall{q.Get("senderid"), q.Get("apipassword"), q.Get("mobileno")}
		fmt.Fprint(w, time.Now().UnixNano()%1_000_000+1)
	}))
	defer gateway.Close()
	next := func(t *testing.T) gatewayCall {
		t.Helper()
		select {
		case call := <-calls:
			return call
		case <-time.After(15 * time.Second):
			t.Fatal("the SMS gateway got nothing")
			return gatewayCall{}
		}
	}

	callbackKey := strings.Repeat("c", 40)
	baseline, err := notify.DecodeConfig(strings.NewReader(`{"sms":{"providers":{"envsms":{"type":"onewaysms","endpoint":"` + gateway.URL +
		`","username":"env","password":"env-password-1","sender_id":"ENV"}},"routes":{"*":"envsms"},"callback_key":"` + callbackKey + `"}}`))
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	rand.Read(key)
	secrets, err := settings.NewStore(db, base64.StdEncoding.EncodeToString(key), runtime.IDs.Next)
	if err != nil {
		t.Fatal(err)
	}
	// Two replicas share the database; each applies the file, then watches.
	replicas := [2]*support.Service{support.New(db), support.New(db)}
	logs := [2]*appliedLog{{}, {}}
	stores := [2]*providers.Store{}
	watch, stopWatch := context.WithCancel(ctx)
	var watchers sync.WaitGroup
	defer func() { stopWatch(); watchers.Wait() }()
	for i, replica := range replicas {
		replica.SetIDSource(runtime.IDs)
		replica.ConfigureNotifyLimits(notify.Limits{AddressHourly: 1000})
		if err := replica.Notifier().ApplyConfig(baseline); err != nil {
			t.Fatal(err)
		}
		stores[i] = providers.New(db, secrets, runtime.IDs.Next, baseline, nil)
		logger := slog.New(slog.NewJSONHandler(logs[i], nil))
		watchers.Go(func() {
			secrets.Watch(watch, 100*time.Millisecond, logger, func(settings.Values) {}, stores[i].Watcher(replica.Notifier(), logger))
		})
	}
	editor, worker := replicas[0], replicas[1]
	operatorSlug, tenant := "ops-"+strings.ToLower(rand.Text()[:10]), "c1-"+strings.ToLower(rand.Text()[:10])
	const password = "sample secure test password"
	for _, slug := range []string{operatorSlug, tenant} {
		if err := editor.BootstrapAdmin(ctx, slug, "Org "+slug, "owner", password); err != nil {
			t.Fatal(err)
		}
	}
	console := func(store *providers.Store) {
		editor.ConfigureConsole(support.ConsoleConfig{OperatorTenant: operatorSlug, Settings: secrets, Integrations: store})
	}
	console(stores[0])
	signer := testPlatform(t, editor)
	var ready atomic.Bool
	api := handler(&ready, editor)
	raw := func(method, target, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.RemoteAddr = "198.51.100.41:4000"
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		api.ServeHTTP(response, request)
		return response
	}
	check := func(method, target, token, body string, status int, out any) string {
		t.Helper()
		response := raw(method, target, token, body)
		if response.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, target, response.Code, status, response.Body)
		}
		// No answer ever carries a secret.
		for _, secret := range []string{"env-password-1", "console-password-1", "console-password-2", callbackKey} {
			if strings.Contains(response.Body.String(), secret) {
				t.Fatalf("%s %s exposes a secret: %s", method, target, response.Body)
			}
		}
		if out != nil {
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return response.Body.String()
	}
	login := func(slug string) support.Session {
		var session support.Session
		check("POST", "/v1/staff/login", "", `{"tenant":"`+slug+`","login":"owner","password":"`+password+`"}`, 200, &session)
		return session
	}
	operator, owner := login(operatorSlug), login(tenant)
	list := func() providers.Integrations {
		t.Helper()
		var result providers.Integrations
		check("GET", "/v1/console/integrations", operator.Token, "", 200, &result)
		return result
	}
	find := func(all providers.Integrations, kind, name string) providers.Integration {
		t.Helper()
		for _, item := range all.Items {
			if item.Kind == kind && item.Name == name {
				return item
			}
		}
		t.Fatalf("no %s/%s in %+v", kind, name, all.Items)
		return providers.Integration{}
	}
	body := func(value any) string { out, _ := json.Marshal(value); return string(out) }

	// Only operators see or change integrations.
	check("GET", "/v1/console/integrations", owner.Token, "", 403, nil)
	check("PUT", "/v1/console/integrations/sms/x", owner.Token, `{"document":{},"revision":"0","reason":"No"}`, 403, nil)
	check("PUT", "/v1/console/notification-policy", owner.Token, `{"policy":{"time_zone":"UTC"},"reason":"Not mine"}`, 403, nil)

	// The environment's items show with their secrets hidden.
	all := list()
	env := find(all, "sms", "envsms")
	if !all.Editable || env.Source != "environment" || !env.Environment ||
		!strings.Contains(string(env.Document), `"password":{"set":true}`) || !strings.Contains(string(env.Document), `"sender_id":"ENV"`) {
		t.Fatalf("environment item %+v", env)
	}
	if routes := find(all, "sms_routes", "default"); !strings.Contains(string(routes.Document), `"callback_key":{"set":true}`) ||
		routes.ReportPath != "" || env.ReportPath != "" {
		t.Fatalf("routes %+v, environment provider without its own key %+v", routes, env)
	}

	// The database may hold earlier runs: a fresh provider name, the routes' current revision.
	provider := "c" + strings.ToLower(rand.Text()[:8])
	routesRevision := find(all, "sms_routes", "default").Revision

	// Invalid documents are refused with the loader's reason.
	console1 := map[string]any{"type": "onewaysms", "endpoint": gateway.URL, "username": "console", "password": "console-password-1", "sender_id": "CONSOLE"}
	check("PUT", "/v1/console/integrations/sms/"+provider, operator.Token, body(map[string]any{"document": map[string]any{"type": "twilio"},
		"revision": "0", "reason": "Second provider"}), 422, nil)
	check("PUT", "/v1/console/integrations/sms/"+provider, operator.Token, body(map[string]any{"document": console1, "revision": "0", "reason": ""}), 422, nil)
	check("PUT", "/v1/console/integrations/sms_routes/default", operator.Token, body(map[string]any{
		"document": map[string]any{"routes": map[string]string{"*": "missing"}}, "revision": routesRevision, "reason": "Route"}), 422, nil)
	check("PUT", "/v1/console/integrations/push_app/default", operator.Token, body(map[string]any{
		"document": map[string]any{"apns": map[string]any{"key_file": "/etc/hosts", "key_id": "k", "team_id": "t", "topic": "a.b"}},
		"revision": "0", "reason": "Push"}), 422, nil)
	check("PUT", "/v1/console/integrations/storage/default", operator.Token, `{"document":{},"revision":"0","reason":"S3"}`, 422, nil)

	// Save a provider, then route every number to it; the routes keep the
	// environment's shared callback key without sending it.
	check("PUT", "/v1/console/integrations/sms/"+provider, operator.Token, body(map[string]any{"document": console1, "revision": "0",
		"reason": "Second provider"}), 200, nil)
	check("PUT", "/v1/console/integrations/sms/"+provider, operator.Token, body(map[string]any{"document": console1, "revision": "0",
		"reason": "Concurrent editor"}), 409, nil)
	check("PUT", "/v1/console/integrations/sms_routes/default", operator.Token, body(map[string]any{
		"document": map[string]any{"routes": map[string]string{"*": provider}},
		"revision": routesRevision, "reason": "Move all traffic"}), 200, nil)
	for i, name := range []string{"editor", "worker"} {
		logs[i].wait(t, name, 0, func(items []string) bool { return slices.Contains(items, "sms/"+provider) })
	}
	all = list()
	saved := find(all, "sms", provider)
	if saved.Source != "console" || saved.Environment || saved.Revision == "0" || saved.UpdatedAt == nil ||
		!strings.Contains(string(saved.Document), `"password":{"set":true}`) {
		t.Fatalf("saved item %+v", saved)
	}
	// The provider got its own report URL key, shown to the operator as a path.
	reportPrefix := "/v1/notification-callbacks/sms/" + provider + "/"
	providerKey := strings.TrimPrefix(saved.ReportPath, reportPrefix)
	if !strings.HasPrefix(saved.ReportPath, reportPrefix) || len(providerKey) != 43 ||
		!strings.Contains(string(saved.Document), `"callback_key":{"set":true}`) || strings.Contains(string(saved.Document), providerKey) {
		t.Fatalf("report path %q of %s", saved.ReportPath, saved.Document)
	}
	routes := find(all, "sms_routes", "default")
	if routes.Source != "console" || !routes.Environment || !strings.Contains(string(routes.Document), `"callback_key":{"set":true}`) {
		t.Fatalf("console routes %+v", routes)
	}
	var stored string
	if err := db.QueryRowContext(ctx, "SELECT document FROM provider_configs WHERE kind = 'sms' AND name = ?", provider).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "console-password-1") || !strings.Contains(stored, `"sealed"`) {
		t.Fatalf("stored document is not sealed: %s", stored)
	}
	// The replicas created one sealed unsubscribe key between them.
	var keys int
	var keyDocument string
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(CAST(document AS CHAR)) FROM provider_configs
		WHERE kind = 'secret' AND name = 'notify.unsubscribe_key'`).Scan(&keys, &keyDocument); err != nil || keys != 1 ||
		!strings.Contains(keyDocument, `"sealed"`) {
		t.Fatalf("unsubscribe key rows %d %s %v", keys, keyDocument, err)
	}
	// The callback key kept from the environment still authenticates reports on both replicas,
	// and so does the provider's own key.
	if !editor.Notifier().CallbackKey("sms", callbackKey) || !worker.Notifier().CallbackKey("sms", callbackKey) {
		t.Fatal("the kept callback key is not in effect")
	}
	if _, ok := worker.Notifier().SMSCallback(provider, providerKey); !ok {
		t.Fatal("the provider's key is not in effect on the worker")
	}
	check("GET", saved.ReportPath+"?mtid=1&status=1", "", "", 200, nil)
	check("GET", reportPrefix+strings.Repeat("x", 43)+"?mtid=1&status=1", "", "", 404, nil)
	check("POST", saved.ReportPath, "", `[]`, 404, nil)
	check("GET", "/v1/notification-callbacks/onewaysms/"+callbackKey+"?mtid=1&status=1", "", "", 200, nil)

	// The editor queues; the worker replica sends with the console provider.
	org := map[string]any{"id": tenant}
	platformCall := func(path string, claims map[string]any, status int, out any) {
		t.Helper()
		check("POST", path, "", assertion(signer, claims), status, out)
	}
	platformCall("/v1/platform/notification-categories", map[string]any{"act": "notify.category", "tenant": org,
		"category": map[string]any{"key": "account.security", "kind": "transactional", "names": map[string]string{"en-US": "Security"}}}, 200, nil)
	platformCall("/v1/platform/notification-templates", map[string]any{"act": "notify.template", "tenant": org, "template": map[string]any{
		"key": "login_code", "channel": "sms", "body": "Your code is {{code}}.", "variables": []string{"code"}}}, 200, nil)
	work, stopWork := context.WithCancel(ctx)
	workDone := make(chan struct{})
	go func() { defer close(workDone); worker.DeliverPush(work, slog.Default()) }()
	defer func() { stopWork(); <-workDone }()
	phone := fmt.Sprintf("+6019%07d", time.Now().UnixNano()%10_000_000)
	sendCode := func(ref string) {
		t.Helper()
		var sent support.NotificationSent
		platformCall("/v1/platform/notifications", map[string]any{"act": "notify", "tenant": org, "notification": map[string]any{
			"client_ref": ref, "category": "account.security", "channels": []string{"sms"},
			"template": map[string]any{"key": "login_code", "vars": map[string]string{"code": "482913"}},
			"targets":  []map[string]any{{"phone": phone}}}}, 200, &sent)
		if sent.Queued != 1 {
			t.Fatalf("send %s: %+v", ref, sent)
		}
	}
	sendCode("c1-console")
	if call := next(t); call.sender != "CONSOLE" || call.password != "console-password-1" || call.number != strings.TrimPrefix(phone, "+") {
		t.Fatalf("console provider call %+v", call)
	}

	// A test sends with the submitted document, keeps the stored password, saves nothing and is audited.
	console2 := map[string]any{"type": "onewaysms", "endpoint": gateway.URL, "username": "console", "sender_id": "TRIAL"}
	var result providers.IntegrationResult
	check("POST", "/v1/console/integrations/sms/"+provider+"/test", operator.Token, body(map[string]any{"document": console2,
		"probe": map[string]any{"to": phone, "text": "Hello"}, "reason": "Check the trial sender"}), 200, &result)
	if call := next(t); result.Outcome != "accepted" || result.MessageID == "" || call.sender != "TRIAL" || call.password != "console-password-1" {
		t.Fatalf("test %+v %+v", result, call)
	}
	check("POST", "/v1/console/integrations/sms/"+provider+"/test", operator.Token, body(map[string]any{
		"probe": map[string]any{"to": "12345"}}), 422, nil)
	if find(list(), "sms", provider).Revision != saved.Revision {
		t.Fatal("a test changed the revision")
	}

	// Change the password: the next send uses it on the worker.
	console1["password"] = "console-password-2"
	before := [2]int{}
	for i := range logs {
		before[i], _ = logs[i].applied()
	}
	check("PUT", "/v1/console/integrations/sms/"+provider, operator.Token, body(map[string]any{"document": console1, "revision": saved.Revision,
		"reason": "Rotate the password"}), 200, nil)
	for i, name := range []string{"editor", "worker"} {
		logs[i].wait(t, name, before[i], func([]string) bool { return true })
	}
	sendCode("c1-rotated")
	if call := next(t); call.password != "console-password-2" {
		t.Fatalf("rotated call %+v", call)
	}
	if kept := find(list(), "sms", provider); kept.ReportPath != saved.ReportPath {
		t.Fatalf("a save without the key changed the report path: %s", kept.ReportPath)
	}

	// The audit names the editor and the reason and hides secrets.
	var changes []providers.IntegrationChange
	text := check("GET", "/v1/console/integrations/changes", operator.Token, "", 200, &changes)
	if len(changes) < 4 || changes[0].Action != "save" || changes[0].Reason != "Rotate the password" || changes[0].ChangedByLogin != "owner" ||
		!strings.Contains(string(changes[0].OldDocument), `"password":"***"`) || !strings.Contains(string(changes[0].NewDocument), `"password":"***"`) {
		t.Fatalf("changes %s", text)
	}
	if test := changes[1]; test.Action != "test" || test.Reason != "Check the trial sender" || !strings.Contains(string(test.Result), `"outcome":"accepted"`) ||
		strings.Contains(string(test.Result), strings.TrimPrefix(phone, "+")) || !strings.Contains(string(test.NewDocument), `"sender_id":"TRIAL"`) {
		t.Fatalf("test change %+v", test)
	}
	var page []providers.IntegrationChange
	check("GET", "/v1/console/integrations/changes?kind=sms_routes", operator.Token, "", 200, &page)
	if len(page) == 0 || page[0].Kind != "sms_routes" || !strings.Contains(string(page[0].NewDocument), `"callback_key":"***"`) {
		t.Fatalf("routes changes %+v", page)
	}
	page = nil
	check("GET", "/v1/console/integrations/changes?after="+changes[1].ID, operator.Token, "", 200, &page)
	if len(page) < 2 || page[0].ID != changes[2].ID || page[1].ID != changes[3].ID {
		t.Fatalf("second page %+v", page)
	}

	// Rotating the key replaces the report URL at once; the audit hides both keys.
	before = [2]int{}
	for i := range logs {
		before[i], _ = logs[i].applied()
	}
	check("PUT", "/v1/console/integrations/sms/"+provider, operator.Token, body(map[string]any{
		"document": map[string]any{"type": "onewaysms", "endpoint": gateway.URL, "username": "console", "sender_id": "CONSOLE",
			"callback_key": map[string]bool{"rotate": true}}, "revision": find(list(), "sms", provider).Revision, "reason": "Rotate the report key"}), 200, nil)
	for i, name := range []string{"editor", "worker"} {
		logs[i].wait(t, name, before[i], func([]string) bool { return true })
	}
	rotated := find(list(), "sms", provider)
	if rotated.ReportPath == saved.ReportPath || !strings.HasPrefix(rotated.ReportPath, reportPrefix) ||
		!strings.Contains(string(rotated.Document), `"password":{"set":true}`) {
		t.Fatalf("rotated %+v", rotated)
	}
	check("GET", saved.ReportPath+"?mtid=1&status=1", "", "", 404, nil)
	check("GET", rotated.ReportPath+"?mtid=1&status=1", "", "", 200, nil)
	page = nil
	check("GET", "/v1/console/integrations/changes?kind=sms", operator.Token, "", 200, &page)
	if len(page) == 0 || page[0].Reason != "Rotate the report key" || !strings.Contains(string(page[0].OldDocument), `"callback_key":"***"`) ||
		!strings.Contains(string(page[0].NewDocument), `"callback_key":"***"`) || strings.Contains(string(page[0].NewDocument), providerKey) {
		t.Fatalf("rotation audit %+v", page)
	}

	// The email gateway gets a generated key and report URL too.
	email := map[string]any{"url": gateway.URL, "token": strings.Repeat("t", 32), "from": "noreply@example.com",
		"message_id_domain": "example.com", "public_url": "https://im.example.com"}
	// Earlier runs removed theirs; a save sends the latest change of the item.
	var emailRevision int64
	if err := db.QueryRowContext(ctx, `SELECT COALESCE((SELECT id FROM provider_config_changes WHERE tenant_id = 0 AND kind = 'email'
		AND name = 'default' AND action <> 'test' ORDER BY changed_at DESC, id DESC LIMIT 1), 0)`).Scan(&emailRevision); err != nil {
		t.Fatal(err)
	}
	check("PUT", "/v1/console/integrations/email/default", operator.Token, body(map[string]any{"document": email,
		"revision": strconv.FormatInt(emailRevision, 10), "reason": "Mail gateway"}), 200, nil)
	gatewayItem := find(list(), "email", "default")
	if !strings.HasPrefix(gatewayItem.ReportPath, "/v1/notification-callbacks/email/") || len(gatewayItem.ReportPath) != len("/v1/notification-callbacks/email/")+43 {
		t.Fatalf("email report path %q", gatewayItem.ReportPath)
	}
	for i, name := range []string{"editor", "worker"} {
		logs[i].wait(t, name, 0, func(items []string) bool { return slices.Contains(items, "email/default") })
	}
	check("POST", gatewayItem.ReportPath, "", `{"events":[]}`, 200, nil)
	email["callback_key"] = map[string]bool{"rotate": true}
	check("PUT", "/v1/console/integrations/email/default", operator.Token, body(map[string]any{"document": email,
		"revision": gatewayItem.Revision, "reason": "Rotate the mail key"}), 200, nil)
	rotatedGateway := find(list(), "email", "default")
	if rotatedGateway.ReportPath == gatewayItem.ReportPath || rotatedGateway.ReportPath == "" {
		t.Fatalf("email rotation %q", rotatedGateway.ReportPath)
	}
	check("DELETE", "/v1/console/integrations/email/default?revision="+rotatedGateway.Revision+"&reason=Remove+the+gateway", operator.Token, "", 200, nil)

	// Removing a provider the routes use is refused; reset the routes, then remove it.
	all = list()
	check("DELETE", "/v1/console/integrations/sms/"+provider+"?revision="+find(all, "sms", provider).Revision+"&reason=Retire", operator.Token, "", 422, nil)
	check("DELETE", "/v1/console/integrations/sms_routes/default?revision="+find(all, "sms_routes", "default").Revision+"&reason=Back+to+the+file",
		operator.Token, "", 200, nil)
	check("DELETE", "/v1/console/integrations/sms/"+provider+"?revision="+find(all, "sms", provider).Revision+"&reason=Retire", operator.Token, "", 200, nil)
	check("DELETE", "/v1/console/integrations/sms/"+provider+"?revision="+find(all, "sms", provider).Revision+"&reason=Again", operator.Token, "", 409, nil)
	for i, name := range []string{"editor", "worker"} {
		logs[i].wait(t, name, 0, func(items []string) bool {
			return !slices.Contains(items, "sms/"+provider) && slices.Contains(items, "sms/envsms")
		})
	}
	sendCode("c1-environment")
	if call := next(t); call.sender != "ENV" || call.password != "env-password-1" {
		t.Fatalf("environment call %+v", call)
	}
	if routes := find(list(), "sms_routes", "default"); routes.Source != "environment" {
		t.Fatalf("reset routes %+v", routes)
	}

	// A locked kind is read-only; a console without IM_SETTINGS_KEY saves nothing.
	locked, _ := providers.ParseLock("sms")
	console(providers.New(db, secrets, runtime.IDs.Next, baseline, locked))
	all = list()
	if all.Kinds[1].Kind != "sms" || !all.Kinds[1].Locked || !all.Kinds[2].Locked || all.Kinds[3].Locked {
		t.Fatalf("locked kinds %+v", all.Kinds)
	}
	check("PUT", "/v1/console/integrations/sms/"+provider, operator.Token, body(map[string]any{"document": console1, "revision": "0",
		"reason": "Locked"}), 409, nil)
	unkeyed, _ := settings.NewStore(db, "", runtime.IDs.Next)
	console(providers.New(db, unkeyed, runtime.IDs.Next, baseline, nil))
	if list().Editable {
		t.Fatal("editable without IM_SETTINGS_KEY")
	}
	check("PUT", "/v1/console/integrations/sms/"+provider, operator.Token, body(map[string]any{"document": console1, "revision": "0",
		"reason": "No key"}), 409, nil)
	console(stores[0])

	// The operator edits the platform default policy, audited as a console change.
	check("PUT", "/v1/console/notification-policy", operator.Token, `{"policy":{"time_zone":"Bad/Zone"},"reason":"Bad zone"}`, 400, nil)
	check("PUT", "/v1/console/notification-policy", operator.Token, `{"policy":{"time_zone":"UTC"}}`, 422, nil)
	check("PUT", "/v1/console/notification-policy", operator.Token,
		`{"policy":{"time_zone":"Asia/Kuala_Lumpur","sends_per_minute":100000},"reason":"Malaysia default"}`, 200, nil)
	var view support.PolicyView
	check("GET", "/v1/console/notification-policy?tenant="+url.QueryEscape(tenant), operator.Token, "", 200, &view)
	if view.Own != nil || view.Effective.TimeZone != "Asia/Kuala_Lumpur" || view.Default == nil || view.Default.TimeZone != "Asia/Kuala_Lumpur" {
		t.Fatalf("default policy %+v", view)
	}
	var audit notify.Page[notify.AuditRecord]
	check("GET", "/v1/console/notification-audit?tenant=*&entity=policy&source=console", operator.Token, "", 200, &audit)
	if len(audit.Items) == 0 || audit.Items[0].Tenant != "" || audit.Items[0].OccurredBy != operator.ActorID ||
		!strings.Contains(string(audit.Items[0].After), "Asia/Kuala_Lumpur") || audit.Items[0].Reason != "Malaysia default" {
		t.Fatalf("policy audit %+v", audit.Items)
	}
	check("PUT", "/v1/console/notification-policy", operator.Token, `{"policy":{},"reason":"Restore"}`, 200, nil)
}
