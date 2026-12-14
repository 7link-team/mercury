# Notifications

[简体中文](notifications.zh-CN.md)

One built-in module sends every notification the system produces — IM messages and calls today, business events from the platform from now on — over app push, an in-app inbox, SMS, email and WhatsApp. Credentials for each channel are configured once for the whole deployment.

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
| P2 | SMS (Aliyun, OneWaySMS), email, WhatsApp and in-app inbox channels; contacts, direct addresses, templates, fallback, provider reports, suppressions, one-click unsubscribe, per-address limit, daily usage | Backend implemented and tested locally |
| P3 | Topics, tenant broadcast, scheduled send and cancel | Backend implemented and tested locally |
| P4 | Rate limits, quiet hours, per-channel daily caps | Backend implemented and tested locally |

Each phase ships with its own migration, tests and acceptance.

## P2 decisions

The user answered O1–O6 on 2026-12-14: direct addresses yes; every country eventually, with many providers, starting with Aliyun SMS and OneWaySMS (v3's SMS code as reference); the rest, including the in-app inbox and WhatsApp, left to the implementer.

| # | Question | Decision |
|---|---|---|
| O1 | Direct addresses | Yes for SMS, email and WhatsApp, transactional categories only, limited per address. No direct push tokens. |
| O2 | SMS providers | Aliyun SMS and OneWaySMS behind one `Sender` interface. Routes map dialing prefixes to providers, longest prefix first, `*` for the rest, so a new country or provider is configuration only. |
| O3 | Email transport | The HTTP mail gateway protocol of `IM_MAIL_CONFIG`, configured separately in `IM_PUSH_CONFIG` with its own sender address. |
| O4 | In-app inbox | **Built in.** Push is best effort and every business would otherwise rebuild the same list; the inbox reuses the notification record, preferences and retention. Rich business pages stay with the business through `link` and `data`. |
| O4 | WhatsApp | **Built in, template messages only** (WhatsApp Cloud API). It has the same shape as SMS (approved template, phone number, delivery reports). Conversations, replies and the 24-hour session window stay with the business or IM's own channels. |
| O4 | Webhook channel | Not built: the platform already knows what it sent. |
| O5 | Templates | Push, inbox and email take inline content or a template; SMS and WhatsApp only templates. `provider_refs` maps a provider to its own approved template: an Aliyun template code under the SMS provider's name from `sms.providers` (such as `aliyun-cn`), a WhatsApp template name under `whatsapp`; OneWaySMS sends the rendered body. |
| O6 | Fallback | Ordered `fallback` channels per person when nothing at the current step was accepted: no endpoint, switched off, suppressed, over the limit, rejected by the provider, or a failed delivery report. The inbox never counts as reaching someone. |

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
| `notify_preferences` | One person's explicit choice | Primary key `(tenant_id, actor_id, app_id, category_key, channel)`; `category_key` `*` is every marketing category; `channel` `*`, `push`, `sms`, `email` or `whatsapp` |
| `notify_notifications` | One platform send | Primary key `(tenant_id, id)`; unique `(tenant_id, client_ref)`; `targets` as sent (with the resolved person), `payload` (at most 8 KB), `kind`, `priority`, `collapse_key`, `expires_at`; P3 columns `topic`, `send_at`, `fanout_*`, `canceled_*` |
| `notify_deliveries` | One delivery to one device, or one skipped person | `notification_id`, or `conversation_id` with `message_seq` or `call_id`; `channel`, `app_id`, `installation_id`, `endpoint_hash`, `endpoint_hint`; `state`, `reason`, `attempts`, `lease_id`, `available_at`, `expires_at`, `finished_at` |
| `notify_delivery_attempts` | One provider call, or a decision not to call | Primary key `(delivery_id, attempt)`; `outcome`, `http_status`, `reason`, `duration_ms`, `replica` |
| `notify_audit_events` | One change | `AUTO_INCREMENT` id, so SQL such as the migration can write events; `source`, `entity`, `entity_key`, `action`, `before_value`, `after_value`, `occurred_by`, `assertion_hash`, `client_ip` |

Choices that shape the tables:

- **Deliveries keep no foreign key to devices, messages or calls.** Records must survive a device being removed or a conversation being archived. The worker re-checks the device, the message and the call with joins before every send, as it does today.
- **`available_at` becomes NULL when a delivery finishes**, so the `next_delivery` range scan only meets queued rows. MySQL has no partial indexes.
- **Skipped recipients of platform sends are recorded too.** A target without a device, or who switched the category off, gets one row with `state = 'skipped'` and `reason` `no_endpoint` or `opted_out`, so a record answers "why did this person not get it". IM messages and calls do not record people without devices: that would be a row per message.
- **Tokens and addresses never leave the device table in full.** Records carry a digest and the last four characters.

### P2 tables

Also in `00005_notifications.sql`, which had not been released when P2 was added.

| Table | One row is | Key columns |
|---|---|---|
| `notify_contacts` | A person's phone or email, set by the platform | Primary key `(tenant_id, actor_id, kind)`; `address`, `address_hash`, `locale` |
| `notify_templates` | Text for one channel and locale | Primary key `(tenant_id, template_key, channel, locale)`; tenant 0 shared, locale `*` any; `subject`, `body`, `html`, `variables`, `provider_refs`, `disabled_at` |
| `notify_suppressions` | An address that must not be sent to | Primary key `(tenant_id, channel, address_hash)`; `reason` `unsubscribed` (marketing only), `bounced`, `complained`, `manual` |
| `notify_inbox` | One notification in one person's inbox | Primary key `(tenant_id, actor_id, notification_id)`; its own copy of the payload, `read_at` |
| `notify_usage_daily` | Counts per UTC day, organization, channel, provider and dialing region | `accepted`, `delivered`, `failed`, `segments` |

`notify_deliveries` gains `target_index` and `step` (fallback), `endpoint` (the address, cleared when the delivery finishes; a CHECK enforces it), `locale`, `provider`, `region` and `segments`.

### P3 and P4 tables

| Table | Purpose | Key columns |
|---|---|---|
| `notify_topic_members` | Topic subscriptions | Primary key `(tenant_id, app_id, topic, actor_id)`; `subscribed_at`, `subscribed_by` |
| `notify_policies` | Sending policy; tenant 0 is the platform default | Primary key `tenant_id`; `quiet_start`, `quiet_end` (minutes after local midnight, CHECK both or neither, each below 1440; the API also refuses equal values), `time_zone`, `marketing_daily` (JSON per channel), `sms_daily`, `sends_per_minute`; `updated_at`, `updated_by` |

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
- Logout deletes the devices registered by that session. A platform revoke or a disabled staff member deletes all devices of that actor; a revoke also deletes their contacts and inbox. An invalid-token reply from APNs or FCM deletes the device. Each removal is audited with its cause.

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
| Every change to devices, categories, preferences, notifications, contacts, templates, suppressions, topics and policies | `notify_audit_events` | `notify.audit_days`, default 180 |

Audit events record before and after values with tokens and addresses masked, the source, the actor, and the assertion digest or client IP. They are written in the same transaction as the change.

### Messaging channels

- **Configuration** (`IM_PUSH_CONFIG`, next to `apps`):

  ```json
  {
    "apps": { "default": { "fcm": { "project_id": "shop-app", "credentials_file": "/run/secrets/fcm.json" } } },
    "sms": {
      "providers": {
        "oneway": { "type": "onewaysms", "username": "…", "password": "…", "sender_id": "INFO", "prefix": "RM0.00 ",
                    "callback_key": "32+ random characters" },
        "aliyun-cn": { "type": "aliyun", "access_key_id": "…", "access_key_secret": "…", "sign_name": "七联",
                       "callback_key": "32+ random characters" }
      },
      "routes": { "60": "oneway", "86": "aliyun-cn", "*": "aliyun-cn" }
    },
    "email": { "url": "https://mail-gateway.example.com/send", "token": "32+ characters", "from": "notify@example.com",
               "message_id_domain": "example.com", "public_url": "https://im.example.com", "callback_key": "32+ characters" },
    "whatsapp": { "phone_number_id": "1234567890", "access_token": "…", "app_secret": "32+ characters", "verify_token": "16+ characters" }
  }
  ```

  Each SMS provider has its own `callback_key` for its delivery report URL. The v2.1.0 shared `sms.callback_key` is still accepted: a provider without its own key needs it, and it keeps the legacy report URLs below working. Providers and the mail gateway saved in the operations console get a generated key (32 random bytes, base64url), and the console shows the full report URL to copy and rotates the key on request ([provider-config.md](provider-config.md)). The OneWaySMS `prefix` (such as Malaysia's `RM0.00 `) is configuration, not code. WhatsApp also takes optional `api_version` and `endpoint`. Aliyun numbers in +86 are sent without the country code; others with it.
- **Who gets what.** A known person gets SMS and WhatsApp at their contact phone and email at their contact email, in the contact's locale (else the request's `locale`). A bare `{phone}` or `{email}` target uses the request's `locale`. Preferences apply per channel; suppressions and the per-address limit (`notify.address_hourly`, default 10 per address and channel per hour, counted across organizations) apply to every address.
- **Sending.** Each SMS, email or WhatsApp delivery is rendered when it is sent, so a template fixed in the meantime applies. Retries follow push. An invalid number or address ends as `invalid_endpoint`.
- **Delivery reports** move `accepted` to `delivered` or `rejected`, and a failure starts the next fallback step. An SMS report URL names its provider, and a report matches only that provider's deliveries, since two accounts of one provider can issue the same message ID:
  - OneWaySMS: `GET /v1/notification-callbacks/sms/{provider}/{callback_key}?mtid=&status=`. Status 0 and 1 are delivered, 100 is interim and ignored, anything else failed. v3 treated only 1 as success; this must be confirmed with OneWaySMS on the live account.
  - Aliyun: `POST /v1/notification-callbacks/sms/{provider}/{callback_key}` with the SmsReport array, answered `{"code":0,"msg":"成功"}`; matched by `out_id` (our delivery ID).
  - An unknown provider, a wrong key, or the other type's method (GET for Aliyun, POST for OneWaySMS) answers 404.
  - Deprecated since this release, kept for v2.1.0 configurations: `GET /v1/notification-callbacks/onewaysms/{key}` and `POST /v1/notification-callbacks/aliyun/{key}` with the shared `sms.callback_key`; they match by message ID among every provider's deliveries.
  - WhatsApp: `GET` and `POST /v1/notification-callbacks/whatsapp`, verified by `verify_token` and the `X-Hub-Signature-256` HMAC.
  - Mail gateway: `POST /v1/notification-callbacks/email/{callback_key}` with `{events: [{message_id, event}]}`; `bounced` and `complained` also suppress the address.
- **Unsubscribe.** Marketing email to a known person carries a signed one-click link (`List-Unsubscribe`, RFC 8058) to `/v1/notification-unsubscribe`. GET shows a confirmation page, POST switches the category off for email. The signing key is derived from the mail gateway token, so nothing new is configured.
- **Inbox.** `inbox` in `channels` stores the notification for each known person who has not switched the category off; the app lists it with `GET /v1/notification-inbox`, marks items read and deletes them. Text is rendered in the reader's locale when listed. Items are kept for `notify.inbox_days` (default 90).
- **Usage.** Every final state adds to `notify_usage_daily`; SMS parts are counted from the text (GSM 160/153, UCS-2 70/67). Kept for `notify.usage_days` (default 400).

### Topics, broadcast and schedule

- **Topics.** The platform adds and removes people (`sub`) in a topic per app; unknown subjects are listed, not created. A person lists their topics and may leave one. Topic keys follow the category key rule.
- **Targets.** A send has exactly one of `targets` (up to 100), `topic`, or `audience`: `customers` (every requester identity of the organization) or `staff`.
- **Fan-out.** Topic and audience sends answer at once with `scheduled: true` and zero counts; the worker expands them 500 people per step in the background, so a large audience never holds a request or a long transaction. Preferences, policies and fallback apply per person as for a direct send.
- **Schedule.** `send_at` (RFC 3339, at most 30 days ahead) holds the whole send until that time; a past or empty `send_at` means now.
- **Cancel.** `notification-cancellations` by ID or `client_ref` marks queued deliveries `canceled` and stops a pending fan-out or schedule. Accepted deliveries are not recalled. A second cancel answers `already: true`.

### Policies

- **Scope.** The operator sets the platform default (tenant 0); an organization sets its own. Each field the organization leaves empty inherits the default; an empty default means no limit. The console shows the organization's own policy and the effective one.
- **Quiet hours** apply to marketing categories. A delivery inside them waits until they end in the person's time zone (from the device, else the policy's `time_zone`, else UTC) without using an attempt, and is `skipped` with `quiet_hours` if they last past its expiry. Transactional categories ignore them.
- **`marketing_daily`** caps marketing notifications per person, channel and UTC day; a push to several devices counts once. Over the cap: `skipped`, reason `capped`.
- **`sms_daily`** caps SMS per organization per UTC day, in every category: `skipped`, reason `tenant_cap`.
- **`sends_per_minute`** limits platform sends per organization; over it the send answers 429 with `Retry-After: 60` and nothing is stored.
- Every policy and topic change is audited (`policy`, `topic` entities).

## API

| Method and path | Caller | Purpose |
|---|---|---|
| `POST /v1/platform/notifications` | Platform, `act: notify` | Send to up to 100 subjects |
| `POST /v1/platform/notification-queries` | Platform, `act: notify.read` | Status by notification ID or `client_ref`, with counts per state and per-recipient results |
| `POST /v1/platform/notification-categories` | Platform, `act: notify.category` | Create, update or disable a category |
| `POST /v1/platform/notification-preferences` | Platform, `act: notify.preference` | Change a user's preference on their behalf |
| `GET /v1/notification-preferences?app=` | Signed-in user | Categories with localized names, state and lock |
| `PUT /v1/notification-preferences/{app}/{category}` | Signed-in user | Switch one category (`*` for every marketing category); body `{enabled, channel}` with `channel` `push`, `sms`, `email`, `whatsapp` or `*` (default) |
| `GET /v1/notification-inbox` | Signed-in user | The inbox of an app, newest first, with the unread count; `unread=true` lists unread only |
| `POST /v1/notification-inbox/read` | Signed-in user | Mark items (`ids`) or everything (`all`) read |
| `DELETE /v1/notification-inbox/{id}` | Signed-in user | Remove one item |
| `POST /v1/platform/notification-contacts` | Platform, `act: notify.contact` | Set or clear people's phone, email and locale |
| `POST /v1/platform/notification-templates` | Platform, `act: notify.template` | Create, change or disable a template; `shared` from the operator only |
| `POST /v1/platform/notification-suppressions` | Platform, `act: notify.suppression` | Block or unblock an address |
| `POST /v1/platform/notification-topics` | Platform, `act: notify.topic` | Add or remove people in a topic |
| `GET /v1/notification-topics?app=` | Signed-in user | The user's topics |
| `DELETE /v1/notification-topics/{app}/{topic}` | Signed-in user | Leave a topic |
| `POST /v1/platform/notification-cancellations` | Platform, `act: notify.cancel` | Cancel a notification by ID or `client_ref` |
| `POST /v1/platform/notification-policies` | Platform, `act: notify.policy` | Set the organization's policy; `shared` (the default) from the operator only |
| `GET /v1/console/notification-policy` | Organization admin | Own, effective and platform default policy |
| `GET /v1/console/notification-usage` | Organization admin; the operator any organization or `*` | Daily usage by channel, provider and region |
| `/v1/notification-callbacks/…`, `/v1/notification-unsubscribe` | Providers; email recipients | Delivery reports and unsubscribe, described above |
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
| Exceptions | Unknown app or category: 400. Unknown subjects: listed in the response. No device: skipped record. A requested channel that is not configured: 503 (push to an unconfigured app: 400). Too many sends per minute: 429. Provider unreachable: retry, then rejected. Payload or claims too large: 400 |
| Audit | `notify_audit_events`, attempts and records as above |
| Deletion and retention | Physical deletion after the retention settings; devices on logout, revoke, invalid token or 90 days; contacts and inbox on revoke |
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
| Configuration | `IM_PUSH_CONFIG` (apps, SMS and routes, email gateway, WhatsApp) as the starting value of each provider; operators may replace, test and reset each one in the console (`/v1/console/integrations`, [provider-config.md](provider-config.md)) unless `IM_CONSOLE_LOCK` keeps its kind in the environment, and every replica applies a change within 5 seconds; runtime settings `notify.record_days` (`IM_NOTIFY_RECORD_DAYS`, 30), `notify.im_record_days` (`IM_NOTIFY_IM_RECORD_DAYS`, 7), `notify.audit_days` (`IM_NOTIFY_AUDIT_DAYS`, 180), `notify.inbox_days` (`IM_NOTIFY_INBOX_DAYS`, 90), `notify.usage_days` (`IM_NOTIFY_USAGE_DAYS`, 400), 0–3650; `notify.address_hourly` (`IM_NOTIFY_ADDRESS_HOURLY`, 10, 1–1000); editable in the console |
| States | A delivery without a device is `skipped`, never left queued |
| Core workflow impact | IM message and call push move into the module with unchanged behavior |
| Existing data impact | Devices copied, queued jobs left to the previous release; old tables kept for one release |
| Provider dependencies | APNs, FCM; Aliyun SMS, OneWaySMS, the HTTP mail gateway, WhatsApp Cloud API |
| Compatibility | Compatible upgrade |
| Conflicts | None known |
| Testability | `internal/notify` unit tests (configuration, APNs and FCM payloads, locale choice, content validation; addresses, routing, templates, OneWaySMS, Aliyun signing, WhatsApp, email gateway, report parsing, unsubscribe tokens); `TestNotificationSchedulingMySQL` (cancel, schedule, topics and leaving, topic fallback, customer broadcast, marketing and SMS caps, quiet hours, transactional bypass, sends per minute, policy view and audit); `TestNotificationChannelsMySQL` (SMS, email, WhatsApp, inbox, fallback, reports, suppressions, unsubscribe, address limit, usage, revoke); `TestBusinessNotificationsMySQL` (categories, send, idempotency, delivery, status, preferences, records, isolation, sign-out, revoke, audit, retention); `TestPushDevicesMySQL` and `TestCallMySQL` (IM alerts, retries, invalid and rotated tokens, two workers) |
| Acceptance traceability | P1c console screens to be designed before that step |
| Responsive delivery | P1c console page: table at desktop, collapsible filters at tablet, cards at phone; reviewed with screenshots at 1440, 900 and 390 px |
| Precision | Limits and defaults are stated as numbers above |
