# Zero-configuration tenancy

[简体中文](zero-config.zh-CN.md)

On 2026-12-09 the user asked:

- why each merchant needs an entry in `IM_REQUESTER_CONFIG`, when a platform may have 10,000 merchants;
- for everything that can be automatic to be automatic, and the simplest possible setup;
- for configuration limited to the database, storage, Agora keys and similar infrastructure, with every other parameter defaulted and optional;
- for users, merchants, the platform and sessions to be managed automatically, with no cold-start configuration or bulk initialization.

Decisions confirmed the same day:

1. **Trust.** No shared secret. The platform signs short-lived assertions with its private key; IM verifies them with the public keys at the platform's JWKS URL, the way enterprise single sign-on (OIDC) works.
2. **Tenants** are created automatically the first time an assertion names them. Their identifiers are usually snowflake IDs.
3. **Staff** sign in through the platform; they have no IM password.
4. **One deployment serves one platform**, but organization types are open: platform, merchant, agency, property management office and any future type, in a hierarchy of any depth. Staff positions are open too.
5. **Standalone use** gets a one-time local setup form for the first administrator.
6. **Parent organizations** see their direct children's statistics, never their conversations.

## Evidence: what a deployment needs today

| Item today | Per | What a person does | Problem |
|---|---|---|---|
| `7link-im provision <slug> <name>` | Tenant | Runs a CLI command for each merchant | 10,000 merchants means 10,000 commands |
| `IM_REQUESTER_CONFIG` file: one secret per tenant, `merchant_tenants` links | Tenant | Edits a JSON file, distributes it to every replica, restarts | Secrets for every merchant in a file; a restart per merchant; a 64 KB limit; a leak of the file or of any request exposes the secret |
| `queue_id` in sessions | Queue | Copies a generated ID into the integrating backend | The backend must know IM-internal IDs |
| `bootstrap-admin` with `IM_BOOTSTRAP_PASSWORD`, then invitations and passwords | Tenant, staff member | Creates the first admin by CLI and invites every agent | Merchant staff already have accounts in the platform |
| `requester kind` limited to `customer` and `merchant` | — | — | Agencies, property offices and residents cannot be told apart |
| `IM_OPERATOR_TENANT` | Deployment | Names the operator tenant | One more variable |
| `IM_RTC_CONFIG` `tenants` map | Tenant | Lists each tenant that may call | Voice is off for every new merchant until the file changes |
| `7link-im migrate` | Release | Runs migrations before deploying | A manual step on every upgrade |

## Decision

### What is configured

| Kind | Variables | Required |
|---|---|---|
| Database | `IM_MYSQL_DSN`, optional `IM_MYSQL_TLS_CA_FILE` | Yes |
| Platform | `IM_PLATFORM_JWKS_URL`: the HTTPS address of the platform's public keys | To integrate a platform |
| Realtime | `IM_REDIS_URL` | For more than one replica |
| Storage | `IM_S3_ENDPOINT`, `IM_S3_BUCKET`, `IM_S3_ACCESS_KEY`, `IM_S3_SECRET_KEY` | For attachments and archiving |
| Voice | `IM_AGORA_APP_ID`, `IM_AGORA_APP_CERTIFICATE` | For calls |
| Push | `IM_PUSH_CONFIG` | For mobile alerts |
| Email | `IM_MAIL_CONFIG` | For the email channel |

Everything else has a default. `IM_SETTINGS_KEY` stays optional: without it, secret runtime settings are read from the environment, as today.

### Assertions

The platform backend creates a JWT for each call, signed with its private key (RS256, ES256 or EdDSA), and posts it to IM. Nothing secret travels: an assertion is valid for at most 5 minutes, names its audience, and is accepted once.

```mermaid
sequenceDiagram
  autonumber
  participant SB as Platform backend
  participant J as Platform JWKS URL
  participant IM as 7link-IM
  participant DB as MySQL
  SB->>SB: sign assertion with the private key<br/>{act: requester, tenant: {id, name, type, parent}, sub, kind, queue}
  SB->>IM: POST /v1/platform/sessions {assertion}
  IM->>J: fetch public keys (cached, refreshed on an unknown key ID)
  IM->>IM: verify signature, audience, expiry, single use
  IM->>DB: create missing tenants up the chain, queue, identity
  IM-->>SB: {token, expires_at, handoff: {code, expires_at}}
  SB-->>SB: hand the one-time code to the browser (#handoff=code), or the token to an SDK
```

Claims every assertion carries:

| Claim | Meaning |
|---|---|
| `aud` | `7link-im` |
| `iat`, `exp` | Issued and expiry times; `exp − iat` at most 300 seconds |
| `jti` | Unique ID, 8–128 characters; a replay is refused |
| `act` | `requester`, `staff`, `revoke` or `tenant` |
| `tenant` | `{id, name, type, parent}`; `parent` is the same shape, to any depth |

| `act` | Further claims | Effect |
|---|---|---|
| `requester` | `sub`, `kind` (label such as `customer`, `resident`), `name`, `org` (the organization the person speaks for), `attributes`, `queue` (name) | Requester session, 1 hour |
| `staff` | `sub`, `name`, `role` (`agent` or `admin`), `position` (label such as `客服`, `物业管家`), `queues` (names) | Staff session, 8 hours; opens the workbench (`/#handoff=<code>`) or, for administrators, the console (`/console.html#handoff=<code>`) |
| `revoke` | `target` (`requester` or `staff`), `sub`, `org` | Ends the identity's sessions and connections; a staff member is disabled until the next `staff` assertion. A staff member disabled by an IM administrator stays disabled. |
| `tenant` | `disabled` (true or false) | Disables or restores the tenant; a disabled tenant blocks every organization beneath it, at any depth |

### What becomes automatic

1. **Migrations run at start-up** under the existing MySQL migration lock. `7link-im migrate` stays available; `IM_AUTO_MIGRATE=off` turns the start-up run off where the service account may not change the schema.
2. **Organizations are created on first use**, together with every missing ancestor in `tenant.parent`. A later assertion with another name, type or parent updates them; an omitted name, type or parent keeps the stored value, and a new organization without a name is named by its ID. A parent chain that would make a cycle is refused. Requesters sent without `queue` wait in the organization's shared pool, which every agent sees, as today.
3. **Queues are named.** A missing queue is created in that tenant. `queue_id` stays accepted on the old path.
4. **Staff come from the platform.** The first `staff` assertion creates the account; later ones update the name, role, position and, when `queues` is present, set the queue memberships to exactly that list.
5. **Contacting the parent is automatic.** Staff of any organization with a parent see **Contact {parent name}** in the workbench. They reach the parent's shared pool as a requester whose kind is their organization's type and whose organization is their own. A link in `IM_REQUESTER_CONFIG` still takes precedence.
6. **Operators** are the administrators of one organization: the first top-level organization (no parent) an assertion declares with type `platform`, or the setup form's organization. Nothing is inferred from an organization's place in the tree otherwise. `IM_OPERATOR_TENANT`, when set, names it explicitly.
7. **Parent administrators** open the console for any direct child: queues, waits, agents and trends, never message text.
8. **Voice** is on for every tenant when `IM_AGORA_APP_ID` and `IM_AGORA_APP_CERTIFICATE` are set. `IM_RTC_CONFIG` still overrides, for several providers or versions.

### Without a platform

With no `IM_PLATFORM_JWKS_URL` and no administrator in the database, `/console.html` offers a one-time form: organization name and ID, administrator login and password. Every replica prints the same 12-character setup code in its log at start-up (`setup_code`); the form always asks for it, from the server itself as well. The form and the code disappear once an administrator exists. `bootstrap-admin` stays for scripted installs.

Implementation note (2026-12-09): the design first allowed the form from loopback only. The gateway forwards every request with `X-Forwarded-For`, so a container install would never have seen it; the setup code, as Jenkins and Grafana use, replaced that restriction. Later the remaining loopback exemption was dropped as well, so the code is always required.

## Scope

Included:

1. Migration 47: organization type, parent and audit columns on `tenants`; `position` on `actors`; `display_name` on `staff_accounts`; `kind_label` on `requester_identities`; `staff_identities`; `platform_assertions`; `setup_codes`. Queue names were already unique per tenant (`queue_name`).
2. JWKS fetching and JWT verification (RS256, ES256, EdDSA) with the standard library; cache of 10 minutes, refresh on an unknown key ID at most once per 30 seconds.
3. `POST /v1/platform/sessions`, `POST /v1/platform/revocations`, `POST /v1/platform/tenant-states`, each taking `{"assertion": "<JWT>"}`.
4. Automatic organizations, ancestors, queues, requester and staff identities; staff disable and restore.
5. Contacting the parent from the workbench, generalizing today's platform support.
6. Operators and parent administrators in the console.
7. Agora from the environment for every tenant.
8. Start-up migrations and the local first-administrator form.
9. Staff names, positions and requester kind labels shown in the workbench and console.
10. Spring Boot guide rewritten around assertions (Nimbus JOSE + JWT, which Spring Security already ships), help center and READMEs in three languages, API reference.

Excluded:

- Several platforms in one deployment.
- Billing, plans and quotas.
- Parent access to child conversations.

## Workflow

| State | Entered by | Leaves by |
|---|---|---|
| Organization: absent | — | Named by an assertion, directly or as an ancestor → active |
| Organization: active | Creation, or `tenant` assertion with `disabled: false` | `tenant` assertion with `disabled: true` → disabled |
| Organization: disabled | `tenant` assertion with `disabled: true` | `tenant` assertion with `disabled: false` → active |
| Staff: absent | — | First `staff` assertion → active |
| Staff: active | `staff` assertion | `revoke` with `target: staff` → disabled |
| Staff: disabled | `revoke`, or an IM administrator | The next `staff` assertion → active, only after a `revoke`; disabled by an IM administrator, it stays disabled |

Invalid transitions:

- Any session for a disabled organization, or under a disabled ancestor: 403; nothing is created.
- An assertion that moves an organization under itself or one of its descendants: 400.
- An organization created by the CLI or the local form is not changed by assertions unless one names it; then it joins the platform's hierarchy.

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | See Evidence. |
| Scope | See Scope. |
| Rollout | One release. Existing deployments keep every current mechanism; setting `IM_PLATFORM_JWKS_URL` adds the platform path. Migration 47 is online. |
| Workflow | See Workflow. |
| Exceptions | JWKS unreachable: cached keys keep working; with no cached key, 503. Bad signature, audience, expiry or replay: 401. Invalid claims or a parent cycle: 400. Disabled organization: 403. Concurrent first assertions: unique keys on slug, queue name and subject make one insert win and the rest read it. |
| Audit | `tenants.created_by`, `updated_at/by`, `disabled_at/by` (0 = platform). `staff_identities` with `created_at/by`, `updated_at/by`. Every assertion is logged with `act`, tenant, subject and `jti`, never the token. |
| Deletion and retention | No deletion by assertion; disabling keeps data. Used `jti` rows are deleted after their expiry. |
| Access control | IM holds only public keys; neither a database dump nor the configuration lets anyone sign. Staff tokens carry the tenant, role and position the platform asserted. Parent administrators read child statistics only. |
| Calculations | Hierarchy depth is unlimited; IM walks parents iteratively and stops on a repeat. |
| Modes | Platform mode (JWKS URL set) and standalone mode. Both may have password accounts. |
| Field dependencies | `org` defaults to empty for people speaking for themselves. `queues` applies to `staff` only. |
| State actions | Disabling an organization ends the sessions of it and every organization beneath it, and refuses new ones. |
| Validation | Organization ID `^[a-z0-9][a-z0-9-]{0,62}$`; names 1–160 characters; type and kind labels `^[a-z][a-z0-9_-]{0,31}$`; position 1–64 characters; `sub` 1–128; at most 20 queue names; assertion at most 16 KB. |
| Data model | `setup_codes(id, code, created_at, created_by)`, one row until the first administrator exists. `tenants` + `kind VARCHAR(32) NULL`, `parent_id BIGINT NULL`, `origin ENUM('local','platform')`, `created_by`, `updated_at NULL/updated_by`, `disabled_at NULL/disabled_by`, key `(parent_id)`. `actors` + `position VARCHAR(64) NULL`. `staff_accounts` + `display_name VARCHAR(160) NULL`. `requester_identities` + `kind_label VARCHAR(32) NULL`. `staff_identities(tenant_id, subject_key BINARY(32), actor_id, created_at, created_by, updated_at, updated_by, PK (tenant_id, subject_key), UNIQUE (tenant_id, actor_id))`. `platform_assertions(jti_hash BINARY(32) PK, expires_at, expires_by, KEY (expires_at))`. `support_queues` keeps its unique `queue_name (tenant_id, name)`. |
| Time audit | Every `xx_at` has its `xx_by BIGINT NOT NULL DEFAULT 0`. |
| Indexes | `tenants (parent_id)`, the two new primary keys, `staff_identities (tenant_id, actor_id)`, `platform_assertions (expires_at)`. |
| DDL | Columns with `ALGORITHM=INSTANT`; the parent index with `ALGORITHM=INPLACE, LOCK=NONE`. |
| Localization | Contact-parent button, position and kind labels, setup form, console child picker, help center, in zh-CN, en-US and ms-MY. |
| Configuration | See "What is configured". No longer required: `IM_REQUESTER_CONFIG`, `IM_OPERATOR_TENANT`, `IM_BOOTSTRAP_PASSWORD`, `IM_RTC_CONFIG`, the `migrate` and `provision` steps. |
| States | See Workflow. |
| Core workflow impact | A second way to get requester sessions; staff sessions without passwords; contacting a parent replaces fixed platform links. |
| Existing data impact | Existing tenants are `origin = local` with no parent. Nothing is rewritten. |
| Provider dependencies | The platform serves a JWKS document. Agora keys move to the environment. |
| Compatibility | Every current mechanism keeps working: `IM_REQUESTER_CONFIG`, `merchant_tenants`, `queue_id`, passwords, invitations, CLI commands, `IM_OPERATOR_TENANT`, `IM_RTC_CONFIG`. |
| Conflicts | A tenant reachable both ways: both work. A queue name equal to an existing queue: reused. Staff with a password account and a platform identity: the platform identity is a separate account. |
| Testability | Go with MySQL and a local JWKS server: first assertion creates an organization chain, queue and identity; 20 concurrent first assertions create one of each; replay, wrong audience, expired, unknown key and bad signature refused; key rotation picked up; cycle refused; disabled ancestor refuses; staff create, update, queue set, revoke and restore; contact-parent session; parent administrator sees child statistics and not another tenant; setup form without a code only from loopback, with the logged code elsewhere, once, and one winner among 5 concurrent submissions. |
| Acceptance traceability | Each Scope item maps to a test above. |
| Responsive delivery | The setup form, contact button and child picker reuse existing components. |
| Precision | None. |
