# Feature reference

[简体中文](features.zh-CN.md) · [README](../README.md)

Details for each feature. Setup and deployment are in the [README](../README.md) and [docs/deployment.md](deployment.md).

## Contents

- [Accounts and sign-in](#accounts-and-sign-in)
- [Queues and assignment](#queues-and-assignment)
- [Conversations](#conversations)
- [Signed-in requesters](#signed-in-requesters)
- [Visitor context](#visitor-context)
- [Realtime controls](#realtime-controls)
- [Operations console](#operations-console)
- [Queue experience](#queue-experience)
- [Quick replies](#quick-replies)
- [Product catalog](#product-catalog)
- [Attachments and voice notes](#attachments-and-voice-notes)
- [Tickets](#tickets)
- [SLA](#sla)
- [Agent shifts](#agent-shifts)
- [Operations report](#operations-report)
- [Email](#email)
- [Mobile notifications](#mobile-notifications)
- [Voice calls](#voice-calls)
- [API reference and help center](#api-reference-and-help-center)

## Accounts and sign-in

| Way in | How |
|---|---|
| Platform integration | Staff open the workbench with `/#handoff=<code>` from the platform (administrators: `/console#handoff=<code>`). The code works once, within one minute. No IM password. See [zero-config.md](zero-config.md). |
| Standalone first admin | Open `/console` and enter the setup code printed in the service log. |
| Command line | Set `IM_BOOTSTRAP_PASSWORD` (12 bytes or more), run `7link-im bootstrap-admin <slug> "<name>" <login>`. Once per tenant. |
| Staff password | `POST /v1/staff/login` with `tenant`, `login`, `password`. |

- Admins issue 24-hour single-use invitations (`POST /v1/staff/invitations`); the invitee sets a password with `POST /v1/staff/invitations/accept`.
- Admins list staff with `GET /v1/staff` (100 per page after `after`, a login; `q` matches logins and display names, `enabled=true` leaves out disabled accounts) and disable an agent with `POST /v1/staff/{id}/disable`. An agent disabled here stays disabled when the platform signs them in again; one revoked by the platform is re-enabled by its next `staff` assertion.
- `POST /v1/session/logout` revokes the current token.
- HTTP permissions are checked against the database on every request. Realtime connections revalidate about every 30 seconds.
- Rate limits per source, shared by all replicas through MySQL: guest entry 30 per minute, login 12, invitation acceptance 12. Staff sign-in is also limited per account: 10 per minute from one address and 100 from all addresses together, so guessing from one place cannot lock the real person out.
- Anonymous visitors, per session each minute: 240 reads, 120 writes, 10 new conversations, 10 attachments; per address: 600 writes and 30 new conversations. IPv6 addresses count per /64.
- Over a limit returns HTTP 429 with `Retry-After`. Only proxies listed in `IM_TRUSTED_PROXY_CIDRS` may supply `X-Forwarded-For`.
- With `IM_PLATFORM_JWKS_URL` set, anonymous chat is closed in each organization until its admin turns on **Anonymous visitors** in the console ("Queue settings"; `GET`/`PUT /v1/console/guest-access`). A closed organization answers 404, like an unknown one. Without a platform, anonymous visitors are always allowed.

## Queues and assignment

- Admins create named queues in the workbench and add or remove agents. Only members see, claim and receive conversations of a named queue.
- The default queue (no queue chosen, and conversations from before queues) is open to every enabled agent of the tenant.
- `GET /v1/queues` returns one page of queues in name order: `q` keeps names containing it, `limit` is 1–100 (50 by default) and `next_cursor` fetches the next page. The platform creates queues by name, so an organization may have tens of thousands; every queue and staff picker in the workbench searches the server as you type instead of loading the whole list.
- An agent with active conversations in a queue must transfer or close them before being removed from it.
- Agents switch automatic assignment on or off. The workbench renews availability every 15 seconds; it expires 45 seconds after the last renewal.
- Capacity per agent defaults to 10 (1 to 100). Automatic assignment picks an available, eligible agent with spare capacity and gives them the oldest waiting conversation they can take. Manual claims and transfers also check capacity.

## Conversations

| Operation | Endpoint |
|---|---|
| Open a guest session | `POST /v1/tenants/{slug}/guest-sessions` |
| Create a conversation | `POST /v1/conversations` (`request_key`, `subject`) |
| Search or page authorized conversations | `GET /v1/conversations/page` (`q`, unread and read progress) |
| List own conversations | `GET /v1/conversations` |
| Transfer targets | `GET /v1/conversations/transfer-targets` (100 per page after `after`, a login; `q` matches logins and display names) |
| Claim, transfer, or close | `POST /v1/conversations/{id}/{claim,transfer,close}` |
| Send text | `POST /v1/conversations/{id}/messages` (`request_key`, `body`) |
| Read messages after a sequence | `GET /v1/conversations/{id}/messages?after=0` |
| Read the latest messages before a sequence | `GET /v1/conversations/{id}/messages?before=` (`last_sequence + 1` for the newest page) |
| Update the read cursor | `PUT /v1/conversations/{id}/read` |

- Reuse the original request key when retrying. MySQL commits a change and its notification together.
- WebSocket clients connect at `/connection/websocket` with their session token. Redis events only tell clients to refresh; message bodies always come from the authorized HTTP history.
- Closing keeps the history.
- The web clients open a conversation at its newest 50 messages and load 50 earlier ones when the reader scrolls to the top or chooses **Load earlier messages**, keeping the reading position; new messages are read forward from the newest one loaded.

## Signed-in requesters

The platform backend signs in customers and merchant members with assertions; see [zero-config.md](zero-config.md) for the claims.

1. Publish the platform's public keys as a JWKS document and set `IM_PLATFORM_JWKS_URL` to its HTTPS address.
2. After authenticating the user, the backend signs an assertion with `act: requester` and posts it to `POST /v1/platform/sessions`:
   - customer: `{"act":"requester","tenant":{"id":"shop-7","type":"merchant"},"sub":"account-14","kind":"customer"}`
   - merchant member asking the platform (after checking the right to represent the shop): `{"act":"requester","tenant":{"id":"platform","type":"platform"},"sub":"member-23","kind":"merchant","org":"shop-7"}`
3. The response carries a one-hour session token and a one-time `handoff` code. Open the support page with `#handoff=<code>`, or give the token to an SDK; keep the private key on the backend.

| Claim | Effect |
|---|---|
| `queue` | Binds the session to the queue with that name, created if missing. A different queue on creation returns 403. `GET /v1/session` returns it and the Web demo offers only that queue. |
| `name` (≤ 160) | Shown to agents. A later assertion without it keeps the stored name. |
| `attributes` (≤ 12) | Verified details shown to agents (label ≤ 32, value ≤ 200 characters). |

- Revoke: `POST /v1/platform/revocations` with an assertion carrying `act: revoke`, `target: requester`, `sub` and `org`. Every token of that identity stops working.
- Agents see the requester type, organization and name in `GET /v1/conversations/page`; a guest appears as `guest`.
- **Contact platform support:** staff of an organization whose parent was set by platform assertions (`tenant.parent`) see **Contact {parent name}** in the workbench. `GET /v1/capabilities` reports `platform_support` for them; `POST /v1/platform-support/sessions` issues a one-hour session as a merchant requester of the parent, with the child organization's ID as the shop. It is not bound to a queue.
- Clients: in the Web, H5 or desktop demo choose **Use a customer session token**; in Android and iOS enter **Customer session token**. Embedded clients use `new SupportClient(session.token, mercuryOrigin)`; Android and Swift pass the session to `authenticated` or call `resumeRequester`.
- End-to-end test: `npm --prefix desktop run test:e2e` with `IM_TEST_BINARY`, `IM_TEST_MYSQL_DSN`, `IM_TEST_REDIS_URL` and `IM_TEST_BROWSER` (Chrome or Edge); add `IM_TEST_S3_*` for image previews.

## Visitor context

Agents see a visitor panel above the messages (`GET /v1/conversations/{id}/context`).

| Source | Data |
|---|---|
| Server, at creation | client IP, User-Agent, Accept-Language |
| Web SDK | channel (web, H5, desktop, mini program), page URL and title, referrer, locale, time zone, item with its variant (`variant_id`, `variant`) |
| Web client URL | `?tenant=<slug>`, `?item_type=product&item_id=…&item_title=…&item_url=…&item_price=…`, `&item_image=…&item_field=Label:Value` (product cards) |
| Integrating backend | verified `attributes` |

Location votes across every configured GeoIP database (MaxMind GeoLite2, IP2Location LITE, DB-IP Lite, ip2region): country by per-country trust, region and city by agreement. The panel shows how many agree and the required attributions.

| Setting | Use |
|---|---|
| `IM_GEOIP_DB` | Static `.mmdb`, `.bin` or `.xdb` files |
| `IM_GEOIP_DIR`, `IM_GEOIP_SOURCES` | Download and refresh every `IM_GEOIP_UPDATE_INTERVAL` (default 24h), e.g. `ip2region,dbip`. One directory per replica. |
| `geolite2` source | also `IM_GEOIP_MAXMIND_ACCOUNT_ID`, `IM_GEOIP_MAXMIND_LICENSE_KEY` |
| `ip2location` source | also `IM_GEOIP_IP2LOCATION_TOKEN` |
| `IM_GEOIP_URL_<NAME>` | Mirror address for a source |
| `IM_VISITOR_IP=off` | Stop recording IPs (also turns off location) |

Design: [visitor-context.md](visitor-context.md), [geoip.md](geoip.md).

### Product cards

A product page can open support with `item_image=` (https) and up to four `item_field=Label:Value` besides `item_title`, `item_price` and `item_url`. A requester who arrives with a product goes to their most recent open conversation in the queue they were sent to, or to a new conversation whose subject defaults to the product title; an open conversation is pointed at the new item (`PUT /v1/conversations/{id}/context/item`). On every page load a "You are asking about" bar above the composer shows the product with its variant state (the chosen values, the options still to choose, or "Choose a variant"), until the conversation's last card is that product and variant or the requester dismisses it for that conversation, product and variant. Only after they select Send product does a message of kind `card` go out (`POST /v1/conversations/{id}/cards`). Both sides see the image, title, price, fields and link; agents see it marked as provided by the customer and not verified. Title up to 120 characters, price up to 32, at most 4 fields, https images and links only. The server never fetches the image or the page; the gateway's CSP allows https images for this. SDKs: `sendCard` on Web, Android and iOS.

A card can name the product variant (`variant_id`, up to 128 characters) with the variant's option values as its fields. With the [product catalog](#product-catalog) configured, the server checks that the variant exists for the product (400 `unknown_variant` otherwise); the card stays unverified. Cards an agent sends from the catalog carry `source: "catalog"` and are shown as verified.

## Realtime controls

- Logout, staff disable and requester revoke close the affected WebSockets on every replica at once.
- Agents see whether the requester is online and when last seen. Admins list online users across replicas (`GET /v1/realtime/users`).

| Limit | Setting | Default |
|---|---|---|
| Connections per user | `IM_REALTIME_MAX_USER_CONNECTIONS` | 20 |
| Commands per connection | `IM_REALTIME_COMMAND_RATE` / `IM_REALTIME_COMMAND_BURST` | 10/s, burst 40 |
| Handshakes per address | `IM_REALTIME_HANDSHAKES_PER_MINUTE` | 60 per replica |

`IM_METRICS_TENANT_LABELS=on` adds connections per tenant to the metrics. Design: [realtime-controls.md](realtime-controls.md).

## Operations console

`/console` (views under `/console/*`, see [routing.md](routing.md)).

| Who | Sees |
|---|---|
| Tenant admin | Own tenant: waiting and active per queue, wait and handling times, last 24 hours, agent load, online users by role, messages per second, minute and hour |
| Parent organization admin | The above, plus statistics of direct children (never their conversations) |
| Operator (admin of `IM_OPERATOR_TENANT`; without it, of the setup organization or the first top-level organization an assertion declares with type `platform`) | Any or all tenants, replicas, dependency probes, outbox, GeoIP feeds; changes runtime settings and the notification providers (Integrations) without a restart |

Changes reach every replica within 5 seconds and are recorded with their reason. Secret settings and provider secrets need `IM_SETTINGS_KEY` (32 bytes, base64). Design: [console.md](console.md).

## Queue experience

- While a requester waits, a labelled bot posts a welcome with queue position, number waiting and estimated wait, and suggests published knowledge-base articles.
- Automatic replies in Chinese, English and Malay, in the language the conversation started in (English when none or another language). Each organization words its own welcome and no-agent text, per queue if needed; the system default and then the built-in text cover what it leaves empty.
- The requester can leave an email or phone number instead of waiting.
- A job closes waits whose requester went offline and offers a leave-message after a long wait.
- Platform defaults are runtime settings (`queue.abandon_minutes`, `queue.message_minutes`, `queue.bot`); tenant admins override them per queue in the console under "Queue settings".

Design: [queue-experience.md](queue-experience.md).

## Quick replies

Texts agents insert into the composer. Organization admins keep shared replies; every agent can keep personal replies that only they see. Agents cannot change shared replies.

| Operation | Endpoint |
|---|---|
| List, search or rank for a conversation | `GET /v1/quick-replies` (`conversation_id`, `q`, `owner=personal\|shared`, `cursor`, `limit`) |
| Read one | `GET /v1/quick-replies/{id}` |
| Create (also "save as quick reply" from a sent message) | `POST /v1/quick-replies` (`shared` for admins) |
| Edit with the revision | `PATCH /v1/quick-replies/{id}` (409 on a stale revision) |
| Delete | `DELETE /v1/quick-replies/{id}` |
| Count an insertion | `POST /v1/quick-replies/{id}/use` |
| Platform sync by external key (admin session) | `PUT /v1/quick-replies/external`, `POST /v1/quick-replies/external/deletions` |

- A reply applies to one product variant (`item_id` + `variant_id`), one product (`item_id`), one queue, or the whole organization. Product and variant match the item the client reported in the conversation context.
- For a conversation the order is variant, product, queue, organization; within each, personal before shared, then use count from the highest, then title. A variant reply never shows for another variant.
- Title up to 80 characters, text up to 2,000 per language (zh-CN, en-US, ms-MY; at least one), shortcut of lowercase letters, digits and hyphens up to 32, unique per owner. Texts may hold `{customer_name}`, `{agent_name}`, `{product_title}` and `{organization_name}`; the client fills them in when the reply is inserted.
- The sync takes up to 100 items, all or none, 60 calls a minute per organization; the same items sent twice change nothing.
- The workbench interface (lightning button and "/" in the composer, a Quick replies tab under Knowledge, "save as quick reply" on sent messages) is planned with the workbench redesign.

Design: [quick-replies.md](quick-replies.md).

## Product catalog

Agents search the integrating platform's products live and send product cards that the server builds from the platform's data. IM stores no catalog. On when `IM_PLATFORM_CATALOG_URL` is set (it needs `IM_SETTINGS_KEY`); `GET /v1/capabilities` reports `catalog`.

| Operation | Endpoint |
|---|---|
| Search (agents) | `GET /v1/catalog/products?q=&cursor=&limit=` |
| One product with its variants (agents; a requester only for the product of their own conversation) | `GET /v1/catalog/products/{id}?conversation_id=` |
| Send a card built from the catalog (assigned agent) | `POST /v1/conversations/{id}/catalog-cards` `{request_key, product_id, variant_id?}` |
| IM's public keys for the platform | `GET /v1/platform/jwks.json` (public, cached 5 minutes) |

- IM signs each call to the platform with its own Ed25519 key (`iss` `7link-im`, `aud` the origin of the catalog URL, 60 seconds, `tenant`, `sub`, `role`) and sends the conversation or user language as `Accept-Language`. The key is created on first need, kept in MySQL with the private half encrypted, and shared by all replicas.
- Products have up to 3 options and 100 variants. A product with variants needs a chosen variant (400 `variant_required`); its option values become the card fields, and its price, image and link replace the product's. A variant that cannot be bought is sent with `available: false` and shown out of stock.
- IM drops products and variants that break the contract (lengths, https-only links, control or text-direction characters), waits at most 3 seconds, reads at most 1 MiB, and caches a product for 30 seconds. Failures answer 503 `catalog_unavailable`; a product the platform does not know answers 404.
- The agent's product search sheet and the customer's variant picker are planned with the workbench redesign.

Design: [product-catalog.md](product-catalog.md). Platform contract and Spring Boot sample: help center, Business backend integration → Product catalog.

## Attachments and voice notes

- Needs the `IM_S3_*` settings (see README). Uploads up to 10 MiB; Web voice notes up to 60 seconds (WebM, Ogg, MP4, MP3, WAV, AAC).
- Upload: `POST /v1/conversations/{id}/attachments?name=example.pdf&kind=file`, body `application/octet-stream`, with `Idempotency-Key`.
- Download: `GET /v1/conversations/{id}/attachments/{sequence}`. Agents who take over a conversation can read its earlier attachments.
- The Web demo previews images and PDF and plays audio and video by extension; everything stays downloadable. Web SDK: `sendAttachment`, `downloadAttachment`.
- Uploads not committed as a message within an hour are removed.
- Closed conversations older than `IM_ARCHIVE_HOT_DAYS` (default 90) move to compressed objects under `archive/` and are read back transparently; `IM_ARCHIVE_RETENTION_MONTHS` (default 24; 0 keeps them forever) deletes them, with or without object storage. `IM_ARCHIVE_CLIENT_IP_DAYS` (default 90; 0 keeps them) clears visitor IP addresses. See [message-storage.md](message-storage.md).

## Tickets

- From a conversation they handle, agents choose "Create or open ticket". One ticket per conversation; creating again returns it.
- Members of a named queue see its tickets; default-queue tickets are open to the tenant's agents. Seeing a ticket does not grant access to the conversation.
- States: in progress, waiting, resolved; resolved tickets can be reopened. Each change records who, when and the revision; a stale revision returns 409.
- Assignment, priority (default normal) and internal notes. Disabling an agent or removing them from a queue releases their assignments.

| Operation | Endpoint |
|---|---|
| Create or open | `POST /v1/conversations/{id}/ticket` |
| List | `GET /v1/tickets` (`after`, `limit`, `status`) |
| Change status | `PUT /v1/tickets/{id}/status` (`revision`, `status`) |
| Assign, prioritize, note | `PATCH /v1/tickets/{id}` (`revision`, `action`: `assignment`/`priority`/`note`, `value`) |
| Candidates | `GET /v1/tickets/{id}/assignees` (100 per page after `after`; `q` matches logins and display names) |
| History | `GET /v1/tickets/{id}/events` |

## SLA

Set per queue in "Manage queues" or through `GET`/`PUT /v1/tickets/sla-policy` (omit `queue_id` for the default queue).

| Target | Rule |
|---|---|
| Resolution (`0`–`43200` minutes, 0 = off) | Taken from the queue at creation. The clock keeps running while waiting. A reopened ticket restarts from the reopen time with the same target. |
| First response (`first_response_minutes`) | Starts at conversation creation; the first agent message (text, attachment or voice note) counts. Closing before a reply counts as cancelled. |
| Business hours (`business_hours`) | `mode: "always"`, or `mode: "business"` with an IANA `time_zone` and `days` (`weekday` 0 = Sunday, `start_minute`, `end_minute`). Up to 100 `exceptions` per queue (`date`, `closed`, or special hours). Only business minutes count; daylight-saving gaps are skipped. |
| Automatic escalation (`escalate_overdue`, off by default) | Overdue unanswered conversations are marked escalated in the inbox; overdue unresolved tickets become urgent. Runs on every replica inside one MySQL transaction. |

## Agent shifts

- Admins set up to 120 non-overlapping shifts per agent under "Agent shifts" (entered and shown in UTC; the API accepts RFC 3339 with offsets).
- With shifts on, automatic assignment needs the agent online, in a shift, in the queue and with capacity. Shifts on but empty pauses their automatic assignment. Manual claims are unaffected.
- `GET /v1/staff/{id}/schedule`; `PUT /v1/staff/{id}/schedule` with `enabled`, `revision` and the full `shifts` list (`starts_at`, `ends_at`). Stale revisions return 409.

## Operations report

- "Operations report" in the workbench, filtered by UTC dates and all, default or one queue.
- Counts conversations created in the period (incoming, waiting, active, closed) with linked tickets, time to first assignment, first response, first resolution, SLA attainment and current agent distribution.
- `GET /v1/reports/operations?from=…&to=…` (RFC 3339, end exclusive, at most 93 days), `queue` empty, `default` or an ID; agents page with `after_agent`.

## Email

1. Give every replica the same `IM_MAIL_CONFIG` file: an array of mailboxes with `id`, `tenant`, optional `queue_id` and a `token` of at least 32 bytes.
2. A trusted gateway posts to `POST /v1/mail/inbound/{mailbox}` with `X-IM-Mail-Token` and JSON `sender`, `message_id`, optional `in_reply_to`, `subject`, `text`. Duplicates are dropped by mailbox and Message-ID; replies from the same sender join the active thread.
3. For agent replies add `outbound` (`url`, `token`, `message_id_domain`). The gateway receives `mailbox`, `to`, `subject`, `text`, `message_id`, `in_reply_to`; it must persist `Idempotency-Key` and keep the Message-ID.

The workbench shows pending, accepted by gateway, or failed. Connection failures, 408, 429 and 5xx retry up to 8 times with the same Message-ID. Final delivery and bounces belong to the gateway. Outbound mail is plain text.

## Mobile notifications

- Operators configure push apps (uploading the APNs `.p8` key and the FCM service-account JSON), SMS providers and routes, the email gateway and WhatsApp in the console under Integrations: secrets are write-only and sealed with `IM_SETTINGS_KEY` (without it the page is read-only), Test sends with unsaved values, saves need a reason and are listed in the change history, and every replica applies a change within 5 seconds without a restart. Each SMS provider and the email gateway gets a generated delivery report URL to copy, with Rotate key. A console value overrides the `IM_PUSH_CONFIG` item and Reset returns to it; `IM_CONSOLE_LOCK` keeps listed kinds in the environment. Design: [provider-config.md](provider-config.md).
- `IM_PUSH_CONFIG` names the optional shared provider file, the starting value of each provider. `apps` maps 1–32 app IDs to their own credentials (the earlier single-app file still works as the app `default`). APNs: `key_file`, `key_id`, `team_id`, `topic`, `sandbox`, and `pushkit: true` for background calls (`.voip` topic). FCM: `credentials_file`, `project_id`. Optional `sms`, `email` and `whatsapp` sections configure the other notification channels; see [notifications.md](notifications.md).
- Apps register device tokens with a signed-in session and provide the localized text `IM_NEW_MESSAGE` (iOS) or `im_new_message` (Android).
- Before sending, the worker rechecks that the device is still registered to the person with the same token and has not expired, that the person is still enabled, and that the message is still unread by a participant of the conversation (for a call: still ringing for them while the caller's session is valid). Sessions no longer bind devices: a device stays until logout, a revoke, a disabled staff account, an invalid token, or 90 days after it was last registered. Up to six attempts; a notification lives at most 15 minutes. Apps fetch the body through the conversation API.
- Incoming calls use the `incoming_call` event (conversation ID, call ID, expiry): PushKit on iOS, high-priority FCM data on Android.

## Voice calls

- One Agora project for everyone: `IM_AGORA_APP_ID` and `IM_AGORA_APP_CERTIFICATE`.
- Per-tenant providers: `IM_RTC_CONFIG`, which takes precedence.

See [rtc-providers.md](rtc-providers.md).

## API reference and help center

- OpenAPI at `/openapi.json` and `/openapi.yaml`, interactive reference at `/docs`, landing page at `/`. `IM_API_DOCS=off` removes them.
- `7link-im openapi --out docs/openapi.json [--format json|yaml]` exports the document without a database; a test fails when the committed [openapi.json](openapi.json) drifts.
- `/help` covers visitors, agents, admins, operators and the Spring Boot integration in three languages.
- Design: [api-docs-and-help.md](api-docs-and-help.md). Page addresses: [routing.md](routing.md). Integration architecture: [integration-architecture.md](integration-architecture.md).
