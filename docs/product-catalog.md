# Product catalog and cards with variants

[简体中文](product-catalog.zh-CN.md)

Agents answer questions about products, and most products come in variants (SKU: colour, size). Agents search the integrating platform's catalog live and send a product card that the server builds from the platform's data, with the chosen variant. Customers send the product they were viewing with its variant. IM keeps no copy of the catalog.

Decisions by the user on 2026-12-10:

1. **Live catalog, nothing stored.** Agents search products live from the platform. One infrastructure setting, `IM_PLATFORM_CATALOG_URL` (base URL). Unset, the feature is off and `GET /v1/capabilities` reports `catalog: false`.
2. **IM's own key.** IM authenticates to the platform with an Ed25519 key it generates on first need, stores in MySQL with the private half encrypted by `IM_SETTINGS_KEY`, and shares across replicas (unique insert; the losers read the winner's key). The public keys are at `GET /v1/platform/jwks.json` (public, `Cache-Control` max-age 300). Each catalog request carries `Authorization: Bearer <JWT>`: `iss` `7link-im`, `aud` the origin of `IM_PLATFORM_CATALOG_URL`, `iat`, `exp` 60 seconds later, `jti`, `tenant` (the tenant slug: the organization ID the platform uses), `sub` (the IM actor ID), `role` (`agent` or `requester`), plus `Accept-Language` from the conversation or user language.
3. **Platform contract.** `GET {base}/products?q=&cursor=&limit=` → `{items: [product], next_cursor}`; `GET {base}/products/{id}` → product. A product is `{id, title, image?, url?, price?, options: [{name, values}] (≤3), variants: [{id, title?, options: {name: value}, price?, image?, url?, available}] (≤100)}`. IM validates and normalizes (card lengths, https-only links without credentials, no control or text-direction characters), drops invalid variants and items instead of failing the response, reads at most 1 MiB, waits at most 3 seconds, follows no redirect to another host, answers failures with 503 and the stable code `catalog_unavailable` (and logs them), and a platform 404 with 404.
4. **IM endpoints.** `GET /v1/catalog/products?q=&cursor=` for the organization's agents; `GET /v1/catalog/products/{id}?conversation_id=` for agents, and for requesters only for the product of their own conversation's context item (anything else 404). A short in-memory cache (30 seconds) per organization and product.
5. **Cards with variants.** `Card` gains `variant_id` (≤128); the chosen variant's option values become the card fields (label = option name, value = option value). Requester cards stay client-supplied and unverified, now with `variant_id`. Agents send a card by posting `{product_id, variant_id?}`: the server fetches the product and builds the card itself, marked as from the catalog (`source: "catalog"`). Idempotent by request key like the existing card endpoint. A product with variants and none chosen is refused with a clear validation error; a variant with `available: false` can be sent and the card shows it out of stock (`available` is stored in the card).
6. **Customer rule.** When the product page provides a complete variant selection, the card is sent with it; when it is missing or partial, the client fetches `GET /v1/catalog/products/{id}?conversation_id=` and asks the customer to choose before sending. With the catalog configured, IM checks that a requester's `variant_id` exists for the product; without it, IM accepts it as before.

## Scope

Included:

1. Migration `00003_platform_signing_keys.sql`: table `platform_signing_keys`.
2. `IM_PLATFORM_CATALOG_URL` (requires `IM_MYSQL_DSN` and `IM_SETTINGS_KEY`), the signing key and `GET /v1/platform/jwks.json`.
3. `GET /v1/catalog/products`, `GET /v1/catalog/products/{id}`, `POST /v1/conversations/{id}/catalog-cards`, and `catalog` in `GET /v1/capabilities`.
4. `Card.variant_id`, `Card.available`, `Card.source`; variant check of client cards when the catalog is configured.
5. Web SDK: `catalogProducts`, `catalogProduct`, `sendCatalogCard`, the `Capabilities`, `CatalogProduct`, `CatalogVariant`, `CatalogOption`, `CatalogPage` types, and the new card fields.
6. OpenAPI (tag "Product catalog"; the JWKS operation under "Integration" with the platform contract and samples), help center (configuration row and Business backend integration → Product catalog with a Spring Boot example, three languages), `docs/deployment`, `docs/features`.

Excluded:

- Clients besides the Web workbench and visitor page; their interface is under [Interface](#interface).
- Android and iOS SDKs (follow-up).
- Signing-key rotation and a console view of the key. The table can hold retired keys (`active` NULL) and the JWKS publishes every stored key, so rotation can be added without a schema change.
- Checking stock or price at send time for requester cards (they stay unverified), prices as numbers, currencies, carts or orders.
- Replay protection of IM's tokens on the platform side (the platform may remember `jti` for 60 seconds; the sample does not).

## Rollout

- Migration `00003` only adds a table. A binary of the previous release ignores it, so a rolling upgrade works.
- The feature stays off until `IM_PLATFORM_CATALOG_URL` is set on every replica; set it after the platform serves the two endpoints. Replicas without it answer 404 on the catalog endpoints and `catalog: false`, so set it on all replicas in one deployment.
- Existing card messages have no `variant_id`, `available` or `source`; clients show them as before (unverified).

## Workflow

Agent card:

| Step | Condition | Result |
|---|---|---|
| Search | catalog configured, caller is an agent | page of products; requester 403; unconfigured 404 |
| Pick product | — | `GET /v1/catalog/products/{id}?conversation_id=` for fresh variants and stock |
| Send | caller is the assigned agent, conversation open | card message with `source: "catalog"` |
| Send without variant | product has variants | 400 `variant_required`; nothing stored |
| Send unknown variant | variant not listed (or dropped as invalid) | 400 `unknown_variant` |
| Retry same key, same product and variant | — | the stored message, without calling the platform |
| Same key, other product or variant | — | 409 |
| Send to a closed conversation | no stored request | 409 |
| Not assigned, other organization | — | 404 |

Customer card:

| Page selection | Client action | Server check |
|---|---|---|
| Complete variant | `POST /v1/conversations/{id}/cards` with `variant_id` | catalog configured: variant must be listed for `id` (else 400 `unknown_variant`); not configured: accepted |
| Missing or partial | `GET /v1/catalog/products/{id}?conversation_id=`, customer picks, then send | as above |
| Product without variants | send without `variant_id` | none |

`source` and `available` are set by the server; values a client sends are ignored. A card's `variant_id` needs `id` (400 otherwise). Cards are messages and have no further state.

## Calculations

No monetary calculation: prices are display text from the platform, up to 32 characters. The card's price, image and link are the variant's when the variant has one, otherwise the product's. Fields are the product's options in the platform's order, each with the variant's value; at most 3, within the card's limit of 4. The token's `exp` is `iat` + 60 seconds.

## API

```http
GET  /v1/platform/jwks.json                                     getPlatformJWKS        (public)
GET  /v1/catalog/products?q=&cursor=&limit=20                   searchCatalogProducts  (agents)
GET  /v1/catalog/products/{id}?conversation_id=                 getCatalogProduct      (agents; requesters: own context product)
POST /v1/conversations/{id}/catalog-cards                       sendCatalogCard        (assigned agent)
POST /v1/conversations/{id}/cards                               sendCard               (unchanged; card gains variant_id)
GET  /v1/capabilities                                           getCapabilities        (gains catalog)
```

```json
GET /v1/catalog/products?q=lamp
→ {"items": [{"id": "lamp-1001", "title": "Desk lamp", "price": "RM 59.00", "url": "https://platform.example.com/p/1001",
              "options": [{"name": "Colour", "values": ["Black", "White"]}, {"name": "Size", "values": ["S", "M"]}],
              "variants": [{"id": "lamp-1001-white-s", "options": {"Colour": "White", "Size": "S"},
                            "price": "RM 49.00", "available": false}]}],
   "next_cursor": "page-2"}

POST /v1/conversations/{id}/catalog-cards
{"request_key": "c-1", "product_id": "lamp-1001", "variant_id": "lamp-1001-white-s"}
→ {"id": "…", "kind": "card", "body": "Desk lamp\nRM 49.00\nColour: White\nSize: S\nhttps://platform.example.com/p/1001",
   "card": {"template": "product", "id": "lamp-1001", "variant_id": "lamp-1001-white-s", "title": "Desk lamp",
            "price": "RM 49.00", "url": "https://platform.example.com/p/1001",
            "fields": [{"label": "Colour", "value": "White"}, {"label": "Size", "value": "S"}],
            "available": false, "source": "catalog"}, …}

GET /v1/platform/jwks.json
→ {"keys": [{"kty": "OKP", "crv": "Ed25519", "kid": "<RFC 7638 thumbprint>", "use": "sig", "alg": "EdDSA", "x": "…"}]}
```

Error details are stable codes where clients must react: `catalog_unavailable` (503), `variant_required` (400), `unknown_variant` (400).

## Interface

Built in the Web workbench and visitor page (`web/src/catalog.ts`, `web/src/cards.ts`, `web/src/main.ts`; no Figma frames exist):

- **Agent product picker.** A Products (bag) button in the composer tools, shown when `capabilities.catalog` is true to the agent assigned to an open chat conversation. It opens a popover above the composer on wide screens and a bottom sheet on phones. A search field (300 ms debounce, Enter searches at once) lists products with image, title, price and ID; "Load more" uses `next_cursor`. Without a query, the conversation's context product (an item of type `product` or none, with an ID the catalog knows) is listed first under "Product in this conversation". A product without variants is sent when its row is chosen (the row says Send); a product with variants opens its variants (the row says Choose variant), fetched fresh with `conversation_id`. Loading, no products, and failures (`catalog_unavailable` and others) with Try again are shown in the picker. Escape and Close return focus to the button.
- **Variant chips.** One radio group per option (arrow keys, Home and End move and choose; one tab stop per group). A value with no variant in stock for the other chosen values is marked "Out of stock" in words and struck through, and stays selectable, since an out-of-stock variant can be sent. Choosing a value that no variant combines with the other choices keeps it and drops the conflicting choices. When every option has a value, the variant's price and image replace the product's and its stock is shown. Send stays disabled until a variant is chosen. Each send attempt keeps its request key until it succeeds or the product or variant changes, so a retry cannot send twice. `variant_required` and `unknown_variant` reload the product and show the message above Send.
- **Customer variant picker.** The visitor page reads `?item_variant_id=` and `?item_variant=` with the other `item_*` parameters and sends them as `context.item.variant_id` and `variant`. On Send product in the "You are asking about" bar with the catalog on and an item ID, it fetches the product for the conversation: a known `item_variant_id` is sent at once; a product without variants is sent without one; otherwise a dialog (bottom sheet on phones) shows the same chips, preselected from `item_variant` text such as "Colour: Black / Size: L", and sends the chosen variant (Cancel sends nothing). The card takes the variant's price, image and link and its option values as fields. A product the catalog does not know (404) is sent as the page describes it, without a variant. With the catalog off, the page's card is sent as before. The bar reads the same product to show its image and price when the page gave none, and its variant state: "White / L" for a complete variant, "Black · Size to choose" for a partial one, and "Choose a variant" when the product has variants and the page chose none.
- **Cards.** Catalog cards show "Verified by the store"; client cards still show "Provided by the customer, not verified" to agents. `available: false` shows an "Out of stock" badge next to the price, in both views.

### Planned copy

| Key | zh-CN | en-US | ms-MY |
|---|---|---|---|
| Toolbar button | 商品 | Products | Produk |
| Search placeholder | 搜索商品名称或编号 | Search products by name or ID | Cari produk mengikut nama atau ID |
| Empty result | 没有找到商品 | No products found | Tiada produk ditemui |
| Load more | 加载更多 | Load more | Muat lagi |
| Choose variant | 请选择规格 | Choose a variant | Pilih varian |
| Out of stock | 缺货 | Out of stock | Kehabisan stok |
| Send card | 发送商品卡片 | Send product card | Hantar kad produk |
| Verified badge | 商家已核实 | Verified by the store | Disahkan oleh kedai |
| Unverified badge | 顾客提供，未经核实 | Provided by the customer, not verified | Diberikan oleh pelanggan, belum disahkan |
| Catalog unavailable | 商品目录暂时无法访问，请稍后再试 | The product catalog is unavailable. Try again shortly. | Katalog produk tidak tersedia. Cuba sebentar lagi. |
| Variant required | 这个商品有多个规格，请先选择 | This product has variants. Choose one first. | Produk ini mempunyai varian. Pilih satu dahulu. |

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | User decisions above. Project sources: `Card` and `httpsURL` in `internal/support/card.go` (title 120, price 32, fields 4 with labels 32 and values 120, https without credentials); `singleLine` and `unsafeRune` in `identity.go` (control and text-direction characters); `ContextItem.variant_id` in `visitor_context.go`; platform JWT handling in `internal/platformauth` (`ParseJWKS`, Ed25519 verification, loopback-only HTTP for the JWKS URL); secret sealing with AES-GCM under `IM_SETTINGS_KEY` in `internal/settings/store.go`; idempotent sends by `request_key` in `chat.go`; inbox visibility of conversations in `conversationContext`; `isDuplicateKey` for unique races. |
| Scope | See [Scope](#scope). |
| Rollout | See [Rollout](#rollout). |
| Workflow | See [Workflow](#workflow). |
| Exceptions | Catalog unset: catalog endpoints and JWKS 404, `catalog: false`. Empty search: `{"items": []}`. Platform unreachable, slower than 3 seconds, non-200 other than 404, body over 1 MiB, malformed JSON, redirect to another origin or more than 3 redirects, invalid product on lookup, search answering 404: 503 `catalog_unavailable`, logged with organization and path. Product 404: 404. Invalid search items or variants: left out and counted in a warning log. Product whose variants are all invalid: left out (search) or 503 (lookup). More than 3 options or 100 variants: product invalid. More search items than `limit`: the first `limit`. Cursor that is not 1–512 printable ASCII characters: dropped (no next page). Signing key unreadable (for example `IM_SETTINGS_KEY` changed): 503 on catalog calls and JWKS, error logged. Long text: rejected at the card limits, never truncated. |
| Audit | Catalog cards are messages: author, time, request key and the full card JSON are stored and archived like other messages. The signing key row records `created_at`/`created_by` (0, the system). Platform failures are logged (`catalog request failed`, `catalog products dropped`, `catalog product is invalid`) with organization slug, path and status. Successful catalog calls are not logged individually; the platform sees each `jti`, `tenant`, `sub` and `role`. |
| Deletion and retention | No catalog data is stored except inside sent cards, which follow message retention and archiving. The signing key is kept with no expiry; deleting its row (operator action) makes the next need create a new key, after which the platform's cached JWKS refreshes within 5 minutes. The product cache lives in process memory for at most 30 seconds, up to 2,048 entries. |
| Access control | Client: any bearer session. Search: agents of the session's organization; requesters 403. Lookup: agents (with `conversation_id`, only a conversation they see in the inbox, else 404); requesters only with `conversation_id` of their own conversation and only its context product (type `product` or empty), else 404. Catalog card: the agent assigned to the conversation; other agents and other organizations 404; requesters 403. Tenant: from the session; the platform receives the session organization's slug as `tenant` and must scope products to it. JWKS: public. |
| Calculations | See [Calculations](#calculations). |
| Modes | Search (list): query, cursor, limit. View: one product with variants. Create: catalog card (agent) or client card (requester). No edit or delete: cards are messages. |
| Field dependencies | `variant_id` on a client card needs `id`. `variant_id` on a catalog card is required when the product has variants and must be absent otherwise (400 `unknown_variant`). `conversation_id` is required for requester lookups and optional for agents (it selects the language). Price, image and link fall back from variant to product. `available` and `source` come only from the server. `Accept-Language`: the conversation's locale for conversation calls, else the first tag of the caller's `Accept-Language`, else none. |
| State actions | Send card: no confirmation (the planned sheet's Send is the confirmation); failure shows the mapped message; a sent card cannot be withdrawn. Retry with the same key is safe. Search and lookup have no side effects on IM besides the cache and, once, key creation. |
| Validation | `q` up to 100 characters, one line (400 otherwise); `cursor` up to 512 characters (422 when longer) of printable ASCII (400 otherwise); `limit` 1–50 (default 20; out of range 422); product ID 1–128 characters, one line; `request_key` `^[A-Za-z0-9_-]{1,36}$`. Platform data: product `id` 1–128, `title` 1–120, `price` up to 32, `image`/`url` https without credentials, up to 2,048, no spaces, quotes, angle brackets or backslashes; options 0–3 with distinct names 1–32 and 1–100 distinct values 1–120; variants 0–100 with distinct IDs 1–128, `title` up to 120, `options` naming exactly one listed value of every option, `available` boolean (absent means false). Text is trimmed and must not contain control or text-direction characters (U+202A–U+202E, U+2066–U+2069, U+200E, U+200F, U+061C). Card `variant_id` up to 128. |
| Data model | See [DDL](#ddl). `kid` is the RFC 7638 thumbprint of the public key. `public_key` is the 32-byte Ed25519 key. `private_key` is `{"sealed": base64(nonce ‖ AES-256-GCM(seed))}` with the additional data `platform_signing_key:<kid>`. `active` is 1 for the signing key and NULL for a retired one. Card JSON in `messages.card` gains `variant_id`, `available`, `source` (no column change). |
| Time audit | `created_at` with `created_by BIGINT NOT NULL DEFAULT 0` (0 = system). No other time fields. Card messages use the existing `messages.created_at` and author. |
| Indexes | Primary key `kid`. `platform_signing_key_active (active)` unique: MySQL allows many NULLs in a unique index, which makes "one active key" a plain unique key; the loser of a concurrent insert gets a duplicate-key error and reads the winner's row (PostgreSQL would use a partial unique index `WHERE active`; not used here). Reads are `WHERE active = 1` (the unique index) and a full scan of a table with one or a few rows for the JWKS. |
| DDL | See [DDL](#ddl). |
| Localization | Catalog text comes from the platform in the `Accept-Language` IM sends. API error details are stable codes; the planned interface maps them to the copy in [Planned copy](#planned-copy) (zh-CN, en-US, ms-MY; Malay is the longest, so chips and buttons wrap). Help center content is in all three languages with the same section IDs. No source translation is missing. |
| Configuration | `IM_PLATFORM_CATALOG_URL`: environment only, set by the deployment operator, changed rarely, restart to apply; HTTPS, or HTTP for a loopback host; no credentials, query or fragment; requires `IM_MYSQL_DSN` and `IM_SETTINGS_KEY` (start-up fails otherwise). Fixed in code: 3-second timeout, 1 MiB body, 3 same-origin redirects, 30-second cache with 2,048 entries, 60-second token, 5-minute JWKS `Cache-Control`, 1-minute JWKS reuse per replica. Enumerations: `role` `agent`, `requester`; `source` `catalog`. |
| States | Default: feature off. Undefined: a card without `source` is client-supplied (unverified); a card without `available` has no stock information. Ambiguous: a variant whose `available` is absent counts as not available; the cache may serve data up to 30 seconds old. |
| Core workflow impact | Sending cards: client cards with `variant_id` are checked against the catalog when configured, which adds one platform call (cached) and can now fail with 400 `unknown_variant` or 503. Nothing else changes in conversations, routing, archiving or retention. |
| Existing data impact | Up: adds `platform_signing_keys`, empty. Down: drops it, which deletes IM's signing key; a later up creates a new key on first need. Existing messages are unchanged. |
| Provider dependencies | The integrating platform's catalog API (two GET endpoints) and its ability to verify EdDSA JWTs (the Spring Boot sample uses Nimbus JOSE + JWT with Tink). MySQL for the key. No other service. |
| Compatibility | Compatible upgrade. New operations and optional fields; `Capabilities.catalog` is a new required response field that older clients ignore. Requester cards with an unknown variant were accepted before and are now refused while the catalog is configured (by decision 6). |
| Conflicts | Two replicas creating the key race on the unique `active` key; one wins and the other reads it. Two agents cannot both send to one conversation (only the assigned agent may). Same request key with another product or variant: 409. A product that changes between a retry's fetches cannot produce two messages (the request key is unique per conversation and author). |
| Testability | Go, `internal/httpserver/catalog_test.go` (`TestProductCatalogMySQL`, MySQL, an httptest platform that verifies every JWT against IM's `/v1/platform/jwks.json`): configuration refused for unsafe URLs and without `IM_SETTINGS_KEY`; one key created across 16 concurrent requests to two services, sealed in MySQL; JWKS `Cache-Control`; claims (`iss`, `aud`, `tenant`, `sub`, `role`, 60-second lifetime, unique `jti`) and `Accept-Language` from header and conversation; search normalization (http image, text-direction title, 101 variants, non-object item dropped; invalid variants dropped); limit and cursor passing; malformed page, redirect, 101-variant lookup and 3-second timeout → 503 `catalog_unavailable`; platform 404 → 404; requester search 403; requester lookup only for the own conversation's context product; 30-second cache; catalog cards (variant fields, price, image and link fallback, `available` false and true, `source`, plain-text body, `variant_required`, `unknown_variant` including a dropped variant, product without variants, retry returns the same message, same key with another variant 409, unassigned agent and other organization 404, requester 403); requester card `variant_id` check and ignored `source`/`available`; feature off (capabilities, 404s, variant accepted). `internal/support/catalog_test.go`: normalization rules and card building. `card_test.go`: variant validation and `sameCard`. Web: `web/test/sdk.mjs` covers the new SDK calls and error codes. |
| Acceptance traceability | Decision 1 → feature-off and capabilities tests. Decision 2 → concurrent key creation, JWKS and claims tests. Decision 3 → normalization, timeout, 503 and 404 tests. Decision 4 → access tests and cache test. Decision 5 → catalog card tests. Decision 6 → requester card tests. No Figma designs exist for the planned interface; they are missing and belong to the workbench redesign. |
| Responsive delivery | Planned, with the workbench redesign: desktop (1200 px and up) shows the product sheet as a panel beside the conversation, 420 px wide, results scrolling inside it; tablet (768–1199 px) as a drawer over the conversation with 44 px rows and chips; phone (320–767 px) as a full-height bottom sheet above the on-screen keyboard's safe area, titles on two lines, chips wrapping, Send fixed at the bottom. The customer picker is a bottom sheet on phone and a dialog on tablet and desktop. No screenshots exist yet because no interface is built in this change. |
| Precision | Every limit above is enforced by the server and covered by tests, except the interface items, which are planned. "Live" means each search and each uncached lookup calls the platform. |

## DDL

```sql
CREATE TABLE `platform_signing_keys` (
  `kid` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `public_key` varbinary(32) NOT NULL,
  `private_key` json NOT NULL,
  `active` tinyint DEFAULT NULL,
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`kid`),
  UNIQUE KEY `platform_signing_key_active` (`active`),
  CONSTRAINT `platform_signing_key_active_flag` CHECK ((`active` is null) or (`active` = 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

Down: `DROP TABLE IF EXISTS platform_signing_keys`.

## Deviations from the model guidance

- The key table has no `tenant_id`: IM is one client of the platform, so one key serves every organization, and the organization travels in the `tenant` claim.
- `kid` is the RFC 7638 thumbprint, so every replica derives the same ID from the key.
- Error details for the three catalog cases are bare codes (`catalog_unavailable`, `variant_required`, `unknown_variant`) instead of sentences, so clients can match them.
- `available` on a variant defaults to false when the platform omits it.
- A product lookup that breaks the contract is 503, not 404, because the product exists and the platform is at fault.
- `limit` (1–50, default 20) is added to the search endpoint and passed to the platform.

## Open questions

1. Signing-key rotation (new key published before use, old key retired after 5 minutes) is not built. Recommendation: add it when a deployment requires periodic rotation; the schema already allows retired keys.
2. A requester card with `variant_id` is refused with 503 while the platform is down. Recommendation: keep failing closed, because the rule asks IM to validate the variant; the client can send the card without the variant.
3. Requester cards are not checked against the context product or price. Recommendation: keep them unverified as decided; agents rely on the catalog card for verified data.
