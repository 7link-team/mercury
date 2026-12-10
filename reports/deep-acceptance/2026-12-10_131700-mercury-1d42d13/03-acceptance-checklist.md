# Acceptance checklist

Candidate: `1d42d13` (main), baseline `v0.2.6`. Mode: **full** (authentication, migrations, global settings and every client changed: 126 files, +11.8k lines since v0.2.6).
Sources: MEMORY.md items 11–30 (user requirements and decisions 2026-12-09/10), README, docs/*.md, docs/openapi.json, CI workflow `.github/workflows/ci.yml`.

| AC | Criterion | Roles / surface | End state and side effects | Mandatory | Cases |
|---|---|---|---|---|---|
| AC-01 | The service starts, reports liveness and readiness, and stops cleanly | Operator | `/livez` 200, `/readyz` 200 with MySQL, 503 without | Yes | TC-01 |
| AC-02 | A v0.2.6 database with data upgrades to head; replicas migrate under a lock; a separate migration account works | Operator | All rows readable and writable after migration 47–49 | Yes | TC-02, SQL audit |
| AC-03 | Conversation lifecycle: guest or signed-in requester opens, waits in queue, agent claims, both exchange messages and attachments, close | Requester, agent | Messages ordered by sequence, read cursors, attachments downloadable, statistics counted | Yes | TC-03, TC-04 |
| AC-04 | Platform assertions open requester and staff sessions, revoke them and disable organizations; replays and bad signatures refused | Integrator backend | Organizations, queues and people created on first use; jti used once | Yes | TC-05 |
| AC-05 | Pages open with one-time hand-off codes (1 minute, single use); token links refused | Requester, staff | Code consumed once; new session with same expiry | Yes | TC-06 |
| AC-06 | Tenant isolation and role authorization on every read and write path | All | Denied requests change no data | Yes | Security audit |
| AC-07 | Abuse limits: guest quotas per session and address (/64), sign-in per account and address, HTTP 429 | Anonymous | Counters expire; reruns unaffected | Yes | TC-07 |
| AC-08 | With a platform, anonymous visitors are closed per organization until an admin opens them | Admin, anonymous | Closed answers 404 like unknown | Yes | TC-08 |
| AC-09 | Product card: offered once, sent only on consent, idempotent, validated, kept in the archive, unverified for agents | Requester, agent | One card message; body has a plain-text form | Yes | TC-09 |
| AC-10 | Realtime sync across replicas, replica replacement, Redis failover | All clients | No lost or duplicated messages after reconnect | Yes | TC-10 |
| AC-11 | Retention: conversations 24 months, visitor IP 90 days; unresolved tickets kept; archive read-back identical | Operator | Rows removed in batches; archive objects deleted | Yes | TC-11 |
| AC-12 | Console: live dashboard, trends (empty data shows zero line), settings with revision and reason, admin vs operator scope | Admin, operator | Audited changes; stale revision refused | Yes | TC-12 |
| AC-13 | Help center and docs: one article per menu entry, 3 locales, general (not marketplace-only) wording, commands match code | All readers | Old anchors resolve | Yes | Design audit |
| AC-14 | Transport and browser security: MySQL TLS for remote hosts, CSP and security headers, sandboxed attachments | Operator | Clear-text remote MySQL refused unless `IM_MYSQL_TLS=off` | Yes | TC-13 |
| AC-15 | SDK contracts for Web, Android and iOS match the API | Client developers | Typed calls succeed; unknown fields tolerated | Yes | TC-14 |
| AC-16 | Published OpenAPI has no drift and follows conventions | Integrators | `docs/openapi.json` equals the served document | Yes | TC-15 |
| AC-17 | Observability: HTTP and realtime metrics, alert rules with tests | Operator | Metrics on the private port only | No | TC-16 |
| AC-18 | Container deployment: two replicas behind the gateway, read-only containers, health-gated start | Operator | `docker compose up --wait` healthy | Yes | TC-17 |
| AC-19 | Responsive, theme, keyboard and screen-reader basics on visitor, workbench, console, help | All | No horizontal scroll at 390/900/1440 px | No | Design audit |
| AC-20 | Licensing: PolyForm Noncommercial with commercial licensing available; dependency licenses compatible | Business | — | Yes | TC-18 |

## High-impact patterns (A1–A8)

| ID | Applies | Reason | Minimum check |
|---|---|---|---|
| A1 Drafts / staged submission | Partly | Composer drafts and create drafts reuse request keys | Retry with the same key returns the stored message (TC-04, TC-09) |
| A2 Uploads and rich content | Yes | Attachments up to 10 MiB, voice notes, product cards | Size limits, interrupted upload, previews (TC-04) |
| A3 Multistep state machine | Yes | Conversation waiting → assigned → closed/abandoned; tickets; calls | Illegal transitions refused (TC-03) |
| A4 Role or data isolation | Yes | Multi-tenant with org tree | Security audit, TC-05, TC-08 |
| A5 Money | No | Prices are display text only; no calculation | N/A |
| A6 Retryable writes | Yes | Request keys, hand-off codes, assertions (jti), outbox delivery | TC-04, TC-06, TC-09 |
| A7 Older records / mixed versions | Yes | Upgrade from v0.2.6, old clients with `#requester=` links, old archives | TC-02, TC-06 |
| A8 Jobs and multiple workers | Yes | Retention, archive, abandonment, sampler, outbox, GeoIP across replicas | Code audit, TC-10, TC-11 |
