package support

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"log/slog"
	"strconv"
	"strings"
	"testing"
)

// handlerReads counts the rows a connection has read from storage engines.
func handlerReads(t *testing.T, ctx context.Context, conn *sql.Conn) int {
	t.Helper()
	rows, err := conn.QueryContext(ctx, `SHOW SESSION STATUS WHERE Variable_name IN
		('Handler_read_first', 'Handler_read_next', 'Handler_read_prev', 'Handler_read_rnd', 'Handler_read_rnd_next')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	total := 0
	for rows.Next() {
		var name, value string
		if err := rows.Scan(&name, &value); err != nil {
			t.Fatal(err)
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			t.Fatal(err)
		}
		total += n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return total
}

// explain returns table -> "select_type type key" for each row of the plan.
func explain(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) map[string]string {
	t.Helper()
	rows, err := db.QueryContext(ctx, "EXPLAIN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	plan := map[string]string{}
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			t.Fatal(err)
		}
		row := map[string]string{}
		for i, column := range columns {
			row[column] = values[i].String
		}
		plan[row["table"]] = row["select_type"] + " " + row["type"] + " " + row["key"]
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestRetentionHousekeepingMySQL(t *testing.T) {
	service, ctx := setupDatabase(t)
	db := service.db
	logger := slog.New(slog.DiscardHandler)
	count := func(t *testing.T, query string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	// bulk generates rows with recursive queries. Contexts and tickets need
	// conversations through foreign keys; the rows here test only how the
	// statements read, so they are inserted without the checks.
	bulk := func(t *testing.T, statements ...string) {
		t.Helper()
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		statements = append([]string{"SET SESSION foreign_key_checks = 0, cte_max_recursion_depth = 10000"}, statements...)
		// The connection returns to the pool with the defaults back.
		statements = append(statements, "SET SESSION foreign_key_checks = 1, cte_max_recursion_depth = DEFAULT")
		for _, statement := range statements {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("expired sessions and hand-off codes are deleted in batches", func(t *testing.T) {
		// Retention and IP clearing are off: sessions are deleted anyway.
		service.ConfigureArchivePolicy(ArchivePolicy{HotDays: 90})
		live, err := service.Provision(ctx, "retention-sessions", "Sessions")
		if err != nil {
			t.Fatal(err)
		}
		long, err := service.OpenGuest(ctx, "retention-sessions")
		if err != nil {
			t.Fatal(err)
		}
		recent, err := service.OpenGuest(ctx, "retention-sessions")
		if err != nil {
			t.Fatal(err)
		}
		hash := func(session Session) []byte {
			sum := sha256.Sum256([]byte(session.Token))
			return sum[:]
		}
		// Two days past expiry is deleted; an hour past expiry stays for now.
		exec(t, `UPDATE chat_sessions SET expires_at = CURRENT_TIMESTAMP - INTERVAL 2 DAY WHERE token_hash = ?`, hash(long))
		exec(t, `UPDATE chat_sessions SET expires_at = CURRENT_TIMESTAMP - INTERVAL 1 HOUR WHERE token_hash = ?`, hash(recent))
		exec(t, `INSERT INTO agent_presence (token_hash, valid_until) VALUES (?, CURRENT_TIMESTAMP - INTERVAL 2 DAY)`, hash(long))
		var source [32]byte
		copy(source[:], hash(live))
		kept, err := service.createHandoff(ctx, db, source)
		if err != nil {
			t.Fatal(err)
		}
		copy(source[:], hash(long))
		if _, err := service.createHandoff(ctx, db, source); err != nil {
			t.Fatal(err)
		}
		// 1,200 unredeemed codes past expiry: more than two batches.
		bulk(t, `INSERT INTO session_handoffs (code_hash, session_hash, expires_at)
			WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 1200)
			SELECT UNHEX(SHA2(CONCAT('expired-', i), 256)), X'`+hex.EncodeToString(hash(live))+`', UTC_TIMESTAMP(6) - INTERVAL i SECOND FROM n`)

		// Another replica holding the retention lock keeps this one idle.
		other, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer other.Close()
		if _, err := other.ExecContext(ctx, `DO GET_LOCK('im_retention', 0)`); err != nil {
			t.Fatal(err)
		}
		if _, err := service.RetentionRound(ctx, logger); err != nil {
			t.Fatal(err)
		}
		if n := count(t, `SELECT COUNT(*) FROM session_handoffs`); n != 1202 {
			t.Fatalf("a replica without the lock deleted hand-off codes: %d left", n)
		}
		if _, err := other.ExecContext(ctx, `DO RELEASE_LOCK('im_retention')`); err != nil {
			t.Fatal(err)
		}

		if _, err := service.RetentionRound(ctx, logger); err != nil {
			t.Fatal(err)
		}
		if n := count(t, `SELECT COUNT(*) FROM session_handoffs WHERE expires_at < UTC_TIMESTAMP(6)`); n != 0 {
			t.Fatalf("%d expired hand-off codes remain", n)
		}
		code := kept.Code
		if _, err := service.redeemHandoff(ctx, code); err != nil {
			t.Fatalf("an unexpired hand-off code was deleted: %v", err)
		}
		if n := count(t, `SELECT COUNT(*) FROM chat_sessions WHERE token_hash = ?`, hash(long)); n != 0 {
			t.Fatal("a session two days past expiry was kept")
		}
		if n := count(t, `SELECT COUNT(*) FROM agent_presence WHERE token_hash = ?`, hash(long)); n != 0 {
			t.Fatal("the presence of a deleted session was kept")
		}
		if n := count(t, `SELECT COUNT(*) FROM chat_sessions WHERE token_hash = ?`, hash(recent)); n != 1 {
			t.Fatal("a session an hour past expiry was deleted")
		}
		if _, err := service.authenticate(ctx, "Bearer "+live.Token); err != nil {
			t.Fatalf("a live session was deleted: %v", err)
		}
	})

	t.Run("a round with no visitor IP address to clear reads no rows", func(t *testing.T) {
		// 5,000 old contexts already cleared, 300 old ones holding an
		// address, and 200 recent ones.
		bulk(t, `INSERT INTO conversation_contexts (tenant_id, conversation_id, client_ip, created_at)
			WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 5500)
			SELECT 900001, i, IF(i > 5000, '203.0.113.7', NULL),
				IF(i > 5300, UTC_TIMESTAMP(6) - INTERVAL i SECOND, UTC_TIMESTAMP(6) - INTERVAL 100 DAY - INTERVAL i SECOND) FROM n`)
		if err := service.clearClientIPs(ctx, 90); err != nil {
			t.Fatal(err)
		}
		if n := count(t, `SELECT COUNT(*) FROM conversation_contexts WHERE tenant_id = 900001 AND client_ip IS NOT NULL`); n != 200 {
			t.Fatalf("%d addresses held, want the 200 recent ones", n)
		}

		if plan := explain(t, ctx, db, clearClientIPsStatement, 90, deletionBatch)["conversation_contexts"]; !strings.HasSuffix(plan, "range conversation_context_ip") {
			t.Fatalf("clearing plan: %s", plan)
		}
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		before := handlerReads(t, ctx, conn)
		result, err := conn.ExecContext(ctx, clearClientIPsStatement, 90, deletionBatch)
		if err != nil {
			t.Fatal(err)
		}
		read := handlerReads(t, ctx, conn) - before
		t.Logf("a batch with nothing to clear read %d rows", read)
		if changed, _ := result.RowsAffected(); changed != 0 || read != 0 {
			t.Fatalf("a batch with nothing to clear changed %d rows and read %d", changed, read)
		}
	})

	t.Run("retention candidates probe tickets by index", func(t *testing.T) {
		// 3,000 conversations closed three years ago; every third has a ticket,
		// half of them unresolved.
		bulk(t, `INSERT INTO conversations (tenant_id, id, requester_id, request_key, subject, created_at, closed_at)
			WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 3000)
			SELECT 900002, i, i, LPAD(i, 36, '0'), 'old', UTC_TIMESTAMP(6) - INTERVAL 36 MONTH - INTERVAL i MINUTE,
				UTC_TIMESTAMP(6) - INTERVAL 36 MONTH - INTERVAL i MINUTE FROM n`,
			`INSERT INTO support_tickets (tenant_id, id, conversation_id, subject, status)
			SELECT tenant_id, id, id, 'old', IF(id % 2 = 0, 'resolved', 'open') FROM conversations
			WHERE tenant_id = 900002 AND id % 3 = 0`)
		exec(t, `ANALYZE TABLE conversations, support_tickets, calls`)

		plan := explain(t, ctx, db, retentionCandidatesQuery, 24, retentionBatch)
		if plan["t"] != "DEPENDENT SUBQUERY eq_ref ticket_conversation" || plan["k"] != "DEPENDENT SUBQUERY eq_ref call_active" ||
			!strings.HasSuffix(plan["c"], " conversation_waiting") {
			t.Fatalf("candidate plan: %v", plan)
		}
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		before := handlerReads(t, ctx, conn)
		rows, err := conn.QueryContext(ctx, retentionCandidatesQuery, 24, retentionBatch)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for rows.Next() {
			found++
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		read := handlerReads(t, ctx, conn) - before
		t.Logf("%d candidates read %d rows", found, read)
		// One index entry per conversation looked at (200 found, about 40 held
		// by a ticket); the 1,000 tickets are never scanned.
		if found != retentionBatch || read > 2*retentionBatch {
			t.Fatalf("found %d candidates reading %d rows", found, read)
		}
	})
}
