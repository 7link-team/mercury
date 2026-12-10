# API / OpenAPI contract audit: Mercury 1d42d13

- Candidate: `1d42d13` (main). Baseline: tag `v0.2.6`.
- Scope: `docs/openapi.json` drift, operation inventory against registered routes, operationIds, routes outside the document, status codes and error mapping, breaking changes from v0.2.6, and the effect on the Web, Android and iOS SDKs.
- Method: regenerated the document, compared it by script, read the source, and ran black-box calls against a local service (127.0.0.1:18282, DB `im_audit_api`, Redis prefix `im-audit-api`). The service was stopped and both audit databases (`im_audit_api`, `im_audit_api_t`) were dropped afterwards. No source files were changed.
- Evidence: `evidence/api-security/` (`operation-inventory.txt`, `blackbox-probe.txt` with tokens redacted, `probe.py`).

## 1. Generated document drift

| Check | Result |
|---|---|
| `go run ./cmd/7link-im openapi --out %TEMP%\im-audit\openapi.json` then `cmp` with `docs/openapi.json` | **No drift** (byte-identical) |
| Live `/openapi.json` on the local service | Served (`application/openapi+json`). `/openapi.yaml` and `/docs` are served too, because `IM_API_DOCS` is on by default. |

## 2. Operation inventory

- There are **82 operations** in `docs/openapi.json`, against 71 in v0.2.6. Each operationId maps to exactly one registration in `internal/support/*.go` or `internal/httpserver/api.go`. The mapping is in `operation-inventory.txt`.
- **Duplicate operationIds:** none.
- **Security per operation:**
  - 69 operations use `bearer`.
  - 2 use `requesterKey`: `openRequesterSession` and `revokeRequesterSessions`. The `authorize` middleware skips these, and the handler checks the per-tenant key in constant time.
  - 11 are public: `/livez`, `/readyz`, `GET`/`POST /v1/setup`, `/v1/staff/login`, `/v1/staff/invitations/accept`, `/v1/session/handoffs/redeem`, `/v1/tenants/{slug}/guest-sessions`, and the 3 `/v1/platform/*` operations, which need a signed assertion.
- **Rate limits on public operations:**
  - `openGuestSession`, `loginStaff`, `acceptStaffInvite`, `setupFirstAdmin` and `redeemSessionHandoff` have per-address limits (`rate.go:71-91`).
  - The `/v1/platform/*` operations have no address limit. Instead they rely on signature verification, a JWKS refetch at most every 30 s, and single-use jti.

### Routes outside the document (all intentional)

| Route | Status |
|---|---|
| `GET /connection/websocket` | Not an HTTP operation. It is mentioned in the "Realtime and devices" tag description (`internal/httpserver/openapi.go:45`). |
| `POST /v1/mail/inbound/{mailbox}` (`receiveInboundEmail`) | Registered only when `IM_MAIL_CONFIG` defines mailboxes (`inbound_email.go:73-76`). `PublishedOpenAPI` documents a deployment without optional integrations (`api.go:89-92`). Without mailboxes the route returns 404 (verified). |
| `/docs`, `/openapi.json`, `/openapi.yaml`, `/` (landing) | Framework endpoints. They are off with `IM_API_DOCS=off`. |
| `/metrics`, `/debug/pprof/` | Not served on the API listener: 404 (verified). Metrics use the separate `IM_METRICS_ADDR`. |
| Attachment download | Documented as `downloadAttachment`, with binary media types. |

## 3. Status codes and error mapping (`internal/support/http.go:255-287`)

| Mapping | Notes |
|---|---|
| `ErrInvalid` → 400 | Business validation. Schema validation (huma) → 422. |
| `ErrUnauthorized` → 401 plus `WWW-Authenticate: Bearer` | Verified live. |
| `ErrForbidden` → 403, `ErrNotFound` → 404 | Cross-tenant and non-participant access returns 404 everywhere tested. |
| `ErrConflict` / `ErrAtCapacity` / `ErrNotWaiting` / `settings.ErrStale` → 409 | |
| Unavailable dependencies → 503 | |
| `ErrTooManyRequests` → 429 | |
| Anything else → 500 `request failed` | The cause is logged server-side and not echoed. |
| Body size → 413 (`request body is too large limit=32768 bytes`) | Verified. 413 is listed only on `sendAttachment`. |
| `Cache-Control: no-store` on every bearer operation | Verified. |

## 4. Changes since v0.2.6

- **Removed operations, schemas or properties:** none. **New required request fields:** none.
- **Added operations (11):**
  - `listConsoleChildren`, `getGuestAccess`, `putGuestAccess`
  - `getSetup`, `setupFirstAdmin`
  - `sendCard`
  - `openPlatformSession`, `revokePlatformIdentity`, `setPlatformTenantState`
  - `createSessionHandoff`, `redeemSessionHandoff`
- **Added response fields:**
  - `Capabilities.platform_name`
  - `LiveAgent` / `StaffMember` / `TransferTarget`: `name` (required) and `position`
  - `Message.card`
  - `RequesterDetails.label` and `RequesterProfile.label`
  - `Session.handoff`
- **Enum widening:**
  - `Message.kind`: `chat|bot` → `chat|bot|card`.
  - New `Card.template` enum `product`.
- **Behaviour changes outside the schema:**
  1. The Web page no longer accepts `#requester=` / `#staff=` session tokens in the fragment. It shows the "handoff expired" error instead (`web/src/main.ts:541-553`). The migration path is `POST /v1/session/handoffs` → `#handoff=<code>`, documented in `docs/api-docs-and-help.md:87`.
  2. With `IM_PLATFORM_JWKS_URL` set, `openGuestSession` returns 404 for each organization until an admin opens anonymous chat (`identity.go:133-146`). Migration `00048_security.sql:24-29` adds `guests_open_at` as NULL for existing tenants.
  3. `POST /v1/setup` requires the setup code on every request.

### Client impact

| Client | Impact |
|---|---|
| Web SDK `web/src/sdk.ts` | Updated to match: `Session.handoff`, `GuestAccess`, `Handoff`, `Card`, `kind: "card"`, `StaffRef`, `consoleChildren`, `redeemHandoff`, `setupFirstAdmin`. Additive, so third-party TS consumers compile unchanged. |
| Android `SupportClient.kt` / `Card.kt` | `sendCard` added. The v0.2.6 SDK never parsed `Message.kind`, so old apps show a card as its plain-text `body` (`Card.text()`). No crash path. |
| iOS `SupportClient.swift` / `Card.swift` | Same as Android. The old SDK does not decode `kind`, so cards degrade to body text. |
| Integrators linking `supportUrl#requester=<token>` | **Breaks**: they must switch to hand-off codes. This is intentional and documented (`docs/api-docs-and-help.md:87`, help center note), but the help center's architecture diagram still describes the old link (API-3). |
| Platform deployments relying on anonymous web chat | Anonymous chat stops after the upgrade until each organization's admin turns it on (API-4). |

## 5. Findings

### API-1: 429 responses are undocumented on bearer operations, and the per-account 429 sends no Retry-After (S3)

- **Protection requirement:** the contract should list every status a client must handle, and every 429 should tell the client when to retry.
- **Location:**
  - `internal/support/http.go:204`: `secured()` declares `Errors: []int{400, 401, 403, 404, 409, 422, 500, 503}`, with no 429 and no 413.
  - `internal/support/rate.go:108-136`: `guestOverQuota` answers 429 with `Retry-After` on any bearer operation a guest calls.
  - `internal/support/accounts.go:132-135` together with `http.go:275-276`: the per-account login limit returns `ErrTooManyRequests`, which maps to a 429 **without** `Retry-After`. The per-address 429 in `rate.go:153-156` sets it.
  - `downloadAttachment` (`attachments_http.go:63`) also omits 429.
- **Reachability:** any guest or requester session. For example, the 11th `createConversation` within a minute returns `429` with `Retry-After: 60` (verified: `[200 x10, 429, 429]`). Repeated staff login attempts on one account also return 429, with no Retry-After (verified).
- **Impact:** generated clients (OpenAPI codegen) treat 429 as an undeclared error. SDK back-off cannot read a retry hint from the per-account login 429. Correctness of the service is unaffected.
- **Evidence:** `blackbox-probe.txt`, final lines. Login: `401 x10` then `HTTP/1.1 429 Too Many Requests` with no `Retry-After` header.
- **Regression assertion:**
  - The OpenAPI test asserts that every operation with `security: bearer` lists `429` (and `413`) in `responses`.
  - An HTTP test asserts that every 429 response, including the per-account staff login one, carries a numeric `Retry-After`.

### API-2: The setup code is documented as optional but always required (S3)

- **Protection requirement:** the request schema and SDK docs must match what the server enforces.
- **Location:**
  - `internal/support/setup.go:33`: `Code string json:"code,omitempty"`, so the schema's `required` is `[name, slug, login, password]`.
  - `internal/support/setup.go:112-118` rejects a missing or wrong code with 403 on every request.
  - `web/src/sdk.ts:310-311` says "`code` is needed away from the server" and types it `code?: string`.
  - `GET /v1/setup` already returns `code_required: true` whenever setup is available.
- **Reachability:** an operator using the SDK or OpenAPI to run first-time setup from the server host itself.
- **Impact:** a `POST /v1/setup` without a code gets a bare 403 `operation is not allowed`, which looks like an authorization failure rather than a missing field. This is a usability and contract mismatch only; it does not weaken the security control.
- **Evidence:** `POST setup no code → 403` (`blackbox-probe.txt`). `SetupRequest.required = ['name','slug','login','password']`.
- **Regression assertion:**
  - The OpenAPI test asserts that `SetupRequest.required` contains `code`, or that the field description states it is always required.
  - An HTTP test asserts that `POST /v1/setup` without a code returns a 4xx whose detail names the setup code.

### API-3: The help center architecture diagram still says "Open supportUrl#requester=token" (S3)

- **Protection requirement:** integration documentation must not instruct a flow the client now rejects.
- **Location:** `web/src/help/architecture.ts:32` (zh-CN), `:49` (en-US), `:66` (ms-MY): `open: "Open supportUrl#requester=token"`.
- **Reachability:** every reader of `help.html` (architecture / integration sequence diagram).
- **Impact:** an integrator who follows the diagram builds links that `web/src/main.ts:547-549` rejects with "handoff expired". The text note in `web/src/help/*.ts:580` and `docs/api-docs-and-help.md:87` give the correct flow.
- **Evidence:** `grep -n "requester=" web/src/help/architecture.ts` → 3 hits.
- **Regression assertion:** a Web unit test asserts that no help-center locale string, including `help/architecture.ts`, contains `#requester=` or `#staff=` except inside the "no longer accepted" warning note.

### API-4: Upgrading a platform deployment closes anonymous chat for every existing organization (S3)

- **Protection requirement:** a behaviour change on upgrade should be called out to operators, or the existing state should be migrated explicitly.
- **Location:**
  - `internal/storage/00048_security.sql:24-29` adds `guests_open_at` NULL for all rows.
  - `internal/support/identity.go:133-146` returns 404 when it is NULL and a platform verifier is configured.
- **Reachability:** deployments upgraded from v0.2.6 with `IM_PLATFORM_JWKS_URL` set whose sites used `POST /v1/tenants/{slug}/guest-sessions`.
- **Impact:** after the upgrade, anonymous website chat fails with 404 until each organization's admin turns on "Anonymous visitors". Recovery is per tenant and immediate. Closed is the secure default, and `docs/features.md:43` describes it, but there is no upgrade or release note.
- **Evidence:** code and migration as cited. Not exercised live, because no JWKS was available locally. `internal/support/platform_test.go` covers the switch.
- **Regression assertion:** a release checklist or upgrade note item. Optionally, an upgrade test asserts that, with a platform configured, `openGuestSession` for a pre-existing tenant returns the documented status, and that the release notes mention the switch.

## 6. Open leads (not confirmed as defects)

- L-API-1: `secured()` also lists 403/409/422 for every operation, which over-declares some of them. This is cosmetic.
- L-API-2: Business validation returns 400 while schema validation returns 422, so clients must handle both for "invalid input". This is consistent but worth stating in the API description.
- L-API-3: `/docs`, `/openapi.*` and the landing page are public by default (`IM_API_DOCS` on). The gateway serves `/docs` without the page CSP (`deploy/nginx.conf:113-125`, intentional). Decide whether production sets `IM_API_DOCS=off`.
- L-API-4: `TestPublicRateMySQL` fails when run in the same minute after other rate tests on the same database (`attempt 0 got 429`) and passes alone. It is order-dependent on the shared `request_limits` bucket. This is test hygiene, not a product defect.
