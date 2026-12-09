# Message storage: hot and cold tiers, search, and retention

[简体中文](message-storage.zh-CN.md)

The `messages` table grows without limit today. The user asked on 2026-12-09 for the final design in one step rather than in phases. This page defines where messages live over their lifetime, how they are read and searched there, and when they are deleted.

## Evidence

- **Primary key.** `messages` has the primary key `(tenant_id, conversation_id, seq)`.
- **Reading is cheap.** Opening a conversation and paging (`seq > ? ORDER BY seq LIMIT ?`) is a clustered range read, so it does not slow down as the table grows.
- **Secondary indexes on every row:**
  - `message_request (tenant_id, conversation_id, author_id, request_key)` for idempotency;
  - `message_id (id)`;
  - `(tenant_id, author_id)` for the actor foreign key.
- **Search scans text.** Inbox search runs `LOCATE(?, hit.body)` over every message of every conversation the agent can see. This is the part that degrades linearly.
- **Rows that point at a single message** (foreign key on `message_seq`): `conversation_attachments`, `inbound_email_messages`, `outbound_email_messages`, `push_outbox`. Many other tables point at `conversations`.
- **Partitioning is ruled out.** MySQL does not allow foreign keys on partitioned tables, and every unique key would have to include the partition column. Partitioning `messages` would mean dropping the foreign keys and redefining the primary key and both unique keys.
- **No retention.** No job deletes or archives anything today.
- **Size estimate (unmeasured).** A message with a 100–300 byte body plus the three secondary indexes takes roughly 0.6–1 KB in InnoDB. At 1 million messages a day that is about 0.6–1 GB a day, or 220–365 GB a year. A seeded load test replaces these figures before rollout; see Testability.

## Decision: where messages live

```mermaid
flowchart LR
  subgraph Hot["Hot tier: MySQL (RDS)"]
    O["Open conversations"] --- C1["Closed within hot window<br/>(default 90 days)"]
    FT["FULLTEXT ngram index<br/>on hot message bodies"]
  end
  subgraph Cold["Cold tier: object storage (OSS, private)"]
    A["One gzip JSON object per conversation<br/>archive/{tenant}/{yyyy}/{mm}/{conversation}.json.gz"]
  end
  subgraph Meta["Always in MySQL"]
    CV["conversations row, tickets, contexts,<br/>contacts, transfers, reports"]
    IX["conversation_archives index row"]
  end
  C1 -- "archive job after hot window" --> A
  A -. "read on demand, cached" .-> R["Same API response"]
  CV --- IX
  A -- "retention period ends" --> D["Deleted with the conversation"]
```

| Data | Where | For how long |
|---|---|---|
| Messages of open conversations | MySQL `messages` | While open |
| Messages of conversations closed less than `hot_days` ago | MySQL `messages` | `hot_days` (default 90, platform setting) |
| Messages of older closed conversations | One compressed object per conversation in the private bucket, plus an index row in MySQL | Until the tenant's retention ends |
| Conversation metadata (subject, requester, queue, agent, times, close reason, tickets, contexts, contacts) | MySQL, always | Until the tenant's retention ends |
| Attachments | Bucket (as today). Their metadata moves into the archive object | Until the tenant's retention ends |
| Everything of a conversation older than the tenant's `retention_months` | Physically deleted | — (0 = keep forever, the default) |

Why this design:

- **MySQL keeps only working data.** Its size is bounded by traffic times the hot window, not by the age of the business. Backups, failovers, DDL and the buffer pool stay small.
- **Cold reads stay cheap.** One conversation is one object, so reading an old conversation is one GET, plus a cache.
- **No new infrastructure.** The bucket already exists for attachments, and OSS has lifecycle rules for storage classes.
- **The API does not change.** Clients and agents read archived conversations through the same endpoints.

## Scope

Included:

1. **Search.** A migration adds `FULLTEXT INDEX message_search (body) WITH PARSER ngram` on `messages`, and `FULLTEXT INDEX conversation_subject_search (subject) WITH PARSER ngram` on `conversations`.
   - Inbox search becomes `MATCH … AGAINST (? IN BOOLEAN MODE)` on both.
   - Queries shorter than 2 characters match the subject only.
   - Archived conversations are found by subject, requester, ID and filters, but not by message text. The UI says "Older conversations are searched by subject".
2. **Archive job.** It runs every 5 minutes on one replica, using a MySQL named lock (`GET_LOCK('im_archive', 0)`). For each chat or email conversation closed more than `hot_days` ago, with no pending push and no open call, it:
   1. reads its messages, attachment metadata and email Message-ID rows;
   2. writes the object with the server-side checksum, then checks the object size;
   3. in one transaction: inserts `conversation_archives`, deletes the `push_outbox`, `conversation_attachments`, `outbound_email_messages` and `messages` rows, and repoints `inbound_email_messages` to the conversation level (see the data model).

   It handles at most 200 conversations per run, oldest first. It is resumable: an object without an index row is overwritten on retry.
3. **Reading archived conversations.**
   - `GET /v1/conversations/{id}/messages` and the attachment download check `conversation_archives` when the conversation is closed and has no hot rows.
   - The object is fetched, verified against the stored SHA-256 and cached per replica (LRU, 64 MB, 10 minutes). Pages are served from it with the same `after` and `limit` semantics.
   - Archived conversations are read-only. They are already closed, and sending to a closed conversation is already rejected.
   - Unread counts for archived conversations are 0.
4. **Retention.** `tenant_retention(tenant_id, retention_months, updated_at, updated_by)` holds each tenant's period; 0 means forever, and the platform operator manages it in the console.
   - The purge job runs daily under a named lock and deletes conversations closed before `now − retention_months`. That covers all child rows, the archive object and the attachment objects.
   - Batches are at most 500 conversations, and each run is limited to 15 minutes.
   - Each run records a row in `retention_runs` with the counts.
5. **Smaller rows.** `request_key` changes from `CHAR(36)` to `BINARY(16)` (UUID bytes). This shrinks the row and the `message_request` index.
6. **Observability.** Metrics `im_archive_conversations_total{result}`, `im_archive_lag_seconds` (oldest closed conversation past the hot window that is not yet archived), `im_archive_read_seconds` and `im_retention_deleted_total{kind}`. Alerts fire when the archive lag exceeds 1 day or the archive job fails 3 times in a row.
7. **Console.** A "Data retention" section in runtime settings for `archive.hot_days` (7–3650, default 90). Retention per tenant is on the platform overview tenant row (operators).

Excluded:

- An external search engine (OpenSearch or Elasticsearch). This can be added later if full-text search over archives becomes a requirement.
- Sharding MySQL, and changing the database engine.
- Archiving open conversations, however old.
- Exporting archives to the tenant (a later feature).

## Workflow

| State | Condition | Transitions |
|---|---|---|
| hot | messages rows exist | → archiving: closed for more than `hot_days`, no pending push or call |
| archiving | object written, no index row yet | → archived: the transaction commits. → hot: a failure; the object is overwritten on retry |
| archived | `conversation_archives` row exists, no messages rows | → purged: the retention period ends |
| purged | conversation and all objects deleted | final |

Invalid transitions:

- **Archiving an open conversation:** skipped.
- **Writing to an archived conversation:** 409 "The conversation is closed", as today for closed conversations.
- **Archived object missing or with a wrong checksum on read:** 503 with the error "Archived messages are unavailable", an error log and the metric `im_archive_read_errors_total`. The data is never silently dropped.

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | See Evidence. |
| Scope | See Scope. |
| Rollout | Migration A: FULLTEXT indexes, `conversation_archives`, `tenant_retention`, `retention_runs`, the inbound email FK change, and `request_key` to `BINARY(16)`. The index builds online with `ALGORITHM=INPLACE`; the column change copies the table. On large tables, run it in a maintenance window or with gh-ost/pt-online-schema-change. The archive job starts with `archive.hot_days` = 90 and works through the backlog at 200 conversations per 5 minutes (57,600 a day). Retention starts at 0 (forever) for every tenant. |
| Workflow | See Workflow. |
| Exceptions | Bucket unavailable: archiving pauses (metric), hot reads unaffected, archived reads 503. Very large conversations (over 50,000 messages): the object is streamed and compressed; the reader pages from the decompressed stream without caching objects over 16 MB. Clock skew between replicas: the cut-off uses MySQL `UTC_TIMESTAMP()`. |
| Audit | Archiving records `archived_at`/`archived_by` (0 = system) per conversation. Purges record `retention_runs` (started, finished, counts per table, error). Retention changes record `updated_at`/`updated_by` and appear in the change history. |
| Deletion and retention | Physical deletion after `retention_months` per tenant, default forever. The hot window moves data and deletes nothing. |
| Access control | Archived reads use the same checks as hot reads (requester or authorized agent). Retention is set by operators only; tenant admins see their period. Objects are in the private bucket, never presigned to clients. |
| Calculations | Archive due: `closed_at < UTC_TIMESTAMP() − INTERVAL hot_days DAY`. Purge due: `closed_at < UTC_TIMESTAMP() − INTERVAL retention_months MONTH`. Archive lag: `now − min(closed_at)` of due but unarchived conversations, or 0. |
| Modes | Console: edit `archive.hot_days` (runtime setting with reason); edit a tenant's retention (operator, with reason and confirmation showing the number of conversations that will be deleted at the next run). |
| Field dependencies | `retention_months` must be 0, or at least `ceil(hot_days / 30)`. A shorter retention would delete hot data before it is archived, which is allowed: purge deletes from both tiers. |
| State actions | Retention change: confirmation dialog with the count of affected conversations. It is not reversible once purged. |
| Validation | `hot_days` 7–3650. `retention_months` 0–600. |
| Data model | `conversation_archives(tenant_id BIGINT, conversation_id BIGINT, object_key VARCHAR(255) NOT NULL, message_count INT NOT NULL, last_seq BIGINT NOT NULL, bytes BIGINT NOT NULL, sha256 BINARY(32) NOT NULL, archived_at DATETIME(6) NOT NULL, archived_by BIGINT NOT NULL DEFAULT 0, PK (tenant_id, conversation_id), FK → conversations)`. `tenant_retention(tenant_id BIGINT PK, retention_months SMALLINT UNSIGNED NOT NULL DEFAULT 0, updated_at DATETIME(6) NOT NULL, updated_by BIGINT NOT NULL DEFAULT 0)`. `retention_runs(id BIGINT PK, started_at DATETIME(6) NOT NULL, started_by BIGINT NOT NULL DEFAULT 0, finished_at DATETIME(6) NULL, finished_by BIGINT NOT NULL DEFAULT 0, conversations INT NOT NULL DEFAULT 0, messages BIGINT NOT NULL DEFAULT 0, objects INT NOT NULL DEFAULT 0, error VARCHAR(500) NULL)`. `inbound_email_messages`: the FK on `(tenant_id, conversation_id, message_seq)` → messages becomes an FK → conversations, keeping `message_seq` as a plain column, so email threading works after archiving. Archive object JSON: `{version:1, tenant_id, conversation_id, messages:[{seq,id,author_id,kind,body,bot,created_at,attachment?:{…}}], email:{inbound:[…], outbound:[…]}}`. |
| Time audit | `archived_at`/`archived_by`, `updated_at`/`updated_by`, `started_at`/`started_by`, `finished_at`/`finished_by`. |
| Indexes | `conversations (closed_at)`: already covered by `conversation_waiting (closed_at, …)` for the due scan. FULLTEXT ngram on `messages(body)` and `conversations(subject)`. `conversation_archives` PK. |
| DDL | One migration with the statements above. The down migration refuses to run while `conversation_archives` has rows, because the messages are no longer in MySQL. |
| Localization | Console labels, the "older conversations are searched by subject" hint, and error texts in zh-CN, en-US and ms-MY. |
| Configuration | `archive.hot_days` (runtime setting, operators), `tenant_retention` (operators per tenant). The bucket and prefix reuse `IM_S3_*`. Archiving requires the bucket; without it the job stays off and the console says so. |
| States | Per conversation as in Workflow. Console: retention "Forever" or "N months". |
| Core workflow impact | Message listing and attachment download gain the archived branch. Inbox search changes to FULLTEXT. Inbound email threading uses the conversation-level reference. |
| Existing data impact | The backlog of closed conversations older than 90 days is archived gradually after rollout. The `request_key` conversion is lossless (UUID text to bytes). |
| Provider dependencies | MySQL 8 FULLTEXT ngram (already used for knowledge), and the S3-compatible bucket. |
| Compatibility | Compatible. The API is unchanged; archived reads are slower (one object GET on a cache miss). |
| Conflicts | Archive versus late events on a closed conversation (push retry, email reply): pending push blocks archiving, and an email reply to a closed conversation opens a new one, as today. Archive versus purge: both take their own named lock, and purge skips conversations being archived (row lock with `SKIP LOCKED`). |
| Testability | Go with MySQL and a bucket fake: archive round trip (byte-identical API output before and after), checksum mismatch → 503, attachment download from an archived conversation, inbound email reply after archiving, retention purge counts, FULLTEXT search in Chinese, English and Malay, and the archive-lag metric. Load: seed 50 million messages across 1 million conversations in a staging RDS, and measure insert p99, page read p99, search p99 and table size before and after archiving. These numbers replace the estimate above. |
| Acceptance traceability | Each Scope item maps to a test above. Console screens follow the existing settings and overview layouts. |
| Responsive delivery | Only console fields change; they reuse the existing responsive settings layout. |
| Precision | Thresholds and sizes as listed. The size estimate is marked unmeasured until the load test. |
