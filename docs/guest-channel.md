# Anonymous visitor channel

[简体中文](guest-channel.zh-CN.md)

> **Status: design, not implemented.** What ships today is simpler: with a platform (`IM_PLATFORM_JWKS_URL`), each organization's admin turns **Anonymous visitors** on or off in the console (Queue settings, `GET`/`PUT /v1/console/guest-access`); a closed organization answers 404. Without a platform, anonymous visitors are always allowed. This document describes a later extension with site lists, limits and reception hours.

Anonymous visitors open conversations from a website without signing in (`POST /v1/tenants/{slug}/guest-sessions`). Before this change every tenant accepted them, including merchant tenants. Now the channel is closed unless a platform operator opens it for a tenant, and an open channel has its own limits, website list, queue, reception hours and block list.

The supported paths are:

| Who | To whom | How |
|---|---|---|
| Signed-in customer | Merchant or platform | Signed assertion from the platform's backend (`POST /v1/platform/sessions`) |
| Signed-in merchant | Platform | Signed assertion, or platform contact from the merchant workbench |
| Anonymous website visitor | A tenant whose anonymous channel is open, normally only the platform | `guest-sessions` |

Signed-in paths are unchanged.

## Scope

- **Per-tenant channel**, configured in the operations console by platform operators only:
  - on or off;
  - allowed websites (origins);
  - the queue that receives anonymous conversations;
  - limits: new sessions per address per minute, new sessions per tenant per day, open conversations per visitor, messages per visitor per minute;
  - whether visitors may send attachments;
  - blocked addresses (IPs and CIDR ranges);
  - reception hours (time zone, weekly hours, dated exceptions) and the reply shown outside them.
- **Outside reception hours** the channel takes messages instead of live chat:
  - the visitor sees the offline reply and when reception opens, and may leave a name, email or phone number;
  - the conversation is not routed until reception opens; agents can still claim it.
- **Public channel status** for the website widget: whether the channel is open, whether reception is live, the offline reply and whether attachments are allowed.
- **Audit**: every change records the old and new configuration, the operator and a reason.
- **Excluded**: CAPTCHA or proof-of-work (put a WAF or CDN bot rule in front of `guest-sessions` when needed), verifying the visitor's contact details, and anonymous access from the mobile SDKs.

## Defaults and rollout

- A tenant without a configuration row:
  - the tenant named by `IM_OPERATOR_TENANT` is open with default limits, any website, no reception hours (always live);
  - every other tenant is closed;
  - without `IM_OPERATOR_TENANT`, every tenant stays open as before and the server logs a warning at startup, because there is no operator to manage the channel.
- Default limits: 10 new sessions per address per minute, 2,000 new sessions per tenant per day, 3 open conversations per visitor, 20 messages per visitor per minute, attachments off.
- The global limit of 30 `guest-sessions` requests per address per minute stays as a ceiling for all tenants.

## API

### `GET /v1/tenants/{slug}/guest-channel` (public)

```json
{"open": true, "live": false, "opens_at": "2026-12-10T01:00:00Z", "offline_reply": "We are closed…", "attachments": false}
```

- `open` is false when the channel is closed or the tenant does not exist; the other fields are then absent.
- `live` is false outside reception hours; `opens_at` is the next opening time (absent when there are no future hours).
- Rate-limited like `guest-sessions` (60 per address per minute).

### `POST /v1/tenants/{slug}/guest-sessions` (public)

Checks, in order:

1. Channel open, else 403 `anonymous chat is not available`.
2. Address not blocked, else 403.
3. When the channel lists websites, the `Origin` header must equal one of them, else 403.
4. Per-address limit for the tenant, else 429 with `Retry-After`.
5. Daily limit for the tenant (UTC day), else 429 with `Retry-After` until the next day.

The session is bound to the channel queue when one is set. Sessions last 24 hours.

### Conversations of anonymous visitors

- Creating a conversation when the visitor already has the maximum of open conversations returns 409.
- Outside reception hours the conversation is created with `after_hours: true` and `route_after` set to the next opening. The response and later reads include both fields.
- Conversation context accepts `contact` (`name` ≤ 80, `email` ≤ 254, `phone` ≤ 32, all optional). Agents see it as unverified.
- Sending more messages than the per-minute limit returns 429 with `Retry-After`. Attachments return 403 when the channel does not allow them.

### Console (operators)

- `GET /v1/console/guest-channels?q=` lists tenants with their channel state (configured, open, source `console` or `default`), at most 100, filtered by slug prefix.
- `GET /v1/console/guest-channels/{slug}` returns the effective configuration, its `revision`, and the tenant's queues for the queue picker.
- `PUT /v1/console/guest-channels/{slug}` takes `{"config": {...}, "revision": "…", "reason": "…"}`. 409 on a stale revision, 422 on an invalid field, 404 for an unknown tenant.
- `GET /v1/console/guest-channels/{slug}/changes?after=` lists changes, newest first, 50 per page.

Configuration fields:

| Field | Type | Limits |
|---|---|---|
| `enabled` | boolean | |
| `origins` | list of origins | at most 20; `https://host[:port]` or `http://localhost[:port]`; no path |
| `queue_id` | queue ID or empty | must be a queue of the tenant |
| `sessions_per_minute` | integer | 1–30 per address |
| `sessions_per_day` | integer | 1–1,000,000 per tenant |
| `open_conversations` | integer | 1–20 per visitor |
| `messages_per_minute` | integer | 1–120 per visitor |
| `attachments` | boolean | |
| `blocked` | list of IPs or CIDRs | at most 500 |
| `hours` | business hours or null | the same structure as SLA business hours; null means always live |
| `offline_reply` | text | at most 500 characters; required when `hours` is set |

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | `OpenGuest` had no per-tenant switch, so merchant tenants accepted anonymous visitors. The user decided: operators open the channel per tenant; the platform tenant stays open by default; controls for websites, queue, limits, hours with an offline reply and leave-a-message, and protection against abuse. |
| Scope | See Scope. |
| Rollout | The baseline schema (`00001_schema.sql`) has the tables and `conversations.route_after`. Organizations under a platform do not accept anonymous visitors until an operator opens their channel. |
| Workflow | Visitor: widget reads channel status → opens session → creates conversation (live, or after hours with an offline reply and optional contact) → sends messages. Operator: list → edit → save with reason → history. |
| Exceptions | Closed channel 403; blocked address 403; wrong website 403; limits 429 with `Retry-After`; too many open conversations 409; attachments off 403; limit storage unavailable 503 (fail closed). |
| Audit | `guest_channel_changes` rows in the same transaction as the change: old and new configuration, reason, operator ID and login, time. Never edited. |
| Deletion and retention | Configuration rows are replaced in place. Change rows are kept. Usage counters are deleted after 2 days. |
| Access control | Only operators read or change channels. The public status reveals nothing beyond what the widget shows. Session checks run on the server; the `Origin` check stops other websites from embedding the widget but not scripts, so the address and daily limits remain the defense against scripts. |
| Calculations | Daily limit uses the UTC day. Reception: the next opening is found with the SLA business-hours calendar, including exceptions and daylight-saving changes. Rate limits use fixed one-minute windows shared by all replicas through MySQL. |
| Modes | Console: list, edit form with a confirmation step, history. Widget: live chat or leave a message. |
| Field dependencies | `offline_reply` is required with `hours`. `queue_id` must belong to the tenant. Disabling the channel keeps the configuration. |
| State actions | Closing the channel stops new sessions immediately; existing sessions and conversations continue until they expire or close. Blocking an address stops new sessions from it; existing sessions continue. |
| Validation | As in the configuration table. Origins are lowercased, deduplicated and stored without a trailing slash. CIDRs are normalized. Contact fields are trimmed, control characters refused, email must contain `@`. |
| Data model | `guest_channels (tenant_id PK → tenants, config JSON, updated_at, updated_by)`; `guest_channel_changes (id PK, tenant_id, old_config JSON NULL, new_config JSON, reason, changed_at, changed_by, changed_by_login)`; `guest_channel_usage (tenant_id, day DATE, sessions, PK (tenant_id, day))`; `conversations.route_after DATETIME(6) NULL` with `route_after_by BIGINT NOT NULL DEFAULT 0`. |
| Time audit | `updated_at`/`updated_by`, `changed_at`/`changed_by`, `route_after`/`route_after_by`. |
| Indexes | `guest_channel_changes (tenant_id, changed_at, id)` for revisions and history. Routing reads `route_after` on rows it already selects. |
| DDL | The baseline schema (`00001_schema.sql`) has the three tables and the column. |
| Localization | Console and widget copy in zh-CN, en-US and ms-MY. The offline reply is written by the operator in the language they choose. |
| Configuration | `IM_OPERATOR_TENANT` decides the default. No new environment variables. |
| States | Widget: loading, live, leave a message, closed, rate limited. Console: loading, empty, saved, stale, invalid. |
| Core workflow impact | Routing skips conversations whose `route_after` is in the future. Anonymous visitors' messages are rate-limited per visitor. Signed-in requesters are not affected. |
| Existing data impact | Existing conversations have no `route_after` and route as before. Existing anonymous sessions of closed tenants keep working until they expire (at most 24 hours). |
| Provider dependencies | MySQL. |
| Compatibility | API compatible; anonymous sessions are refused for tenants whose channel is closed. |
| Conflicts | Two operators editing one channel: the revision check rejects the later save. |
| Testability | Go: defaults, operator-only access, each check of session opening, limits, open conversations, message rate, attachments, after-hours routing, contact, audit and stale revisions. Web: SDK endpoint tests. Browser: an operator closes and opens the channel and the guest form reflects it; after-hours leave-a-message. |
| Acceptance traceability | Each Scope item maps to an endpoint above and to the tests. |
| Responsive delivery | Console form: two columns on desktop, one column on phones, touch targets at least 44px. Widget banner works at 320px. |
| Precision | Limits are per replica-shared minute windows and can admit a burst at a window boundary (up to twice the limit within one minute). The `Origin` check trusts the browser. |
