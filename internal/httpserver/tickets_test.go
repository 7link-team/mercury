package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func TestTicketsMySQL(t *testing.T) {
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
	service := support.New(db)
	service.SetIDSource(runtime.IDs)
	api := handler(&atomic.Bool{}, service)
	tenant := strings.ToLower(rand.Text())
	const password = "ticket integration password"
	if err := service.BootstrapAdmin(ctx, tenant, tenant, "owner", password); err != nil {
		t.Fatal(err)
	}

	request := func(method, path, token, body string, want int, output any) {
		t.Helper()
		response := chatRequest(api, method, path, token, body)
		if response.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, response.Code, want, response.Body)
		}
		if output != nil {
			if err := json.Unmarshal(response.Body.Bytes(), output); err != nil {
				t.Fatal(err)
			}
		}
	}
	provision := func(slug string) support.Session {
		t.Helper()
		session, err := service.Provision(ctx, slug, slug)
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	var owner support.Session
	request("POST", "/v1/staff/login", "", `{"tenant":"`+tenant+`","login":"owner","password":"`+password+`"}`, 200, &owner)
	agent := provision(tenant)
	member := provision(tenant)
	outside := provision(strings.ToLower(rand.Text()))
	guest, err := service.OpenGuest(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}

	var queue support.Queue
	request("POST", "/v1/queues", owner.Token, `{"name":"Tier 2"}`, 200, &queue)
	membership := "/v1/queues/" + queue.ID.String() + "/members/"
	request("PUT", membership+agent.ActorID.String(), owner.Token, `{"member":true}`, 200, nil)
	request("PUT", membership+member.ActorID.String(), owner.Token, `{"member":true}`, 200, nil)
	var conversation support.Conversation
	request("POST", "/v1/conversations", guest.Token,
		`{"request_key":"room","subject":"退款咨询","queue_id":"`+queue.ID.String()+`"}`, 200, &conversation)
	base := "/v1/conversations/" + conversation.ID.String()
	request("POST", base+"/claim", agent.Token, "", 200, nil)
	request("POST", base+"/ticket", guest.Token, "", 403, nil)
	request("POST", base+"/ticket", member.Token, "", 404, nil)
	var ticket, repeated support.Ticket
	request("POST", base+"/ticket", agent.Token, "", 200, &ticket)
	request("POST", base+"/ticket", agent.Token, "", 200, &repeated)
	if ticket != repeated || ticket.Status != "open" || ticket.Revision != 1 ||
		ticket.Subject != conversation.Subject || ticket.QueueID != queue.ID {
		t.Fatalf("unexpected ticket: %+v / %+v", ticket, repeated)
	}

	detail := "/v1/tickets/" + ticket.ID.String()
	request("GET", detail, owner.Token, "", 404, nil)
	request("GET", detail, outside.Token, "", 404, nil)
	request("GET", detail+"/events", outside.Token, "", 404, nil)
	request("GET", "/v1/tickets", guest.Token, "", 403, nil)
	var tickets []support.Ticket
	request("GET", "/v1/tickets?status=open&limit=1", member.Token, "", 200, &tickets)
	if len(tickets) != 1 || tickets[0] != ticket {
		t.Fatalf("unexpected member list: %+v", tickets)
	}
	request("GET", "/v1/tickets?after="+ticket.ID.String(), member.Token, "", 200, &tickets)
	if len(tickets) != 0 {
		t.Fatalf("cursor duplicated ticket: %+v", tickets)
	}
	request("GET", "/v1/tickets", owner.Token, "", 200, &tickets)
	if len(tickets) != 0 {
		t.Fatalf("private queue leaked: %+v", tickets)
	}

	results := make(chan *httptest.ResponseRecorder, 2)
	for _, token := range []string{agent.Token, member.Token} {
		go func() {
			results <- chatRequest(api, "PUT", detail+"/status", token, `{"revision":1,"status":"pending"}`)
		}()
	}
	first, second := <-results, <-results
	if (first.Code != 200 || second.Code != 409) && (first.Code != 409 || second.Code != 200) {
		t.Fatalf("concurrent transition: %d %s / %d %s", first.Code, first.Body, second.Code, second.Body)
	}
	request("PUT", detail+"/status", member.Token, `{"revision":2,"status":"resolved"}`, 200, nil)
	request("PUT", detail+"/status", member.Token, `{"revision":3,"status":"pending"}`, 409, nil)
	request("PUT", detail+"/status", member.Token, `{"revision":3,"status":"open"}`, 200, nil)
	request("PUT", detail+"/status", member.Token, `{"revision":4,"status":"open"}`, 200, nil)
	var events []support.TicketEvent
	request("GET", detail+"/events?after=1", member.Token, "", 200, &events)
	if len(events) != 3 || events[0].Revision != 2 || events[0].Status != "pending" ||
		events[1].Status != "resolved" || events[2].Status != "open" || events[2].ActorID != member.ActorID || events[2].OccurredAt.IsZero() {
		t.Fatalf("unexpected event trail: %+v", events)
	}
	request("GET", detail+"/assignees", owner.Token, "", 404, nil)
	request("PATCH", detail, guest.Token, `{"revision":4,"action":"note","value":"private"}`, 403, nil)
	request("PATCH", detail, outside.Token, `{"revision":4,"action":"note","value":"private"}`, 404, nil)
	request("PATCH", detail, agent.Token, `{"revision":4,"action":"assignment","value":"`+owner.ActorID.String()+`"}`, 404, nil)
	request("PATCH", detail, agent.Token, `{"revision":4,"action":"assignment","value":"`+member.ActorID.String()+`"}`, 200, &ticket)
	if ticket.AssigneeID != member.ActorID || ticket.Priority != "normal" || ticket.Revision != 5 {
		t.Fatalf("unexpected assigned ticket: %+v", ticket)
	}
	request("PATCH", detail, member.Token, `{"revision":4,"action":"priority","value":"urgent"}`, 409, nil)
	request("PATCH", detail, member.Token, `{"revision":5,"action":"priority","value":"urgent"}`, 200, nil)
	request("PATCH", detail, member.Token, `{"revision":6,"action":"note","value":"  已核对附件  "}`, 200, nil)
	request("PATCH", detail, member.Token, `{"revision":7,"action":"note","value":" "}`, 400, nil)
	request("PATCH", detail, member.Token, `{"revision":7,"action":"priority","value":"invalid"}`, 400, nil)
	request("PUT", membership+member.ActorID.String(), owner.Token, `{"member":false}`, 200, nil)
	request("GET", detail+"/events", member.Token, "", 404, nil)
	request("PUT", detail+"/status", member.Token, `{"revision":8,"status":"resolved"}`, 404, nil)
	// Decode into a fresh value because the unassigned field is omitted.
	ticket = support.Ticket{}
	request("GET", detail, agent.Token, "", 200, &ticket)
	if !ticket.AssigneeID.Zero() || ticket.Priority != "urgent" || ticket.Revision != 8 {
		t.Fatalf("queue removal did not release the assignment: %+v", ticket)
	}
	request("GET", detail+"/events?after=4", agent.Token, "", 200, &events)
	if len(events) != 4 || events[0].Kind != "assignment" || events[0].AssigneeID != member.ActorID ||
		events[1].Kind != "priority" || events[1].Priority != "urgent" ||
		events[2].Kind != "note" || events[2].Note != "已核对附件" ||
		events[3].Kind != "assignment" || !events[3].AssigneeID.Zero() || events[3].ActorID != owner.ActorID {
		t.Fatalf("unexpected ticket work audit: %+v", events)
	}
	request("PATCH", detail, agent.Token, `{"revision":8,"action":"assignment","value":"`+agent.ActorID.String()+`"}`, 200, nil)
	request("POST", "/v1/staff/"+agent.ActorID.String()+"/disable", owner.Token, "", 200, nil)
	request("PUT", membership+owner.ActorID.String(), owner.Token, `{"member":true}`, 200, nil)
	request("GET", detail, owner.Token, "", 200, &ticket)
	if !ticket.AssigneeID.Zero() || ticket.Revision != 10 {
		t.Fatalf("staff disable did not release the assignment: %+v", ticket)
	}

	const policyPath = "/v1/tickets/sla-policy"
	namedPolicy := policyPath + "?queue_id=" + queue.ID.String()
	var policy support.TicketSLAPolicy
	request("GET", namedPolicy, owner.Token, "", 200, &policy)
	if policy.ResolutionMinutes != 0 {
		t.Fatalf("unset policy: %+v", policy)
	}
	request("PUT", namedPolicy, member.Token, `{"resolution_minutes":15}`, 403, nil)
	request("GET", namedPolicy, guest.Token, "", 403, nil)
	request("PUT", namedPolicy, owner.Token, `{"resolution_minutes":43201}`, 422, nil)
	request("PUT", namedPolicy, owner.Token, `{"resolution_minutes":60,"first_response_minutes":15}`, 200, &policy)
	request("PUT", policyPath, owner.Token, `{"resolution_minutes":20}`, 200, nil)
	request("GET", namedPolicy, owner.Token, "", 200, &policy)
	if policy.ResolutionMinutes != 60 || policy.FirstResponseMinutes != 15 {
		t.Fatalf("default policy overwrote the named queue policy: %+v", policy)
	}
	request("GET", detail, owner.Token, "", 200, &ticket)
	if ticket.SLA != nil {
		t.Fatalf("existing ticket acquired a policy: %+v", ticket.SLA)
	}

	var room support.Conversation
	request("POST", "/v1/conversations", guest.Token,
		`{"request_key":"sla-room","subject":"SLA test","queue_id":"`+queue.ID.String()+`"}`, 200, &room)
	roomPath := "/v1/conversations/" + room.ID.String()
	readFirstResponse := func(session support.Session) *support.FirstResponseSLA {
		t.Helper()
		var page support.InboxPage
		request("GET", "/v1/conversations/page?q=SLA+test", session.Token, "", 200, &page)
		if len(page.Items) != 1 || page.Items[0].ID != room.ID {
			t.Fatalf("unexpected SLA inbox: %+v", page)
		}
		return page.Items[0].FirstResponseSLA
	}
	firstResponse := readFirstResponse(owner)
	if firstResponse == nil || firstResponse.State != "running" ||
		!firstResponse.DueAt.Equal(room.CreatedAt.Add(15*time.Minute)) {
		t.Fatalf("unexpected first response target: %+v", firstResponse)
	}
	if readFirstResponse(guest) != nil {
		t.Fatal("guest inbox exposed an internal SLA")
	}
	request("POST", roomPath+"/claim", owner.Token, "", 200, nil)
	request("POST", roomPath+"/messages", guest.Token, `{"request_key":"question","body":"Do you have an update?"}`, 200, nil)
	if got := readFirstResponse(owner); got.State != "running" || got.RespondedAt != nil {
		t.Fatalf("guest message ended the SLA: %+v", got)
	}
	var replied support.Message
	request("POST", roomPath+"/messages", owner.Token, `{"request_key":"reply","body":"I am checking."}`, 200, &replied)
	request("POST", roomPath+"/messages", owner.Token, `{"request_key":"reply","body":"I am checking."}`, 200, nil)
	request("POST", roomPath+"/messages", owner.Token, `{"request_key":"reply-2","body":"More details."}`, 200, nil)
	if got := readFirstResponse(owner); got.State != "met" || got.MessageSequence != replied.Sequence ||
		got.RespondedAt == nil || !got.RespondedAt.Equal(replied.CreatedAt) {
		t.Fatalf("first reply was not preserved: %+v", got)
	}
	var timed support.Ticket
	request("POST", roomPath+"/ticket", owner.Token, "", 200, &timed)
	if timed.SLA == nil || timed.SLA.State != "running" || timed.SLA.Minutes != 60 || timed.SLA.DueAt.IsZero() {
		t.Fatalf("unexpected new SLA: %+v", timed.SLA)
	}
	firstDeadline := timed.SLA.DueAt
	slaTicket := "/v1/tickets/" + timed.ID.String()
	request("PUT", namedPolicy, owner.Token, `{"resolution_minutes":0}`, 200, &policy)
	if policy.FirstResponseMinutes != 15 {
		t.Fatalf("resolution-only client cleared the response target: %+v", policy)
	}
	request("PUT", slaTicket+"/status", owner.Token, `{"revision":1,"status":"pending"}`, 200, &timed)
	if timed.SLA == nil || !timed.SLA.DueAt.Equal(firstDeadline) {
		t.Fatalf("pending changed the deadline: %+v", timed.SLA)
	}
	if _, err := db.ExecContext(ctx, "UPDATE support_tickets SET sla_due_at = UTC_TIMESTAMP(6) - INTERVAL 1 SECOND WHERE id = ?", timed.ID); err != nil {
		t.Fatal(err)
	}
	request("GET", slaTicket, owner.Token, "", 200, &timed)
	if timed.SLA.State != "overdue" {
		t.Fatalf("expected overdue SLA: %+v", timed.SLA)
	}
	request("PUT", slaTicket+"/status", owner.Token, `{"revision":2,"status":"resolved"}`, 200, &timed)
	if timed.SLA.State != "breached" || timed.SLA.ResolvedAt == nil {
		t.Fatalf("expected SLA breach: %+v", timed.SLA)
	}
	expiredDeadline := timed.SLA.DueAt
	timed = support.Ticket{}
	request("PUT", slaTicket+"/status", owner.Token, `{"revision":3,"status":"open"}`, 200, &timed)
	if timed.SLA.State != "running" || timed.SLA.ResolvedAt != nil ||
		timed.SLA.Minutes != 60 || !timed.SLA.DueAt.After(expiredDeadline) {
		t.Fatalf("reopen did not start a new SLA: %+v", timed.SLA)
	}
	request("PUT", slaTicket+"/status", owner.Token, `{"revision":4,"status":"resolved"}`, 200, &timed)
	if timed.SLA.State != "met" {
		t.Fatalf("expected SLA to be met: %+v", timed.SLA)
	}
	events = nil
	request("GET", slaTicket+"/events?after=2", owner.Token, "", 200, &events)
	if len(events) != 3 || events[0].SLADueAt == nil || events[0].SLAResolvedAt == nil ||
		!events[0].SLADueAt.Equal(expiredDeadline) || events[1].SLAResolvedAt != nil || events[2].SLAResolvedAt == nil {
		t.Fatalf("SLA history across reopen: %+v", events)
	}

	var today time.Time
	if err := db.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&today); err != nil {
		t.Fatal(err)
	}
	tomorrow := time.Date(today.Year(), today.Month(), today.Day()+1, 9, 0, 0, 0, time.UTC)
	calendar := support.BusinessHours{Mode: "business", TimeZone: "UTC", Days: []support.BusinessDay{
		{Weekday: tomorrow.Weekday(), StartMinute: 540, EndMinute: 600},
	}}
	configure := func(hours support.BusinessHours, want int) {
		t.Helper()
		payload, err := json.Marshal(support.TicketSLAPolicy{ResolutionMinutes: 30, FirstResponseMinutes: 15, BusinessHours: &hours})
		if err != nil {
			t.Fatal(err)
		}
		request("PUT", namedPolicy, owner.Token, string(payload), want, nil)
	}
	configure(support.BusinessHours{Mode: "business", TimeZone: "Local", Days: calendar.Days}, 400)
	calendar.Exceptions = []support.BusinessDate{
		{Date: tomorrow.Format(time.DateOnly), Closed: true},
		{Date: tomorrow.AddDate(0, 0, 1).Format(time.DateOnly), StartMinute: 540, EndMinute: 600},
	}
	configure(calendar, 200)
	effectiveOpening := tomorrow.AddDate(0, 0, 1)
	request("PUT", namedPolicy, owner.Token, `{"resolution_minutes":30}`, 200, &policy)
	if policy.BusinessHours == nil || policy.BusinessHours.TimeZone != "UTC" {
		t.Fatalf("an update without business hours cleared the calendar: %+v", policy.BusinessHours)
	}
	request("POST", "/v1/conversations", guest.Token,
		`{"request_key":"schedule","subject":"Schedule test","queue_id":"`+queue.ID.String()+`"}`, 200, &room)
	roomPath = "/v1/conversations/" + room.ID.String()
	var scheduledInbox support.InboxPage
	request("GET", "/v1/conversations/page?q=Schedule+test", owner.Token, "", 200, &scheduledInbox)
	if len(scheduledInbox.Items) != 1 || scheduledInbox.Items[0].FirstResponseSLA == nil ||
		!scheduledInbox.Items[0].FirstResponseSLA.DueAt.Equal(effectiveOpening.Add(15*time.Minute)) {
		t.Fatalf("unexpected business-hours first response: %+v", scheduledInbox)
	}
	request("POST", roomPath+"/claim", owner.Token, "", 200, nil)
	request("POST", roomPath+"/ticket", owner.Token, "", 200, &timed)
	if timed.SLA == nil || !timed.SLA.DueAt.Equal(effectiveOpening.Add(30*time.Minute)) {
		t.Fatalf("unexpected business-hours resolution: %+v", timed.SLA)
	}
	slaTicket = "/v1/tickets/" + timed.ID.String()
	configure(support.BusinessHours{Mode: "always"}, 200)
	request("PUT", slaTicket+"/status", owner.Token, `{"revision":1,"status":"resolved"}`, 200, nil)
	request("PUT", slaTicket+"/status", owner.Token, `{"revision":2,"status":"open"}`, 200, &timed)
	if timed.SLA == nil || !timed.SLA.DueAt.Equal(effectiveOpening.Add(30*time.Minute)) {
		t.Fatalf("reopen applied a newer calendar: %+v", timed.SLA)
	}

	// Leave both timers overdue. The configured queue stays inactive until opted in.
	if _, err := db.ExecContext(ctx, "UPDATE conversations SET first_response_due_at = UTC_TIMESTAMP(6) - INTERVAL 1 SECOND WHERE id = ?", room.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE support_tickets SET sla_due_at = UTC_TIMESTAMP(6) - INTERVAL 1 SECOND WHERE id = ?", timed.ID); err != nil {
		t.Fatal(err)
	}
	request("GET", namedPolicy, owner.Token, "", 200, &policy)
	if policy.EscalateOverdue {
		t.Fatal("automation was not opt-in")
	}
	request("PUT", namedPolicy, owner.Token, `{"resolution_minutes":30,"escalate_overdue":true}`, 200, &policy)
	if !policy.EscalateOverdue {
		t.Fatal("automation was not enabled")
	}
	request("PUT", namedPolicy, owner.Token, `{"resolution_minutes":30}`, 200, &policy)
	if !policy.EscalateOverdue {
		t.Fatal("an update without escalate_overdue cleared automation")
	}

	otherDB, err := storage.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer otherDB.Close()
	runWorkers := func() {
		t.Helper()
		workers, stop := context.WithCancel(ctx)
		done := make(chan struct{}, 2)
		for _, worker := range []*support.Service{support.NewWithRealtime(db), support.NewWithRealtime(otherDB)} {
			go func() {
				worker.EscalateOverdue(workers, slog.Default())
				done <- struct{}{}
			}()
		}
		defer func() { stop(); <-done; <-done }()
		timeout := time.Now().Add(8 * time.Second)
		for {
			var count int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM realtime_outbox AS o JOIN tenants AS t
				ON o.channel_name = CONCAT('queue:', t.id) WHERE t.slug = ?`, tenant).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count >= 2 {
				if count != 2 {
					t.Fatalf("got %d escalation dispatches, want 2", count)
				}
				return
			}
			if time.Now().After(timeout) {
				t.Fatalf("timed out waiting for both escalations, notifications: %d", count)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	runWorkers()
	runWorkers()
	timed = support.Ticket{}
	request("GET", slaTicket, owner.Token, "", 200, &timed)
	if timed.Priority != "urgent" || timed.Revision != 4 || timed.SLA.EscalatedAt == nil || timed.SLA.ResolvedAt != nil {
		t.Fatalf("unexpected ticket escalation: %+v %+v", timed, timed.SLA)
	}
	events = nil
	request("GET", slaTicket+"/events?after=3", owner.Token, "", 200, &events)
	if len(events) != 1 || events[0].Kind != "sla_escalation" || !events[0].ActorID.Zero() {
		t.Fatalf("unexpected escalation audit: %+v", events)
	}
	request("GET", "/v1/conversations/page?q=Schedule+test", owner.Token, "", 200, &scheduledInbox)
	if scheduledInbox.Items[0].FirstResponseSLA.EscalatedAt == nil {
		t.Fatal("first response escalation marker is missing")
	}
	request("PUT", slaTicket+"/status", owner.Token, `{"revision":4,"status":"resolved"}`, 200, nil)
	timed = support.Ticket{}
	request("PUT", slaTicket+"/status", owner.Token, `{"revision":5,"status":"open"}`, 200, &timed)
	if timed.SLA == nil || timed.SLA.EscalatedAt != nil {
		t.Fatalf("reopened cycle inherited the previous escalation: %+v", timed.SLA)
	}

	reportPath := "/v1/reports/operations?from=" + today.Add(-time.Hour).Format(time.RFC3339) +
		"&to=" + today.Add(time.Hour).Format(time.RFC3339)
	if _, err := db.ExecContext(ctx, `UPDATE conversations SET
		first_assigned_at = created_at + INTERVAL 30 SECOND,
		first_response_at = created_at + INTERVAL 60 SECOND
		WHERE id = ?`, room.ID); err != nil {
		t.Fatal(err)
	}
	request("GET", reportPath, guest.Token, "", 403, nil)
	request("GET", reportPath, member.Token, "", 403, nil)
	var report support.OperationsReport
	request("GET", reportPath+"&queue="+queue.ID.String(), owner.Token, "", 200, &report)
	if report.Conversations != 3 || report.Tickets != 3 || report.Active != 2 || report.Waiting != 1 ||
		report.QueueSamples != 3 || report.ResponseSamples != 2 || report.FirstResponseSLA.Met != 1 ||
		report.FirstResponseSLA.Breached != 1 || report.TicketsResolved != 1 || report.ResolutionSamples != 3 ||
		report.ResolutionSLA.Met != 1 || len(report.Agents) != 1 || report.Agents[0].Login != "owner" ||
		report.AverageQueueSeconds < 10 || report.AverageResponseSeconds < 30 {
		t.Fatalf("unexpected operations report: %+v", report)
	}
	request("GET", reportPath+"&queue="+queue.ID.String()+"&after_agent="+owner.ActorID.String(), owner.Token, "", 200, &report)
	if len(report.Agents) != 0 || report.Conversations != 3 {
		t.Fatalf("agent pagination changed totals: %+v", report)
	}
	request("GET", reportPath+"&queue=default", owner.Token, "", 200, &report)
	if report.Conversations != 0 || report.QueueSamples != 0 || report.Tickets != 0 || len(report.Agents) != 0 {
		t.Fatalf("default queue included other queues: %+v", report)
	}
	var outsideOwner support.Session
	otherTenant := strings.ToLower(rand.Text())
	if err := service.BootstrapAdmin(ctx, otherTenant, otherTenant, "owner", password); err != nil {
		t.Fatal(err)
	}
	request("POST", "/v1/staff/login", "", `{"tenant":"`+otherTenant+`","login":"owner","password":"`+password+`"}`, 200, &outsideOwner)
	request("GET", reportPath+"&queue="+queue.ID.String(), outsideOwner.Token, "", 404, nil)
	request("GET", reportPath, outsideOwner.Token, "", 200, &report)
	if report.Conversations != 0 || report.Tickets != 0 {
		t.Fatalf("cross-tenant report leaked data: %+v", report)
	}
}
