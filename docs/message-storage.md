# Message storage: hot and cold tiers, SQL optimization, retention, and wire format

[简体中文](message-storage.zh-CN.md)

The `messages` table grows without limit today. On 2026-12-09 the user asked for:

- the final design in one step, not in phases;
- full automation with no human intervention, done safely, cleanly and reliably;
- the strongest possible SQL optimization;
- the best-performing wire protocol.

This page defines:

- where messages live and how they move between tiers on their own;
- which SQL changes were made and the measurements behind each;
- when data is deleted;
- which wire formats the API and realtime channel use, and why.

## Evidence

The measurements were taken on a local MySQL 8.4 with a 2 GB buffer pool. The seeded data was:

- one tenant with 40 agents and 300,000 requesters;
- 400,000 conversations spread over 365 days, about 10,000 per agent;
- 6,000,000 messages, 15 per conversation;
- 20% of the closed conversations left unassigned (abandoned).

The scripts are in `deploy/perf/`.

| Query | Before | After | Change |
|---|---|---|---|
| Agent inbox, first page | 24 ms: the `OR` access check read and sorted all 10,098 of the agent's conversations | 0.9 ms | Two index-ordered branches (`UNION ALL`), each limited to one page. The joins and unread counts run only for the page. |
| Agent search, matches found | 84 ms | 1.5 ms | Same rewrite: scanning stops once a page is full. |
| Agent search, no match | 145 ms: scans 150,000 messages | about 35 ms after the 90-day hot window (estimated: the cost scales with messages scanned) | The hot tier bounds the scan. `LIKE` with escaping instead of `LOCATE` (−22%, same case- and accent-insensitive matching). A 3-second statement budget falls back to subject search. |
| Requester inbox, history page, archive due scan | 0.1–0.6 ms | unchanged | Already index range reads. |
| `messages` indexes | 1,585 MB beside 1,194 MB of data | 865 MB (−45%); table footprint −26% | Dropped `message_id` (unique index on `id`, used by no query) and the `author_id` foreign key with its index (only the key used it). With everything in the buffer pool, insert latency did not change measurably; the gain is memory and I/O once data exceeds RAM. |
| Sending a message | 9 statements | 7 statements | `created_at` is set by the application instead of re-read. The idempotency check runs only when the insert reports a duplicate key, or for a closed conversation. |

Other facts:

- **Readers are already bounded.** The `messages` primary key `(tenant_id, conversation_id, seq)` makes reading and paging a conversation a clustered range read.
- **Rows that point at a single message:** `conversation_attachments`, `inbound_email_messages`, `outbound_email_messages` and `push_outbox`. Email threading only matches open conversations (`inbound_email.go`), so the email Message-ID rows of closed conversations can move to the archive with them.
- **Partitioning is ruled out.** MySQL partitioned tables cannot have foreign keys, and every unique key would have to include the partition column.
- **Message FULLTEXT is ruled out.** Adding the first FULLTEXT index rebuilds `messages` and blocks writes for the whole build. Deletes, including archiving, also leave entries that only `OPTIMIZE TABLE` removes. Both need a person, which breaks the full-automation requirement.
- **Changing `request_key` to `BINARY(16)` is dropped.** It would copy the whole table and block writes.

## Decision

```mermaid
flowchart LR
  subgraph Hot["Hot tier: MySQL"]
    O["Open conversations"] --- C1["Closed within hot_days<br/>(default 90)"]
  end
  subgraph Cold["Cold tier: private bucket"]
    A["archive/{tenant}/{conversation}.json.gz<br/>one object per conversation"]
  end
  subgraph Meta["Always in MySQL"]
    CV["conversations, tickets, contexts,<br/>contacts, transfers, reads"]
    IX["conversation_archives row<br/>(key, size, SHA-256)"]
  end
  C1 -- "archive job, every minute" --> A
  A -. "read on demand, verified, cached" .-> R["Same API response"]
  CV --- IX
  A -- "retention_months reached (default 24)" --> D["Purge job deletes everything"]
```

| Data | Where | How long |
|---|---|---|
| Messages of open conversations | MySQL `messages` | While open |
| Messages of conversations closed less than `hot_days` ago | MySQL `messages` | `hot_days`, default 90 (runtime setting `archive.hot_days`) |
| Older messages, attachment metadata and email Message-IDs | One gzip JSON object per conversation in the existing private bucket, plus a `conversation_archives` row | Until retention ends |
| Conversation metadata, tickets, contexts, contacts, transfers, reads | MySQL | Until retention ends |
| Attachment files | Bucket, unchanged | Until retention ends |
| Everything of conversations closed more than `retention_months` ago | Deleted | `archive.retention_months`, default 24 (0 keeps forever) |
| Visitor IP addresses of conversations started more than `client_ip_days` ago | Cleared | `archive.client_ip_days`, default 90 (0 keeps them) |

Nothing needs an operator:

- The jobs start with the service.
- Defaults: archive after 90 days, delete closed conversations after 24 months, clear visitor IP addresses after 90 days. Personal data is not kept longer than support needs it. Set a value to 0 to keep that data.
- Every replica may run the jobs; a MySQL named lock lets one work at a time.
- Without a bucket the archive job stays off and every message stays in MySQL.

## Scope

Included:

1. **Migration 46, online only.**
   - Every statement either creates a new table or uses `ALGORITHM=INPLACE, LOCK=NONE`, so MySQL refuses the statement rather than blocking writes. No table copy.
   - On `messages`: drop `message_id`, and drop the `author_id` foreign key and its index.
   - New tables: `conversation_archives`, `retention_runs` and `object_deletions`.
2. **Inbox and search SQL.**
   - The agent inbox is the deferred `UNION ALL` described in Evidence: the agent's own conversations, plus waiting conversations in the agent's queues. The second branch reads the `conversation_waiting` index through an optimizer hint.
   - The requester inbox gets the same deferred join.
   - Search uses `LIKE … ESCAPE '!'` with `!`, `%` and `_` escaped (independent of the SQL mode), and runs under `MAX_EXECUTION_TIME(3000)`.
   - When the budget runs out, the same page runs again matching subjects only, and the response carries `"partial": true`. The inbox then says "The search took too long, so only subjects were matched. Try a more specific word."
3. **Send path.**
   - The application supplies `created_at`; replicas use UTC with microseconds.
   - The insert runs first. A duplicate-key error on `message_request` (MySQL 1062) triggers the existing idempotency lookup and comparison.
   - A closed conversation is checked first: a retry of a stored message still returns it, and a new message is still rejected. Once the conversation is archived its message rows are gone, so a retry is refused with 409 like any other write.
   - The bot path gets the same `created_at` change.
4. **Archive job** (`RunArchive`). It starts every minute while a bucket is configured.
   1. Take `GET_LOCK('im_archive', 0)` on one connection; if another replica holds it, skip this round.
   2. Pick up to 100 due conversations, oldest first. Due means closed more than `hot_days` ago, with no unexpired `push_outbox` row for a message and no ringing or active call. A watermark on `closed_at` moves past a conversation only once it is archived, and a daily sweep starts again from the beginning, so a conversation that had to wait is picked up later.
   3. For each conversation, read the messages, attachment metadata and email rows, and build the object.
   4. Write the object, read it back, and compare its SHA-256 with the computed one.
   5. In one transaction: lock the conversation row, check that `last_seq` is unchanged, insert `conversation_archives`, and delete the child rows and `messages`. The deletes are bounded by the primary key.
   6. A failure leaves MySQL untouched. The object is overwritten on the next try.

   A round stops after 50 seconds. At 100 conversations a minute, a backlog of 144,000 conversations a day clears without a burst.
5. **Reading archived conversations.**
   - `history` and the attachment download fall back to `conversation_archives` when the conversation has an archive row.
   - The object is fetched with its expected size and verified against the stored SHA-256.
   - Each replica caches decoded objects up to 64 MB in total for 10 minutes; objects larger than 8 MB are not cached.
   - Paging keeps the `after` and `limit` semantics.
   - A missing object or a mismatched checksum returns 503 and logs an error, and counts `im_archive_reads_total{result="error"}`; nothing is dropped silently.
   - Archived conversations are already closed, so writes are rejected as today.
6. **Retention purge** (`RunRetention`). It starts every 10 minutes under `GET_LOCK('im_retention', 0)`, and only when `archive.retention_months` > 0. It runs with or without object storage. In the same round, while `archive.client_ip_days` > 0, it clears `client_ip` in `conversation_contexts` older than that many days.
   - It deletes conversations closed before `now − retention_months`, oldest first: at most 200 per round, and at most 5 minutes per round.
   - Conversations with a ticket that is not resolved, or a live call, are left out of the scan and never deleted.
   - For each conversation, one transaction locks the conversation row (`FOR UPDATE SKIP LOCKED`), checks again that it is expired and has no open ticket, queues its archive object and every attachment object (from the rows and from the archive) in `object_deletions`, and deletes every child row and the conversation row, children first.
   - After the commit, the queued objects are deleted from the bucket and their queue rows removed. A failed delete stays queued and is retried next round; deleting a missing object counts as done. No row ever points at a deleted object, and no object is left behind.
   - Requester actors are kept: other conversations and tickets may reference them.
   - Each round with work writes a `retention_runs` row with its counts.
7. **Observability.**
   - New metrics:
     - `im_archive_conversations_total{result="archived|failed"}`;
     - `im_archive_backlog` (due but not yet archived, sampled each round by the replica holding the lock; absent until sampled);
     - `im_archive_reads_total{result="hit|miss|error"}`;
     - `im_retention_deleted_total{kind="conversation|object"}`.
   - The `IMArchiveBacklog` alert fires when the backlog is above 10,000 for 6 hours, with a promtool test.
8. **Runtime settings.**
   - `archive.hot_days`: integer, 7–3650, default 90.
   - `archive.retention_months`: integer, 0–600, default 24.
   - `archive.client_ip_days`: integer, 0–3650, default 90.
   - All are in the existing settings page under a new "Message storage" group. The help center chapter "Message storage and retention" explains them, in three languages.

Excluded:

- Per-tenant retention. One platform-wide period keeps the job automatic; a per-tenant override can be added later.
- Full-text search on message text in archived conversations. Archived conversations are found by subject, requester and filters.
- External search engines, sharding, and partitioning.

## Workflow

| State | Condition | Transitions |
|---|---|---|
| hot | `messages` rows exist | → archived: closed more than `hot_days` ago, no pending push or call, and the object is verified |
| archived | `conversation_archives` row exists and there are no `messages` rows | → purged: closed more than `retention_months` ago |
| purged | Conversation, rows and objects are deleted | Final |

Invalid transitions:

- **An open conversation** is never selected.
- **A conversation that changes during archiving** (its `last_seq` moved): the transaction rolls back, the object is overwritten on the next round, and nothing is lost.
- **Writing to an archived conversation:** 409, as for any closed conversation.

## Wire format

| Channel | Format today | Decision |
|---|---|---|
| REST API (`/v1/…`) | JSON, described by OpenAPI 3.1 | Keep JSON, add gzip at the gateway |
| Realtime, Android (centrifuge-java) and iOS (centrifuge-swift) | Protobuf | Keep |
| Realtime, Web (centrifuge-js) | JSON | Keep |

Reasons:

- **The database, not encoding, sets latency.** Inbox and history queries take 0.2–1.5 ms; encoding a 30-item page with `encoding/json` measured about 20 µs. Moving REST to Protobuf would save little and break the OpenAPI document, the generated Spring Boot client, browser debugging and every existing integration.
- **Size is the part worth winning, and gzip wins it.** `deploy/nginx.conf` compresses JSON, JavaScript, CSS, SVG and YAML responses over 1 KB at level 5. Measured at level 5: a synthetic 30-item inbox page went from 17,136 to 1,275 bytes, and `/openapi.json` from 301,568 to 16,147 bytes. Real pages with more varied text compress less, but the repeated keys alone make up most of a page. Responses carry no secret that repeats across responses, so compression does not expose one (BREACH).
- **Realtime frames are tiny.** The server publishes only `{"type":"sync"}` signals and clients fetch content over REST. Mobile already uses Protobuf, the more compact format. On the Web the Protobuf client would add bundle size to save a few bytes per signal, so JSON stays.
- **No WebSocket compression.** permessage-deflate keeps a compression window per connection, tens of kilobytes each, for frames that are already a few bytes.
- **No upstream keepalive at the gateway.** Pooled connections would save a TCP handshake on the private network, but a pooled connection to a replica that just stopped fails after a POST is sent, and nginx does not retry it; replica failover matters more.

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | See Evidence. |
| Scope | See Scope. |
| Rollout | Migration 46 is online and needs no window. The archive job starts in the first minute after deployment and clears the backlog at 100 conversations a minute. Purging uses the 24-month default unless an operator changes it; set `IM_ARCHIVE_RETENTION_MONTHS=0` before upgrading to keep everything, because deletion cannot be undone. |
| Workflow | See Workflow. |
| Exceptions | Bucket down: archiving pauses and is counted as failed; hot reads work; archived reads return 503; it resumes on its own. MySQL lock lost (connection drop): the round ends, and another replica takes over the next minute. Search budget exceeded: subject-only results with `partial`. Very large conversations: one object; objects over 8 MB are not cached. |
| Audit | `archived_at`/`archived_by` (0 = system) per conversation. `retention_runs` with `started_at`/`started_by`, `finished_at`/`finished_by` and counts. Setting changes are audited with reasons, as today. |
| Deletion and retention | Physical deletion only by the purge, after `retention_months`; default 24 months. The hot window moves data and deletes nothing that is not stored and verified first. |
| Access control | Archived reads use the same checks as hot reads. Settings are for operators only. Objects are private and never presigned. |
| Calculations | Due for archiving: `closed_at < UTC_TIMESTAMP(6) − INTERVAL hot_days DAY`. Due for purging: `closed_at < UTC_TIMESTAMP(6) − INTERVAL retention_months MONTH`. |
| Modes | The settings page edits both values with a reason. A change applies on the next round. |
| Field dependencies | None. A retention period shorter than `hot_days` is allowed: the purge deletes from both tiers. |
| State actions | The retention setting's label and the help center warn that deletion after the period is permanent. |
| Validation | `hot_days` 7–3650; `retention_months` 0–600; `client_ip_days` 0–3650. |
| Data model | `object_deletions(id BIGINT PK, kind VARCHAR(16), object_key VARCHAR(255), attempts INT, created_at, created_by)`: the outbox of objects to remove after a purge commits. `conversation_archives(tenant_id, conversation_id, object_key VARCHAR(255), message_count INT, last_seq BIGINT, bytes BIGINT, sha256 BINARY(32), archived_at DATETIME(6), archived_by BIGINT NOT NULL DEFAULT 0, PK (tenant_id, conversation_id), FK → conversations)`. `retention_runs(id BIGINT PK, started_at, started_by, finished_at NULL, finished_by, conversations INT, objects INT, error VARCHAR(500) NULL)`. Object: gzip JSON `{"version":1,"tenant_id","conversation_id","last_seq","messages":[…],"attachments":[…],"inbound_email":[…],"outbound_email":[…]}`. |
| Time audit | `archived_at`/`archived_by`, `started_at`/`started_by`, `finished_at`/`finished_by`. |
| Indexes | Dropped on `messages`: `message_id`, and `messages_ibfk_2` with its foreign key. Used: `conversation_queue` (agent branch) and `conversation_waiting` (waiting branch and due scan). New: the `conversation_archives` PK and `retention_runs` PK. |
| DDL | Online statements only (see Scope 1). Down migration: re-adds the indexes and the foreign key, and refuses while `conversation_archives` has rows. |
| Localization | The partial-search hint, the settings group, labels and explanations, in zh-CN, en-US and ms-MY. |
| Configuration | `archive.hot_days`, `archive.retention_months` and `archive.client_ip_days` as runtime settings with the `IM_ARCHIVE_HOT_DAYS`, `IM_ARCHIVE_RETENTION_MONTHS` and `IM_ARCHIVE_CLIENT_IP_DAYS` environment defaults. The bucket reuses `IM_S3_*`. |
| States | See Workflow. |
| Core workflow impact | Message history and attachment downloads gain the archive branch. The inbox SQL is rewritten with identical results. The send path drops two statements. |
| Existing data impact | Conversations closed more than 90 days ago are archived gradually after deployment. Messages do not change in content. |
| Provider dependencies | The S3-compatible bucket already used for attachments. |
| Compatibility | API unchanged except the optional `partial` field on inbox pages. Clients that ignore it keep working. |
| Conflicts | Archive versus late writes: lock plus `last_seq` check. Archive versus purge: separate named locks, the purge locks each conversation row with `SKIP LOCKED`, and it rechecks the archive checksum it read inside its transaction. Purge versus a failed object delete: the `object_deletions` outbox. Archive versus push retry: conversations with push rows wait. |
| Testability | `TestArchiveMySQL` (Go, MySQL, in-memory bucket): history pages for the requester and the agent are byte-identical before and after archiving; the attachment downloads from the archive; writes are refused; a damaged copy returns 503; retention 0 keeps everything; retention 1 month deletes the conversation, its archive and its attachment objects, empties the outbox and records a run. The existing inbox, search, cursor, queue and idempotency tests pass unchanged against the rewritten SQL. The `IMArchiveBacklog` rule has a promtool case in `alerts.test.yml`. The load measurements above are repeatable with the seed and benchmark scripts in `deploy/perf/`. |
| Acceptance traceability | Each Scope item maps to a test. |
| Responsive delivery | The settings group and inbox hint reuse existing responsive components. |
| Precision | Thresholds as listed. The search-miss figure after archiving is an estimate from linear scaling and is marked as such. |
