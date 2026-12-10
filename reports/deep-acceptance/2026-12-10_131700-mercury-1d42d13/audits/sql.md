# SQL and data audit: Mercury 1d42d13 (baseline v0.2.6)

Auditor: SQL/data specialist. The audit did not change source files. All scratch databases (`im_audit_sql_up`, `im_audit_sql_fresh`, `im_audit_sql_base`, `im_audit_sql_ddl`), the temporary `.audit-tmp/` programs, the v0.2.6 worktree and the built binaries were removed at the end. No other database was touched.

## Scope

- Migrations added since v0.2.6: `git diff --name-only v0.2.6..1d42d13 -- internal/storage` returns `00047_platform_tenancy.sql`, `00048_security.sql`, `00049_cards.sql`, `migrate.go` (the requireTLS DSN change) and `tls_test.go`.
- Hot-path SQL in `internal/support`: inbox, history, queue figures, retention (`purgeExpired`, `purgeConversation`, `clearClientIPs`), archive selection, `request_limits` purge, `tenantBlocked`, console live/overview/children, knowledge FULLTEXT, handoff, platform assertions, and setup.
- Data lifecycle: retention defaults, protected tickets, object outbox, the audit-column convention, charset/collation and JSON columns.
- Concurrency: the unique keys behind idempotency and single use.

Note: during the audit, HEAD moved to `d3fa99d`, a docs-only commit with 7 `.md` files and no `.go` or `.sql` changes. The binaries were built at 13:19 from 1d42d13.

## Build and environment

- MySQL 8.4.8 at 127.0.0.1:24847 (`SELECT VERSION()` returned `8.4.8`).
- Baseline binary: `git worktree add %TEMP%/im-v026-sql v0.2.6`, then `go build ./cmd/7link-im`.
- Candidate binary: `go build ./cmd/7link-im` at 1d42d13.
- SQL runner: a small Go program using `github.com/go-sql-driver/mysql` from the repo module, plus two small Go programs for the concurrency and MDL tests.

## Checks and evidence

### C1. Upgrade v0.2.6 → head with data

1. `IM_MYSQL_DSN=.../im_audit_sql_up im-v026.exe migrate` reached goose version 46.
2. The database was seeded at v0.2.6 schema with: 3 tenants (CJK and emoji names), 15,060 actors, staff accounts, requester identities with JSON attributes, 9 queues, **90,000 conversations** spread over 36 months (10% waiting, 10% open and assigned), **720,000 messages** (CJK and emoji bodies), 90,000 `conversation_contexts` with IPs, 12,858 attachments, 8,183 tickets (open/pending/resolved), 50,000 `request_limits`, 5,568 `conversation_archives`, sessions and reads.
3. `im-head.exe migrate` ran 47, 48 and 49 in **1.05 s** in total. `goose_db_version` shows 47, 48 and 49 applied.
4. `information_schema.innodb_tables.total_row_versions`: messages=1, actors=2, tenants/staff_accounts/requester_identities=1. The 00049 `messages` ALTER ran INSTANT, with no rebuild of 720k rows.
5. Schema parity between the upgraded database and a fresh head migrate (columns, types, nullability, defaults, collations, indexes, constraints): **0 differences**.
6. Down parity: the Down sections of 49→48→47 were applied by hand on a fresh head database (with a card row present) and compared with a fresh v0.2.6 schema: **0 differences**.
7. The v0.2.6 binary refuses a newer schema at start (CheckSchema), and `im-v026 migrate` on the head database is a no-op (exit 0). Rollback therefore means restoring a backup, which matches docs/deployment.md "Upgrades".
8. Reads and writes after the upgrade, through the head server against the upgraded database (sessions were inserted for an existing agent and requester):
   - `GET /v1/conversations/page` returned 200 with upgraded rows and requester profiles.
   - `GET /v1/conversations/{id}/messages` returned 200, including an old attachment join.
   - `POST /v1/conversations/{id}/messages` returned 200 and seq 10.
   - `POST .../cards` returned 200. The emoji and CJK card JSON round-tripped byte-exact: body hex `E59586E5938120F09F9880...`, and the `card` JSON was intact.
   - Replaying the same request_key and card returned 200 with the same message. The same key with a different card returned **409**.
   - `GET .../context` returned 200.
9. Mixed-version rolling window: v0.2.6 has no `SELECT *` and no positional tenant INSERT, and all new columns are nullable or defaulted, so old pods keep working on the migrated schema.

### C2. Online safety of each new DDL (MySQL 8.4)

| Statement | Algorithm (verified) | Notes |
|---|---|---|
| 00047 `tenants` ADD 8 columns, `ALGORITHM=INSTANT` | INSTANT | explicit |
| 00047 `tenants` ADD KEY tenant_parent, INPLACE/LOCK=NONE | INPLACE | small table |
| 00047 `actors`/`staff_accounts`/`requester_identities` ADD COLUMN INSTANT | INSTANT | explicit |
| 00047 CREATE staff_identities / platform_assertions / setup_codes | n/a | |
| 00048 `actors` ADD disabled_at/by INSTANT | INSTANT | |
| 00048 `tenants` ADD STORED generated `operator_slot` + UNIQUE | **COPY** (INPLACE refused: error 1845) | no ALGORITHM clause. Rebuilds `tenants`, which blocks writes to tenants only and is small. Acceptable. |
| 00048 `UPDATE tenants ... operator_at` backfill | no-op on v0.2.6 upgrades | origin/kind were added in 00047 as 'local'/NULL, so no row matches (see lead L1) |
| 00048 CREATE session_handoffs (FK → chat_sessions ON DELETE CASCADE) | n/a | FK verified (1452 for an unknown session) |
| 00048 `conversation_contexts` ADD KEY INPLACE/LOCK=NONE | INPLACE | |
| 00049 `messages` MODIFY ENUM(+card) + ADD card JSON | **INSTANT** (verified with explicit `ALGORITHM=INSTANT` on a 720k copy) | no ALGORITHM clause (see SQL-3) |
| 00049 Down: MODIFY ENUM(-card) | **COPY** (INSTANT/INPLACE refused: 1846) + unindexed `UPDATE messages ... WHERE kind='card'` | rollback only; docs say to roll back by restoring a backup |

### C3. Hot-path EXPLAIN and handler counts (upgraded populated database)

| Query | Plan | Verdict |
|---|---|---|
| Inbox, agent "mine" branch | ref `conversation_queue`, backward index scan, covering | OK |
| Inbox, requester branch | ref `conversation_requester`, backward, covering | OK |
| Inbox, agent "waiting" branch | ref `conversation_waiting` (closed_at, agent_id) + **filesort**. The index has no tenant prefix, so it read all waiting rows of all tenants (Handler_read_next=3000 for one tenant's 51-row page). | pre-existing, lead L3 |
| Inbox outer joins (ri, em, reads) | eq_ref/PK | OK |
| History (messages + attachments + outbound) | PK range + 2× eq_ref | OK, no N+1 |
| Queue position / waiting count | range/ref `conversation_named_queue`, covering, capped LIMIT | OK |
| Queue handle-time estimate | range `conversation_closed` | OK |
| Retention candidates | range `conversation_waiting`. The NOT EXISTS tickets subquery was **materialized by a full scan of support_tickets** (Handler_read_rnd_next=8,385, tmp writes 5,656 for 200 candidates). | SQL-5 |
| `clearClientIPs` UPDATE | range `conversation_context_created` | SQL-2 |
| Archive selection | 5.6k archives: materialized the archive PK. 65k archives: eq_ref anti-join that read 65k already-archived rows to find 100 (the watermark bounds this between sweeps). | acceptable by design |
| purgeConversation deletes (14 statements) | every one uses PK or an FK index; none scans | OK |
| `request_limits` purge | range `request_limits_expiry` LIMIT 500 | OK |
| platform_assertions / session_handoffs purge | range on expiry index | OK |
| tenantBlocked recursive CTE | const PK + eq_ref per level, depth ≤ 16 | OK (runs per authenticated request only when the tenant has a parent) |
| Console live, tenant scope | `conversation_report` / `conversation_closed` ranges | OK |
| Console live, operator "*" scope: last-24h `created_at >= ?` | **ALL** (Handler_read_rnd_next=90,001), polled every 5 s by the console | pre-existing, lead L4 |
| consoleChildren | ref `tenant_parent` + filesort (≤ children) | OK, but see SQL-4 |
| Knowledge FULLTEXT (ngram) | not exercised with data (table empty) | not evaluated |

### C4. Concurrency and uniqueness (two-connection Go program)

- `session_handoffs` single use: T1 ran `SELECT ... FOR UPDATE`, then DELETE, then commit. T2 was blocked on the same code, then got **no rows**. **PASS**
- `tenant_operator` (operator_slot): tenant 1001 claimed OK, and a second tenant got **1062** `tenants.tenant_operator`. **PASS**
- `platform_assertions` jti replay: the second INSERT got **1062** on PK, which the code maps to 401. **PASS**
- `messages.message_request` (tenant, conversation, author, request_key): a duplicate got **1062**. Over HTTP, a card replay returned the same message and a changed card returned 409. **PASS**
- `staff_identities` first-login race: PK + unique actor. `issueStaffSession` retries 1062/1213 (`retryable`, platform.go:409). PASS (code review).

### C5. Data lifecycle

- **Default retention runs at first boot.** I started the head server on the upgraded database with no archive environment variables. In the first round, 1.4 s after boot, it **deleted 101 conversations** closed more than 24 months ago (`retention_runs` id 49753027439034368, conversations=101) and cleared every visitor IP older than 90 days.
- With `IM_ARCHIVE_RETENTION_MONTHS=0` on a restart there was no new `retention_runs` row and the conversation count stayed at 89,899. The opt-out works.
- Unresolved tickets are protected. Expired conversations held by open/pending tickets numbered 1,417 before and 1,417 after. There were 0 orphan `conversation_reads`, and FK order deletes cleanly.
- Archives: conversation_contexts are not part of archive objects, so clearing the IP in the database is enough. The object outbox queued attachment keys, which stay queued (attempts++) when no store is configured.
- **Audit-column convention** (every `xx_at` has `xx_by BIGINT NOT NULL DEFAULT 0`): all columns added in 00047–00049 comply. The deviations come from v0.2.6 or earlier: `conversations.closed_by` is nullable, and calls/messages/conversations `created_at`, `chat_sessions.expires_at`, `staff_invitations.accepted_at/expires_at`, `conversation_transfers.created_at`, `dlocks/worker_ids.expires_at` have no `_by`.
- Charset: every table is utf8mb4 (0900_ai_ci). The only non-utf8mb4 columns are deliberate `ascii_bin` keys. JSON columns are `messages.bot`, `messages.card` (new), `requester_identities.attributes`, `runtime_settings.value`, `runtime_setting_changes.old/new_value`, `support_tickets.sla_business_hours` and `ticket_sla_policies.business_hours`. The card JSON key order is normalized by MySQL, and `sameCard` compares decoded structs, so replay works (verified).

## Denominator

- **Migrations:** 3 migration files. 15 DDL statements classified by algorithm, 1 backfill, and 3 Down sections executed.
- **Schema comparisons:** 2 full schema diffs (upgrade vs fresh, and down vs v0.2.6), both with 0 differences.
- **Query plans:** 30 EXPLAINs and 6 handler-count measurements.
- **Concurrency and locking:** 5 concurrency/uniqueness checks, 1 MDL demonstration and 1 lock census.
- **HTTP smoke:** 9 calls after the upgrade.
- **Lifecycle:** 2 retention runs (default and opt-out).

## Confirmed findings

### SQL-1 (S2, decision): Upgrading turns on irreversible retention deletion at first boot

- Where: `internal/support/archive.go:52` (`DefaultArchivePolicy{HotDays: 90, RetentionMonths: 24, ClientIPDays: 90}`) and `internal/settings/catalog.go:100-103`. In v0.2.6 the default was `RetentionMonths: 0`.
- Evidence: see C5. 101 conversations and their rows were hard-deleted, and all IPs older than 90 days were cleared, within 1.4 s of the first boot of the head binary on a v0.2.6 database with no configuration change. The job deletes 200 conversations every 10 minutes from then on.
- Why only S2: this is intentional (PDPA) and documented in docs/deployment.md "Upgrades" ("set `IM_ARCHIVE_RETENTION_MONTHS=0` ... before upgrading"). The opt-out was verified. However, the effect is irreversible and needs only one missed release-note line. If operators cannot be relied on to read the notes, treat it as S0.
- Suggested fix or gate: require an explicit acknowledgement, or delay the first purge (for example, log the would-be count for N days). Alternatively, release-gate on the operator confirming the setting.
- Regression check: an integration test that boots against a v0.2.6-seeded database with default env and asserts the intended behaviour (no purge until acknowledged, or a logged dry run).

### SQL-2 (S2, performance): `clearClientIPs` re-reads and row-locks the whole cleared history on every batch

- Where: `internal/support/retention.go:92-104`, using the index `conversation_context_created (created_at)` from 00048.
- Why: the predicate `client_ip IS NOT NULL` is not in the index. Cleared rows stay at the head of the `ORDER BY created_at` range, so every batch walks all older rows and does a PK lookup for each. Because this is an UPDATE under REPEATABLE READ, it also X-locks every row it scans.
- Evidence from a steady-state batch that updated 0 rows: Handler_read_next=**82,503**, Handler_update=0, 186 ms. Inside a transaction, `performance_schema.data_locks` held **82,504 PRIMARY X,REC_NOT_GAP + 82,648 secondary X** locks (trx_rows_locked=165,152).
- Scale: cost is about 2.3 µs per row with a warm cache. Steady state is O(contexts older than 90 days) every 10 minutes, about 20 s per round at 10M rows.
- Upgrade backlog: up to 20 batches per round each rescan the growing cleared prefix. That cost is roughly quadratic, and it eats into the 5-minute `retentionRoundBudget` that `purgeExpired` shares.
- Suggested fix: index `(client_ip IS NULL)`-style data, or keep a created_at watermark (as archive does). For example, add a functional or generated `ip_present` column and index `(ip_present, created_at)`, or remember the last cleared `created_at`.
- Regression check: an EXPLAIN/handler test showing that a no-op round reads at most one batch of index entries.

### SQL-3 (S3): Migrations can stall the hot table behind a metadata lock, and 00049 does not pin INSTANT

- Where: `internal/storage/00049_cards.sql:2-4` (no `ALGORITHM=INSTANT`) and `internal/storage/migrate.go` (no `lock_wait_timeout`; the server default is 31,536,000 s). Auto-migrate runs at the start of a new pod while old pods serve traffic.
- Evidence: the same 00049 ALTER on a scratch table, run while one open transaction had read the table. The ALTER waited, and a **plain SELECT from a third session was blocked for the full 3 s client timeout**. Two sessions were "Waiting for table metadata lock". On `messages` this would stall all chat traffic for as long as any transaction touching messages stays open.
- The INSTANT path itself is verified on 8.4. Without the clause, though, MySQL would silently fall back to a COPY rebuild of `messages` if INSTANT is unavailable (for example after 64 row versions). This contradicts the "no maintenance window" intent stated in 00046 and used in 00047/00048.
- Suggested fix: `SET SESSION lock_wait_timeout = 5` (with retry) in Migrate, and add `ALGORITHM=INSTANT` to 00049.
- Regression check: a migration test asserting that each ALTER on a large table declares its algorithm.

### SQL-4 (S3): A non-ASCII console search returns 500 (MySQL error 3988)

- Where: `internal/support/console.go:280` (consoleChildren, new in this candidate). The same issue was already in `platformOverview` at console.go:640 in v0.2.6.
- Evidence: `GET /v1/console/children?q=%E4%B8%AD` as a tenant admin returned **500** `{"detail":"request failed"}`, while `q=a` returned 200 `[]`. In SQL, `EXECUTE ... USING '中%'` against the `ascii_bin` slug gives `Error 3988: Conversion from collation utf8mb4_0900_ai_ci into ascii_bin impossible for parameter`.
- Suggested fix: reject a non-matching `q` (validate it against `slugPattern` characters) with 400, or return an empty list.
- Regression check: a unit test with a CJK `q` expecting 400 or `[]`.

### SQL-5 (S3, performance): The retention candidate query fully scans `support_tickets` every round

- Where: `internal/support/retention.go:117`. The query is unchanged from v0.2.6, but it now runs by default (SQL-1).
- Evidence: EXPLAIN shows `MATERIALIZED t ALL` with no index. Handler_read_rnd_next=8,385 (the whole tickets table) and 5,656 temp-table writes to return 200 candidates. The cost is O(tickets) every 10 minutes.
- Suggested fix: rewrite the check as a correlated `NOT EXISTS` probing `ticket_conversation (tenant_id, conversation_id)` (for example with `/*+ NO_SEMIJOIN() */`) so each candidate does one eq_ref.
- Regression check: an EXPLAIN assertion in the retention test.

## Open leads (not confirmed as defects)

- **L1. The 00048 operator backfill is dead code for v0.2.6 upgrades.** `origin`, `kind` and `parent_id` are added fresh in 00047, so no row matches. Behaviour is unchanged from v0.2.6: an upgraded standalone install has no operator unless `IM_OPERATOR_TENANT` is set, because the setup form is unavailable once an admin exists. Product should confirm this is intended.
- **L2. Retention can stall behind the oldest failures.** When the oldest 200 expired conversations all fail (archive row present but store unavailable, or objects missing), `purgeExpired` reselects the same 200 each round and newer expired conversations are never reached. This was observed with no S3: archived rows failed with "archived messages are unavailable" at the head of the order.
- **L3. The inbox "waiting" branch scans all tenants (pre-existing).** It uses `conversation_waiting`, which has no tenant prefix, so every agent inbox load reads every tenant's waiting or left-message conversations and filesorts them. It is worth an index `(tenant_id, closed_at, agent_id, created_at, id)` for large multi-tenant deployments.
- **L4. The operator "*" live dashboard full-scans `conversations` (pre-existing).** The last-24h `created_at` query does this every 5 s per open console. More deployments now have an operator, because it is marked automatically by setup or the platform.
- **L5. Expired-code cleanup inside the handoff redeem transaction can contend.** `handoff.go:102` deletes expired codes inside the redeem transaction. Under REPEATABLE READ, when no unexpired row exists the range lock reaches the supremum, which briefly blocks concurrent `createHandoff` inserts and can deadlock two concurrent redeems (surfacing as an error). Consider moving the cleanup outside the transaction.
- **L6. The object-deletion drain sorts the whole queue.** `object_deletions` is drained with `ORDER BY attempts, id LIMIT 500` and no index, which is a filesort of the whole queue. The queue grows without bound when a store is missing.
- **L7. Retention does not cover all personal data.** Retention removes conversation rows only. `requester_identities` (display name, shop, attributes JSON), `actors`, and context fields such as user_agent, page_url and referrer persist until the conversation is purged or forever. This should be checked against the PDPA claim in archive.go:50-52.
- **L8. The MySQL TLS default may block startup after upgrade (for the deploy/config auditor).** `requireTLS` (migrate.go) now enforces verified TLS for any non-loopback MySQL host. A v0.2.6 compose deployment using `tcp(mysql:3306)` without TLS will fail to connect after upgrade unless `IM_MYSQL_TLS=off` is set. The default is documented in the deployment config table, but not in the "Upgrades" notes. Not reproduced end to end here.
