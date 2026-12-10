# Quick replies

[简体中文](quick-replies.zh-CN.md)

Agents answer the same questions many times a day. Quick replies are texts an agent inserts into the composer instead of typing them again. The organization keeps a shared set; every agent can keep their own. Replies can target one product variant, one product, one queue or the whole organization, and the list for a conversation shows the closest ones first. The integrating platform can keep shared replies in step with its own catalogue or FAQ.

Decisions by the user on 2026-12-10:

1. **Ownership.** Shared replies belong to the organization and are maintained by its administrators. Any agent can keep personal replies that only they see. Agents cannot change shared replies.
2. **Scope and ranking.** A reply applies to one product (matched by the product ID the client reports in the conversation context), one queue, or the whole organization. With a conversation the list shows product replies, then queue replies, then general ones; within a level, personal before shared, then use count from the highest, then title.
3. **Platform sync.** The platform upserts shared replies by its own external key, idempotently, and deletes by key. It authorizes with an admin staff session from the existing assertion (`POST /v1/platform/sessions`, `act` `staff`, `role` `admin`). At most 100 items per call.
4. **Save from a conversation and usage.** An agent creates a personal reply and an administrator a shared one from text the client supplies (the client pre-fills it from a sent message). `POST /v1/quick-replies/{id}/use` counts an insertion and records when and by whom; it ranks replies and is kept as a future learning signal. No AI work now.
5. **Variants (added the same day).** Products have variants (SKU, such as colour and size). A reply can also target one variant of a product: scope is exactly one of variant (`item_id` + `variant_id`), product (`item_id`), queue or organization. The conversation context carries the variant the customer asks about (`item.variant_id`, `item.variant`). Ranking is variant, product, queue, general. A variant reply never shows for another variant of the same product; a product reply shows for every variant. Product cards and a product catalogue are a separate, open decision and are not part of this work.

## Scope

Included:

1. Table `quick_replies` and the context columns `conversation_contexts.item_variant_id` and `item_variant` (migration `00002_quick_replies.sql`).
2. API under `/v1/quick-replies` (see [API](#api)): list with ranking, search, owner filter and cursor pages; read one; create; edit with revision; delete; count a use; batch sync and delete by external key.
3. `ContextItem.variant_id` (up to 128 characters) and `ContextItem.variant` (up to 120), stored with the other context fields and shown to agents as unverified.
4. Web SDK types and methods (`quickReplies`, `quickReply`, `createQuickReply`, `updateQuickReply`, `deleteQuickReply`, `useQuickReply`, `syncQuickReplies`, `deleteSyncedQuickReplies`), the helpers `quickReplyText` and `fillQuickReply`, and `pageContext` keeping the variant fields.
5. OpenAPI (tag "Quick replies"; the sync operations are under "Integration" with Spring Boot and curl samples), help center (Business backend → Organizations, queues and context → Quick replies from your catalogue, three languages), `docs/features`.

Excluded:

- Any client besides the Web workbench. The Web workbench interface is described under [Interface](#interface).
- Android and iOS SDKs. They gain the variant fields and quick-reply calls in a follow-up.
- AI suggestions or learning from use counts, product cards for variants, a product catalogue, import or export files, folders or tags, sharing a personal reply (an administrator creates a shared copy instead), attachments in replies.

## Rollout

- Migration `00002_quick_replies.sql` only adds a table and two nullable columns. Servers apply it at start-up (or `7link-im migrate`); a binary of the previous release ignores the new columns, so a rolling upgrade works.
- No settings or flags. The API is available to every organization as soon as the server runs the new binary.
- Existing conversations have no variant (`NULL`), so they match product, queue and general replies only.

## Workflow

A reply has no status field. Its life:

| From | Action | To | Who |
|---|---|---|---|
| — | create (`POST /v1/quick-replies`) | exists, revision 1 | any agent (personal); administrator (`shared: true`) |
| — | sync with a new key | exists, revision 1, `external_key` set | administrator session |
| exists | edit (`PATCH`, current revision) | exists, revision + 1 | owner (personal); administrator (shared) |
| exists | sync with the same key and other content | exists, revision + 1 | administrator session |
| exists | sync with the same key and the same content | unchanged, same revision | administrator session |
| exists | use (`POST .../use`) | exists, `use_count` + 1, same revision | anyone who can see it |
| exists | delete, or delete by key | gone (physical) | owner (personal); administrator (shared) |

Rejected transitions:

- Edit with a stale revision: 409. The client reads the reply again (`GET /v1/quick-replies/{id}`) and retries.
- An agent editing or deleting a shared reply: 403. Anyone touching another agent's personal reply or another organization's reply: 404, as if it did not exist.
- Changing the owner, or turning a personal reply into a shared one: not possible through the API. The administrator creates a shared reply from the same text.
- Requesters (customers, guests, merchant members) calling any quick-reply operation: 403.

## Calculations

Ranking for a conversation, from first to last, on the replies the caller can see (shared ones and their own) that fit the conversation:

1. Level: variant (0), product (1), queue (2), organization (3).
2. Personal before shared.
3. `use_count` from the highest.
4. `title` in the column collation (`utf8mb4_0900_ai_ci`: case and accents ignored).
5. `id` from the lowest, so the order is total and pages never repeat or skip.

A reply fits a conversation when `queue_id` is empty or equals the conversation's queue, and `item_id` is empty or equals the context item ID with `variant_id` empty or equal to the context variant ID. The context item counts as a product when its `type` is `product` or absent; an order, service or other item matches no product reply. Product and variant IDs compare exactly (binary collation), as the client reported them.

Without `conversation_id`, every visible reply is listed in the same order.

`use_count` adds 1 per call and stops at 4,294,967,295 (`INT UNSIGNED`).

No monetary or tax values are involved.

## API

```http
GET    /v1/quick-replies?conversation_id=&q=&owner=personal|shared&cursor=&limit=30   listQuickReplies
GET    /v1/quick-replies/{id}                                                         getQuickReply
POST   /v1/quick-replies                                                              createQuickReply
PATCH  /v1/quick-replies/{id}                                                         updateQuickReply
DELETE /v1/quick-replies/{id}                                                         deleteQuickReply
POST   /v1/quick-replies/{id}/use                                                     useQuickReply
PUT    /v1/quick-replies/external                                                     syncQuickReplies
POST   /v1/quick-replies/external/deletions                                           deleteSyncedQuickReplies
```

```json
POST /v1/quick-replies
{"shared": true, "title": "Shipping time", "shortcut": "ship",
 "texts": {"zh-CN": "{customer_name}您好，2 天内发货。", "en-US": "Hi {customer_name}, it ships within 2 days."},
 "item_id": "sku-1001", "variant_id": "sku-1001-red-l"}

→ {"id": "…", "shared": true, "title": "Shipping time", "shortcut": "ship", "texts": {…}, "scope": "variant",
   "item_id": "sku-1001", "variant_id": "sku-1001-red-l", "use_count": 0, "revision": 1,
   "created_at": "2026-12-10T09:00:00Z", "editable": true}

PATCH /v1/quick-replies/{id}
{"revision": 1, "title": "Shipping", "shortcut": "", "item_id": "", "variant_id": "", "queue_id": "…"}

GET /v1/quick-replies?conversation_id=…&limit=30
→ {"items": [ … ], "next_cursor": "…"}

PUT /v1/quick-replies/external     (administrator session)
{"items": [{"external_key": "sku-1001/shipping", "title": "Shipping time", "texts": {"en-US": "…"},
            "item_id": "sku-1001", "variant_id": "sku-1001-red-l"},
           {"external_key": "faq:returns", "title": "Returns", "texts": {"zh-CN": "…"}, "queue": "After-sales"}]}
→ [{"external_key": "sku-1001/shipping", "id": "…", "outcome": "created"},
   {"external_key": "faq:returns", "id": "…", "outcome": "unchanged"}]

POST /v1/quick-replies/external/deletions   (administrator session)
{"external_keys": ["sku-1001/shipping", "never-synced"]}
→ {"deleted": 1}
```

The response of `PATCH` and of `use` is the reply. `DELETE` returns `{"completed": true}`.

### Placeholders

Texts may hold `{customer_name}`, `{agent_name}`, `{product_title}` and `{organization_name}`. The server stores them as written and only checks that every brace belongs to one of these four. The client replaces them when the agent inserts the reply into the composer, from what it already shows: the requester's name in the visitor panel, the agent's own display name, the context item title, and the organization name from `GET /v1/session`. A placeholder without a value stays in the text, so the agent sees it and edits it before sending. The Web SDK's `fillQuickReply(text, values)` does this; `quickReplyText(reply, locale)` picks the text for the conversation language, then English, then the first language that is set.

## Interface

Built in the Web workbench (`web/src/quick-replies.ts`; no Figma frames exist):

- **Composer.** The lightning button in the composer tools, or `/` at the start of an empty message, opens a picker of the replies ranked for the open conversation (`GET /v1/quick-replies?conversation_id=…&limit=100`). It is a popover above the composer on wide screens and a bottom sheet on phones, and is offered only to the agent assigned to an open chat conversation. Typing (after `/`, or in the picker's search field) filters by title, shortcut and text; when the first page was not everything, the filter is sent to the server as `q` after 200 ms. Arrow keys move, Enter inserts, Escape closes and returns focus to the message box. Each row shows the title, the level badge (This variant, This product, the queue name, General), Personal for the agent's own replies, the shortcut and a two-line preview. Loading, an error with Try again, no replies (with Manage quick replies for administrators) and no match are shown in the picker.
- **Inserting.** The text for the conversation language (`quickReplyText`) has its placeholders filled: `{customer_name}` from the conversation context or requester, `{agent_name}` from `name` of `GET /v1/session` (the agent's display name, or login name when none is set), `{product_title}` from the context item when it is a product, and `{organization_name}` from the session's organization. A placeholder without a value is removed. The text goes in at the cursor (or replaces the `/query`); it is never sent by itself, and inserting is refused when the message would exceed 4,000 characters. `use` is called for each inserted reply once the message is sent.
- **Knowledge view.** A Quick replies tab beside Articles lists the visible replies with the owner filter (All, Personal, Shared), search and Load more, and creates, edits and deletes replies marked `editable` (delete asks for confirmation). Synced replies say that the next sync replaces edits; agents see shared replies read-only. A stale revision (409) loads the latest version and asks the agent to make the change again.
- **Sent messages.** "Save as quick reply" on the agent's own text messages opens a form with the text, its language and the scopes the conversation offers (whole organization, this queue, this product, this variant). Agents save personal replies; administrators can also share.

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | User decisions above. Project sources: `ContextItem` in `internal/support/visitor_context.go` (ID up to 128 characters, filtered with `plainText`); `ReplyText` in `internal/support/queue_experience.go` (500 characters per language, so a new type with the same keys and 2,000 is used); `knowledge.go` and `shifts.go` return 409 on a stale revision; inbox cursor pages in `inbox.go`; queue names are created on first use by `ensureQueue` in `platform.go`; staff assertions give `role` `admin` sessions; `countRequest` in `rate.go` is the shared per-minute limiter; `secured` in `http.go` caps request bodies at 32 KiB. |
| Scope | See [Scope](#scope). |
| Rollout | See [Rollout](#rollout). |
| Workflow | See [Workflow](#workflow). |
| Exceptions | No replies: `{"items": []}`. Conversation without an item, or with an order, service or other item: only queue and general replies. Conversation without a queue: no queue replies. Conversation the agent cannot see (another agent's, a closed one never assigned to them, a queue they are not in, another organization's): 404. Unknown queue ID or another organization's queue: 404. Text in no language the conversation uses: the client falls back to English, then any set language. Large lists: pages of 1–100 (default 30) with an opaque cursor; a malformed cursor answers 400. Longest values: title 80, each text 2,000, so a 100-item batch of three 2,000-character texts in 4-byte characters (2.4 MB) fits the 3 MiB sync body. Use count at its maximum stays there. Rate limit reached: 429 with `Retry-After`. |
| Audit | Each row records `created_at`/`created_by`, `updated_at`/`updated_by` (content edits and sync updates), `last_used_at`/`last_used_by`, and `revision` (content changes). Sync writes record the administrator actor of the platform session, whose platform subject identifies the integration. Deletions are physical and leave no row; the request appears in the HTTP access log and metrics (operation `deleteQuickReply` or `deleteSyncedQuickReplies`). |
| Deletion and retention | Physical deletion by the owner (personal) or an administrator (shared), or by external key. No automatic expiry. Personal replies stay when their agent is disabled or revoked; they become visible again if the person is restored. Replies are not part of conversation archives or the retention purge. Deleting a queue is not possible in the product, so the queue foreign key never blocks. |
| Access control | Client: any staff client with a bearer session; requesters get 403. Role: agents list, read and use shared and their own replies, and create, edit and delete their own; administrators also create, edit and delete shared replies and call the sync operations. Tenant: the organization comes from the session; other organizations' replies, conversations and queues answer 404. Data: personal replies are visible only to their owner, including to administrators (404). Shop: each shop is its own organization, so its replies are separate. |
| Calculations | See [Calculations](#calculations). |
| Modes | List: composer panel (ranked for a conversation) and management tab (owner filter, search, pages). Create: title, texts, shortcut, scope, and Shared for administrators. Edit: the same fields; owner and external key cannot change. View: `GET /v1/quick-replies/{id}`, used after a 409. Restrictions: `editable` false hides edit and delete in the interface; the server enforces them regardless. |
| Field dependencies | `shared` needs an administrator. At most one of `queue_id` and `item_id`; `variant_id` needs `item_id`; none means the whole organization. Sync items may give `queue` (a name, created if missing) instead of `queue_id`, never both. `queue_id` must name a queue of the caller's organization. Edit: absent fields keep their value; an empty `shortcut`, `queue_id`, `item_id` or `variant_id` clears it, and the result must still satisfy these rules (clearing `item_id` while a variant remains answers 400). `texts` in an edit replaces all three languages. |
| State actions | Delete: the planned interface asks for confirmation; it cannot be undone (a synced reply comes back with the next sync of its key). Use: called after the text is inserted, not when the message is sent; failure is ignored by the interface. Save from message: opens the create form pre-filled; nothing is saved until the agent confirms. Failures show the server's message next to the form; 409 offers to reload the reply. |
| Validation | Title: 1–80 characters after trimming, one line, no control or text-direction characters. Texts: per language up to 2,000 characters after trimming, CR LF stored as LF, line breaks allowed, no other control or text-direction characters (U+202A–U+202E, U+2066–U+2069, U+200E, U+200F, U+061C), at least one language non-empty, and braces only as `{customer_name}`, `{agent_name}`, `{product_title}` or `{organization_name}`. Shortcut: optional, `^[a-z0-9][a-z0-9-]{0,31}$`, unique per organization and owner (shared replies share one namespace). `item_id`, `variant_id`: up to 128 characters, one line, as `ContextItem.id`. `external_key`: `^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`, unique per organization, case-sensitive. Search `q`: up to 100 characters, matched as a literal substring of title, shortcut and each language. Batch: 1–100 items, keys unique within the batch. Context variant: `variant_id` up to 128 and `variant` up to 120 characters, one line. Schema violations (lengths, item counts, `limit`) answer 422; rule violations answer 400; duplicate shortcut 409. |
| Data model | See [DDL](#ddl). `owner_id` 0 means shared, otherwise the agent's actor ID (no foreign key, because 0 is not an actor). `texts` is a JSON object with the keys `zh-CN`, `en-US`, `ms-MY`. `revision` starts at 1. `use_count` starts at 0. `conversation_contexts` gains `item_variant_id VARCHAR(128) NULL` and `item_variant VARCHAR(120) NULL`. |
| Time audit | `created_at`/`created_by`, `updated_at`/`updated_by` (`updated_at` NULL until the first change, like `tenants.updated_at`), `last_used_at`/`last_used_by`; every `_by` is `BIGINT NOT NULL DEFAULT 0` (0 = system). The context columns are covered by the existing `conversation_contexts.created_at`/`created_by`. |
| Indexes | Primary key `(tenant_id, id)`. `quick_reply_shortcut (tenant_id, owner_id, shortcut)` unique; MySQL allows many NULL shortcuts in a unique index, which gives the "unique when set" rule without a conditional index (PostgreSQL would need `WHERE shortcut IS NOT NULL`; not used here). `quick_reply_external_key (tenant_id, external_key)` unique, likewise NULL for replies not synced. Since migration 00004 the ranking reads indexes already in rank order, so a page costs the same with ten replies or a hundred thousand: the stored column `scope_level` (0 variant, 1 product, 2 queue, 3 organization) and `quick_reply_rank (tenant_id, owner_id, scope_level, use_count DESC, title)` serve the list without a conversation and the general level; `quick_reply_item_rank (tenant_id, item_id, variant_id, owner_id, use_count DESC, title)` the conversation's variant and product; `quick_reply_queue_rank (tenant_id, queue_id, owner_id, use_count DESC, title)` its queue and the foreign key to `support_queues`. Each level and owner (personal, shared) is one index range read from the cursor for at most a page; only those at most eight short ranges are merged. A search reads the same ranges and stops when a range has a page; a term that matches almost nothing reads the caller's ranges in full. |
| DDL | See [DDL](#ddl). |
| Localization | Reply texts are stored per language (zh-CN, en-US, ms-MY). The API's error details are English problem details, as in the rest of the API. The planned interface copy is in [Planned copy](#planned-copy) in all three languages; Malay strings are the longest, so buttons and badges must wrap or truncate with a tooltip. No source translation is missing. |
| Configuration | None at runtime. Fixed limits in code: 100 items per batch, 60 sync or delete-by-key calls per minute per organization, 3 MiB sync body, 32 KiB for other requests, page size 1–100 (default 30). Replies are content managed by administrators, agents and the platform, changed at any time. Enumerations: `scope` `variant`, `product`, `queue`, `organization`; `owner` `personal`, `shared`; sync `outcome` `created`, `updated`, `unchanged`. |
| States | Default: no replies. Undefined: a language with no text uses the fallback in `quickReplyText`. Ambiguous: a personal and a shared reply with the same shortcut both appear, personal first; an administrator's edit of a synced reply lasts until the platform syncs that key again. |
| Core workflow impact | Conversation creation stores two more nullable context columns. Agents' visitor panels receive `item.variant_id` and `item.variant`. Nothing else changes in sending, routing, archiving or retention. |
| Existing data impact | Up: adds `quick_replies` and the two nullable context columns; existing rows get NULL. Down: drops `quick_replies` and the two columns, which deletes all quick replies and recorded variants. |
| Provider dependencies | MySQL 8.0.16 or later for enforced `CHECK` constraints and the `->>` JSON operator (the project requires MySQL 8.4). No external service. |
| Compatibility | Compatible upgrade. New operations and optional fields only; existing clients keep working. |
| Conflicts | Two syncs creating the same new key race on the unique key; the loser retries the whole batch (up to 3 attempts) and then answers 409. A batch can move a shortcut between its own replies (changing shortcuts are released first). An administrator's edit of a synced reply is replaced by the next sync of that key. Concurrent edits use the revision (409). Use counts from many agents are single-row increments and never conflict. |
| Testability | Go, `internal/httpserver/quick_replies_test.go` (`TestQuickRepliesMySQL`, MySQL): isolation (other organization 404 on read, edit, delete, use, list and conversation; another agent's personal reply 404; agent editing or deleting a shared reply 403; requester 403; no token 401), ranking for two variants of one product and for another agent, owner filter, search over title, shortcut and text ignoring case with literal wildcards, cursor pages equal the full ranking, validation (lengths 422, blank title, empty texts, unknown placeholder, stray brace, text direction, control character, queue with product, variant without product, shortcut pattern, unknown and foreign queue 404, duplicate shortcut 409), edit (stale revision 409, scope moves and clears, revision and `updated_at`), use counter, sync (admin only, created then unchanged with the same IDs, update by key keeps the use count, queue created by name, shortcut move within a batch, all-or-none on a shortcut clash, duplicate and malformed keys, item limits, a full 100-item batch of 2,000-character texts), delete by key (admin only, other organization deletes nothing, repeat deletes nothing, 100 keys), owner and admin deletes. `internal/support/quick_replies_test.go`: placeholders, text rules, cursor encoding. `visitor_context_test.go`: variant validation. Web: `web/test/sdk.mjs` covers every SDK call and the text helpers. |
| Acceptance traceability | Decision 1 → isolation and edit tests. Decision 2 and 5 → ranking tests for the red and blue variants and agent B. Decision 3 → sync and delete-by-key tests. Decision 4 → create (personal and shared) and use tests. No Figma designs exist for the planned interface; they are missing and belong to the workbench redesign. |
| Responsive delivery | Planned, with the workbench redesign: desktop (1200 px and up) shows the panel above the composer, anchored to it, up to 8 rows with the list scrolling inside it; tablet (768–1199 px) the same panel at full composer width with 44 px rows; phone (320–767 px) a bottom sheet over the on-screen keyboard's safe area with 44 px rows, titles truncated to one line and the text preview to two. The management tab is a table on desktop and cards on tablet and phone. No screenshots exist yet because no interface is built in this change. |
| Precision | All limits above are enforced by the server and covered by tests, except the interface items, which are planned. "Ranked" means the exact order in [Calculations](#calculations). |

## DDL

```sql
ALTER TABLE `conversation_contexts`
  ADD COLUMN `item_variant_id` varchar(128) DEFAULT NULL,
  ADD COLUMN `item_variant` varchar(120) DEFAULT NULL;

CREATE TABLE `quick_replies` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `owner_id` bigint NOT NULL DEFAULT '0',
  `title` varchar(80) NOT NULL,
  `shortcut` varchar(32) DEFAULT NULL,
  `texts` json NOT NULL,
  `queue_id` bigint DEFAULT NULL,
  `item_id` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,
  `variant_id` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,
  `external_key` varchar(128) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `revision` bigint NOT NULL DEFAULT '1',
  `use_count` int unsigned NOT NULL DEFAULT '0',
  `last_used_at` datetime(6) DEFAULT NULL,
  `last_used_by` bigint NOT NULL DEFAULT '0',
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime(6) DEFAULT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`id`),
  UNIQUE KEY `quick_reply_shortcut` (`tenant_id`,`owner_id`,`shortcut`),
  UNIQUE KEY `quick_reply_external_key` (`tenant_id`,`external_key`),
  KEY `quick_reply_owner` (`tenant_id`,`owner_id`,`use_count`),
  KEY `quick_reply_queue` (`tenant_id`,`queue_id`),
  KEY `quick_reply_item` (`tenant_id`,`item_id`,`variant_id`),
  CONSTRAINT `quick_reply_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `quick_reply_queue` FOREIGN KEY (`tenant_id`, `queue_id`) REFERENCES `support_queues` (`tenant_id`, `id`),
  CONSTRAINT `quick_reply_one_scope` CHECK ((`queue_id` is null) or (`item_id` is null)),
  CONSTRAINT `quick_reply_variant_needs_item` CHECK ((`variant_id` is null) or (`item_id` is not null)),
  CONSTRAINT `quick_reply_synced_shared` CHECK ((`external_key` is null) or (`owner_id` = 0))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

Down drops the table and the two columns.

Migration 00004 adds `scope_level tinyint GENERATED ALWAYS AS (CASE WHEN variant_id IS NOT NULL THEN 0 WHEN item_id IS NOT NULL THEN 1 WHEN queue_id IS NOT NULL THEN 2 ELSE 3 END) STORED` and replaces `quick_reply_owner`, `quick_reply_queue` and `quick_reply_item` with the three rank indexes listed under Review dimensions, Indexes. Its Down restores them.

## Planned copy

| Key | zh-CN | en-US | ms-MY |
|---|---|---|---|
| Composer button | 快捷回复 | Quick replies | Balasan pantas |
| Search placeholder | 输入 / 后搜索标题、指令或内容 | Search title, shortcut or text | Cari tajuk, pintasan atau teks |
| Empty list | 还没有快捷回复 | No quick replies yet | Belum ada balasan pantas |
| No match | 没有匹配的快捷回复 | No matching quick replies | Tiada balasan pantas yang sepadan |
| Level badges | 规格 / 商品 / 队列 / 全部 | Variant / Product / Queue / All | Varian / Produk / Baris gilir / Semua |
| Owner filter | 全部 / 我的 / 共享 | All / Mine / Shared | Semua / Saya / Dikongsi |
| Personal badge | 我的 | Mine | Saya |
| Synced note | 由平台维护，下次同步会覆盖修改 | Managed by the platform; the next sync replaces edits | Diurus oleh platform; penyegerakan seterusnya menggantikan suntingan |
| Save from message | 存为快捷回复 | Save as quick reply | Simpan sebagai balasan pantas |
| Shared option | 共享给组织 | Share with the organization | Kongsi dengan organisasi |
| Delete confirmation | 删除这条快捷回复？此操作无法撤销。 | Delete this quick reply? This cannot be undone. | Padam balasan pantas ini? Tindakan ini tidak boleh dibuat asal. |
| Stale edit | 这条回复已被修改，请重新载入后再编辑。 | This reply was changed. Reload it and edit again. | Balasan ini telah diubah. Muat semula dan sunting lagi. |

## Deviations from the model guidance

- `texts` uses `QuickReplyTexts` with the same keys as `ReplyText`, because `ReplyText` allows 500 characters per language and quick replies allow 2,000.
- `revision` is added, as for knowledge articles and staff schedules, so concurrent edits answer 409.
- `updated_at` is NULL until the first change, like `tenants.updated_at`; `created_at` defaults to the current time.
- `item_id`, `variant_id` and `external_key` compare exactly (binary collations), because product and platform keys are case-sensitive identifiers. The shortcut keeps the table collation; validation already limits it to lowercase.
- The management filter is called `owner` (`personal`, `shared`), because `scope` names where a reply applies.
- `GET /v1/quick-replies/{id}` is added so a client can reload a reply after a 409.
- The sync operations live at `PUT /v1/quick-replies/external` and `POST /v1/quick-replies/external/deletions` and are listed under the Integration tag with samples, like the other calls a platform backend makes.
- Sync items may name a queue by `queue` as well as `queue_id`; a missing name is created, as the requester and staff assertions already do.

## Open questions

1. Personal replies of a disabled or revoked agent are kept. Should they be deleted after some time? Recommendation: keep them, because platform revocation is routine (every sign-out) and the person usually returns.
2. Should administrators be prevented from editing synced replies? Recommendation: allow it and show the synced note, because a fix may be urgent and the platform remains the source of truth.
3. The visitor page should read `?item_variant_id=` and `?item_variant=`; this belongs to the workbench and visitor page redesign that owns `web/src/main.ts`.
