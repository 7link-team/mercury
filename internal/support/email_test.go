package support

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfigureInboundEmail(t *testing.T) {
	token := strings.Repeat("a", 32)
	mailbox := Mailbox{
		ID: "billing", Tenant: "example", QueueID: "billing-queue", Token: token,
		Outbound: &EmailGateway{
			URL: "https://mail.example.test/deliver", Token: token, MessageIDDomain: "mail.example.test",
		},
	}
	encode := func(entries ...Mailbox) string {
		t.Helper()
		data, err := json.Marshal(entries)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	var service Service
	valid := encode(mailbox)
	if err := service.ConfigureInboundEmail(strings.NewReader(valid)); err != nil {
		t.Fatal(err)
	}
	stored, ok := service.mailboxes[mailbox.ID]
	if !ok || stored.Tenant != mailbox.Tenant || stored.QueueID != mailbox.QueueID ||
		stored.Outbound == nil || *stored.Outbound != *mailbox.Outbound {
		t.Fatalf("unexpected stored mailbox: %+v", stored)
	}

	tests := []struct{ name, config string }{
		{"unknown field", strings.Replace(valid, `"tenant"`, `"unexpected"`, 1)},
		{"trailing document", valid + "[]"},
		{"duplicate mailbox", encode(mailbox, mailbox)},
		{"invalid queue", strings.Replace(valid, "billing-queue", "different/queue", 1)},
		{"short token", strings.Replace(valid, token, "short", 1)},
		{"remote plaintext gateway", strings.Replace(valid, "https://", "http://", 1)},
		{"invalid gateway domain", strings.Replace(valid, `"message_id_domain":"mail.example.test"`, `"message_id_domain":"invalid-.test"`, 1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := service.ConfigureInboundEmail(strings.NewReader(test.config)); err == nil {
				t.Fatal("invalid configuration was accepted")
			}
			if len(service.mailboxes) != 1 || service.mailboxes[mailbox.ID].Outbound != stored.Outbound {
				t.Fatal("invalid configuration changed the active mailbox")
			}
		})
	}
}

func TestNormalizeInboundEmail(t *testing.T) {
	input := InboundEmail{
		Sender: "LocalPart@EXAMPLE.TEST", MessageID: "<message@example.test>",
		InReplyTo: "<parent@example.test>", Subject: "  Order update  ", Text: "  Received\n",
	}
	want := input
	want.Sender = "LocalPart@example.test"
	want.Subject = "Order update"
	want.Text = "Received"
	if got, err := normalizeInboundEmail(input); err != nil || got != want {
		t.Fatalf("normalized email = %+v, %v. Want %+v", got, err, want)
	}

	tests := []struct {
		name   string
		change func(*InboundEmail)
	}{
		{"display name", func(email *InboundEmail) { email.Sender = "Customer <buyer@example.test>" }},
		{"malformed sender", func(email *InboundEmail) { email.Sender = "invalid@" }},
		{"empty subject", func(email *InboundEmail) { email.Subject = "  " }},
		{"oversized text", func(email *InboundEmail) { email.Text = strings.Repeat("a", 4001) }},
		{"invalid message ID", func(email *InboundEmail) { email.MessageID = "<bad message@example.test>" }},
		{"invalid reply ID", func(email *InboundEmail) { email.InReplyTo = "<bad\r\nparent@example.test>" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			invalid := input
			test.change(&invalid)
			if _, err := normalizeInboundEmail(invalid); !errors.Is(err, ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestOutboundEmailGatewayRequest(t *testing.T) {
	email := outboundEmail{
		Mailbox: "billing", To: "buyer@example.test", Subject: "Order update", Text: "Received",
		MessageID: "<message@example.test>", InReplyTo: "<parent@example.test>",
	}
	token := strings.Repeat("b", 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/deliver" ||
			r.Header.Get("Authorization") != "Bearer "+token ||
			r.Header.Get("Idempotency-Key") != email.MessageID ||
			r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected gateway request")
		}
		var body outboundEmail
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body != email {
			t.Errorf("gateway body = %+v, %v. Want %+v", body, err, email)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	gateway := EmailGateway{URL: server.URL + "/deliver", Token: token, MessageIDDomain: "example.test"}
	if !gateway.valid() {
		t.Fatal("loopback gateway should be accepted")
	}
	if status, err := gateway.send(t.Context(), server.Client(), email); err != nil || status != http.StatusAccepted {
		t.Fatalf("gateway send = %d, %v. Want %d", status, err, http.StatusAccepted)
	}
}
