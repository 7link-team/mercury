# Design, end-to-end workflows, UI, localization, accessibility, terminology

- Candidate: `1d42d13`, the demo stack at http://127.0.0.1:5173 (Vite) with API on :8080 (database `im_demo`). The stack was not restarted.
- Method: Playwright MCP browser with isolated contexts per role (guest, agent, console admin, help). The repo e2e (`npm --prefix desktop run test:e2e`) was **not** run. All workflow evidence comes from the live demo stack.
- Accounts: tenant `demo` owner (admin, not operator), tenant `platform` owner (operator) and `platform/agent1` (non-admin).
- Synthetic data created in tenant `demo`: guest conversations "AUDIT guest card flow" (claimed by owner, open), "AUDIT full workflow" (closed), "AUDIT leave message ms" (waiting, message left), and "AUDIT long Subjectwithoutanyspaces…" (waiting). No demo data was deleted.
- Evidence: `evidence/ui/*.png` (paths below are relative to the run folder).
- Working tree note: `git status` shows `MEMORY.md` and `internal/httpserver/openapi_test.go` modified and `.gate-tmp/` untracked. This audit did not make those changes; it wrote only this file and `evidence/ui/`.

## Results by check

| # | Check | Locale / viewport | Outcome | Evidence |
|---|---|---|---|---|
| 1a | Guest enters tenant `demo` and creates a conversation | en-US, 1440 | PASS. The queue banner shows "You are number 1 · 1 waiting · No agent is available…", "Leave a message instead" and the bot welcome. No estimate appeared because no agent was accepting, which is correct. The estimate with an accepting agent was not exercised (see leads). | e2e-02 |
| 1b | Product card offer (`item_title/price/image/url`) | en-US, 1440 | PASS. The offer appears once and Send posts the card. The offer stays hidden after send. The agent sees the card with "Provided by the customer, not verified". | e2e-02, e2e-03, e2e-06 |
| 1c | Agent claims, replies, sends attachment; requester sees it; download | en-US, 1440 | PASS. The bot posts "agent has joined", the reply and `a.txt` reach the guest, and the guest download returns `a.txt`. | e2e-07, e2e-08 |
| 1d | Close | en-US, 1440 | PASS. Both sides show Closed and the guest composer is hidden. | e2e-09 |
| 1e | Leave message (validation, then submit) | ms-MY, 390 touch | PASS. "Masukkan e-mel atau nombor telefon." appears for an empty contact. After submit the banner, bot reply and "Mesej" tag all appear. | e2e-10, e2e-11 |
| 1f | Console: tenant admin live dashboard, queue settings | en-US, 1440 | PASS (with UX-6 and UX-7) | console-04 |
| 1g | Console: operator overview / runtime settings / history | en-US, 1440 | PASS, except E2E-1 | console-05-* |
| 1h | Console permission denied (non-admin), bad password | en-US, 1440 | PASS. Shows "No access…" and "Sign-in failed. Check the tenant, account and password." | console-02, console-03 |
| 1i | Help: 23 articles, one per menu entry, prev/next chain | en-US, ms-MY, zh-CN | PASS. Each menu entry shows exactly one article. The pager runs Introduction to Operations console with no gaps. | help-* |
| 1j | Old anchors | en-US | PASS. `#b2b2c-context` and `#item-context` open "Organizations, queues and context" at the item section. `#b2b2c`, `#b2b2c-revoke` and `#queue-experience` resolve. `#overview` and `#architecture` resolve. `#spring-boot` and `#legacy-secrets` open directly. An unknown hash falls back to Introduction. | help-01 |
| 2a | Empty message chart | en-US, 1440 (platform tenant, 0 messages) | PASS. Axes are drawn with a flat zero line, and the chart reads "No messages in this period." | console-06 |
| 2b | Loading / error states | en-US, 390 / 1440 | Console error states PASS. The staff-login inline status PASSES. The guest-entry and token errors fail (UX-2). | ux-guest-error-offscreen-* |
| 2c | Long content (160-char unbroken subject, 300-char URL, long text) | ms-MY, 390 | PASS. No overflow; scrollWidth equals clientWidth. | ux-long-content-ms-390 |
| 2d | 390 / 900 / 1440, light and dark; workbench, console, help | en-US / ms-MY | PASS. There is no horizontal page scroll on any page at any width, and the dark theme is legible. | ux-*-{390,900,1440}-{light,dark} |
| 2e | Keyboard order and visible focus | zh-CN default, 1440 | PASS. Every focus stop shows a visible ring, the theme radiogroup is a single tab stop, and dialogs close with Esc. The workbench has no skip link (UX-8). | a11y-focus-* |
| 2f | 44 px touch targets | 390 / 900 / 1440 | Partial (UX-9) | — |
| 3 | Localization: console (5 views), workbench + 3 dialogs, help (all articles) scanned for CJK in en/ms and English in zh | en-US, ms-MY, zh-CN | UI chrome is complete in all three locales, with no U+FFFD and no raw keys. Exceptions: UX-1, UX-3, DOC-3. | — |
| 4 | Terminology | all | TERM-1 … TERM-3 | — |
| 5 | Docs accuracy: every `/v1/...` in help/README/docs checked against `docs/openapi.json`, and `IM_*` checked against code | — | Accurate. Every endpoint exists or is marked design-only (`docs/guest-channel.md` is labelled "design, not implemented"). `/v1/mail/inbound/{mailbox}` is registered in code but left out of openapi on purpose (`internal/httpserver/openapi.go:25`). Every documented `IM_*` variable exists. README's `provision` and `migrate` subcommands exist (`cmd/7link-im/main.go:48,53`). Exception: DOC-1. | — |

## Findings

### E2E-1 — S2 — The platform overview counts every tenant with no open conversation as "1 waiting", which raises a false "unattended" alarm
- Steps: Sign in to the console as `platform/owner` and open Platform overview.
- Observed: The tenant table shows `shop-7` with Waiting 1, yet the totals card shows Waiting 1, which is exactly `demo`'s single waiting conversation. The API reports the same split: `totals.waiting=1`, `demo.waiting=1`, `shop-7.waiting=1`. The page raises the warning "1 tenants have visitors waiting and no agent connected: shop-7".
- Cause: `internal/support/console.go:637-641` counts `COUNT(CASE WHEN c.agent_id IS NULL THEN 1 END)` over `tenants LEFT JOIN conversations`. For a tenant with no open conversations the joined row has `c.agent_id` NULL, so it counts as 1. The alarm in `web/src/console/alarms.ts:33` is built from this field. The `active` column correctly uses `COUNT(c.agent_id)`.
- Expected: Waiting 0 for a tenant with no open conversations, and no alarm (docs/console.md: alarm when a tenant has visitors waiting).
- Evidence: console-05-overview-en-1440.png. en-US, 1440.

### UX-1 — S2 — The workbench and visitor page ignore the browser language, forget the chosen language on reload, and the bot then speaks a different language
- Steps: Open `/?tenant=demo` in a browser whose language is en-US or ms-MY.
- Observed:
  - The page always starts in 简体中文. `web/index.html` is hard-coded to zh-CN and `main.ts` never reads `navigator.language`. The console and help do read it (`console/ui.ts:230`, `help.ts:52`).
  - A visitor who switches to English or Bahasa Melayu loses that choice on reload.
  - Bot messages use `navigator.language` (`sdk.ts:212` → `queue_experience.go:412`), not the language chosen on the page. A zh-CN browser user who picked English saw "【自动回复】您好，欢迎咨询！…" in an otherwise English chat. The agent also sees bot text in the requester's language.
- Expected: The same locale resolution as console and help (?lang, then stored choice, then browser), and bot replies in the language shown to the visitor.
- Evidence: ux-01-landing-default-locale-390.png (ms-MY browser, page in zh-CN), e2e-08 (English UI, Chinese bot). en-US/ms-MY, 390/1440.

### UX-2 — S2 — Errors on the workbench start screen render below the fold with no focus move
- Steps: On `/`, enter an invalid tenant ID and select Continue as guest, or enter an invalid agent token, or go offline.
- Observed: The message ("Check your input and try again." / "The request failed. Try again.") goes to `#error` at the bottom of the page. That is y≈968 in a 900 px viewport at 1440 wide, and y≈1607 in an 844 px viewport at 390. The page does not scroll and focus drops to `<body>`, so a sighted user sees nothing happen. The error does have `role=alert`. A closed organization also answers 404 to guests (identity.go:150), so this is the visible symptom when an organization has anonymous visitors turned off.
- Expected: The error appears next to the form that failed, like the staff-login inline status, which works.
- Evidence: ux-guest-error-offscreen-en-390.png, ux-guest-error-offscreen-en-1440.png. en-US.

### UX-3 — S3 — Visitor start screen: copy and structure
- The full-width colon "：" is hard-coded (main.ts:60, :446) and appears in every locale: "Tenant：Demo Support (demo)", "Penyewa：…".
- Visitors see internal terms: "Tenant" / "Penyewa" plus the slug, "Account interface language" on a guest session, and the agent sign-in and agent-token forms on the same screen as "Continue as guest". A first-time visitor sees three sign-in paths (guest, customer session token, staff).
- The connection badge reads "Realtime online" / "实时在线", which is awkward. "Connected" is clearer.
- An invalid agent token reports "Your session has expired. Sign in again." The token was never valid.
- Evidence: e2e-02, ux-01, ux-error-states-en-390. en-US/ms-MY.

### UX-4 — S3 — A guest loses the conversation on reload (open lead; the demo surface may be intentional)
- Reloading `/` after entering as a guest returns to the sign-in screen. The guest session (24 h server-side, identity.go:162) is not kept, so the visitor cannot get back to the waiting conversation, which is later closed as abandoned. Agents are also signed out on reload, because the workbench stores no session (the console does). If the page is meant for visitors in production, this should be at least S2.

### UX-5 — S3 — On phones the conversation is below the fold after creation
- At 390, the side panel (sign-out, language, subject, search, list) stacks above the chat. After "New conversation" the queue banner and composer sit about 750 px further down, and nothing scrolls to them. On the agent workbench, the conversation list comes after about 10 admin controls (routing, schedule, capacity, queues, knowledge, reports, tickets) at every width.
- Evidence: e2e-11-guest-message-left-ms-390.png, ux-workbench-900-dark.png.

### UX-6 — S3 — Console legend style leak: every role legend item gets a green line marker
- In "Online users by role", every item shows a green dash before its coloured swatch. The cause is that `.legend li::before` (console.css:382, for chart legends) also applies to the breakdown legend (console.css:139).
- Evidence: ux-console-role-legend-en-1440.png.

### UX-7 — S3 — Console copy and formatting nits
- "1 tenants have visitors waiting…" has no singular form (console/ui.ts:17).
- Agents with no login name show as raw IDs ("49514265073221632") in the live Agents table.
- The same duration is written "3 min 28 sec" in the Waiting card and "3min28sec" in the figures.
- In KPI cards the number moves vertically depending on whether a detail line exists (Waiting/Active/Agents accepting misalign).
- Evidence: console-04-overview-en-1440.png.

### UX-8 — S3 — The workbench (`/`) has no skip link; console and help do
- Evidence: a11y-focus-workbench-1440.png.

### UX-9 — S3 — Touch targets below 44 px
- The theme switch buttons are 38×38 on all three pages at every width.
- The console trend range buttons ("1 hour / 6 hours / 24 hours") are 38 px high.
- In the workbench, the "Staff schedule" summary is 22 px high, "Visitor details" is 32 px, and the brand link is 30 px.
- All of these are above the WCAG 2.5.8 24 px minimum but below the 44 px project target.

### UX-10 — S3 — Composer: Enter inserts a newline and there is no hint or Ctrl+Enter send
- The `#text` textarea has no keydown handler, so Enter adds a newline. Users of most chat tools expect Enter to send.

### TERM-1 — S3 — Marketplace wording presented as the default model
- `README.md:7`: "Organizations, **merchants**, staff, queues and sessions are created automatically". Merchants are not a general entity.
- Help "Organizations, queues and context" (`web/src/help/en-US.ts:60-61`, mirrored in zh/ms) lists only "Platform organization" and "**Shop organizations**: one per merchant". Line 58 just above says the tree can be any shape.
- The console "Online users by role" always shows a **Merchants** bucket (and the zh/ms equivalents), even for non-marketplace deployments.
- The workbench "Contact platform support" button and the help role table ("Merchant member … merchant workbench", en-US.ts:47) assume a platform-and-shops setup.
- The `B2B2C` string remains only in the legacy anchor alias table (help.ts:200), which is fine.

### TERM-2 — S3 — Tenant vs organization
- The UI says "Tenant / Tenant ID / 租户标识 / Penyewa" (workbench, console login, "Tenant administrator").
- Help and README say "organization" ("Every … belongs to an organization, also called a tenant"; `/?tenant=<organization ID>`; `openGuest(organization)` at en-US.ts:731).
- The SDK signature is `openGuest(tenant)` (sdk.ts:296).
- Pick one user-facing term and use the other only as a parenthetical.

### TERM-3 — S3 — Requester / customer / visitor / guest / "other participant" for the same person
- In one conversation, the agent sees:
  - the label "Guest" in the inbox,
  - "Other participant" on the requester's messages (conversation-copy.ts:56),
  - "Visitor details → Identity: Visitor (not signed in)",
  - "Provided by the **customer**, not verified" on the card (cards.ts:12), even though the requester is a guest.
- The console queue settings use "requester".

### DOC-1 — S3 — The "How it works" architecture diagram and text describe the earlier tenant-secret integration as the main flow
- `web/src/help/architecture.ts` (all locales) draws "Secret manager / tenant secrets", "Server to server, Bearer tenant secret", and `SB->>IM: POST requester-sessions, Bearer tenant secret` (lines 27-29, 44-47, 126).
- It also includes the warning "The tenant secret stays in the Spring Boot backend…" (273) and a troubleshooting row "Wrong tenant secret".
- The same help, under "Integration principle", says new integrations use signed assertions to `POST /v1/platform/sessions` with nothing secret shared, and lists tenant secrets under "Earlier tenant secrets". README says the same.
- Expected: The diagrams show the assertion/JWKS flow, or are labelled as the earlier path.
- Evidence: help-03-diagram-zh-1440.png.

### DOC-2 — S3 — Mixed language in help code samples
- The text diagram `productionLayout` (help/samples.ts:590-597, "Load balancer or ingress (TLS)…") is shared by the zh-CN and ms-MY "Deployment and upgrades" articles. It is the only English prose block in those locales. Comments in other code samples are acceptable.

## Open leads (not filed as findings)
1. **Estimate wait not verified.** The banner's "about N min" estimate needs an agent who is accepting chats but at full capacity, so new chats are not auto-assigned. This was not reproduced on the shared demo.
2. **Mojibake in stored change reasons.** Change history shows reasons stored as U+FFFD ("���գ…"). The UI labels them "Contains unreadable characters", which handles it gracefully. Check whether `PUT /v1/console/settings/{name}` rejects or repairs non-UTF-8 `reason` input. This belongs to the backend or security audit.
3. **Guest sessions for unknown slugs without a platform.** When no platform (JWKS) is configured, `openGuest` for an unknown valid slug goes straight to `createSession` (identity.go:162). Check whether this auto-creates tenants from anonymous traffic. Not tested, to avoid creating tenants.
4. **Operations report time zone.** The workbench Operations report takes dates in UTC ("Tarikh mula · UTC"), while the console shows Asia/Kuala_Lumpur. Confirm this is intended.
5. **Desktop e2e not run.** `npm --prefix desktop run test:e2e` was not run in this audit. It needs a separate DB (`im_audit_e2e`) and a build.
