# Zero-configuration tenancy

[简体中文](zero-config.zh-CN.md)

On 2026-12-09 the user asked:

- why each merchant needs an entry in `IM_REQUESTER_CONFIG`, when a platform may have 10,000 merchants;
- for everything that can be automatic to be automatic, and the simplest possible setup;
- for configuration limited to the database, storage, Agora keys and similar infrastructure, with every other parameter defaulted and optional;
- for users, merchants, the platform and sessions to be managed automatically, with no cold-start configuration or bulk initialization.

This page defines what an operator still configures, and how tenants, staff and requesters come into being without anyone registering them.

## Evidence: what a deployment needs today

| Item today | Per | What a person does | Problem |
|---|---|---|---|
| `7link-im provision <slug> <name>` | Tenant | Runs a CLI command for each merchant | 10,000 merchants means 10,000 commands |
| `IM_REQUESTER_CONFIG` file: one secret per tenant, `merchant_tenants` links, `require_routed_requesters` | Tenant | Edits a JSON file, distributes it to every replica, restarts | Secrets for every merchant in a file; a restart for each new merchant; a 64 KB file limit |
| `queue_id` in sessions and links | Queue | Copies a generated ID from the console into the integrating backend | The backend must know IM-internal IDs |
| `7link-im bootstrap-admin` with `IM_BOOTSTRAP_PASSWORD` | Tenant | Creates the first admin by CLI | One CLI run per tenant, then invitations and passwords for every staff member |
| Staff logins and passwords, invitations | Staff member | Admins invite every agent | Merchant staff already have accounts in the platform |
| `IM_OPERATOR_TENANT` | Deployment | Names the operator tenant | One more variable |
| `IM_SETTINGS_KEY` | Deployment | Generates a 32-byte key | One more secret, needed before any secret setting can be saved |
| `IM_RTC_CONFIG` `tenants` map | Tenant | Lists each tenant that may call | Voice is off for every new merchant until the file changes |
| `7link-im migrate` | Release | Runs migrations before deploying | A manual step on every upgrade |

## Decision

One secret connects the platform backend to IM. With it, the backend names tenants, queues, staff and requesters by its own identifiers, and IM creates whatever does not exist yet, on first use.

```mermaid
sequenceDiagram
  autonumber
  participant SB as Platform backend (Spring Boot)
  participant IM as 7link-IM
  participant DB as MySQL
  SB->>IM: POST /v1/platform/requester-sessions<br/>Bearer IM_PLATFORM_KEY<br/>{tenant: "shop-7", tenant_name: "Kedai 7", queue: "After-sales", kind, subject, …}
  IM->>DB: tenant shop-7 missing → create it with a default queue
  IM->>DB: queue "After-sales" missing → create it
  IM->>DB: requester identity → create or update
  IM-->>SB: {token, expires_at}
  SB->>IM: POST /v1/platform/staff-sessions<br/>{tenant: "shop-7", subject: "member-23", name, role: "admin"}
  IM->>DB: staff identity missing → create an agent account
  IM-->>SB: {token, expires_at}
```

### What is configured

| Kind | Variables | Required |
|---|---|---|
| Database | `IM_MYSQL_DSN`, optional `IM_MYSQL_TLS_CA_FILE` | Yes |
| Platform connection | `IM_PLATFORM_KEY` (32 or more characters, shared with the platform backend) | Yes, to integrate a platform |
| Realtime | `IM_REDIS_URL` | For more than one replica |
| Storage | `IM_S3_ENDPOINT`, `IM_S3_BUCKET`, `IM_S3_ACCESS_KEY`, `IM_S3_SECRET_KEY` (`IM_S3_REGION`, `IM_S3_SESSION_TOKEN` optional) | For attachments and archiving |
| Voice | `IM_AGORA_APP_ID`, `IM_AGORA_APP_CERTIFICATE` | For calls |
| Push | `IM_PUSH_CONFIG` (APNs key, FCM credentials) | For mobile alerts |
| Email | `IM_MAIL_CONFIG` (gateway URL and tokens) | For the email channel |

Everything else is a runtime setting with a default, changed in the console when needed. Nothing is per tenant in the environment.

### What becomes automatic

1. **Migrations run at start-up.** Each replica runs pending migrations under the goose lock before it serves; the others wait. `7link-im migrate` stays available but is no longer a deployment step.
2. **The platform tenant exists from the first start.** Slug `platform`, created if missing. Its admins are operators; `IM_OPERATOR_TENANT` is no longer needed and, when set, still wins.
3. **Merchant tenants are created on first use.** Any platform call that names a tenant slug creates it if missing, with the given `tenant_name` (or the slug) and a default queue. A later call with a different `tenant_name` renames it. Every such tenant belongs to the platform tenant.
4. **Queues are named, not numbered.** Platform calls take `queue: "<name>"`. A missing queue is created in that tenant. `queue_id` stays accepted.
5. **Staff come from the platform's single sign-on.** `POST /v1/platform/staff-sessions {tenant, subject, name, role, queues}` creates or updates a staff account keyed by the platform's member ID and returns a session. `role` is `agent` or `admin`; `queues` lists queue names to join. No passwords, no invitations. The platform opens the workbench with the token in the `#staff=` fragment.
6. **Revocation follows the platform.** `POST /v1/platform/staff-sessions/revoke {tenant, subject}` disables the account and disconnects it on every replica. Requester revocation is unchanged.
7. **Merchants reach platform support without links.** Every tenant created through the platform is linked to it; the shop is the tenant slug and the display name is the tenant name. Agents of any merchant see **Contact platform support**. The platform's queue for merchants is the runtime setting `platform.merchant_queue` (default: the platform's default queue).
8. **Voice is on for every tenant when Agora keys are set.** The console can turn it off per tenant. `IM_RTC_CONFIG` stays readable for multiple providers or versions.
9. **The settings encryption key is derived.** HKDF-SHA256 of `IM_PLATFORM_KEY` with the label `7link-im settings v1`. `IM_SETTINGS_KEY`, when set, still wins. Rotating the platform key re-encrypts stored secrets on the first start that has both `IM_PLATFORM_KEY` and `IM_PLATFORM_KEY_PREVIOUS`.
10. **Defaults everywhere else.** `IM_REDIS_PREFIX` defaults to `7link-im`; listen address, realtime limits, queue and archive settings already default.

### Without a platform backend

A deployment that only uses the guest channel needs no platform key. On the first start with no admin anywhere, the console shows a one-time setup form on `127.0.0.1` only: name the first admin and set a password. The `bootstrap-admin` command stays for scripted installs.

## Scope

Included:

1. Platform API: `POST /v1/platform/requester-sessions`, `POST /v1/platform/requester-sessions/revoke`, `POST /v1/platform/staff-sessions`, `POST /v1/platform/staff-sessions/revoke`, `GET /v1/platform/tenants` (paged, for reconciliation), `PATCH /v1/platform/tenants/{slug}` (`name`, `disabled`). All take `Authorization: Bearer IM_PLATFORM_KEY`, rate-limited per replica.
2. Lazy creation of tenants, default queues, named queues, requester identities and staff identities, each idempotent under concurrent first calls.
3. Workbench sign-in from a `#staff=` fragment; the sign-in form stays for password accounts.
4. Start-up migrations, the platform tenant, derived settings key, default Agora routing, `platform.merchant_queue`.
5. Local first-admin form when no admin exists and no platform key is set.
6. Spring Boot guide, help center, READMEs and the API reference rewritten around the platform key; the per-tenant file documented only as legacy.

Excluded:

- Several platforms in one deployment. One deployment serves one platform and its merchants.
- Billing, plans and per-tenant quotas.
- Moving existing tenants from `IM_REQUESTER_CONFIG` automatically: both keep working (see Compatibility).

## Workflow

| State | Entered by | Leaves by |
|---|---|---|
| Tenant: absent | — | First platform call naming it → active |
| Tenant: active | Creation, or `PATCH disabled=false` | `PATCH disabled=true` → disabled |
| Tenant: disabled | `PATCH disabled=true` | `PATCH disabled=false` → active |
| Staff: absent | — | First staff session → active |
| Staff: active | Staff session | Staff revoke → disabled |
| Staff: disabled | Staff revoke | A new staff session from the platform → active again |

Invalid transitions:

- A session for a disabled tenant: 403; nothing is created.
- The platform tenant cannot be disabled or renamed through the API.
- A staff session naming the platform tenant requires the platform's own staff; merchants are never admins of the platform tenant (the backend decides; IM only accepts the call).

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | See Evidence: nine manual steps today, three of them per tenant. |
| Scope | See Scope. |
| Rollout | One release. Existing deployments keep `IM_REQUESTER_CONFIG`, staff passwords and `IM_SETTINGS_KEY`; setting `IM_PLATFORM_KEY` enables the platform API alongside them. |
| Workflow | See Workflow. |
| Exceptions | Wrong key: 401. Invalid slug or name: 400 with the field. Disabled tenant: 403. Two first calls at once: the unique keys on slug, queue name and subject make one insert win and the other read it. Migration lock held by a crashed replica: goose's lock expires and the next start continues. |
| Audit | `tenants.created_at/created_by` (0 = platform API), `disabled_at/disabled_by`. Staff identities keep `created_at/by`, `updated_at/by`, `disabled_at/by`. Platform calls are logged with tenant and subject, never the key. |
| Deletion and retention | No deletion through the API; disabling keeps data. Retention follows `archive.retention_months`. |
| Access control | The platform key can act in any tenant, which is what the per-tenant secrets together allow today. It never reaches browsers or apps. Staff tokens carry the tenant and role from the platform call. Operators are the platform tenant's admins. |
| Calculations | Settings key = HKDF-SHA256(IM_PLATFORM_KEY, salt empty, info "7link-im settings v1"), 32 bytes. |
| Modes | Platform mode (key set) and standalone mode (no key). Both may hold password accounts. |
| Field dependencies | `shop` for merchant requesters defaults to the tenant slug when omitted. `queues` on staff sessions only for `agent` and `admin`. |
| State actions | Disabling a tenant ends its sessions and refuses new ones; conversations stay readable to operators. |
| Validation | Slug `^[a-z0-9][a-z0-9-]{0,62}$`; tenant and queue names 1–160 characters; subject 1–128; role `agent`/`admin`; at most 20 queue names per call. |
| Data model | `tenants` gains `platform_tenant_id BIGINT NULL`, `created_by`, `disabled_at NULL`, `disabled_by`. New `staff_identities(tenant_id, subject_key BINARY(32), actor_id, subject VARCHAR(128), display_name VARCHAR(160), created_at, created_by, updated_at, updated_by, disabled_at NULL, disabled_by, PK (tenant_id, subject_key), UNIQUE (tenant_id, actor_id))`. `support_queues` gains `UNIQUE (tenant_id, name)` after duplicate names are suffixed. |
| Time audit | Every `xx_at` above has its `xx_by BIGINT NOT NULL DEFAULT 0`. |
| Indexes | `tenants_slug_uq` (exists), `support_queues (tenant_id, name)` new unique, `staff_identities` PK and actor unique. |
| DDL | New table plus `ADD COLUMN … , ALGORITHM=INSTANT` on `tenants`; the queue unique key is an online `ADD UNIQUE`, after an update that renames duplicates as "Name (2)". |
| Localization | Default queue name, setup form, workbench staff sign-in message, console tenant status, help center, in zh-CN, en-US and ms-MY. |
| Configuration | See "What is configured". New runtime setting `platform.merchant_queue`. Removed as requirements: `IM_REQUESTER_CONFIG`, `IM_OPERATOR_TENANT`, `IM_SETTINGS_KEY`, `IM_BOOTSTRAP_PASSWORD`, `IM_RTC_CONFIG` tenant map, `IM_REDIS_PREFIX`, the `migrate` and `provision` steps. |
| States | See Workflow. |
| Core workflow impact | Requester sessions gain a platform-key path. Staff gain SSO sessions. Merchant-to-platform support no longer needs links. |
| Existing data impact | Existing tenants are unchanged and not linked to the platform until a platform call names them. Duplicate queue names in a tenant are renamed with a suffix by the migration. |
| Provider dependencies | Agora keys from the environment instead of the RTC file. |
| Compatibility | `IM_REQUESTER_CONFIG`, per-tenant secrets, `queue_id`, passwords, invitations, `bootstrap-admin`, `provision`, `migrate`, `IM_OPERATOR_TENANT`, `IM_SETTINGS_KEY` and `IM_RTC_CONFIG` keep working. |
| Conflicts | A tenant named by both `IM_REQUESTER_CONFIG` and the platform key: both credentials work. A queue name equal to an existing queue: reused. |
| Testability | Go with MySQL: first call creates tenant, queue and identity; 50 concurrent first calls create exactly one of each; disabled tenant refuses; staff session creates, updates and revokes; merchant agents see platform support without links; settings key derivation and re-encryption; start-up migration with two replicas; legacy file still works. Browser: B2B2C test rewritten to use only the platform key. |
| Acceptance traceability | Each Scope item maps to a test above. |
| Responsive delivery | The setup form and staff sign-in reuse the existing sign-in layout. |
| Precision | None. |
