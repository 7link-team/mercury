# Visitor context

[简体中文](visitor-context.zh-CN.md)

Agents see where a chat conversation came from: the network address and approximate location, the requester's sign-in state, the client channel and page or app, the item being discussed, and attributes verified by the integrating backend. Visitors also see which tenant they are contacting.

## Scope

Included:

- Server-observed values recorded when a chat conversation is created: client IP address, User-Agent, and Accept-Language. The IP address honors `IM_TRUSTED_PROXY_CIDRS`. The first Accept-Language tag is the locale when the client reports none; a malformed tag is dropped.
- Optional location from one or more GeoIP databases, static (`IM_GEOIP_DB`) or downloaded and kept current (`IM_GEOIP_DIR`, `IM_GEOIP_SOURCES`); see [GeoIP from several databases](geoip.md). Without the file, only the IP address is shown.
- Client-reported values in `POST /v1/conversations` under `context`: channel, page URL and title, referrer, locale, time zone, app name, version and platform, and the item being discussed (type, ID, title, URL, price text, and the product variant: `variant_id` and its description `variant`, added with [quick replies](quick-replies.md)).
- Backend-verified `attributes` on requester sessions, such as membership level. A later exchange that includes `attributes` replaces them; an exchange without them keeps the stored values.
- `GET /v1/conversations/{id}/context` for agents, and a visitor information panel in the Web workbench.
- `PUT /v1/conversations/{id}/context/item` (`changeConversationItem` in the Web SDK) for the requester: when they come back to their open conversation from another product, it replaces the item (all item fields, absent ones cleared) and keeps the rest of the context. See [Routing](routing.md#product-arrival).
- Android and iOS SDKs: `ClientContext.app` reports channel `app`, the device locale and time zone, the app name and version, and the OS version; `conversationContext` reads the agent view.
- The tenant name in `GET /v1/session` and on screen for every signed-in user. The guest form no longer pre-fills a tenant. `?tenant=` pre-fills it, and `?item_type=`, `?item_id=`, `?item_title=`, `?item_url=`, and `?item_price=` describe the item in the Web demo.

Excluded:

- Live online presence, browsing history after the conversation starts, and product images. Images from client URLs would reveal agents' addresses to third parties.
- Email conversations, which have no client context.

## Rules

| Dimension | Rule |
|---|---|
| Evidence | Server values come from the HTTP request. Client values are unverified and labelled as reported by the client. Attributes are verified by the integrating backend, which signs them in its assertion. |
| Workflow | Context is written in the same transaction that creates the conversation. A repeated request with the same `request_key` keeps the original context. The only later change is the item, which the requester may replace while the conversation is open; a closed conversation returns HTTP 409. |
| Access control | Agents of the tenant read context for conversations they can see in their inbox: assigned to them, or unassigned and open in a queue they belong to or the default queue. Requesters and other tenants receive HTTP 404. Only the requester of a conversation replaces its item: agents receive HTTP 403, and other requesters and other tenants HTTP 404. |
| Validation | `channel`: `web`, `h5`, `app`, `desktop`, or `mini_program`. URLs: absolute `http` or `https`, at most 2048 characters. Page and item titles: at most 200 characters. Referrer: URL or empty. Locale: at most 35 characters of letters, digits, and hyphens. Time zone: a valid IANA name, at most 64 characters. App name 64, version 32, platform 32 characters. Item type: `product`, `order`, `service`, or `other`; item ID 128; price text 32 characters; variant ID 128 and variant description 120 characters on one line. Attributes: at most 12 entries, label 1–32 and value 1–200 characters. Text must be valid UTF-8 without control characters. Invalid values return HTTP 400 and create nothing; a replaced item is validated the same way. User-Agent is truncated to 512 bytes. |
| Data model | `conversation_contexts` keyed by tenant and conversation, with nullable columns for each value, `created_at` and `created_by` (the requester). `requester_identities.attributes` is a nullable JSON object. |
| Time audit | `created_at` pairs with `created_by BIGINT NOT NULL DEFAULT 0`. |
| Indexes | Primary key only; reads are by conversation. |
| Deletion and retention | Rows follow their conversation and are deleted with it (foreign key cascade). No separate deletion. |
| Privacy | IP addresses and locations are personal data. Only agents of the tenant can read them, and the API sends `Cache-Control: no-store`. Operators who must not store IP addresses set `IM_VISITOR_IP=off`, which also disables location. |
| Localization | Labels in zh-CN, en-US, and ms-MY. Country names come from `Intl.DisplayNames` in the viewer's language. Region and city names are stored in English. |
| Layout | The panel sits below the conversation header and collapses. Labels and values wrap on phones; long URLs break anywhere. |
| Existing data | The baseline schema (`00001_schema.sql`) has the table and the attributes column. Existing conversations have no context and show "Not recorded". |
| Compatibility | Compatible. All new request fields are optional and new response fields are additive. |
| Provider dependencies | Optional MaxMind DB format file supplied by the operator. |
| Testability | Go integration tests for capture, validation, access, attributes, and the session tenant. SDK tests for page context and User-Agent summaries. The browser test checks the panel and the tenant label. |
