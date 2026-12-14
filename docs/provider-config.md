# Provider configuration in the console

[简体中文](provider-config.zh-CN.md)

Status: decisions D1–D8 confirmed by the user on 2026-12-14; C1 released in v2.2.0; C2–C4 pending (item 42, ADR-3).

## Requirement and decisions

The user asked on 2026-12-14 to configure SMS, email, push, S3 storage and the other providers on the web, "instead of editing a file and restarting every time".

| # | Question | Decision |
|---|---|---|
| D1 | Who configures | The platform operator only, one set for the whole platform. Tables keep a `tenant_id` column (0 today) so per-organization accounts can follow without a breaking migration. |
| D2 | Existing variables and files | Keep working; nothing breaks on upgrade. They are the starting value of each item (D7). |
| D3 | Switching S3 | Each stored file records which storage holds it. New uploads go to the active storage; old files stay readable from theirs. No bulk copy. |
| D4 | Release | Notifications shipped first as v2.1.0; this is the next release. |
| D5 | Sending policy | The operator edits the platform default policy in the console. Organizations keep setting theirs through `notify.policy`. |
| D6 | What stays outside the console | Database DSNs, Redis, `IM_SETTINGS_KEY`, listen addresses, `IM_OPERATOR_TENANT`, time zone, `IM_WEB`/`IM_API_DOCS`. The server needs them before it can read the database, or they change what the process is. |
| D7 | Precedence between a variable and a console value | **Console over environment**, the rule runtime settings already use (`internal/settings/store.go:194-202`): the variable or file is the starting value, a console edit overrides it, Reset returns to it. A deployment that must lock kinds lists them in `IM_CONSOLE_LOCK` (such as `push,storage`); those show read-only. User 2026-12-14. |
| D8 | Platform JWKS and catalog URLs | Stay in the environment: `IM_PLATFORM_JWKS_URL` switches the whole server into platform mode (setup code, guest sign-in, guest access), a deployment decision rather than a provider swap. User 2026-12-14. |

## Today

Every provider is read once at start and held in a plain field (inventory of 2026-12-14):

| Kind | Source today | Secrets | Obstacle to a live swap |
|---|---|---|---|
| Push apps (APNs, PushKit, FCM) | `IM_PUSH_CONFIG` file; key and credential files by path | Yes, in files | Plain map `notify.Service.apps`; the FCM token source is bound to the start-up context |
| SMS (Aliyun, OneWaySMS), routes | `IM_PUSH_CONFIG` `sms` | Yes | Plain fields `sms`, `smsRoutes`, `keys` |
| Email gateway (notifications) | `IM_PUSH_CONFIG` `email` | Yes | Plain field; the unsubscribe key is derived from its token, so a new token breaks every link already sent |
| WhatsApp | `IM_PUSH_CONFIG` `whatsapp` | Yes | Plain field |
| Support mailboxes (inbound and outbound) | `IM_MAIL_CONFIG` | Yes | The inbound route is registered only if mailboxes exist at start; `DeliverEmail` starts only with the file |
| S3 | `IM_S3_*` | Yes | Plain fields; cleanup and archive jobs start only with an endpoint at start; no storage column on any file row |
| Calls (Agora) | `IM_RTC_CONFIG` or `IM_AGORA_*` | Yes | Plain `*rtc.Registry`; calls in progress keep their provider |
| GeoIP | runtime settings | Two | Already live (`geoManager.Apply`) — the pattern to follow |

## Design

### Storage

Migration 00006 (00005 is published in v2.1.0 and locked).

| Table | Purpose | Key columns |
|---|---|---|
| `provider_configs` | One document per kind and name | Primary key `(tenant_id, kind, name)`; `kind` enum `push_app`, `sms`, `sms_routes`, `email`, `whatsapp`, `mailbox`, `storage`, `rtc`; `document` JSON with secret fields sealed one by one (AES-256-GCM, `IM_SETTINGS_KEY`, additional data `kind/name/field`); `disabled_at`; `revision`; `updated_at`, `updated_by` |
| `provider_config_changes` | Audit | `id`, kind, name, `old_document`, `new_document` (secrets as `***`), `reason`, `changed_at`, `changed_by`, `changed_by_login` |
| `object_storages` | Every storage ever used | `id`, `name`, endpoint, bucket, region, sealed keys, `active_at` (one active), `retired_at` |

`conversation_attachments`, `conversation_archives` and `object_deletions` gain `storage_id` (default 0 = the storage from `IM_S3_*`, so existing rows stay correct). Reads and deletes go to the row's storage; writes to the active one.

Files that push needs (APNs `.p8`, FCM service-account JSON) are uploaded in the console and stored sealed inside the document, not as paths. Paths in `IM_PUSH_CONFIG` keep working.

### Applying a change

- The settings watcher already polls `runtime_setting_changes` every 5 seconds on every replica. It also watches `provider_config_changes`, reloads the changed kinds, and builds new provider objects.
- Each consumer holds its providers in an `atomic.Pointer` and swaps it whole. A delivery or request in progress finishes with the object it started with.
- Jobs that start only with configuration today (`DeliverEmail`, `CleanAttachments`, `RunArchive`) always start and do nothing while unconfigured; the inbound mail route is always registered and answers 404 for unknown mailboxes.
- A queued delivery whose provider was removed ends as `channel_unconfigured`, as today.
- The unsubscribe key moves to a random secret stored sealed once (`notify.unsubscribe_key`), so changing the email gateway no longer breaks links. Links signed with the old derived key stay valid for 90 days.
- The FCM token source uses a background context owned by the provider object and stops with it.

### Console

A new operator page **Integrations** (`/console/integrations`), one tab per kind:

- A form per kind, with secret fields write-only (shown as "set" / "not set", replaced by typing a new value) and file pickers for `.p8` and JSON keys.
- Source badge per item: console, environment, default; "Reset" returns to the environment value (D7).
- **Test** button per item: push to a device token, SMS or WhatsApp to a number, an email, an S3 put/get/delete of a test object, an Agora token. The test result is shown and audited; nothing is saved by testing.
- Save asks for a reason, like runtime settings, and uses `revision` for concurrent edits.
- Change history per kind.
- The Notifications **Policy** tab becomes editable for the platform default (D5).

### API

| Method and path | Caller | Purpose |
|---|---|---|
| `GET /v1/console/integrations` | Operator admin | Every kind with its items, sources and revisions; secrets as `{set: true}` |
| `PUT /v1/console/integrations/{kind}/{name}` | Operator admin | Create or replace; body `{document, revision, reason}`; omitted secret fields keep their value |
| `DELETE /v1/console/integrations/{kind}/{name}` | Operator admin | Remove (or reset to the environment value) |
| `POST /v1/console/integrations/{kind}/{name}/test` | Operator admin | Run a test with the submitted (unsaved) document |
| `GET /v1/console/integrations/changes` | Operator admin | Audit, paged |
| `PUT /v1/console/notification-policy` | Operator admin | Platform default policy |

### C1 implementation notes

Where the implementation of C1 settled what the design left open or departed from it:

- `provider_configs.kind` also has `secret`, for values the server creates for itself: the unsubscribe key is the row `secret`/`notify.unsubscribe_key`, created on first start with `IM_SETTINGS_KEY` and never listed. Without `IM_SETTINGS_KEY` links stay signed with the key derived from the gateway token. Links signed with the derived key are accepted until 90 days after the row's `updated_at`.
- `provider_config_changes` has `tenant_id`, `action` (`save`, `disable`, `reset`, `test`) and `result` (a test's outcome and the end of the address). `revision` is the ID of the item's latest change other than a test, as for runtime settings; `provider_configs.revision` keeps the ID of the change that wrote the row.
- SMS is two kinds: `sms` per provider and `sms_routes` (`default`) with the routes. Providers saved before routes exist do not send.
- Each SMS provider and the email gateway has its own `callback_key`, a secret field. A console save without one, or with `""`, generates it (32 random bytes, base64url); `"callback_key": {"rotate": true}` replaces it, and the old URL stops working as soon as the replicas apply the change. The audit shows the key as `***`. `GET /v1/console/integrations` returns `report_path` for these items, the report URL path with the key, which the console prefixes with its origin for the operator to copy; other secrets stay redacted. An SMS report URL is `/v1/notification-callbacks/sms/{provider}/{key}` and matches only that provider's deliveries.
- `sms_routes` keeps an `IM_PUSH_CONFIG` shared `callback_key` (the v2.1.0 URLs `/v1/notification-callbacks/onewaysms/{key}` and `/aliyun/{key}`, now deprecated) when a console save leaves it out; the console no longer edits it. An environment provider without its own key needs the shared one.
- Disable and enable are the `disabled` flag of `PUT`; a disabled item is left out even when the environment has it.
- `IM_CONSOLE_LOCK` takes `push`, `sms` (with its routes), `sms_routes`, `email`, `whatsapp`, and already `mailbox`, `storage`, `rtc`. A locked kind answers 409 to saves and resets, and stored console values of it are ignored until the lock is lifted. Tests stay allowed.
- Console documents carry key content (`apns.key`, `fcm.credentials`) and refuse file paths, so the console cannot make the server read its own files.
- Replaced providers stop their background work (FCM token refresh, idle connections) one minute after the swap, longer than any provider call.

## Phases

| Phase | Scope |
|---|---|
| C1 | Tables, sealing, watcher, Integrations page frame; notification providers (push apps, SMS and routes, email gateway, WhatsApp); unsubscribe key; editable default policy |
| C2 | Support mailboxes (inbound and outbound) |
| C3 | Object storage with `storage_id`, switch and test |
| C4 | Calls (Agora); trusted proxy list as a runtime setting |

Each phase ships with its tests and acceptance; release after C1–C4 unless the user asks for an earlier cut.

## Review

| Dimension | Content |
|---|---|
| Evidence | `internal/settings/{catalog,store}.go`, `cmd/7link-im/{main,console,geoip}.go`, `internal/notify/{notify,providers}.go`, `internal/support/{inbound_email,outbound_email,attachments,archive,identity,platform,catalog}.go`, `internal/storage/objects.go`, `00001_schema.sql` |
| Scope | Included: the kinds above. Excluded: per-organization accounts (D1), platform URLs (D8), bootstrap (D6), key rotation of `IM_SETTINGS_KEY` |
| Rollout | Migration 00006; without console values everything behaves as v2.1.0 |
| Workflow | Item: absent → saved → disabled ↔ enabled → removed; storage: active → retired (readable) → removed only when no row references it |
| Exceptions | No `IM_SETTINGS_KEY`: the page is read-only with an explanation (409 on save). A test that fails: shown with the provider's error code, nothing saved. A document that does not decrypt: skipped, logged, shown as broken |
| Audit | `provider_config_changes` with reason and actor; secrets never logged |
| Access control | Operator administrators only; 403 for everyone else; secrets never returned |
| Validation | The same checks as the file loaders today (`notify.loadSMS` etc.): secrets of 32+ characters where required, https URLs except localhost, known routes |
| Field dependencies | SMS routes refer to existing SMS providers; one active storage; push app keys need their team/key IDs |
| State actions | Save, test, disable, enable, remove, reset; each audited |
| Localization | Page in zh-CN, en-US, ms-MY with the same keys |
| Data model | Above |
| Time audit | Every `xx_at` has `xx_by` |
| Indexes | Primary keys above; changes by `(kind, changed_at)` |
| Configuration | `IM_SETTINGS_KEY` required for console secrets; `IM_CONSOLE_LOCK` (D7) |
| Core workflow impact | Sending, mail and attachments read providers through atomic pointers |
| Existing data impact | `storage_id` 0 for existing rows |
| Provider dependencies | Unchanged |
| Compatibility | Compatible upgrade |
| Testability | Unit tests per kind (validation, sealing, swap under load with `-race`); MySQL tests: save on one service and see it applied on a second one through the watcher; S3 switch with old and new files readable; console page screenshots at 1440, 900 and 390 px |
| Responsive delivery | Forms stack on phones; tables become cards |
