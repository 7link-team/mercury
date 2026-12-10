# Code and architecture audit: Mercury 1d42d13

## Scope

- Candidate: `1d42d13` on `main` ("Describe the service as a general support system rather than a B2B2C one").
- Baseline: `v0.2.6`. `git diff --stat v0.2.6..1d42d13 -- internal cmd pkg` covers 56 files, +3518/-133 lines.
- Area: the Go service (`internal/`, `cmd/`, `pkg/`). This was a read-only review. No source file was changed and nothing was committed.
- Runtime probes ran in a clean export of `1d42d13` (`git archive 1d42d13`) at `C:\Users\FullStack\AppData\Local\Temp\auditcode\src`, with probe tests added only to that copy. The integration database was `im_audit_code` on `127.0.0.1:24847` (MySQL 8.4.8). Redis was `127.0.0.1:26380`.

## Build and checks run

| Command | Tree | Exit | Result |
|---|---|---|---|
| `go vet ./...` | repo (clean at the time) | 0 | clean |
| `go test -count=1 ./...` (no DB env) | repo (clean at the time) | 1 | 1 failure: `TestOpenAPIConventions`. Every other package passed or skipped DB tests. |
| `IM_TEST_MYSQL_DSN=.../im_audit_code IM_TEST_REDIS_URL=... go test -count=1 -p 1 ./internal/...` | repo | 1 | The DB tests ran and passed: `TestPlatformAssertionsMySQL` (10 subtests), `TestSetupFirstAdminMySQL`, `TestSetupWithCodeMySQL`, `TestAbuseLimitsMySQL`, `TestSessionHandoffMySQL` and the rest. The only failure was again `TestOpenAPIConventions`. |
| `go test -count=1 -run TestOpenAPIConventions ./internal/httpserver/` | clean export of 1d42d13 | 1 | failure reproduced on the exact candidate |
| `go test -v -run TestProbe ./internal/support/` (probe file in export) | export + probes | 0 | results under CODE-3 and the concurrency notes |
| `go test -v -run TestProbe ./internal/platformauth/` (probe file in export) | export + probes | 0 | results under CODE-4 |
| `go test -race` | — | not run | Unavailable: `CGO_ENABLED=0` and there is no gcc or clang on the host. Races were reviewed statically only. |

Note: at 13:24, after these runs, `internal/httpserver/openapi_test.go` was modified in the working tree by someone other than this audit. The edit changes the expected anchor to `#integration-principle`. The candidate commit still contains the failing assertion (see CODE-1).

## Denominator (what was inspected)

- **Read in full:** `support/platform.go`, `support/handoff.go`, `support/card.go`, `support/setup.go`, `support/retention.go`, `support/guest_access.go`, `platformauth/verifier.go`, `storage/migrate.go` (Open, Migrate, CheckSchema, requireTLS), migrations `00047`, `00048`, `00049`.
- **Diff hunks reviewed:** `support/chat.go`, `identity.go`, `accounts.go`, `requester_sessions.go`, `rate.go`, `archive.go`, `queue_experience.go`, `console.go`, `platform_support.go`, `realtime.go`, `attachments.go`, `lifecycle.go`, `queues.go`, `reports.go`, `ticket_work.go`, `inbox.go`, `visitor_context.go`, `outbound_email.go`, `inbound_email.go`, `call_http.go`, `console_http.go`, `http.go`; `geoip/update.go`; `rtc/agora.go`, `rtc/rtc.go`; `settings/catalog.go`, `settings/store.go`; `cmd/7link-im/main.go`, `cmd/7link-im/console.go`.
- **Core paths reviewed but unchanged:** `realtime/realtime.go` (outbox dispatch), `realtime/controls.go` (disconnect), `support/archive.go` (namedLock), queue jobs (`offerOne`, `abandonOne`, `waitingPages`), `countRequest`, `createConversationTx`, `appendMessage`/`findMessageRequest`, `claim`, `issueRequesterSession`/`revokeRequester`, `settings.Store.Watch`.
- **Dependency check:** go-sql-driver/mysql v1.10.0. `NewConnector` normalizes the config and fills TLS ServerName, so `requireTLS` and `IM_MYSQL_TLS_CA_FILE` verify the host as intended.

## Confirmed findings

### CODE-1: The candidate commit breaks the unit suite (`TestOpenAPIConventions`)
- **Severity:** S3 (CI/release gate red; no runtime impact)
- **Location:** `internal/httpserver/openapi.go:59` (the overview now links `/help.html#integration-principle`); `internal/httpserver/openapi_test.go:69-70` still requires `/help.html#spring-boot`.
- **Reachability:** every `go test ./...` and CI run.
- **Impact:** `go test ./...` exits 1 on the candidate. A gated pipeline cannot pass, and real regressions in `internal/httpserver` hide behind a known-red package.
- **Evidence:** runtime. It fails on the clean `git archive 1d42d13` export: `openapi_test.go:70: the overview must link to the Spring Boot guide`. Commit 1d42d13 changed `openapi.go` without updating the test. An uncommitted working-tree edit appeared during the audit but is not part of the candidate.
- **Regression assertion:** CI runs `go test ./...` on the release SHA and must exit 0. The test asserts the anchor the overview actually uses.

### CODE-2: The per-account sign-in limit lets anyone lock a named staff member out of password sign-in
- **Severity:** S2 (targeted denial of sign-in; recoverable once the attacker stops)
- **Location:** `internal/support/accounts.go:122-138` (`loginAttemptsPerAccount = 10`, counted per `slug/login` before the password is checked); window logic in `internal/support/rate.go` `countRequest` (fixed 60 s window).
- **Reachability:** unauthenticated `POST /v1/staff/login`. The attacker needs only the tenant slug and a login name. Common names (`owner`, `admin`) and the visible slug are guessable.
- **Impact:** 11 requests per minute, all from one address (the per-IP limit is 12 per minute), refuse the real password with 429 for the rest of each window. An attacker can keep a local administrator, including the setup-form operator admin, locked out indefinitely. Staff who sign in through the platform are unaffected.
- **Evidence:** runtime. The repo test `TestAbuseLimitsMySQL/sign-in attempts per account` (`internal/httpserver/abuse_test.go:103-116`) passed against `im_audit_code`. It shows that after 10 wrong attempts the correct password from a fresh network gets 429.
- **Suggested fix direction:** count only failed attempts, and/or key the account bucket together with the source /24 or /64, or use a softer back-off.
- **Regression assertion:** after N failed attempts from addresses A1..An, a correct password from an unrelated address still signs in, or is delayed but not refused for the whole window. Failed attempts from one address cannot lock a different address out.

### CODE-3: The disabled-organization check stops at 16 levels, but organization depth is unbounded
- **Severity:** S3 (requires a hierarchy deeper than 17 levels)
- **Location:** `internal/support/identity.go:225-246` (`maxTenantDepth = 16` in `tenantBlocked`/`refuseBlocked`, used by `authenticate`, `createSession`, `issueRequesterSession` and `loginStaff`). `internal/support/platform.go:143-155,181-234` (`chain`/`ensureOrgs` accept any depth). `ancestors`/`refuseDisabled` (`platform.go:259-293`) are unbounded.
- **Reachability:** a platform assertion with more than 17 nested parents. Signed by the platform, so trusted input.
- **Impact:** below a disabled ancestor more than 16 levels up, guest sessions (`OpenGuest`), `IM_REQUESTER_CONFIG` requester sessions and local staff password sign-in are still issued and authenticate. Platform sessions are correctly refused. The two checks disagree about what "disabled" covers.
- **Evidence:** runtime probe `TestProbeDeepHierarchyBlock`. It builds a 20-level chain, opens guest access on the leaf and disables the root with `platformTenantState`. Result: `platformSession err=operation is not allowed; OpenGuest err=<nil>; authenticate err=<nil>`.
- **Regression assertion:** either `chain()` refuses depth > `maxTenantDepth`, or `tenantBlocked` covers the full depth. In both cases a guest session under a disabled ancestor at any accepted depth gets 404/401.

### CODE-4: Once cached keys pass `maxStale`, a JWKS outage is reported as an invalid assertion (401), not as unavailable (503)
- **Severity:** S3 (wrong error class during an upstream outage)
- **Location:** `internal/platformauth/verifier.go:217-225`. When `v.keys != nil` and the key is older than `maxStale`, the function returns `ErrInvalid` instead of `ErrUnavailable`. `support/platform.go:110-115` maps `ErrInvalid` to `ErrUnauthorized`.
- **Reachability:** the platform's JWKS URL is unreachable for more than about 1 h after the last successful fetch. A key rotation (new `kid`) during any outage also gets `ErrInvalid`.
- **Impact:** every platform sign-in, revocation and tenant-state call returns 401 "invalid". Integrators and alerting will treat it as a signing or configuration bug rather than a key-fetch outage. Retries with back-off that key on 503 do not fire, and the metrics and logs point the wrong way.
- **Evidence:** runtime probe `TestProbeStaleBeyondMax` (keys warmed 2 h ago, JWKS server closed): `err=invalid platform assertion invalid=true unavailable=false`. Control `TestProbeStaleWithinMax` (30 min): `err=<nil>`, so a stale key is still served within the hour.
- **Regression assertion:** with JWKS down past `maxStale`, `Verify` returns `ErrUnavailable` and `/v1/platform/sessions` answers 503. The same holds for an unknown `kid` while the last fetch failed.

### CODE-5: Expired sessions are never purged, and unredeemed hand-off codes pile up with them
- **Severity:** S3 (unbounded growth; retention gap. The missing purge predates this release; hand-offs make it worse.)
- **Location:** nothing deletes expired `chat_sessions`. The only deletes are by actor or token: `accounts.go:300,345`, `requester_sessions.go:278`, `platform.go:640`. The index `chat_sessions_expiry` (`00002_chat.sql:15`) is never used for a purge. `session_handoffs` is cleaned only inside `redeemHandoff` (`handoff.go:101-104`, 100 rows per redeem). Every `POST /v1/platform/sessions` creates a hand-off (`platform.go:80-84`), whether or not the caller (for example the SDK token flow) ever redeems it.
- **Reachability:** normal traffic. Each guest session (24 h), requester session (1 h), staff session (8 h) and platform session leaves a row behind permanently. Without redeems, each platform session also leaves a hand-off row.
- **Impact:** `chat_sessions`, `session_handoffs` and dependent rows (push devices, routing presence) grow without bound. This conflicts with the retention and PDPA intent added in this release (`archive.go` `DefaultArchivePolicy`): token hashes and actor links are kept forever. Rows are small, so this degrades slowly.
- **Evidence:** static. `grep "expires_at <"` across `internal`, `pkg` and `cmd` finds only `devices.go:86` (a join filter), `handoff.go:102` and `platform.go:137`.
- **Regression assertion:** a retention round removes `chat_sessions` with `expires_at` older than a grace period, cascading to `session_handoffs`. After N platform sessions with no redeem, `session_handoffs` holds no rows past `expires_at` plus the grace period.

### CODE-6: The assertion ID is consumed before the work is done, so a retry after a transient failure gets 401
- **Severity:** S3 (error propagation / integrator retry semantics)
- **Location:** `internal/support/platform.go:128-135`. `accept` inserts the `jti` with autocommit, and only then do `ensureOrgs`, `refuseDisabled` and `issueStaffSession`/`issueRequesterSession` run, each in its own statements or transactions.
- **Reachability:** any transient DB error, deadlock beyond the 3 staff attempts, or request cancellation after `accept`.
- **Impact:** the first call fails with 500 or a cancellation. A platform retrying the same assertion, which is the natural idempotent retry, gets 401 "unauthorized" and must sign a new one. That is safe, but it hides the original failure as an auth error.
- **Evidence:** static, from reading `accept` and its call order in `platformSession`, `platformRevoke` and `platformTenantState`.
- **Regression assertion:** document that assertions are single-attempt (retry = new `jti`), or record the `jti` in the same transaction as the session it issues.

## Verified OK (no finding)

- **Hand-off single use under concurrency:** `SELECT … FOR UPDATE` then `DELETE` in one transaction. Probe `TestProbeHandoffConcurrent`: 24 concurrent redeems of one code gave `successes=1 otherErrors=0`.
- **Platform `jti` replay under concurrency:** primary key on `jti_hash`, and a duplicate maps to 401. Probe `TestProbeJTIReplayConcurrent`: 16 concurrent `platformSession` calls with one token gave `successes=1`.
- **Staff first sign-in race:** retry on 1062/1213, up to 3 attempts. Covered by the repo subtest "concurrent first assertions create one of each" (passed).
- **Disable and re-enable:** `disabled_by=0` (platform) re-enables on the next platform sign-in, and an admin disable stays (subtest passed). Lock order is staff_identities → actors → staff_accounts → queues/members → tickets, the same in `issueStaffSession` and the staff branch of `platformRevoke`.
- **Operator claim:** the generated `operator_slot` column with a unique key enforces at most one operator. A conflict is absorbed. The `operatorClaimed` atomic only short-circuits.
- **Card idempotency:** `appendMessage` locks the conversation first, so a same-key replay is serialized. `sameCard` handles nil and empty `Fields` (`slices.Equal`). JSON round-trip through MySQL preserves the strings. The archive read and write paths carry `card`.
- **Conversation create idempotency:** `ON DUPLICATE KEY UPDATE id = id`, then re-read and compare subject and queue. Unchanged and correct.
- **JWKS verifier:** a single in-flight fetch with waiters on a channel; the fetch is detached from the caller's cancellation (`WithoutCancel` + 5 s timeout). Waiters honour their own ctx. Refetch for an unknown `kid` happens at most every 30 s. The algorithm is bound to the key type. RSA keys are at least 2048 bits. No goroutine leak, because the fetch is synchronous.
- **MySQL TLS:** remote TCP without a `tls=` parameter gets a verified TLS config with no plaintext fallback. `tls=false` and `tls=preferred` to a remote host are refused unless `IM_MYSQL_TLS=off`. The CA-file path overrides `preferred` and disables fallback. The driver fills ServerName. `time_zone='+00:00'` and `Loc=UTC` make the `CURRENT_TIMESTAMP` and `UTC_TIMESTAMP` comparisons consistent.
- **Migrations at start-up:** serialized by `GET_LOCK` (300 s) on a dedicated connection. `IM_MIGRATE_DSN` is honoured. Without auto-migrate, `CheckSchema` runs.
- **Retention across replicas:** the `im_retention` named lock and per-row `FOR UPDATE SKIP LOCKED` re-check. The round starts only after the first settings load (`settingsLoaded`), so a console-set retention value is never skipped. `clearClientIPs` is batched and capped at 20×500 per round.
- **Queue offer and abandon jobs on every replica:** `SKIP LOCKED`, and state is re-checked under the lock. No double close or double offer.
- **Realtime outbox:** `SKIP LOCKED` batch; publishes before the DELETE (at-least-once sync signals, by design).
- **Suggestion fan-out:** bounded by `suggestionSlots` (8). Excess suggestions are dropped, not queued.
- **Setup form:** the named lock serializes submissions. The code check is constant-time, and the code is deleted after use. The form is off when a platform is configured.
- **Crash review:** no reachable nil dereference or out-of-range index found in the new code. `chain()` is iterative, `parts` length is checked before indexing, and `Card`/`Bot` JSON decode failures fall back to nil.

## Open leads (unconfirmed)

1. **Queue jobs head-of-line:** `waitingPages` aborts the whole pass on the first `visit` error (`queue_experience.go:~700-735`). One conversation whose `postBot` or policy lookup keeps failing would stop offers and abandonment for every later conversation. Not reproduced.
2. **Retention head-of-line without object storage:** `purgeExpired` candidates are oldest-first. Archived conversations return `ErrArchiveUnavailable` when `s.archive.store == nil` (`retention.go:169-171`). If the first 200 candidates are archived and S3 has since been unconfigured, the purge never advances. Edge configuration only.
3. **Disabling a large tree is one transaction:** `platformTenantState` (`platform.go:610-669`) walks the whole subtree in one transaction (sessions SELECT/DELETE plus disconnect outbox rows per tenant). Disabling a marketplace root with thousands of merchants could hold locks for a long time or hit the HTTP write timeout. Not measured.
4. **Per-address guest quotas behind CGNAT:** `AddressConversations: 30/min` and `AddressWrites: 600/min` are per IPv4 address (`rate.go` `DefaultGuestQuotas`). Malaysian mobile carriers use CGNAT, so many legitimate visitors share one address. This applies only to the `guest` role, which includes platform customers (requesters are role `guest`). The capacity impact needs load data.
5. **Reparenting race:** `refuseCycle` and the `UPDATE` in `ensureOrgs` (`platform.go:213-224`) are not in one transaction. Two concurrent assertions (A under B, B under A) could create a cycle. `ancestors` and `tenantBlocked` tolerate cycles, so this is not a hang, but it could hide a disabled ancestor.
6. **Requester revoke with a mismatched kind:** `platformRevoke` derives `customer` or `merchant` from `org`. A revoke assertion that omits `org` for a merchant session silently matches nothing and returns `completed: true`.
7. **Hand-off-derived sessions survive logout of the source session** (they share only its expiry). Platform revoke and staff disable do end them, because they delete by actor.
8. **JWKS fetch follows redirects** with the default `http.Client`, including an HTTPS→HTTP downgrade if the platform's server issues one.
9. **TLS mode mismatch is accepted:** `IM_MYSQL_TLS=verify` together with DSN `tls=skip-verify` is accepted without verification (`migrate.go` `requireTLS`). The explicit DSN wins over the explicit env.
10. **Retention default changed from 0 to 24 months** (`settings/catalog.go`, `support/archive.go` `DefaultArchivePolicy`). Upgrades that never set it will start irreversible deletion. This is documented in `docs/deployment.md:81`, so it is a release-communication item, not a code defect.
