package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestInboundEmailMySQL(t *testing.T) {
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
	first, second := newMySQLSupport(t, db), newMySQLSupport(t, db)
	tenant := strings.ToLower(rand.Text())
	agent, err := first.Provision(ctx, tenant, tenant)
	if err != nil {
		t.Fatal(err)
	}
	const token = "example-local-mail-test-secret-000001"
	config := fmt.Sprintf(`[{"id":"support","tenant":%q,"token":%q}]`, tenant, token)
	for _, svc := range []*support.Service{first, second} {
		if err := svc.ConfigureInboundEmail(strings.NewReader(config)); err != nil {
			t.Fatal(err)
		}
	}
	a, b := handler(&atomic.Bool{}, first), handler(&atomic.Bool{}, second)
	post := func(api interface {
		ServeHTTP(http.ResponseWriter, *http.Request)
	}, secret, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/v1/mail/inbound/support", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-IM-Mail-Token", secret)
		response := httptest.NewRecorder()
		api.ServeHTTP(response, req)
		return response
	}
	const initial = `{"sender":"customer@example.test","message_id":"<first@example.test>","subject":"Mail test","text":"First email"}`
	if response := post(a, "invalid", initial); response.Code != 401 {
		t.Fatalf("unauthorized inbound: %d %s", response.Code, response.Body)
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	go func() { results <- post(a, token, initial) }()
	go func() { results <- post(b, token, initial) }()
	parseInbound := func(response *httptest.ResponseRecorder) support.InboundEmailResult {
		t.Helper()
		var result support.InboundEmailResult
		if response.Code != 200 {
			t.Fatalf("inbound returned %d: %s", response.Code, response.Body)
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	received := parseInbound(<-results)
	if repeated := parseInbound(<-results); received != repeated || received.Sequence != 1 {
		t.Fatalf("inbound retry duplicated email: %+v %+v", received, repeated)
	}
	if changed := post(b, token, strings.Replace(initial, "First email", "Different email", 1)); changed.Code != 409 {
		t.Fatalf("altered replay returned %d: %s", changed.Code, changed.Body)
	}
	const reply = `{"sender":"customer@EXAMPLE.TEST","message_id":"<reply@example.test>","in_reply_to":"<first@example.test>","subject":"Re: Mail test","text":"Second email"}`
	threaded := parseInbound(post(b, token, reply))
	if threaded.ConversationID != received.ConversationID || threaded.Sequence != 2 {
		t.Fatalf("email was not threaded: %+v", threaded)
	}
	path := "/v1/conversations/" + received.ConversationID.String()
	if response := chatRequest(a, "POST", path+"/claim", agent.Token, ""); response.Code != 200 {
		t.Fatalf("claim returned %d: %s", response.Code, response.Body)
	}
	inbox := chatRequest(a, "GET", "/v1/conversations/page", agent.Token, "")
	var page support.InboxPage
	if err := json.Unmarshal(inbox.Body.Bytes(), &page); err != nil || len(page.Items) != 1 || page.Items[0].Channel != "email" {
		t.Fatalf("email missing from inbox: %d %s", inbox.Code, inbox.Body)
	}
	response := chatRequest(a, "POST", path+"/messages", agent.Token, `{"request_key":"unavailable","body":"Should not be accepted"}`)
	if response.Code != 503 {
		t.Fatalf("outbound was accepted without a transport: %d %s", response.Code, response.Body)
	}
	history := chatRequest(a, "GET", path+"/messages", agent.Token, "")
	var messages []support.Message
	if err := json.Unmarshal(history.Body.Bytes(), &messages); err != nil ||
		len(messages) != 2 || messages[0].Body != "First email" || messages[1].Body != "Second email" {
		t.Fatalf("unexpected email history: %d %s", history.Code, history.Body)
	}
	foreign := strings.ReplaceAll(strings.ReplaceAll(reply, "customer@", "other@"), "<reply@", "<foreign@")
	if unrelated := parseInbound(post(a, token, foreign)); unrelated.ConversationID == received.ConversationID {
		t.Fatal("different sender was threaded into the previous conversation")
	}

	type delivery struct {
		ID      string `json:"message_id"`
		ReplyTo string `json:"in_reply_to"`
		To      string `json:"to"`
		Text    string `json:"text"`
	}
	attempts := make(chan delivery, 4)
	var count atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var mail delivery
		if err := json.NewDecoder(r.Body).Decode(&mail); err != nil ||
			r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("Idempotency-Key") != mail.ID {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		attempts <- mail
		if mail.Text == "Permanent rejection" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		if mail.Text == "Retry limit" || count.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer gateway.Close()
	config = fmt.Sprintf(`[{"id":"support","tenant":%q,"token":%q,"outbound":{"url":%q,"token":%q,"message_id_domain":"mail.example.test"}}]`,
		tenant, token, gateway.URL, token)
	first, second = newMySQLSupport(t, db), newMySQLSupport(t, db)
	for _, svc := range []*support.Service{first, second} {
		if err := svc.ConfigureInboundEmail(strings.NewReader(config)); err != nil {
			t.Fatal(err)
		}
	}
	a = handler(&atomic.Bool{}, first)
	for range 2 {
		response = chatRequest(a, "POST", path+"/messages", agent.Token, `{"request_key":"outbound","body":"Support reply"}`)
		if response.Code != 200 || !strings.Contains(response.Body.String(), `"email_delivery":"queued"`) {
			t.Fatalf("email reply not queued: %d %s", response.Code, response.Body)
		}
	}
	workersCtx, stop := context.WithCancel(ctx)
	var workers sync.WaitGroup
	for _, worker := range []*support.Service{first, second} {
		workers.Go(func() { worker.DeliverEmail(workersCtx, slog.Default()) })
	}
	defer func() { stop(); workers.Wait() }()
	nextDelivery := func() delivery {
		t.Helper()
		select {
		case value := <-attempts:
			return value
		case <-time.After(12 * time.Second):
			t.Fatal("timed out waiting for outbound gateway")
			return delivery{}
		}
	}
	sent, retry := nextDelivery(), nextDelivery()
	if retry != sent || sent.ID == "" || sent.ReplyTo != "<reply@example.test>" ||
		sent.To != "customer@example.test" || sent.Text != "Support reply" {
		t.Fatalf("unexpected delivery payloads: %+v / %+v", sent, retry)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		history = chatRequest(a, "GET", path+"/messages", agent.Token, "")
		if strings.Contains(history.Body.String(), `"email_delivery":"accepted"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("outbound acceptance missing: %s", history.Body)
		}
		time.Sleep(20 * time.Millisecond)
	}
	answer := fmt.Sprintf(`{"sender":"customer@example.test","message_id":"<answer@example.test>","in_reply_to":%q,"subject":"Re: Mail test","text":"Customer reply"}`, sent.ID)
	if result := parseInbound(post(a, token, answer)); result.ConversationID != received.ConversationID || result.Sequence != 4 {
		t.Fatalf("customer reply to outbound message was not threaded: %+v", result)
	}

	response = chatRequest(a, "POST", path+"/messages", agent.Token,
		`{"request_key":"permanent-rejection","body":"Permanent rejection"}`)
	if response.Code != 200 {
		t.Fatalf("queue rejected reply: %d %s", response.Code, response.Body)
	}
	var rejected support.Message
	if err := json.Unmarshal(response.Body.Bytes(), &rejected); err != nil {
		t.Fatal(err)
	}
	if attempt := nextDelivery(); attempt.Text != rejected.Body || attempt.ID == sent.ID {
		t.Fatalf("unexpected request for rejected reply: %+v", attempt)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		var state string
		var tries int
		var leased bool
		err := db.QueryRowContext(ctx, `SELECT state, attempts, lease_id IS NOT NULL FROM outbound_email_messages
			WHERE conversation_id = ? AND message_seq = ?`, received.ConversationID, rejected.Sequence).Scan(&state, &tries, &leased)
		if err != nil {
			t.Fatal(err)
		}
		if state == "failed" {
			if tries != 1 || leased {
				t.Fatalf("permanent rejection was retried or retained its lease: attempts=%d leased=%v", tries, leased)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("permanent rejection did not reach failed state: %s", state)
		}
		time.Sleep(20 * time.Millisecond)
	}
	response = chatRequest(a, "GET", path+"/messages", agent.Token, "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"email_delivery":"failed"`) {
		t.Fatalf("failed delivery is missing from conversation history: %d %s", response.Code, response.Body)
	}

	stop()
	workers.Wait()
	// Seed persisted delivery state so the test need not wait through production backoff.
	seed := func(key, body string, priorAttempts int, lease string) {
		t.Helper()
		payload, err := json.Marshal(map[string]string{"request_key": key, "body": body})
		if err != nil {
			t.Fatal(err)
		}
		reply := chatRequest(a, "POST", path+"/messages", agent.Token, string(payload))
		var message support.Message
		if reply.Code != 200 || json.Unmarshal(reply.Body.Bytes(), &message) != nil || message.EmailDelivery != "queued" {
			t.Fatalf("could not queue %s: %d %s", body, reply.Code, reply.Body)
		}
		if _, err := db.ExecContext(ctx, `UPDATE outbound_email_messages
			SET attempts = ?, lease_id = NULLIF(?, ''), available_at = UTC_TIMESTAMP(6) - INTERVAL 1 SECOND
			WHERE conversation_id = ? AND message_seq = ?`, priorAttempts, lease,
			received.ConversationID, message.Sequence); err != nil {
			t.Fatal(err)
		}
	}
	seed("lease-recovery", "Lease recovery", 1, rand.Text())
	seed("retry-limit", "Retry limit", 7, "")

	recoveryCtx, finishRecovery := context.WithCancel(ctx)
	workers.Go(func() { second.DeliverEmail(recoveryCtx, slog.Default()) })
	defer func() { finishRecovery(); workers.Wait() }()
	recovered, exhausted := nextDelivery(), nextDelivery()
	if recovered.Text != "Lease recovery" || exhausted.Text != "Retry limit" || recovered.ID == exhausted.ID {
		t.Fatalf("unexpected recovery requests: %+v / %+v", recovered, exhausted)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		var complete int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_email_messages
			WHERE conversation_id = ? AND lease_id IS NULL AND
				((message_id = ? AND state = 'accepted' AND attempts = 2) OR
				 (message_id = ? AND state = 'failed' AND attempts = 8))`,
			received.ConversationID, recovered.ID, exhausted.ID).Scan(&complete); err != nil {
			t.Fatal(err)
		}
		if complete == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("recovery and retry exhaustion did not both complete: %d/2", complete)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
