# Operations console

[简体中文](console.zh-CN.md)

A production web console at `/console` (views under `/console/*`; addresses in [routing.md](routing.md)). It serves two kinds of users:

- **Platform operators**: administrators of the tenant named by `IM_OPERATOR_TENANT` or, without it, of the setup organization or the first top-level organization an assertion declares with type `platform`. They see every tenant, service health and GeoIP status, and they edit runtime settings with an audit trail.
- **Tenant administrators**: they see their own tenant's live dashboard.

The existing date-range operations report stays in the workbench. The console shows live state and rolling 24-hour figures.

## Scope

- **Live dashboard** for one tenant. Operators can pick any tenant or "All tenants".
  - **Conversations:**
    - waiting and active, plus waiting and active for the 50 busiest queues with open conversations (idle queues are not listed, so organizations with thousands of queues stay fast);
    - oldest and average wait of waiting conversations;
    - average age of active conversations;
    - in the last 24 hours: opened, closed, average duration, average first response, and first-response breaches.
  - **Agents:**
    - enabled, connected (realtime presence), and accepting (routing presence);
    - load, meaning active conversations against total capacity;
    - a table of up to 200 agents, busiest first.
  - **Users:** connections and online users by role.
  - **Messages:** per second over the last 10 seconds, a 60-point per-minute series, and a 24-point hourly series.
  - The page polls every 5 seconds while visible.
- **Platform overview** (operators only):
  - totals across all tenants;
  - a table of up to 100 tenants, most active first, filterable by slug;
  - replicas with their connections and users;
  - dependency probes;
  - the outbox's pending count and oldest age;
  - each GeoIP feed's loaded state and last update.
- **Runtime settings** (operators only):
  - The settings in the catalog below can be viewed and changed.
  - Changes apply to every replica within 5 seconds, without a restart.
  - Each change records the old value, new value, operator, time and reason.
  - Secret values are write-only.
- **Integrations** (operators only): the notification providers (push apps, SMS and its routes, the email gateway, WhatsApp) with write-only secrets, tests and a change history; see [Integrations](#integrations).
- **Excluded:**
  - editing tenants, staff or queues (the workbench does this);
  - settings that need a restart (database, Redis, S3, listen addresses, `IM_OPERATOR_TENANT`, `IM_SETTINGS_KEY`);
  - long-term metric storage (Prometheus and Grafana keep it);
  - alert rules.

## Roles

| Role | How it is granted | Console access |
|---|---|---|
| Platform operator | Admin staff of the tenant whose slug equals `IM_OPERATOR_TENANT` (without it, the operator organization marked at setup or by the first `platform` assertion) | All views; any tenant; settings and audit |
| Tenant admin | Admin staff of any other tenant | The live dashboard of their own tenant |
| Other staff and requesters | — | Refused (403); the page shows "No access" |

`GET /v1/session` adds `"operator": true` for operators. `IM_OPERATOR_TENANT` is deployment configuration only, so a console user cannot grant themselves operator rights.

## API

All endpoints need a staff bearer token. Times are UTC RFC 3339. Durations are seconds.

### `GET /v1/console/live?tenant=<slug>`

- Tenant admins may omit `tenant` or pass their own slug.
- Operators may pass any slug, or `*` for all tenants. They default to their own tenant.

```json
{
  "tenant": {"slug": "platform", "name": "Platform Support"},
  "generated_at": "2026-12-09T08:00:00Z",
  "conversations": {
    "waiting": 3, "active": 12, "oldest_wait_seconds": 140, "average_wait_seconds": 61,
    "average_active_seconds": 830,
    "last_24h": {"opened": 240, "closed": 221, "average_duration_seconds": 512,
      "average_first_response_seconds": 38, "first_response_breaches": 4},
    "queues": [{"id": "1", "name": "用户咨询", "waiting": 2, "active": 9}]
  },
  "agents": {
    "enabled": 8, "connected": 6, "accepting": 5, "active_conversations": 12, "capacity": 50,
    "list": [{"id": "9", "login": "agent1", "connected": true, "accepting": true, "active": 4, "capacity": 10}]
  },
  "users": {"connections": 31, "online": 27, "agents": 6, "customers": 15, "merchants": 2, "guests": 4},
  "messages": {
    "per_second": 1.7,
    "per_minute": [{"at": "2026-12-09T07:01:00Z", "count": 95}],
    "per_hour": [{"at": "2026-12-08T09:00:00Z", "count": 4210}]
  }
}
```

- For `*`, `tenant` is `{"slug": "*", "name": ""}`, the queue and agent lists are empty (`[]`), and the other figures cover every tenant.
- Conversations without a queue are counted in a queue row with an empty `id` (the page shows "Default queue").
- `users` comes from the cross-replica survey and is absent without Redis. It also has `replicas` (replicas that answered) and `truncated` (more than 10,000 online users; roles were counted for the 10,000 with the most connections).
- In `messages`, the series run oldest first and minutes without messages count 0.
- `agents.list` holds at most 200 agents: most open conversations first, then connected, then by login; `agents.truncated` is true when the organization has more enabled agents. The counts come from an index alone, open conversations are grouped per agent, and only the listed agents' rows are read, so an organization with tens of thousands of agents costs about the same as one with ten. An idle agent without a login (created by the `provision` command) is listed only while busy or connected.
- Administrators of a parent organization may pass a direct child's slug. The page's organization field searches the children a page at a time with `GET /v1/console/children` (`q` matches slugs that start with it and names that contain it; `cursor`, `limit` 1–100, default 50; answers `{items, next_cursor}` in slug order). Operators can also show any organization by typing its slug.

### `GET /v1/console/overview` (operators)

```json
{
  "generated_at": "…",
  "totals": {"tenants": 42, "waiting": 9, "active": 80, "connections": 400, "online": 350, "messages_per_second": 6.2},
  "tenants": [{"slug": "shop-7", "name": "Kedai 7", "waiting": 2, "active": 7, "agents_connected": 3, "online": 40, "messages_last_hour": 820}],
  "replicas": [{"name": "im-a", "connections": 210, "users": 180}],
  "dependencies": [{"name": "mysql", "up": true}],
  "outbox": {"pending": 0, "oldest_seconds": 0},
  "geoip": [{"feed": "dbip", "kind": "dbip", "loaded": true, "updated_at": "…", "checked_at": "…"}]
}
```

- `realtime` is false when the survey failed; connection figures are then 0.
- A dependency that is down has `error` set to `timeout` or `unavailable`. MySQL is always probed.
- `?q=` filters tenants by a slug prefix.
- The tenant list is sorted by waiting + active, then by messages in the last hour, and has at most 100 rows. Candidates are the 500 busiest tenants, grouped from open conversations only, then idle tenants in slug order from the slug index; no step reads every tenant.

### `GET /v1/console/trends?tenant=<slug>&range=1h|6h|24h`

History for the monitoring charts, with the same tenant rules as `live`.

```json
{
  "range": "1h", "step_seconds": 60,
  "points": [{"at": "…", "sampled": true, "waiting": 3, "active": 12, "online": 240, "agents": 9, "messages": 118}]
}
```

- Every replica runs a sampler once a minute. A Redis lock (`SET NX`, 90 seconds) per minute picks one replica. The sampler reads open conversations per tenant with one grouped query, plus the cross-replica survey, and writes one Redis hash per minute: the field is the tenant ID or `*`, and the value is `waiting,active,online,agents`. The hash expires after 25 hours. Tenants with all four at 0 are left out; the `*` field is always written, so a missing hash means the minute was not sampled.
- Message counts per minute now expire after 25 hours (were 2 hours), so `messages` covers the whole range.
- `1h` returns 60 one-minute points, `6h` returns 72 five-minute points, and `24h` returns 96 fifteen-minute points, oldest first. A bucket averages its sampled minutes (gauges, rounded to one decimal) and sums its messages. `sampled` is false when no minute in the bucket was sampled; the chart then shows a gap.
- The page refreshes trends every 30 seconds and appends the latest live reading to the end of each series, so the charts move with the 5-second poll.
- Alarms are derived in the browser from `live` and `overview`: waiting conversations with no accepting agent (critical), oldest wait over 5 minutes (warning), first-response breaches in 24 hours (warning), agent load at 90% or more (warning), an abandonment rate of 20% or more of closed conversations (warning), tenants with visitors waiting and no agent connected (warning, overview), realtime unavailable or a partial survey (warning), a dependency down (critical), outbox older than 60 seconds (warning), and a GeoIP feed not loaded (info).

### Settings (operators)

- `GET /v1/console/settings` returns, for each setting in the catalog:
  - `name`, `type`, `group`, `secret`, `value`, `configured`, `source` (`console`, `environment`, or `default`), `revision`, `limits`, `env`, `applies`, and `editable`;
  - `value` is the value in effect. A secret has `null` instead; `configured` tells whether it is set. Durations are Go strings such as `"24h0m0s"`.
  - `limits` may have `min` and `max` (numbers; seconds for durations), `min_length` and `max_length` (characters), `values` (list choices), and `pattern`.
  - `revision` is the ID of the setting's most recent change, or `"0"`. IDs from different replicas are not strictly ordered, so "most recent" is decided by `changed_at`, then by ID.
- `PUT /v1/console/settings/{name}` takes `{"value": …, "revision": "<revision from GET>", "reason": "…"}`.
  - If the revision is stale it returns 409.
  - An invalid value or a missing reason returns 422. An unknown name returns 404.
  - Success returns `{"completed": true}`.
  - A secret returns 409 when `IM_SETTINGS_KEY` is unset.
- `DELETE /v1/console/settings/{name}?revision=…&reason=…` removes the console value. The environment value or the default applies again. Resetting a setting that has no console value returns 409.
- `GET /v1/console/settings/changes?after=<id>` lists changes, newest first (by `changed_at`, then ID), 50 per page. `after` is the last ID of the previous page. Each entry has `{id, name, old_value, new_value, reason, changed_at, changed_by, changed_by_login}`. Secret values show as `"***"`.

### Integrations (operators)

Provider configuration for notifications ([provider-config.md](provider-config.md)). Kinds: `push_app` (named by app ID; `{apns, fcm}`), `sms` (named by provider; one Aliyun or OneWaySMS account), `sms_routes` (`default`; `{routes}`, plus the legacy shared `callback_key` from `IM_PUSH_CONFIG`), `email` (`default`; the mail gateway) and `whatsapp` (`default`). Documents have the fields of the matching `IM_PUSH_CONFIG` section and pass the same checks; a console document carries the APNs `.p8` key (`apns.key`) and the FCM service account (`fcm.credentials`) as content, PEM or JSON text or base64, never as a file path. An SMS provider's and the email gateway's `callback_key` is generated on save and rotated with `{"rotate": true}`; the list returns their `report_path`. Secret fields: `apns.key`, `fcm.credentials`, `access_key_secret`, `password`, `callback_key`, `token`, `access_token`, `app_secret`, `verify_token`.

- `GET /v1/console/integrations` returns `{editable, kinds, items}`. `editable` is false without `IM_SETTINGS_KEY`. Each kind has `{kind, locked, single, secrets}`. Each item has `{kind, name, source, environment, disabled, document, revision, updated_at, updated_by, problem}`: `source` is `console` when a console value is stored, else `environment`; `environment` tells whether `IM_PUSH_CONFIG` has the item; secret fields read `{"set": true|false}`; `problem` is `unreadable` (the stored secrets do not decrypt with the current key, so the environment value stays in effect) or `locked`.
- `PUT /v1/console/integrations/{kind}/{name}` takes `{"document": {…}, "disabled": false, "revision": "<revision from GET>", "reason": "…"}`. A secret field left out, `null` or sent back as `{"set": true}` keeps its console value, else the environment's; `""` clears it. The whole configuration is checked with the change before it is stored, so routes to an unknown provider, or a provider removed while routes use it, return 422 with the reason. A stale revision returns 409; a missing reason 422; a locked kind or a missing `IM_SETTINGS_KEY` 409. `disabled` keeps the document but leaves the item out (also out of the environment's configuration). SMS providers saved before their routes do not send until `sms_routes` exists.
- `DELETE /v1/console/integrations/{kind}/{name}?revision=…&reason=…` removes the console value: the environment's applies again, or the item goes. Resetting an item without a console value returns 409.
- `POST /v1/console/integrations/{kind}/{name}/test` takes `{"document": {…}, "probe": {to, channel, subject, text, template, locale, params}, "reason": "…"}` and sends one message with the submitted document (secrets left out come from the stored value), or with the item in effect when `document` is absent. `to` is a device token (`channel` `apns`, `pushkit` or `fcm`), an E.164 number (SMS, routes, WhatsApp) or an email address. It returns `{outcome, status, reason, message_id}` (`outcome` `accepted`, `retry`, `rejected` or `invalid_endpoint`). Nothing is saved; the test is recorded with the document's secrets as `"***"` and only the end of the address. An unusable document or target returns 422. Testing is allowed for locked kinds.
- `GET /v1/console/integrations/changes?kind=…&after=<id>` lists saves, disables, resets and tests, newest first, 50 per page: `{id, kind, name, action, old_document, new_document, result, reason, changed_at, changed_by, changed_by_login}`, secrets as `"***"`.
- `PUT /v1/console/notification-policy` replaces the platform default sending policy with `{policy, reason}`: `policy` is a `notify.Policy` (`quiet_start`, `quiet_end`, `time_zone`, `marketing_daily`, `sms_daily`, `sends_per_minute`) and `reason` 1–200 characters, the same as a `shared` `notify.policy` assertion; organizations' own policies stay theirs. It is recorded in the notification audit (`policy` entity) with source `console`, the operator and the reason. `GET /v1/console/notification-policy` also returns `default`, the platform default itself.

The same 5-second check applies integrations: every replica also watches `provider_config_changes` (tests excluded), rebuilds the notification providers from the environment's items with the console values over them, and swaps them in whole; a delivery in progress finishes with the providers it loaded, and the replaced ones stop a minute later. It logs `provider configuration applied` with the items in effect. A combination that does not build is logged and the previous providers stay.

## Applying settings

Every replica checks `runtime_setting_changes` every 5 seconds (row count and latest ID). When it changed, the replica reads all console values and applies them over its environment configuration, then logs `runtime settings applied` with the names of the console values.

- Realtime limits replace the broker's limits atomically. New connections and the next handshake use them; open connections keep the command rate they started with.
- `visitor.ip_capture` switches IP capture for the next conversation.
- GeoIP settings restart the updater only when the resulting configuration changed. Loaded databases stay in use during the restart. With no sources, only stored copies are loaded.
- `metrics.tenant_labels` is read at each scrape.
- A stored value that no longer passes validation, or a secret that cannot be opened with the current key, is skipped and logged as an error; the replica keeps its environment value for that setting.

## Settings catalog

| Name | Type | Limits | Environment | Applies to |
|---|---|---|---|---|
| `realtime.max_user_connections` | integer | 1–1000 | `IM_REALTIME_MAX_USER_CONNECTIONS` | New connections |
| `realtime.command_rate` | number | 0.1–1000 | `IM_REALTIME_COMMAND_RATE` | New connections |
| `realtime.command_burst` | integer | 1–10000 | `IM_REALTIME_COMMAND_BURST` | New connections |
| `realtime.handshakes_per_minute` | integer | 1–100000 | `IM_REALTIME_HANDSHAKES_PER_MINUTE` | Next handshake |
| `visitor.ip_capture` | boolean | — | `IM_VISITOR_IP` | New conversations |
| `geoip.sources` | list | `geolite2`, `ip2location`, `dbip`, `ip2region` | `IM_GEOIP_SOURCES` | Updater restarts |
| `geoip.update_interval` | duration | 1h–744h | `IM_GEOIP_UPDATE_INTERVAL` | Updater restarts |
| `geoip.maxmind_account_id` | text | 1–20 digits | `IM_GEOIP_MAXMIND_ACCOUNT_ID` | Updater restarts |
| `geoip.maxmind_license_key` | secret | 1–64 characters | `IM_GEOIP_MAXMIND_LICENSE_KEY` | Updater restarts |
| `geoip.ip2location_token` | secret | 1–128 characters | `IM_GEOIP_IP2LOCATION_TOKEN` | Updater restarts |
| `geoip.url.geolite2`, `.ip2location`, `.dbip`, `.ip2region_v4`, `.ip2region_v6` | URL | http or https, at most 2048 characters, or empty | `IM_GEOIP_URL_*` | Updater restarts |
| `metrics.tenant_labels` | boolean | — | `IM_METRICS_TENANT_LABELS` | Next scrape |

- Downloads still need `IM_GEOIP_DIR`, because the directory is deployment configuration.
- Secrets are sealed with AES-256-GCM. The key comes from `IM_SETTINGS_KEY` (32 bytes, base64), and the setting name is the additional data.

## Notification records

`/console/notifications` shows the records of the notification module ([notifications.md](notifications.md)) read only, in five tabs: business notifications, deliveries, audit, usage and policy (below). Administrators see their own organization; operators pick any organization or "All organizations" with the same picker as the live dashboard. Parent administrators do not see their children's records, because records name people.

| Dimension | Decision |
|---|---|
| Evidence | `GET /v1/console/notifications`, `/notifications/{id}`, `/notification-deliveries`, `/notification-deliveries/{id}`, `/notification-audit` and `/notification-usage` (`internal/support/notifications.go`, `internal/support/notify_channels.go`, `internal/notify/records.go`, tag "Notifications" in `docs/openapi.json`). |
| Scope | Business notifications (time, category, client reference, app, priority, targets, deliveries per state); deliveries (time, source, channel, endpoint hint, routing, state, reason code, attempts, finished; routing is the target's position, the fallback step, and for SMS the provider, dialing prefix and parts, each shown when present); audit (time, source, entity, key, action, by, client IP, before and after). Usage: totals per channel and provider, then one row per UTC day, organization (all organizations only), channel, provider and dialing prefix, with accepted, delivered, failed and SMS parts. A notification opens its targets and their deliveries, with links to the deliveries tab filtered to the notification and to one person of it; a delivery opens its attempts (time, duration, outcome, HTTP status, reason, replica). Excluded: sending, cancelling or editing anything, notification content, a person filter control (the filter comes only from a notification's link), charts and export. |
| Rollout | None: the page appears for every administrator with the release. |
| Workflow | Read only. Filters and the open record are part of the address; a filter pushes a history entry, closing a drawer goes back up. A start date after the end date, or a usage range over 400 days, is refused on the page with a message and nothing is loaded. The notification and person filters show as chips that remove them. |
| Exceptions | Loading, load failure with Try again, an empty list ("no records yet", or "no records match" when filtered), a missing or expired record (404) in the drawer, and Load more failure keeping the loaded rows. Long keys and client references are clipped with the full text in a tooltip. |
| Audit | Reading is not recorded. The page shows the module's audit trail. |
| Deletion and retention | No deletion from the page. Rows expire under `notify.record_days`, `notify.im_record_days`, `notify.audit_days` and `notify.usage_days`. The same settings group also holds `notify.inbox_days` (in-app inbox items, not shown on this page) and `notify.address_hourly` (messages per address and channel per hour, not a retention period; deliveries over it show reason `rate_limited`). |
| Access control | The server scopes every call by the session: own organization for administrators, any slug or `*` for operators; another organization answers 404. The page sends `tenant` only for operators. |
| Calculations | `from` is local midnight of the start day and `to` local midnight after the end day, in the browser time zone named in the header and next to the dates, sent as UTC RFC 3339; the server's `to` is exclusive. Usage instead takes UTC days, both included: without dates the server's last 30 days; a lone end date sends the 30 days before it, a lone start date sends today (UTC) as the end. Usage totals sum the loaded rows per channel and provider. |
| Modes | List per tab and a view drawer. No create or edit. |
| Field dependencies | Each tab sends only its own filters: business `category`; deliveries `state`, `channel`, `source` (`im_message`, `im_call`, `business`), `notification` and `actor` (IDs); usage `channel`; audit `source` (`platform`, `user`, `console`, `worker`, `migration`) and `entity`. |
| State actions | None. |
| Validation | Dates are `YYYY-MM-DD`; a usage range covers at most 400 days; category is at most 64 characters; `notification` and `actor` are positive decimal IDs of up to 19 digits; select values outside the lists are dropped from the address. |
| Data model | None (no schema change). |
| Time audit | None. |
| Indexes | None (served by the module's indexes). |
| DDL | None. |
| Localization | zh-CN, en-US and ms-MY. States, channels (`apns`, `pushkit`, `fcm`, `sms`, `email`, `whatsapp`, `inbox`), sources, entities (including `template` and `suppression`), kinds and priorities have labels; an unknown value shows its raw code. Reasons always show the raw code. |
| Configuration | None. |
| States | Delivery states `queued`, `accepted`, `delivered`, `rejected`, `invalid_endpoint`, `expired`, `skipped`, `canceled`; attempt outcomes add `retry`. |
| Core workflow impact | None. |
| Existing data impact | None. |
| Provider dependencies | None. |
| Compatibility | Compatible. The `whatsapp` and `inbox` channel filters need a server that accepts them. |
| Conflicts | None. |
| Testability | `test/routes.mjs` (addresses and per-tab filters), `test/sdk.mjs` (endpoints), and a browser run against mocked responses: row click opens the drawer, closing goes back, filters and Load more send the expected queries. |
| Acceptance traceability | No Figma designs; screenshots at 1440, 900 and 390 px in light and dark. |
| Responsive delivery | Desktop: tables. Tablet: wrapping filters, tables in labeled scroll containers. Phone: two-column filters, rows as cards (usage totals and days too), the drawer as a full-screen sheet. The endpoint shows only its last four characters, or the email domain. |
| Precision | Lists are newest first, 50 per page, and are not polled; reopening the tab or changing a filter reloads. Usage is one request of up to 2000 rows, newest day first; at 2000 rows the page says the list is cut and suggests a narrower range or a channel. |

### Sending policy

`/console/notifications/policy` shows the organization's sending policy read only ([notifications.md](notifications.md#policies)): quiet hours, the time zone for people whose device gave none, marketing notifications per person per UTC day for push, SMS, email and WhatsApp, SMS per organization per UTC day, and platform sends per minute. The business server sets the policy with `notify.policy` assertions (`POST /v1/platform/notification-policies`); the page says so and links to the Help center's notifications article.

An operator viewing the platform's own organization (no `tenant`) edits the platform default (D5 of [provider-config.md](provider-config.md)) at `/console/notifications/policy/edit` with `PUT /v1/console/notification-policy`: quiet hours on or off with start and end times (`HH:MM`, different), the time zone (a list of IANA zones, "Not set (UTC)", and a button for the zone the browser detects), marketing caps per channel (0–1000), SMS per day and sends per minute (0–10,000,000); an empty field means no limit. Save asks for a reason and a confirmation, and the change is recorded in the notification audit (`policy` entity, source `console`, with the reason). The editor starts from the platform default returned as `default`, so it is available whether or not that organization also has a policy of its own.

| Dimension | Decision |
|---|---|
| Evidence | `GET /v1/console/notification-policy` (`getNotificationPolicy`, `internal/support/notify_channels.go`; `PolicyView` `{own, effective, default}` of `notify.Policy`, `internal/notify/policy.go`). |
| Scope | One row per setting with its effective value and its source: "This organization" when `own` sets the field (per channel for marketing caps), else "Platform default". Operators edit the platform default from their own organization (above). Excluded: editing organizations' policies, history (the audit tab's `policy` entity has it). |
| Rollout | None. |
| Workflow | Read only; the organization picker reloads it. No days or filters: the address keeps only `tenant`. |
| Exceptions | Loading; load failure with Try again; no own policy (`own` absent): a notice that every value comes from the platform default, and the table; 404 (an organization that does not exist or is not the caller's): a notice instead of the table. "All organizations" has no single policy and the server refuses `*`, so the page asks the operator to choose an organization and sends nothing. |
| Audit | Reading is not recorded. Policy changes are audited by the module (`policy` entity). |
| Deletion and retention | None. |
| Access control | As the other tabs: own organization for administrators, any slug for operators; `tenant` is sent only by operators. |
| Calculations | Quiet hours are minutes after local midnight shown as `HH:MM–HH:MM`, with "(next day)" when the end is before the start; a field absent from `effective` shows "No limit" (quiet hours "None", time zone "Not set (UTC)"). |
| Modes | View; for operators on their own organization without an own policy, edit of the platform default. |
| Field dependencies | Effective values come from the server's merge of own over default; the page only compares `own` to mark the source. The editor starts from the effective values. |
| State actions | Edit the default: Save → confirm → saved notice; Cancel returns to the view. A 400 shows the server's message. |
| Validation | Editor: times required and different when quiet hours are on; whole numbers within the bounds above. |
| Data model | None. |
| Time audit | None. |
| Indexes | None. |
| DDL | None. |
| Localization | zh-CN, en-US and ms-MY with the same keys; the time zone shows its IANA name. |
| Configuration | The policy itself, set by the business server; no console configuration. |
| States | Inherited or own per field; no limit when absent from both. |
| Core workflow impact | None. |
| Existing data impact | None. |
| Provider dependencies | None. |
| Compatibility | Needs a server with `getNotificationPolicy`; an older server answers 404 and the page shows the not-found notice. |
| Conflicts | None. |
| Testability | `test/routes.mjs` (address and dropped filters), `test/sdk.mjs` (endpoint), and a browser run against mocked responses for own, inherited-only, 404, failure and "All organizations". |
| Acceptance traceability | No Figma designs; screenshots at 1440, 900 and 390 px in light and dark, and in zh-CN and ms-MY. |
| Responsive delivery | Desktop and tablet: a three-column table. Phone: one card per setting. |
| Precision | One request per visit or organization change; not polled. |

## Integrations

`/console/integrations` (operators only) edits the notification providers of phase C1 of [provider-config.md](provider-config.md) through the API above. Tabs: Push apps (`/console/integrations`), SMS, SMS routes, Email, WhatsApp (`/console/integrations/{sms|routes|email|whatsapp}`) and Changes (`/console/integrations/changes?kind=`). An item opens in a drawer at `/console/integrations/{tab}/{name}` (`new` adds a push app or SMS provider; the single kinds have only `default`), and its test in a dialog over the drawer at `…/{name}/test`. Storage, mailboxes and calls (C2–C4) are not shown yet.

| Dimension | Decision |
|---|---|
| Evidence | `listIntegrations`, `putIntegration`, `resetIntegration`, `testIntegration`, `listIntegrationChanges` (`internal/support/integrations.go`, `internal/providers/store.go`); document fields and checks of `internal/notify/{config,providers,messaging}.go`. |
| Scope | Included: list per kind with source, disabled state and problem; add, edit, disable, enable, reset or remove with a reason; test with unsaved values; change history. Excluded: C2–C4 kinds, per-organization accounts, `IM_SETTINGS_KEY` and `IM_CONSOLE_LOCK` (deployment configuration). |
| Rollout | None; without console values nothing changes. |
| Workflow | Item: absent → saved (console) → disabled ↔ enabled → reset (back to the environment) or removed (no environment value). Save and reset need a reason and a confirm step. A stale revision (409) reloads the list, keeps the input and asks to save again; a refused document (422) shows the server's reason in the drawer. |
| Exceptions | Loading; load failure with the stale-data notice; no items ("Not configured" with Configure for single kinds); `editable: false`: a banner "set IM_SETTINGS_KEY", forms read-only, tests allowed; a locked kind: a banner naming `IM_CONSOLE_LOCK`, read-only, tests allowed; `problem: unreadable`: a badge and a notice to enter every secret again; an unknown item in the address: a not-found notice in the drawer; SMS providers without routes: a notice that SMS is not sent yet. |
| Audit | Saves, disables, resets and tests are recorded by the server; the Changes tab lists them with item, action, test outcome, operator, reason and the documents with secrets as `***`. |
| Deletion and retention | Reset and remove delete the console value; change rows are kept. |
| Access control | Operators only (the view is not created for other administrators; the server answers 403). Secrets are never returned or shown. |
| Calculations | None. |
| Modes | List (Edit or View, Test), create (push apps and SMS providers: name field), edit, view (read-only states). Test dialog: push channel (`apns`, `pushkit` when PushKit is on, `fcm`) and device token; phone number, template code or name, variables (`name=value`, comma-separated) and, for WhatsApp, the template language; email address and subject; text; optional reason. |
| Field dependencies | Push: APNs (key, key ID, team ID, topic, PushKit, sandbox) and FCM (project ID, service account) each behind a switch, at least one on. SMS: type `aliyun` (AccessKey ID and secret, signature) or `onewaysms` (username, password, sender ID, prefix), optional endpoint. Routes: rows of prefix → saved, enabled SMS provider, `*` required. Email: URL, token, from, Message-ID domain, public URL. SMS providers and the email gateway show their delivery report URL with Copy, where to paste it, and Rotate key (reason and confirmation; the old URL stops working at once); a new item shows it after the first save. WhatsApp: phone number ID, access token, app secret, verify token, optional API version and endpoint. An environment push app that reads its key from a file shows the path and asks for the file, since console documents carry key content. |
| State actions | Secrets show Set or Not set with Replace (and Clear for optional secrets; every C1 secret is required); a sent `{"set": true}` keeps the stored value. Key fields read a `.p8` or JSON file (at most 64 KB) into the document without displaying it, or take pasted text. The Enabled switch saves the item disabled or enabled. Reset is offered when the source is the console: "Reset to environment value" when the environment has the item, else "Remove". |
| Validation | Names `^[a-z][a-z0-9_-]{0,63}$`, unique per kind; secrets with their minimum lengths (32 for the gateway token and app secret; 16 for the verify token), no control characters; JSON service accounts must parse; route prefixes `*` or 1–8 digits without a leading 0, unique, each with a provider, `*` present; reason 1–200 characters. The server checks the whole configuration again. |
| Data model | None in the browser; see provider-config.md. |
| Time audit | `updated_at` of console items is shown. |
| Indexes | None. |
| DDL | None. |
| Localization | zh-CN, en-US and ms-MY with the same keys; field names also show their JSON key. |
| Configuration | `IM_SETTINGS_KEY` and `IM_CONSOLE_LOCK` decide the read-only states. |
| States | Source console or environment, "Also in environment", disabled, unreadable, locked, new. |
| Core workflow impact | Saved items apply on every replica within 5 seconds (server). |
| Existing data impact | None. |
| Provider dependencies | Tests reach the real provider. |
| Compatibility | Needs a server with the integration endpoints; an older server answers 404 and the page shows the load failure. |
| Conflicts | Two operators: the revision check refuses the later save. |
| Testability | `test/routes.mjs` (addresses, invalid names and tabs), `test/sdk.mjs` (endpoints), and screenshots against mocked responses: each tab, editors, a 422 reason, a route error, the confirm step, a test result, `editable: false` and a locked kind. |
| Acceptance traceability | No Figma designs; screenshots at 1440, 900 and 390 px in light and dark, and zh-CN and ms-MY at 1440 and 390 px. |
| Responsive delivery | Desktop and tablet: rows with Edit and Test, a 560 px drawer. Phone: rows wrap with full-width actions; the drawer and the test dialog are full-screen sheets with the actions pinned at the bottom. |
| Precision | One request per visit; not polled. |

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | Existing data: `conversations` (`first_assigned_at`, `first_response_at`, `first_response_due_at`, `closed_at`, `queue_id`, `agent_id`), `actors.capacity`, `agent_presence`, the realtime presence and survey, the Monitor probes, outbox sampling, and the GeoIP feed state files. Message rates need new Redis counters, because `messages` has no time index. |
| Scope | See Scope. |
| Rollout | The console is served with the Web client. The operator role belongs to the setup organization or the first top-level `platform` organization, unless `IM_OPERATOR_TENANT` names another. Settings start empty, so behavior is unchanged until an operator edits a setting. |
| Workflow | Per setting: unset → console value (PUT) → changed (PUT) → unset (DELETE). A stale revision gives 409, and the page reloads the setting and keeps the operator's input. Invalid input gives 422 with the field message. |
| Exceptions | Without Redis, `users` and the message figures are absent and the page shows "Realtime unavailable". When a survey replica times out, it is omitted and the page shows "partial". When a dependency probe fails, it shows as down. When polling fails, the last data stays with a "stale since" time. |
| Audit | Every PUT and DELETE writes a `runtime_setting_changes` row in the same transaction: name, old and new value (secrets masked), reason, time, operator ID and login. Rows are never edited. |
| Deletion and retention | Settings rows are physically deleted on reset. Change rows are kept indefinitely. Redis message counters expire after 2 minutes (per second), 25 hours (per minute), and 26 hours (per hour). Per-minute gauge hashes expire after 25 hours. |
| Access control | See Roles. Tenant admins are limited to their own tenant on the server; any other `tenant` parameter returns 403. Survey results are filtered by tenant prefix. |
| Calculations | Wait time = now − `created_at` for unassigned open conversations. Active age = now − `first_assigned_at` (or `created_at` when null) for assigned open conversations. 24-hour duration = `closed_at` − `created_at` for conversations closed in the window. First response = `first_response_at` − `created_at` for conversations created in the window that were answered. A breach is `first_response_due_at` < (`first_response_at`, else `closed_at`, else now) for conversations created in the window. Messages per second = sum of the last 10 complete seconds ÷ 10. The minute and hour series end with the current, incomplete period. Load = active ÷ capacity of enabled agents. Averages are rounded to whole seconds. |
| Modes | Dashboard: view only. Settings: list, edit inline per row (Save and Reset with a required reason of 1–200 characters), view the change history. |
| Field dependencies | Secret settings need `IM_SETTINGS_KEY`. GeoIP settings take effect only with `IM_GEOIP_DIR`. When `visitor.ip_capture` is off, no IP is stored and no location is looked up. |
| State actions | Save and Reset require a reason and confirm in place. Failures show the server message next to the row. A change can be reversed by another change, and the history is kept. |
| Validation | As in the catalog. The reason is 1–200 characters without control characters. Durations use Go syntax (`24h`, `90m`). Lists are de-duplicated and lowercased. The `tenant` query is a slug or `*`. `q` is at most 64 characters. |
| Data model | `runtime_settings`: `name VARCHAR(64) ascii PK`, `value JSON NOT NULL` (a sealed secret is `{"sealed": "<base64>"}`), `updated_at DATETIME(6) NOT NULL`, `updated_by BIGINT NOT NULL DEFAULT 0`. `runtime_setting_changes`: `id BIGINT PK`, `name VARCHAR(64) ascii NOT NULL`, `old_value JSON NULL`, `new_value JSON NULL`, `reason VARCHAR(200) NOT NULL`, `changed_at DATETIME(6) NOT NULL`, `changed_by BIGINT NOT NULL DEFAULT 0`, `changed_by_login VARCHAR(64) NOT NULL DEFAULT ''`. |
| Time audit | `updated_at`/`updated_by` and `changed_at`/`changed_by`. |
| Indexes | `runtime_setting_changes (name, changed_at, id)` for the revision check and per-setting history. The primary key serves the paged list. Open conversations and the 24-hour closed figures use the new index `conversations (tenant_id, closed_at)`; the 24-hour opened figures use the existing `conversation_report (tenant_id, created_at, queue_id)`. |
| DDL | The baseline schema (`00001_schema.sql`) has both tables and the `closed_at` index. |
| Localization | All console copy is in zh-CN, en-US and ms-MY. Numbers and times use `Intl` in the viewer's language. Times show the browser time zone, with the zone named in the page header. |
| Configuration | `IM_OPERATOR_TENANT` (slug), `IM_SETTINGS_KEY` (base64 32 bytes), plus the catalog above. |
| States | Loading skeleton, empty tenant ("No conversations yet"), no access, realtime unavailable, partial survey, stale data, and settings without a key. |
| Core workflow impact | Message creation also increments Redis counters after commit, in the background with a 2-second timeout; a failure there is logged at debug level and never fails the message. Replayed requests (same request key) are not counted. Realtime limits and GeoIP become reconfigurable at runtime. |
| Existing data impact | The baseline schema (`00001_schema.sql`) has tables and an index. Message rates start at zero after deployment. |
| Provider dependencies | MySQL and Redis (existing). |
| Compatibility | Compatible. Environment variables keep working as the fallback. |
| Conflicts | Two operators editing one setting: the revision check rejects the later save. Environment values are overridden by console values, and the page shows the source so this is visible. |
| Testability | Go: role checks, live figures from seeded conversations and agents, message counters, overview, settings validation, sealing, revisions, audit, reload callbacks, and two-replica propagation through Redis. Web: SDK endpoint tests. Browser: the operator and tenant admin views, editing a setting, and the audit entry. |
| Acceptance traceability | Each Scope item maps to a console section and to the tests above. There are no Figma designs; the layout follows the responsive contract below. |
| Responsive delivery | Desktop ≥1200px: a left navigation, a 4-column figure grid, and tables. Tablet 768–1199px: collapsible navigation, a 2-column grid, and tables in labeled scroll containers. Phone <768px: a navigation drawer, one column, figure cards, agent and tenant rows as cards, and settings as stacked forms. Touch targets are at least 44px. There is no page-level horizontal scroll. |
| Precision | Live figures are point-in-time reads polled every 5 seconds. Survey counts can miss a replica that does not answer within 3 seconds. Message rates count messages created through the API, including system messages. |
