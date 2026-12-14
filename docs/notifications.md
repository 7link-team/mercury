# Notifications

[简体中文](notifications.zh-CN.md)

One built-in module sends every notification the system produces — IM messages and calls today, business events from the platform from now on — over app push, SMS and email. Credentials for each channel are configured once for the whole deployment.

## Requirement and decisions

Requested by the user on 2026-12-14:

- Push should become an independent built-in module that other business APIs can call, because the whole system will need APNs and Firebase.
- Add SMS, email and other channels to the same module.
- Keep complete delivery records and an audit trail.

Decisions confirmed the same day:

| # | Decision |
|---|---|
| 1 | Devices belong to a user (actor), not to an IM session. Migrating the existing data is accepted. |
| 2 | Several apps, each with its own APNs and FCM credentials. |
| 3 | The business decides content and targets. |
| 4 | All of: module extraction, single and batch sends, delivery status, topics and broadcast, rate limits, quiet hours. |
| 5 | Users switch each category on or off themselves; locked categories cannot be switched off. |
| 6 | SMS and email join the same module. |
| 7 | Delivery records and audit are part of the module. |

The module runs inside the server process. It is not a separate service: the single server image, its replicas and the MySQL outbox already provide distribution and failover.

## Phases

| Phase | Scope | Waiting on |
|---|---|---|
| P1 | Module extraction, several apps, notification API (one user or up to 100), idempotency, categories and preferences, delivery records, attempts, audit, records API, retention | Backend implemented and tested locally |
| P1b | Android, iOS and Web SDKs: register with app, locale and time zone; read and change preferences | P1 API |
| P1c | Console page for records and audit | P1 API; page review below |
| P2 | SMS and email channels, contacts, direct addresses, templates, fallback, provider callbacks, daily usage | Open decisions O1–O6 |
| P3 | Topics, tenant broadcast, scheduled send and cancel | P1 |
| P4 | Rate limits, quiet hours, per-channel daily caps | P1, P3 |

Each phase ships with its own migration, tests and acceptance.

## Open decisions (block P2 only)

| # | Question | Recommendation |
|---|---|---|
| O1 | Direct addresses: send to a phone number or email address that is not a known user | Yes for SMS and email, transactional only, rate limited per address. No direct push tokens. |
| O2 | SMS providers | Depends on the countries served (Malaysia, China, both). Start with one or two behind one interface, routed by country code. |
| O3 | Email transport | Reuse the existing HTTP mail gateway (`IM_MAIL_CONFIG`) first. |
| O4 | More channels (in-app inbox, WhatsApp, webhook) | Decide per channel; none in P2 unless confirmed. |
| O5 | Templates | Both inline content and registered templates; SMS requires a template because providers require pre-approved templates. |
| O6 | Fallback trigger | Fall back only when the earlier channel has no endpoint or fails. "Unopened after N minutes" needs open receipts in every SDK. |

## Architecture

```mermaid
flowchart LR
  P[Platform backend] -- signed assertion --> API[/v1/platform/notifications/]
  IM[IM messages and calls] --> Q
  API --> Q[(notify_notifications<br/>notify_deliveries)]
  Q --> W[Delivery worker<br/>every replica, SKIP LOCKED]
  W --> A[APNs / PushKit]
  W --> F[FCM]
  W -. P2 .-> S[SMS providers]
  W -. P2 .-> E[Email gateway]
  W --> R[(attempts, audit)]
  U[App user] -- session --> PR[/v1/notification-preferences/]
  C[Console] --> REC[/v1/console/notifications/]
```

- **Package `internal/notify`** holds providers, the device registry, preferences, the queue, the worker, records and audit. It knows nothing about conversations. `internal/support` calls it and keeps the HTTP operations, because platform assertions, sessions and roles live there.
- **IM is a caller.** A new message or a ringing call queues deliveries in the same transaction as today. Before sending, the worker asks IM whether the message is still unread or the call still ringing, so behavior is unchanged.
- **Configuration** stays in `IM_PUSH_CONFIG`, an infrastructure secret. The old single-app document still works and becomes the app `default`:

```json
{
  "apps": {
    "default":  { "apns": { "key_file": "...", "key_id": "...", "team_id": "...", "topic": "com.example.shop", "pushkit": true },
                  "fcm":  { "credentials_file": "...", "project_id": "shop-prod" } },
    "merchant": { "apns": { "...": "..." }, "fcm": { "...": "..." } }
  }
}
```

App IDs match `^[a-z][a-z0-9_-]{0,63}$`. An app that is not configured is refused with 400.

## Data model

All times are UTC. Every `xx_at` has an `xx_by BIGINT NOT NULL DEFAULT 0`; 0 is the system. Tables use InnoDB, utf8mb4 and `utf8mb4_0900_ai_ci` like the rest of the schema.

### P1 tables

The DDL is `internal/storage/00005_notifications.sql`; it is the single source and is not repeated here.

| Table | One row is | Key columns |
|---|---|---|
| `notify_devices` | A person's token on one installation, app and platform | Primary key `(tenant_id, app_id, actor_id, installation_id, platform)`; unique `(tenant_id, app_id, platform, device_token_hash)`; `session_hash` of the registering session; `locale`, `time_zone`; `expires_at` 90 days after the last registration |
| `notify_categories` | A kind of notification | Primary key `(tenant_id, app_id, category_key)`; `tenant_id` 0 is shared, `app_id` `*` is every app; `kind`, localized `names` and `descriptions`, `default_enabled`, `locked`, `position`, `disabled_at` |
| `notify_preferences` | One person's explicit choice | Primary key `(tenant_id, actor_id, app_id, category_key, channel)`; `category_key` `*` is every marketing category; `channel` `*` or `push` (later `sms`, `email`) |
| `notify_notifications` | One platform send | Primary key `(tenant_id, id)`; unique `(tenant_id, client_ref)`; `targets` as sent (with the resolved person), `payload` (at most 8 KB), `kind`, `priority`, `collapse_key`, `expires_at`; P3 columns `topic`, `send_at`, `fanout_*`, `canceled_*` |
| `notify_deliveries` | One delivery to one device, or one skipped person | `notification_id`, or `conversation_id` with `message_seq` or `call_id`; `channel`, `app_id`, `installation_id`, `endpoint_hash`, `endpoint_hint`; `state`, `reason`, `attempts`, `lease_id`, `available_at`, `expires_at`, `finished_at` |
| `notify_delivery_attempts` | One provider call, or a decision not to call | Primary key `(delivery_id, attempt)`; `outcome`, `http_status`, `reason`, `duration_ms`, `replica` |
| `notify_audit_events` | One change | `AUTO_INCREMENT` id, so SQL such as the migration can write events; `source`, `entity`, `entity_key`, `action`, `before_value`, `after_value`, `occurred_by`, `assertion_hash`, `client_ip` |

Choices that shape the tables:

- **Deliveries keep no foreign key to devices, messages or calls.** Records must survive a device being removed or a conversation being archived. The worker re-checks the device, the message and the call with joins before every send, as it does today.
- **`available_at` becomes NULL when a delivery finishes**, so the `next_delivery` range scan only meets queued rows. MySQL has no partial indexes.
- **Skipped recipients of platform sends are recorded too.** A target without a device, or who switched the category off, gets one row with `state = 'skipped'` and `reason` `no_endpoint` or `opted_out`, so a record answers "why did this person not get it". IM messages and calls do not record people without devices: that would be a row per message.
- **Tokens and addresses never leave the device table in full.** Records carry a digest and the last four characters.

### Later tables

| Phase | Table | Purpose |
|---|---|---|
| P2 | `notify_contacts` | Phone numbers and email addresses per user, with verification time and source |
| P2 | `notify_templates` | Template key, channel, localized content, provider template code |
| P2 | `notify_usage_daily` | Count per organization, channel and day, for SMS billing |
| P3 | `notify_topic_members` | Topic subscriptions |
| P4 | `notify_policies` | Quiet hours with time zone, daily caps, send rate; row 0 is the platform default |

Their DDL is written with the phase that uses them. P2 adds `notify_deliveries.step` for fallback; P3 and P4 use the columns P1 already has.

### Migration from the current tables

Migration `00005_notifications.sql`:

- **Up** creates the P1 tables and seeds the shared categories `im.message` (switchable) and `im.call` (locked) for every organization and app (`tenant_id` 0, `app_id` `*`), with names in zh-CN, en-US and ms-MY. It copies `push_devices` of unexpired sessions to `notify_devices` (owner from the session, app `default`, expiry 90 days ahead) and writes one `register` audit event per copied device with source `migration`.
- **Queued `push_outbox` jobs are not copied.** Replicas of the previous release keep draining them during the rolling upgrade; copying would send them twice. They expire within 15 minutes.
- **Old tables stay** so those replicas keep working. A later release drops them after copying devices registered in the meantime; the SDK also registers again on every launch.
- **Down** drops the new tables. Devices registered after the upgrade are lost on rollback; earlier registrations are still in `push_devices`.

## Rules

### Devices

- `PUT /v1/devices/{installation_id}/{platform}` keeps its path. The body gains optional `app_id` (default `default`; another value must be configured), `locale` (BCP 47) and `time_zone` (IANA). Old SDKs keep working.
- A device no longer ends with the IM session that registered it. Behavior that changes with this: a person whose session expired still gets alerts for 90 days unless they sign out; the same token may be registered in two organizations (before: 409); a waiting conversation is not closed as abandoned while its requester has a registered device (before: a device of a live session).
- A device belongs to the caller's actor, once per organization: a customer who talks to two shops is reachable by both. Registering a token that another actor of the same organization holds in the same app moves it: the old row is deleted and audited (`device.moved`). Today the second registration fails with 409 instead.
- Registration extends `expires_at` to 90 days ahead. Expired devices are removed by retention.
- Logout deletes the devices registered by that session. A platform revoke or a disabled staff member deletes all devices of that actor. An invalid-token reply from APNs or FCM deletes the device. Each removal is audited with its cause.

### Categories and preferences

- Every notification names a registered, enabled category. IM uses `im.message` and `im.call`.
- The platform registers categories with an assertion. `default_enabled` is true when omitted. Shared categories (`shared` true, stored with `tenant_id` 0) are accepted from the operator organization only (otherwise 403). Keys starting with `im.` are reserved.
- A person sees the most specific category of a key: their organization's before a shared one, the app's own before `*`.
- A recipient gets a notification when the category is locked, otherwise when their own choice says so, otherwise when the category is enabled by default. For a marketing category, a `*` switch set to off wins.
- Preferences are checked when deliveries are queued and again before sending, so switching off stops what is still queued.

### Sending

- `client_ref` is the idempotency key. Repeating it within the retention period returns the first notification and sends nothing.
- Content is `title` and `body` maps per locale, or `loc_key` with `loc_args`, plus optional `link`, `data` (string map), `badge`, `sound`, `image`. The device's locale picks the text: exact match, then language, then en-US, then the first entry.
- `ttl_seconds` is 0 to 604800 (default 86400). `priority` `high` maps to APNs priority 10 and FCM HIGH.
- Up to 100 subjects per call. Unknown subjects are returned in the response and get no delivery records.
- Retry: 3, 6, 12, 24 and 48 seconds, at most six attempts, never past `expires_at`. Each attempt is recorded.

### Records and audit

| What | Where | Kept (runtime setting) |
|---|---|---|
| Notification, content and targets | `notify_notifications` | `notify.record_days`, default 30 |
| Each delivery with its final state | `notify_deliveries` | Business: `notify.record_days`; IM messages and calls: `notify.im_record_days`, default 7 |
| Each provider attempt | `notify_delivery_attempts` | With its delivery |
| Every change to devices, categories, preferences, notifications and later contacts, policies and topics | `notify_audit_events` | `notify.audit_days`, default 180 |

Audit events record before and after values with tokens and addresses masked, the source, the actor, and the assertion digest or client IP. They are written in the same transaction as the change.

## API

| Method and path | Caller | Purpose |
|---|---|---|
| `POST /v1/platform/notifications` | Platform, `act: notify` | Send to up to 100 subjects |
| `POST /v1/platform/notification-queries` | Platform, `act: notify.read` | Status by notification ID or `client_ref`, with counts per state and per-recipient results |
| `POST /v1/platform/notification-categories` | Platform, `act: notify.category` | Create, update or disable a category |
| `POST /v1/platform/notification-preferences` | Platform, `act: notify.preference` | Change a user's preference on their behalf |
| `GET /v1/notification-preferences?app=` | Signed-in user | Categories with localized names, state and lock |
| `PUT /v1/notification-preferences/{app}/{category}` | Signed-in user | Switch one category (`*` for every marketing category); body `{enabled, channel}` with `channel` `push` or `*` (default) |
| `GET /v1/console/notifications` | Organization admin; the operator may choose any organization or `*` | Platform sends with counts per state, filtered by time and category; paged by `cursor` |
| `GET /v1/console/notifications/{id}` | Same | One notification with its content and per-person deliveries |
| `GET /v1/console/notification-deliveries` | Same | Deliveries of every source (`im_message`, `im_call`, `business`), filtered by state, channel and time; paged |
| `GET /v1/console/notification-deliveries/{id}` | Same | One delivery with every provider attempt |
| `GET /v1/console/notification-audit` | Same | Audit events, filtered by time, entity and source; paged |

Records name people and carry content, so a parent organization's administrator does not see a child's records (unlike console statistics). Platform calls follow `docs/zero-config.md`: the request is entirely inside a short-lived, single-use assertion, so no new credential exists. Assertions stay within the 16 KB limit; 100 subjects and an 8 KB payload fit. Responses for another organization's data are 404.

Example claims for a send:

```json
{
  "act": "notify",
  "tenant": { "id": "1880000000000000001", "name": "Kedai 7", "type": "merchant" },
  "notification": {
    "client_ref": "order-1029-shipped",
    "app": "default",
    "category": "order.shipped",
    "priority": "normal",
    "ttl_seconds": 86400,
    "targets": [ { "sub": "account-77" } ],
    "content": {
      "title": { "zh-CN": "订单已发货", "en-US": "Order shipped", "ms-MY": "Pesanan dihantar" },
      "body":  { "zh-CN": "订单 1029 已发出", "en-US": "Order 1029 is on its way", "ms-MY": "Pesanan 1029 dalam perjalanan" },
      "link": "app://orders/1029"
    }
  }
}
```

## Review

| Dimension | Content |
|---|---|
| Evidence | `internal/support/push_*.go`, `devices.go`, `outbound_email.go`, `platform.go`, `00001_schema.sql` (`push_devices`, `push_outbox`), `docs/zero-config.md`, `internal/settings/catalog.go` |
| Scope | Included: the phases above. Excluded: marketing segmentation by attributes, A/B tests, open-rate analytics, a template editor UI |
| Rollout | Migration 00005 with the old tables kept; old SDKs unchanged; IM push behavior unchanged |
| Workflow | Delivery: queued → accepted / rejected / invalid_endpoint / expired / skipped / canceled; P2 adds accepted → delivered. Any other transition is refused by the lease check. Category: enabled ↔ disabled. Notification: created → canceled only while deliveries are queued |
| Exceptions | Unknown app or category: 400. Unknown subjects: listed in the response. No device: skipped record. Provider unreachable: retry, then rejected. Payload or claims too large: 400 |
| Audit | `notify_audit_events`, attempts and records as above |
| Deletion and retention | Physical deletion after the retention settings; devices on logout, revoke, invalid token or 90 days |
| Access control | Platform by assertion and organization; users only their own preferences; console by organization admin, the operator across organizations; 404 across organizations |
| Calculations | Retry delays and TTL only |
| Modes | Console records and audit are read-only lists with a detail view; preferences are a switch list |
| Field dependencies | Locked categories cannot be switched off; `default_enabled` must be 1 when locked; `topic` only for topic targets |
| State actions | Switching a preference takes effect at once and is audited; cancel (P3) marks queued deliveries `canceled` |
| Validation | App and category keys `^[a-z][a-z0-9._-]{0,63}$`; `client_ref` 1–64 printable ASCII; titles 1–100 characters, bodies 1–1000; locales zh-CN, en-US, ms-MY or any BCP 47 tag up to 35 characters; time zones from the IANA database |
| Data model | Above; DDL in `internal/storage/00005_notifications.sql` |
| Time audit | Every `xx_at` has `xx_by` |
| Indexes | Above, one per query: queue, per notification, per user, per message and call, retention, audit lists |
| DDL | `internal/storage/00005_notifications.sql` |
| Localization | Category names and console copy in zh-CN, en-US and ms-MY; missing translations fall back to en-US and are flagged in the console |
| Configuration | `IM_PUSH_CONFIG` (apps); runtime settings `notify.record_days` (`IM_NOTIFY_RECORD_DAYS`, 30), `notify.im_record_days` (`IM_NOTIFY_IM_RECORD_DAYS`, 7), `notify.audit_days` (`IM_NOTIFY_AUDIT_DAYS`, 180), 0–3650, editable in the console |
| States | A delivery without a device is `skipped`, never left queued |
| Core workflow impact | IM message and call push move into the module with unchanged behavior |
| Existing data impact | Devices copied, queued jobs left to the previous release; old tables kept for one release |
| Provider dependencies | APNs, FCM; P2 adds SMS and email providers |
| Compatibility | Compatible upgrade |
| Conflicts | None known |
| Testability | `internal/notify` unit tests (configuration, APNs and FCM payloads, locale choice, content validation); `TestBusinessNotificationsMySQL` (categories, send, idempotency, delivery, status, preferences, records, isolation, sign-out, revoke, audit, retention); `TestPushDevicesMySQL` and `TestCallMySQL` (IM alerts, retries, invalid and rotated tokens, two workers) |
| Acceptance traceability | P1c console screens to be designed before that step |
| Responsive delivery | P1c console page: table at desktop, collapsible filters at tablet, cards at phone; reviewed with screenshots at 1440, 900 and 390 px |
| Precision | Limits and defaults are stated as numbers above |
