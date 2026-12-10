# Queue experience

[简体中文](queue-experience.zh-CN.md)

A requester who waits for a person should know where they stand, get help while they wait, and not leave a conversation open forever when they have gone. This page defines queue status for requesters, the bot that answers while they wait, leaving a message, and closing abandoned waits.

Decisions by the user on 2026-12-09:

- Close a waiting conversation when the requester has been offline for N minutes. The close reason is "abandoned".
- After X minutes of waiting, offer to leave a message. The conversation then becomes non-realtime.
- Both timers can be set per queue, and the platform sets the defaults.
- Before a person picks up, a bot sends a welcome and queue status and suggests knowledge-base articles. Bot messages are clearly labelled. No external language model is used.

## Scope

Included:

1. **Queue status for the requester.** `GET /v1/conversations/{id}/queue` returns the state, the position in the queue, the number waiting, the estimated wait, and whether any agent is accepting. The Web client shows it in a banner above the messages while the conversation waits.
2. **Bot.** Each tenant has one bot actor (`actors.role = 'bot'`). Bot messages have `kind: "bot"`, and clients show a "Bot" label next to them.
   - **Welcome.** When a waiting conversation is created, the bot posts a welcome with the queue position and the estimated wait.
   - **Article suggestions.** When the requester writes while waiting, the bot searches the tenant's published articles and posts up to 3 titles. It does not reply when nothing matches.
   - **Agent joined.** When the conversation is assigned, the bot posts "An agent has joined".
   - **Leave-message offer.** After the queue's leave-message time, the bot posts the offer once, with a `leave_message` action.
3. **Leave a message.** `POST /v1/conversations/{id}/leave-message` stores the contact (name, email, phone, note) and marks the conversation as a message (`left_message_at`). It stays in its queue and is routed as before. It is never closed as abandoned. Agents see a "Message" badge and the contact details in the visitor panel.
4. **Abandoned waits.** A job closes waiting conversations whose requester has been offline for the queue's abandon time. Requesters with a registered push device are exempt, because they are notified when an agent replies. The close reason is `abandoned`, and the bot posts a closing note.
5. **Queue policies.** `queue_policies` holds overrides per organization: abandon minutes, leave-message minutes, bot on or off, and automatic replies. The `default` row is the organization default. It covers conversations without a queue and every field a queue leaves empty. Fields the organization leaves empty use the system defaults from runtime settings. Tenant admins edit them on the console page "Queue settings".
6. **Automatic replies in each language.** The welcome and the no-agent text (added to the welcome when no agent is available) can be written in Chinese, English and Malay. For each language, the reply comes from the first of: the queue, the organization default, the system default (`queue.welcome.*` and `queue.offline.*` in runtime settings), and the built-in text. Other bot notes (queue position, agent joined, leave-message offer, closing note) always use the built-in text.
7. **Conversation language.** A conversation's language is fixed when it starts. The client sends `context.locale`: the language the person chose, otherwise the app's or device's language. Without it, the first `Accept-Language` tag is used. Anything that is not Chinese (`zh*`) or Malay (`ms*`), or no language at all, means English. The visitor page sends the language picked on the page; it starts from a `lang` link parameter, then the earlier choice, then the browser language, then English.
8. **Console figures.** The live dashboard adds abandoned conversations in 24 hours, the abandonment rate, and messages left.

Excluded:

- External language models and free-text answers generated from articles. The bot only lists article titles and links.
- Emailing replies to a left message. When the requester gives an email address, the agent sees it and follows up. Linking the conversation to the email channel needs a tenant mailbox and is a follow-up.
- Android and iOS SDK user interfaces. The SDKs get the new fields and methods in a follow-up. Until then, older clients show bot messages as normal text from another author.
- Reception hours. They belong to the guest channel (item 16) and reuse the leave-message flow here.

## Rollout

- The baseline schema (`00001_schema.sql`) has the columns and tables. Nothing changes for existing open conversations until the jobs run.
- Platform defaults: abandon after 10 minutes offline, offer a leave-message after 15 minutes waiting, bot on. An operator can change them in runtime settings. Setting the abandon time or the leave-message time to 0 turns that feature off.
- The `support` package defaults to all features off (`QueueDefaults{}`). The server always calls `ConfigureQueueDefaults` at start with the runtime settings, or the `IM_QUEUE_ABANDON_MINUTES`, `IM_QUEUE_MESSAGE_MINUTES` and `IM_QUEUE_BOT` environment values, and the system replies from `IM_QUEUE_WELCOME_ZH_CN`, `IM_QUEUE_WELCOME_EN_US`, `IM_QUEUE_WELCOME_MS_MY`, `IM_QUEUE_OFFLINE_ZH_CN`, `IM_QUEUE_OFFLINE_EN_US` and `IM_QUEUE_OFFLINE_MS_MY` (empty uses the built-in text). Code that embeds the package without that call behaves as before.
- Abandonment needs realtime presence (Redis). Without it, the job does not run and the console shows no abandon figures.
- Existing waiting conversations, such as the demo ones that have waited 15 hours, are closed as abandoned by the first job run once their requester is offline and has no push device. This is intended, and it is logged.

## Workflow

Conversation states, as derived from the columns:

| State | Condition |
|---|---|
| waiting | `agent_id IS NULL AND closed_at IS NULL AND left_message_at IS NULL` |
| message | `agent_id IS NULL AND closed_at IS NULL AND left_message_at IS NOT NULL` |
| assigned | `agent_id IS NOT NULL AND closed_at IS NULL` |
| closed | `closed_at IS NOT NULL`, with `close_reason` set to `closed` or `abandoned` |

Allowed transitions:

- waiting → message: the requester leaves a message. This is allowed at any time while waiting, not only after the offer.
- waiting → assigned and message → assigned: routing, transfer, or claim, as before.
- waiting → closed (abandoned): by the job.
- any open state → closed (closed): by the requester or the agent, as before.

Rejected transitions:

- Leaving a message on an assigned or closed conversation, or twice, returns 409 with "The conversation is not waiting".
- Queue status for a closed conversation returns `state: "closed"` with no position.
- An agent cannot post as the bot. Bot messages are written only by the server.

## Calculations

- **Position.** 1 + the number of waiting or message conversations in the same tenant and the same queue (`queue_id` equal, with NULL matching NULL) that were created earlier, ordered by `(created_at, id)`. This matches the routing order within a queue.
- **Queue length.** The number of waiting and message conversations in that queue.
- **Available agents.** Enabled agents who are on shift, present (as in routing), and members of the queue (any agent for the default queue). Agents at capacity still count, because they free up as conversations close; the handle time covers that.
- **Estimated wait.**
  - The handle time is the average of `closed_at − first_assigned_at` over conversations of the queue closed in the last 24 hours. With fewer than 3 such conversations, it is 300 seconds.
  - The estimate is `ceil(position ÷ max(1, accepting agents)) × handle time`, rounded up to whole minutes.
  - With no accepting agents, the estimate is absent and `agents_available` is false. The client still shows the position and the count, and says "No agent is available right now".
  - Estimates over 120 minutes are shown as "more than 2 hours".
- **Offline time.** A requester counts as offline when the cross-replica presence check says they are not connected. The offline time is `now − actors.last_seen_at`; the broker updates `last_seen_at` on connect and on disconnect. With no `last_seen_at`, the offline time is `now − created_at`.
- **Abandonment rate.** Conversations closed as abandoned in the last 24 hours ÷ all conversations closed in the last 24 hours. Both counts use `closed_at`, so the rate never exceeds 100%. It is hidden when none were closed.
- **Bot reply limit.** At most 1 suggestion reply per 30 seconds and at most 10 bot messages per conversation. The welcome, the agent-joined note, the offer and the closing note do not count toward the 30-second limit.

## Article search

- The baseline schema (`00001_schema.sql`) has `FULLTEXT INDEX knowledge_search (live_title, live_body) WITH PARSER ngram`, which handles Chinese, English and Malay text. Migration 00004 rebuilds it without the stopword list (with it, ngram drops every two-character token that contains a stopword such as "a" or "i", so words like "main" or "email" were never found) and adds `knowledge_draft_search (draft_title, draft_body)`.
- The knowledge list (`GET /v1/knowledge/articles?q=`) finds candidates with `MATCH … AGAINST (… IN BOOLEAN MODE)`, requiring each run of two or more letters or digits of the query as a phrase, then keeps articles whose title or body contains the whole query (ignoring case), 50 per page by ID. A query without such a run (one character, or only punctuation) reads the organization's articles in ID order until a page is full.
- The query is `MATCH(live_title, live_body) AGAINST (? IN NATURAL LANGUAGE MODE)` on published articles of the tenant (`live_title IS NOT NULL`). It returns the 3 best scores above 0.
- The message text is cut to 200 characters before the search. Messages shorter than 2 characters are not searched.
- A suggestion carries the article ID and title. Requesters can read published articles through the new `GET /v1/conversations/{id}/articles/{article}`, which returns the live title and body only for an article that the bot suggested in that conversation.

## API

```http
GET /v1/conversations/{id}/queue            (requester of the conversation)
→ {"state": "waiting", "position": 3, "waiting": 7, "agents_available": true,
   "estimated_wait_seconds": 600, "left_message": false, "leave_message_offered": true}

POST /v1/conversations/{id}/leave-message   (requester)
{"name": "Aisyah", "email": "aisyah@example.my", "phone": "+60 12-345 6789", "note": "Please call after 6pm"}
→ 200 {"state": "message"}

GET /v1/conversations/{id}/articles/{article}   (requester; only for articles the bot suggested in this conversation)
→ {"id": "…", "title": "…", "body": "…"}

GET  /v1/console/queue-policies?q=&customized=&cursor=&limit=   (tenant admin)
→ {"items": [{"queue": "…", "name": "Pre-sales", "abandon_minutes": null, "message_minutes": 5,
             "bot": null, "replies": {"welcome": {}, "offline": {}}}], "next_cursor": "…"}
GET  /v1/console/queue-policies/{queue}      (tenant admin; queue "default" or an ID)
→ the same fields plus "effective" and "inherited" values
PUT  /v1/console/queue-policies/{queue}      (tenant admin; queue "default" or an ID)
{"abandon_minutes": 10, "message_minutes": null, "bot": true,
 "replies": {"welcome": {"zh-CN": "…", "en-US": "…"}, "offline": {"en-US": "…"}}}
```

The platform creates queues by name, so an organization may have tens of thousands. The list is therefore a page in name order: `limit` is 1–100 (50 by default), `next_cursor` fetches the next page and is absent on the last one, `q` keeps queues whose names contain it (ignoring case), and `customized=true` keeps queues that set at least one value themselves. Each page reads a range of the `queue_name (tenant_id, name)` index from the cursor; names are unique per organization, so the order is stable while queues are added. A search reads only the organization's entries of that index and stops when the page is full. `customized=true` starts from the organization's `queue_policies` rows, which exist only for queues an administrator edited. The organization default is read on its own (`/default`).

Messages gain two fields:

- `kind`: `"chat"` or `"bot"`.
- `bot`: present on bot messages, for example `{"type": "suggestions", "articles": [{"id": "…", "title": "…"}]}`. The other types are `welcome`, `joined`, `offer` (with an `actions` field holding `["leave_message"]`) and `abandoned`.

The `body` always carries readable text with a localized prefix ([Auto-reply], 【自动回复】, [Balasan automatik]), so older clients still show that it is automatic.

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | Project data: `conversations` has no close reason and no waiting timeout. Routing in `routing.go` orders by `(created_at, id)` and checks queue membership, shift, presence and capacity. The broker calls `MarkSeen` on connect and disconnect (`realtime.go`). `RealtimeStatus.Online` checks presence across replicas. `knowledge_articles` has no search. `messages.author_id` must reference an actor, and `actors.role` is `guest` or `agent`. The demo database has conversations waiting since 2026-12-08 22:01 with no `first_response_due_at`, which is why the breach figure is 0. The user decisions above. |
| Scope | See Scope. |
| Rollout | See Rollout. |
| Workflow | See Workflow. |
| Exceptions | No accepting agents: no estimate and the client says so. A queue with no history uses a 300-second handle time. No matching article: no bot reply. Presence unavailable: abandonment is skipped and logged at debug level once per run. A deleted queue is not possible (queues have no delete). Very long welcome text is limited to 500 characters. Large queues: the position query uses the queue index and counts at most 10,000 rows; when the count reaches that, it shows "10,000+". |
| Audit | Abandon closes are logged with the tenant, conversation and offline minutes, and are visible as `close_reason`. Leaving a message records `left_message_at`/`left_message_by`. Policy edits record `updated_at`/`updated_by`. Bot messages are ordinary rows in `messages`. |
| Deletion and retention | No deletion. Contacts live as long as the conversation, under the existing retention. Policies can be cleared field by field, which falls back to the default. |
| Access control | Queue status, leave-message and articles: only the requester of the conversation (guest role and the conversation's `requester_id`). Agents see contacts through the visitor panel, under the existing rules. Policies: tenant admins for their own tenant. Defaults: operators in runtime settings. Bot actors cannot sign in: they have no credentials, sessions or identity rows. |
| Calculations | See Calculations. |
| Modes | Requester: view the banner and leave a message (form with name, email, phone and note). Agent: view only (badges and contact). Admin: the organization default on top; below it, the queues as compact rows in name order (name and a one-line summary of what the queue sets itself, or "Uses the organization default"), with a name search, an All / Customized filter and "Load more" (50 per page). Edit opens one queue in a drawer (a full-screen sheet on phones) with the same inherit-or-own fields. |
| Field dependencies | Leave-message needs at least one of email or phone. The name is optional, up to 80 characters. `message_minutes` applies only while waiting. The welcome falls back to the built-in text in the requester's language (`conversation_contexts.locale`, then the tenant default `en-US`). |
| State actions | Leave a message: the button shows in the banner after the offer, and also from the start through a "Leave a message instead" link. Submitting it shows a confirmation in the conversation. It is not reversible by the requester; an agent replying makes the conversation assigned as usual. Policy save: inline, with errors next to the field. |
| Validation | Email: up to 254 characters with an `@`. Phone: 6–32 characters of digits, spaces and `+-()`. Note: up to 500 characters. Name: up to 80 characters. No control characters. `abandon_minutes`: 0–1440. `message_minutes`: 0–1440. Welcome: 1–500 characters or null. |
| Data model | `conversations`: add `close_reason ENUM('closed','abandoned') NULL`, `left_message_at DATETIME(6) NULL`, `left_message_by BIGINT NOT NULL DEFAULT 0`, `offered_message_at DATETIME(6) NULL`, `offered_message_by BIGINT NOT NULL DEFAULT 0`. `messages`: add `kind ENUM('chat','bot') NOT NULL DEFAULT 'chat'` and `bot JSON NULL`. `actors.role`: add `'bot'`. New `conversation_contacts(tenant_id BIGINT, conversation_id BIGINT, name VARCHAR(80) NOT NULL DEFAULT '', email VARCHAR(254) NULL, phone VARCHAR(32) NULL, note VARCHAR(500) NOT NULL DEFAULT '', created_at DATETIME(6) NOT NULL, created_by BIGINT NOT NULL DEFAULT 0, PK (tenant_id, conversation_id))`. New `queue_policies(tenant_id BIGINT, queue_id BIGINT NOT NULL DEFAULT 0 — 0 is the default queue, abandon_minutes SMALLINT UNSIGNED NULL, message_minutes SMALLINT UNSIGNED NULL, bot BOOLEAN NULL, welcome VARCHAR(500) NULL, updated_at DATETIME(6) NOT NULL, updated_by BIGINT NOT NULL DEFAULT 0, PK (tenant_id, queue_id))`. |
| Time audit | `left_message_at`/`left_message_by`, `offered_message_at`/`offered_message_by` (0 = system), `created_at`/`created_by` and `updated_at`/`updated_by`. `closed_at`/`closed_by` already exist; abandon closes set `closed_by` to the bot actor. |
| Indexes | Abandon job: `conversation_waiting (closed_at, agent_id, left_message_at, created_at)` to find waiting conversations across tenants. Position and length: the existing `conversation_named_queue (tenant_id, queue_id, agent_id, closed_at, created_at)`. Article search: the ngram FULLTEXT index. Bot actor lookup: `actor_role (tenant_id, role)`. Queue list: the existing `queue_name (tenant_id, name)` for order, cursor and search, and the `queue_policies` primary key for the policy of each queue; no new index. |
| DDL | The baseline schema (`00001_schema.sql`) has the columns, tables and indexes above. |
| Localization | Bot texts, banner, form and console page in zh-CN, en-US and ms-MY. The bot writes in the requester's language from `conversation_contexts.locale` (zh*, ms*, otherwise en). |
| Configuration | Runtime settings (operators): `queue.abandon_minutes` (default 10, 0–1440), `queue.message_minutes` (default 15, 0–1440) and `queue.bot` (default true). Per queue (tenant admins): the same three plus the welcome. Changes take effect on the next job run (within 30 seconds). |
| States | Banner: waiting (position, estimate), no agent available, message left, agent joined (banner hidden), closed. Policy page: loading (skeleton rows), no queues yet, no match for the search, no customized queue, load error with retry, loading more, saving in the drawer, saved (shown on the row), error in the drawer. |
| Core workflow impact | Conversation creation posts the welcome in the same transaction. Requester messages while waiting may trigger a suggestion after commit, in the background. Assignment posts the joined note in the routing transaction. Closing gains a reason. Inbox and visitor panel show the message badge and contact. |
| Existing data impact | Existing conversations get `close_reason` NULL (shown as closed), no message state and `kind = 'chat'` for all messages. No backfill. |
| Provider dependencies | MySQL (FULLTEXT ngram, available in 8.0+) and Redis presence (existing). |
| Compatibility | Compatible. New fields are additive; older clients show bot messages as plain text. |
| Conflicts | Routing and the abandon job can race for the same conversation: both lock the row with `FOR UPDATE SKIP LOCKED`, and the job re-checks `agent_id IS NULL` before closing. A requester leaving a message while the job closes it: the row lock serializes them, and the loser gets 409 or skips. |
| Testability | Go: position and estimate with seeded queues and agents; welcome, suggestions (matching and no match), reply limit, joined note, offer after the threshold, leave-message validation and transitions, abandon with offline, online and push-device requesters, policy defaults and overrides, access control; the queue list with 3,000 seeded queues: cursor stability while queues are added, name search, the customized filter, limit bounds, another organization, and the query plan (an index range, no sort). SDK: new endpoints. Browser: the banner shows the position, a bot reply is labelled, leaving a message switches the banner. |
| Acceptance traceability | Each Scope item maps to the tests above. There are no Figma designs; the layout below is the contract. |
| Responsive delivery | Banner: one line on desktop (position · estimate · leave-message link), two lines on phone, with the button full width. The bot label is a small badge before the author name on all widths. The leave-message form is a single column on all widths and stays above the on-screen keyboard. Policy page: compact rows at every width; the search, filter and count wrap on phones. The editor is a 560px drawer from the right on desktop and tablet and a full-screen sheet on phones, with Save and Cancel kept in view at the bottom. |
| Precision | The estimate is an approximation from recent handle times and is labelled "about". Abandonment checks run every 30 seconds, so a close happens up to 30 seconds after the threshold. Presence counts a requester as online while any of their connections is open on any replica. |
