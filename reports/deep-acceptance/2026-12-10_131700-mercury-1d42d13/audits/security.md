# Defensive security audit: Mercury 1d42d13

- Candidate: `1d42d13`. Baseline: `v0.2.6`. This is a defensive review only. All black-box checks were ordinary product calls against a local service:
  - Binary `%TEMP%\im-audit.exe`, `IM_HTTP_ADDR=127.0.0.1:18282`
  - DB `im_audit_api`, Redis `127.0.0.1:26380`, prefix `im-audit-api`
  - No platform JWKS, no S3 store
- Afterwards the process was stopped and the `im_audit_api` and `im_audit_api_t` databases were dropped. `im_demo`/`im_sectest` and ports 8080/5173 were not touched. No source files were modified. The pre-existing working-tree change to `internal/httpserver/openapi_test.go` was not made by this audit.
- Evidence is in `evidence/api-security/`:
  - `blackbox-probe.txt` (tokens redacted) and `probe.py`
  - `ws.mjs`, `wswait.mjs`
  - `govulncheck.txt`, `npm-audit-web.txt`, `npm-audit-desktop.txt`

## 1. Controls verified

| Area | Result | Evidence |
|---|---|---|
| Tenant and participant isolation: messages, send, card, context, queue status, close, read mark, claim, ticket | Another guest in the same tenant, a guest of another tenant, and an agent of another tenant all get **404**. An agent of the same tenant gets 404 until it claims, then 200. | `blackbox-probe.txt`. Code: `chat.go:66-69` `readableBy`, and `lockConversation`/`history` filter on `tenant_id`. |
| Attachments isolation | The SQL joins `conversations` and requires `requester_id` or `agent_id` = caller, scoped by tenant (`attachments.go:180-188`). The archived path does the same (`:250-262`). | Code. Not run live (no S3 store). `TestAttachmentsMySQL` passes: outsider 404, no token 401. |
| Inbox and search | Every branch is scoped by `tenant_id` plus participant or queue membership (`inbox.go:154-172`). | Code |
| Role checks | Guests get 403 on every console, staff, queue-admin, knowledge-write, ticket, routing and realtime-users endpoint. A non-admin agent gets 403 on every console or admin endpoint. A guest cannot claim. An agent cannot create conversations. | `blackbox-probe.txt` "role" lines |
| Console scope | `?tenant=*` is operator only. Another tenant's slug requires operator, or the caller's tenant must be its direct parent (`console.go:221-258`). A non-admin agent asking for another tenant gets 403. | Live and code |
| Guest access switch | `PUT`/`GET /v1/console/guest-access` require admin and agent role, and only update `WHERE id = caller.tenantID` (`guest_access.go:25-47`). With a platform, a closed or unknown slug answers 404 (`identity.go:133-146`). | Code. Live in standalone mode: `applies:false` |
| Realtime | Server-side subscriptions only: the user channel, plus the tenant queue channel for agents (`support/realtime.go:24-41`). Client `subscribe` to `queue:<tenant>` or another user's channel → `108 not available`. `publish`, `presence` and `history` → 108. RPC → 104. Invalid token → close 3500. Payloads are content-free `{"type":"sync"}`. | `ws.mjs` run |
| Logout and disconnect | `POST /v1/session/logout` deletes the token hash and queues a per-token disconnect. An open WebSocket was closed after about 1.6 s with code 3503 "force disconnect". Staff disable deletes all sessions for the actor and disconnects them (`accounts.go:291-337`). | `wswait.mjs` run |
| Token storage | Session, invite, hand-off and setup-session tokens are 32 random bytes, base64url, stored only as SHA-256 hashes (`identity.go:185-197`, `accounts.go:34-37`). Authentication checks `expires_at`, `enabled`, tenant `disabled_at` and parent tenants (`identity.go:204-227`). Passwords use PBKDF2-SHA256 with 600k iterations and a 16-byte salt. Comparisons are constant-time, with a dummy hash for unknown logins (`accounts.go:150-159`). | Code |
| Hand-off codes | Single use. A replay → 401. The code lifetime is 1 minute (`handoff.go`). | Live |
| Setup | Code required on every request. Wrong code or no code → 403. 12 requests per minute per address. The code is about 60 bits from a 30-character alphabet (slight modulo bias, not material). The setup is gone once an admin exists. With a platform, setup is unavailable. | Live and code |
| Platform assertions (`internal/platformauth/verifier.go`) | `aud` must be `7link-im`. `iat` and `exp` are required, with `exp-iat ≤ 5 min` and ±30 s skew. `jti` is 8-128 characters and single use (`platform_assertions` unique hash, kept until exp+skew). `kid` is required. The algorithm is bound to the key type (RS256 / ES256 / EdDSA|Ed25519). RSA keys must be ≥ 2048 bits. The JWKS URL must be HTTPS. The fetch is bounded to 1 MiB and 5 s. Unknown kids refetch at most every 30 s. Stale keys are used for at most 1 h. | Code. `platformauth` and `support` tests pass. |
| Input handling | Card URL schemes `javascript:`, `http:` and `data:` → 400. A `user:pass@` URL → 400. A bidi title → 400. A bidi subject → 400. A `javascript:` `page_url` in context → 400. Attachment names reject `/ \ . ..`, control characters and bidi characters (`attachments.go:43-48`). | `blackbox-probe.txt` |
| Output encoding (Web) | The only `innerHTML` uses are static icon SVG (`console.ts:88`, `theme.ts:88`) and Mermaid output for bundled help diagrams with `securityLevel:"strict"` (`help.ts:159`). Message, card and context text is set through `textContent`. Links are allow-listed to `http(s)` (`visitor.ts:78-88`, `cards.ts:72-113`) with `noopener noreferrer`, and card images use `referrerPolicy=no-referrer`. A stored body `<img src=x onerror=…>` is returned verbatim as JSON and rendered as text. | grep plus code |
| Attachment serving | `Content-Type` is chosen by the server: octet-stream, or a sniffed audio type for voice. `Content-Disposition: attachment` (inline only for voice) uses `mime.FormatMediaType`. The response sets `X-Content-Type-Options: nosniff`, `Cache-Control: no-store` and `Content-Security-Policy: sandbox; default-src 'none'; …` (`attachments_http.go:89-103`). | Code. `TestAttachmentsMySQL` asserts disposition, nosniff and no-store. |
| Gateway headers (`deploy/nginx.conf`) | nosniff, `Referrer-Policy`, `X-Frame-Options DENY`, `Permissions-Policy` and the page CSP are added at server level and repeated in `/assets/`. The CSP has `script-src 'self'` plus one sha256. The hash matches the inline theme script in `index.html`, `console.html` and `help.html` (recomputed). It also sets `frame-ancestors 'none'`, `base-uri 'self'` and `form-action 'self'`. `server_tokens off`. | Recomputed hash `lFmsXixO…wx4=` |
| X-Forwarded-For | It is ignored unless the peer is in `IM_TRUSTED_PROXY_CIDRS`. The list is read right to left, skipping trusted entries, and a 0-bit prefix is refused (`rate.go:22-69`). Live without trusted proxies: 32 guest-session requests with spoofed `XFF: 10.0.0.N` were limited at the per-address cap of 30 (`429`, `Retry-After`). Compose trusts only the gateway `172.30.98.10/32`. | Live |
| Rate limits | Guest sessions: 30 per minute per address. Login: 12 per address and 10 per account. Invite accept and setup: 12. Redeem: 60. Guest quotas apply per session and per address. WebSocket handshakes are limited per address. On a limiter store failure the service answers 503, so it fails closed. | Live and code |
| Body limits | Bearer operations accept 32 KiB (413 verified), attachments 10 MiB, and the gateway allows 11 MiB. | Live |
| Secrets in logs | There is no request logging. No token, password, DSN or key appears in log calls. The setup code is printed deliberately, is single use and is deleted after setup. Platform assertion logs carry act, tenant, sub and jti, but not the token. | grep plus `server.log` |
| MySQL TLS | TLS is required by default to non-loopback hosts. `tls=false` and `tls=preferred` to a remote host are refused. The CA-file mode pins roots with TLS ≥ 1.2 and no plaintext fallback (`storage/migrate.go:43-58,162-190`). See SEC-4 for the gap. | Code |
| Dependencies | `govulncheck ./...`: 0 vulnerabilities in called code. One vulnerability exists in a required module but is not reachable. `npm audit --omit=dev`: desktop 0. Web has **2 low**: katex prototype pollution GHSA-238p-pmpm-9mq7, via mermaid ≤ 12.1.0. | `govulncheck.txt`, `npm-audit-*.txt` |
| Container hardening | `read_only`, `cap_drop: [ALL]`, `no-new-privileges`. The gateway port is bound to `127.0.0.1:18080`. | `deploy/compose.yml` |

## 2. Findings

### SEC-1: Per-account login limit lets one address lock a staff member out indefinitely (S2)

- **Protection requirement:** brute-force protection for staff sign-in should not let an unauthenticated party deny sign-in to a legitimate user who has the correct password. At minimum, lockout should cost an attacker more than the victim's normal use.
- **Location:** `internal/support/accounts.go:122-136`.
  - `loginAttemptsPerAccount = 10` is counted before the password is checked, keyed by `slug/login`, and applies to correct passwords too.
  - The per-address limit is 12 per minute (`rate.go:77-78`). Because it is higher than the per-account limit, a single address is enough to trigger the account limit every minute.
- **Reachability:** unauthenticated, internet-facing `POST /v1/staff/login`. It needs only the tenant slug and the login name. Logins such as `admin` are predictable, and the setup form suggests an admin login.
- **Impact:** a targeted staff member, including the tenant's only administrator or the operator admin, cannot sign in while the attacker sends 10 wrong attempts per minute. Existing sessions keep working (8 h). Recovery happens automatically when the attack stops, so the impact is limited and recoverable.
- **Evidence (live):** `ops-org/admin`: 9 wrong passwords (401) followed by the correct password → `HTTP/1.1 429 Too Many Requests` with no `Retry-After`. A minute later, with no wrong attempts, the correct password → 200.
- **Regression assertion:** an HTTP test where address A sends 10 wrong attempts on `tenant/login` in a minute, and then a correct login from address B (trusted-proxy XFF) still returns 200. Possible ways to make it pass:
  - Exempt verified-correct credentials from the account bucket.
  - Use progressive delay rather than a hard refusal.
  - Key the account bucket per address-prefix plus account, and keep a much higher global per-account ceiling.

  Also assert that every login 429 carries `Retry-After` (see API-1).

### SEC-2: Sessions created from a hand-off code outlive logout of the session that issued them (S3)

- **Protection requirement:** logging out should end the sessions that logout is expected to end, and holding a token briefly should not give access that outlives the owner's logout.
- **Location:**
  - `internal/support/handoff.go:63-109`: `redeemHandoff` inserts a new, independent `chat_sessions` row with the same expiry, and nothing links it to the source session.
  - `accounts.go:339-352`: `logout` deletes only `token_hash = caller.tokenHash`.
  - `POST /v1/session/handoffs` (`handoff.go:31-33`) can be called by any bearer session, any number of times.
- **Reachability:** a party holding a session token, for example one leaked from a device or a log. It can mint hand-off codes and redeem them into fresh sibling tokens.
- **Impact:** if the owner logs out after noticing the leak, the leaked token dies but the sibling tokens keep working until the original expiry: 24 h for guests, 8 h for staff, or the requester-session lifetime. The scope is bounded:
  - Actor-wide revocation still ends all of them: staff disable, `revokeRequesterSessions`, platform revocation, and tenant disable.
  - Expiry is never extended.
- **Evidence (live):** guest g1 creates a hand-off, redeems it into token T2, then logs out g1. `GET /v1/session` returns 401 with g1 and **200 with T2**.
- **Regression assertion:** an HTTP test asserts that after `POST /v1/session/logout` with token T1, any token redeemed from a hand-off created by T1 returns 401. The alternative is to document that logout is per device, assert that, and assert that an actor-wide revocation path exists for staff and requesters.

### SEC-3: Visitor context accepts bidi controls in titles and credentials or fragments in URLs, which agents then see (S3)

- **Protection requirement:** text from the requester that is shown to agents should go through the same filter as other requester text (`unsafeRune`: no bidi or format controls). URLs shown to agents should not carry credentials or tokens.
- **Location:** `internal/support/visitor_context.go`.
  - `plainText` (`:120-122`) rejects only `unicode.IsControl`. It is used for `page_title`, `item.title`, `item.id`, `item.price`, `app_*` and `attributes` (`:139-160`).
  - `webURL` (`:124-133`) accepts `http`/`https` with `userinfo` and a fragment.
  - The Web SDK strips these client-side (`web/src/sdk.ts:188-201`), but direct API callers and other SDKs are not filtered.
  - The console renders `page_title` and `item.title` as link text (`web/src/visitor.ts:208-215`).
- **Reachability:** any guest or requester calling `POST /v1/conversations` with `context`.
- **Impact:** agents may see spoofed link text, for example a title containing U+202E that reorders "Refund $1.00", or a URL that carries credentials or tokens. It is not script execution: rendering uses `textContent`, and links are http(s) only. Agents are told the context is unverified. Product cards, subjects and attachment names already reject these characters, so the filtering is inconsistent.
- **Evidence (live):** `POST /v1/conversations` with `page_title:"Order ‮gnp.exe"`, `page_url:"https://user:secret@shop.example/p#access_token=abc"`, `item.title:"Refund ‮00.1$"` and `item.url:"http://user:pw@shop.example/x"` → **200**. For comparison, the same bidi character in a card title or subject returns 400.
- **Regression assertion:** a unit test asserts that `ClientContext.validate()` rejects any field containing `unsafeRune` characters, and either rejects or strips `userinfo` and the fragment from `page_url`, `referrer` and `item.url`. This mirrors the existing card tests.

### SEC-4: `IM_MYSQL_TLS=verify` (the default) accepts a DSN with `tls=skip-verify` to a remote host (S3)

- **Protection requirement:** the documented default "verify" mode (`docs/deployment.md:59`: "reached over TLS with a verified certificate") should refuse unverified TLS to remote hosts, as it already refuses `false` and `preferred`.
- **Location:** `internal/storage/migrate.go:170-176`. Any `config.TLSConfig != ""` other than `false`/`preferred` returns nil, so `skip-verify` is allowed under "verify".
- **Reachability:** operator configuration only. A DSN containing `tls=skip-verify` (copied from examples, for instance) silently disables certificate verification, and the service exposes no setting that reveals it.
- **Impact:** an on-path attacker between a replica and RDS can intercept DB credentials and conversation data. Exploiting this requires both a misconfiguration and network position.
- **Evidence:** code reading (switch logic as cited). Not exercised live: only a local loopback MySQL was available.
- **Regression assertion:** a unit test asserts that `requireTLS(ParseDSN("u:p@tcp(db.example:3306)/im?tls=skip-verify"), "verify")` returns an error naming `IM_MYSQL_TLS=off`.

### SEC-5: Console tenant lookup tells tenant admins which slugs exist (S3)

- **Protection requirement:** the codebase explicitly avoids letting slugs be enumerated (`identity.go:137-139`: "A closed one answers like an unknown one, so slugs cannot be enumerated").
- **Location:** `internal/support/console.go:221-258`. `consoleScope` looks up the slug first: an unknown slug → 404 (`:248`), and an existing tenant that is not the caller's child → 403 (`:256`). The same applies to `/v1/console/trends`.
- **Reachability:** any tenant administrator, including the admins of merchant organizations that a platform creates, via `GET /v1/console/live?tenant=<slug>`.
- **Impact:** a tenant admin can list other organizations' slugs, such as other merchants of the platform, by probing for 403 versus 404. No data is disclosed beyond whether a slug exists.
- **Evidence:** code. Live: the operator admin gets 404 for `nonexist-x`, and the non-admin agent gets 403 for an existing tenant. A non-operator admin was not provisioned, so the 403/404 contrast for one caller is from the code.
- **Regression assertion:** an HTTP test asserts that a non-operator admin gets the same status and body for an unknown slug and for an existing non-child slug.

## 3. Open leads (not confirmed as defects)

- **L-SEC-1:** `deploy/nginx.conf` sends no `Strict-Transport-Security`. The gateway listens on plain 8080, and TLS is terminated in front of it. Confirm that the TLS terminator sets HSTS.
- **L-SEC-2:** CSP `img-src https:` lets product-card images from any HTTPS host load in agents' browsers. This reveals agent IP and open time to a host the requester chooses. It is documented and intentional (`nginx.conf:19-20`, no referrer), so it is accepted-risk wording for the release notes.
- **L-SEC-3:** `unsafeRune` (`identity.go:253-256`) does not cover zero-width characters (U+200B-U+200D, U+2060, U+FEFF) or U+2028/U+2029. These can make two logins, names or labels that look identical. They have low impact.
- **L-SEC-4:** Schema validation runs before authorization. For example, a guest calling `PUT /v1/tickets/sla-policy` or `PUT /v1/console/settings/{name}` gets 422, not 403. No data leaks, but unprivileged callers can learn the request shape of admin endpoints (the schema is public anyway).
- **L-SEC-5:** Web dependency `mermaid` → `katex` has 2 low-severity advisories (GHSA-238p-pmpm-9mq7). It is loaded only in the help center to render bundled diagrams with `securityLevel:"strict"`. Upgrade when mermaid ≥ 12.4 is acceptable.
- **L-SEC-6:** `govulncheck` reports 1 vulnerability in a required module that is not called. Run `-show verbose` to identify and track it.
- **L-SEC-7:** The attachment response's `Content-Security-Policy: sandbox …` header is not asserted by `TestAttachmentsMySQL` (`internal/httpserver/attachments_test.go:192-203`). Add it to the download assertions.
- **L-SEC-8:** Without a platform, guest sessions can be opened for every tenant, including the operator organization created by setup. This is documented behaviour ("Without a platform, anonymous visitors are always allowed"). Confirm it is wanted for standalone production.
- **L-SEC-9:** `/v1/platform/*` has no per-address limit. Invalid assertions cost a signature verification each, and unknown `kid` values trigger at most one JWKS fetch every 30 s. This is acceptable, but a WAF rule is advisable.
- **L-SEC-10:** The setup code is stored in plain text in `setup_codes` and printed in the log. It is single use and removed once an admin exists. Anyone with DB or log access before setup can claim the deployment, which is an expected trust boundary.
- **Not tested live:** platform-mode flows (no JWKS available), attachment download headers (no S3 store; covered by code and the MySQL test), and IPv6 /64 bucketing.
