# Page addresses and navigation

[简体中文](routing.zh-CN.md)

Every view, selected item, editor and drawer of the three Web pages has its own path-based address, kept with the History API. Back and forward step through them, a link can be opened in a new tab, and a reload returns to the same place with the same scroll position. The product is not released yet, so the old file and hash addresses get no compatibility code. The one exception is the server's 301 from `/console.html` to `/console` and from `/help.html` to `/help`.

## Scope

Included:

- Path addresses for the support page and workbench (`index.html`), the operations console (`console.html`) and the help center (`help.html`), with the URL map below.
- Entry and restore rules, back and forward with scroll restoration, document titles and not-found states.
- Serving: the embedded Go Web server, the Vite dev server and `vite preview`, and the Electron desktop app.
- `GET /v1/conversations/{id}`, so a deep link to one conversation opens without loading the inbox first.

Excluded:

- Compatibility for old hash addresses (`#conversation=…` and similar) and for `index.html` sub-paths. Only the two 301 redirects above exist.
- Address changes for the API, `/docs`, `/openapi.*`, `/connection/websocket` or `/readyz`.
- Server-side rendering. Every page address returns the same HTML file and the browser renders the view.

## URL map

`{id}` is a decimal ID as the API returns it. Query parameters not listed are dropped when the address is rewritten.

### Support page and workbench (`index.html`)

| Path | Query | Who | View |
|---|---|---|---|
| `/`, `/index.html` | `tenant`, `lang`, `item_type`, `item_id`, `item_title`, `item_url`, `item_price`, `item_variant_id`, `item_variant`, `item_image`, `item_field`; fragment `#handoff=<code>` | Anyone | Entry: sign-in or guest form, then the start view (see Entry and restore) |
| `/inbox` | `q` (search) | Staff | Conversation list |
| `/inbox/conversations/{id}` | — | Staff | One conversation |
| `/tickets` | `status` = `open`, `pending` or `resolved` | Staff | Ticket list |
| `/tickets/{id}` | — | Staff | One ticket |
| `/knowledge` | — | Staff | Replaced by `/knowledge/articles` |
| `/knowledge/articles` | `q` | Staff | Article list |
| `/knowledge/articles/{id}` | — | Staff | One article |
| `/knowledge/articles/new` | — | Admins | New article editor |
| `/knowledge/quick-replies` | `q`, `owner` = `personal` or `shared` | Staff | Quick-reply list |
| `/knowledge/quick-replies/{id}` | — | Staff | One quick reply |
| `/knowledge/quick-replies/new` | — | Staff | New quick-reply editor |
| `/reports` | — | Admins | Replaced by `/reports/operations` |
| `/reports/operations` | `from`, `to` (`YYYY-MM-DD`), `queue` | Admins | Operations report |
| `/admin` | — | Admins | Replaced by `/admin/staff` |
| `/admin/staff` | — | Admins | Admin drawer, staff |
| `/admin/queues` | — | Admins | Admin drawer, queues |
| `/admin/queues/{queueId}` | — | Admins | Admin drawer, one queue |
| `/admin/schedule` | — | Admins | Admin drawer, schedule |
| `/admin/capacity` | — | Admins | Admin drawer, capacity |
| `/conversations` | `q` | Customers, guests | Own conversations |
| `/conversations/{id}` | — | Customers, guests | One conversation |
| `/conversations/new` | — | Customers, guests | New-conversation dialog |

- A staff member opening `/conversations/{id}` is sent to `/inbox/conversations/{id}`, and a customer or guest opening `/inbox/conversations/{id}` to `/conversations/{id}` (replace, no extra history entry).
- "Replaced by" means `history.replaceState`, so back does not return to the parent path.

### Operations console (`console.html`)

| Path | Query | Who | View |
|---|---|---|---|
| `/console`, `/console.html` (301 from the Go server) | fragment `#handoff=<code>` | Admins | Entry, then the last console address or `/console/live` |
| `/console/live` | `tenant` = slug or `*`, `range` = `1h`, `6h` or `24h` | Admins | Live dashboard |
| `/console/queues` | `q`, `customized=1` | Admins | Queue settings list |
| `/console/queues/{queue}` | — | Admins | Edit drawer for one queue; `default` is the organization default |
| `/console/notifications` | `tenant` (operators: slug or `*`), `from`, `to` (`YYYY-MM-DD`), `category` | Admins | Business notification records |
| `/console/notifications/{id}` | as above | Admins | Drawer for one business notification with its targets |
| `/console/notifications/deliveries` | `tenant`, `from`, `to`, `state`, `channel`, `source`, `notification`, `actor` (IDs) | Admins | Delivery records |
| `/console/notifications/deliveries/{id}` | as above | Admins | Drawer for one delivery with its provider attempts |
| `/console/notifications/audit` | `tenant`, `from`, `to`, `source`, `entity` | Admins | Notification audit trail |
| `/console/notifications/usage` | `tenant`, `from`, `to` (UTC days), `channel` | Admins | Daily notification usage by channel and provider |
| `/console/notifications/policy` | `tenant` (a slug; `*` shows a hint to choose one) | Admins | Effective notification sending policy and what it inherits, read only |
| `/console/notifications/policy/edit` | — | Operators | Editor of the platform default policy, on the platform's own organization |
| `/console/overview` | `q` | Operators | Platform overview |
| `/console/settings` | — | Operators | Runtime settings |
| `/console/settings/{name}` | — | Operators | Editor for one runtime setting |
| `/console/history` | `setting`, `q` | Operators | Settings change history |
| `/console/integrations` | — | Operators | Notification provider configuration, push apps tab |
| `/console/integrations/{sms\|routes\|email\|whatsapp}` | — | Operators | The other provider tabs |
| `/console/integrations/{tab}/{name}` | — | Operators | Editor drawer of one item; `new` adds a push app or SMS provider; single kinds have only `default` |
| `/console/integrations/{tab}/{name}/test` | — | Operators | Test dialog over the editor |
| `/console/integrations/changes` | `kind` | Operators | Provider configuration changes and tests |

### Help center (`help.html`)

| Path | Query | Who | View |
|---|---|---|---|
| `/help`, `/help.html` (301 from the Go server) | `lang`; an old `#id` fragment | Anyone | The last help address, else the first article in `lang` or the browser language; `#id` opens the article that has that article or section ID |
| `/help/{locale}` | — | Anyone | First article |
| `/help/{locale}/{article}` | fragment `#section` | Anyone | One article, scrolled to the section heading |

`{locale}` is `zh-CN`, `en-US` or `ms-MY`. Article and section IDs are the `id` fields in `web/src/help/*.ts`, the same in all three languages; for example `/help/en-US/integration-principle` and `/help/zh-CN/spring-boot`. In-content links written as `#id` are resolved to these paths when the article is rendered.

## Entry and restore

1. `#handoff=<code>` is redeemed first and removed from the address (`replaceState`). The code works once, within one minute.
2. An explicit deep link (any path other than the entry) is kept after sign-in.
3. An entry with `item_*` context is never overridden by the last location: a customer goes to the product conversation (see Product arrival).
4. Otherwise the page opens the last location, remembered in `localStorage` per organization and person, if the path is still valid for the person's role.
5. Otherwise the default: `/inbox` for staff, `/conversations` for customers and guests, `/console/live` in the console.
6. Signing out returns to `/`. A remembered location is never shared between people or organizations.

## Product arrival

A customer who opens support from a product page (`/?item_type=product&item_id=…&item_title=…`, with an optional `item_variant_id` and `item_variant`) is routed by the product, not by the last location:

1. The page lists the customer's conversations and opens the most recent open chat conversation in the queue the session is bound to (any queue when it is not bound) at `/conversations/{id}`. Without one it opens `/conversations/new`, with the subject set to the product title; creating it opens the new conversation and records the product as its context.
2. An open conversation that the customer continues is pointed at the product with `PUT /v1/conversations/{id}/context/item`, once per page load, so agents see the product the customer came back from.
3. Above the composer, a medium card ("You are asking about") shows the product's image, title, price and link, and its variant state: the chosen values for a complete variant ("White / L"), the chosen values and the options still to choose for a partial one ("Black · Size to choose"), or "Choose a variant" when the catalog says the product has variants and the page chose none. The catalog fills in the image and price when the page gave none.
4. The bar shows on every page load with item context. It is hidden only while the conversation's last card is the same product and variant, or after the customer selects Not now, which is remembered in `localStorage` for that conversation, product and variant only. Another product or variant shows the bar again.
5. Send product keeps the card rules of [Product catalog](product-catalog.md): a complete variant is sent at once; a partial or missing variant opens the variant picker; with the catalog off the page's card is sent as it is.

The launch parameters and target conversation stay in `sessionStorage` for the tab. Reloading that conversation keeps the product preview. At 1280, 900 and 320 px, the image stays beside the details and the send and dismiss buttons wrap as needed.

## Back, forward and scroll

- Opening a view, item, editor, drawer or dialog pushes a history entry; closing it goes back to the previous entry. On a phone, list and detail are separate entries, so back from a conversation shows the list.
- Choosing a filter or tab and submitting a search push an entry, so back returns to the previous filter. Typing in a box that searches as you type (console queues and history) and clearing a search replace the current entry instead.
- `history.scrollRestoration` is `manual`. The scroll positions of lists, the message thread and help articles are stored in `history.state` of the current entry before leaving it, and restored on back, forward and reload once the data is on screen.
- Links are real `<a href>` elements. A plain left click is handled in the page; middle click, Ctrl, Cmd or Shift click and "Open in new tab" use the browser's own navigation.

## Titles

`document.title` is `<item> · <view> · <brand>`, or `<view> · <brand>` without an open item. The item is a conversation's display name, a ticket or article title, a quick reply's title, a queue or setting name, or a help article title. `<brand>` is the localized name already displayed by the page.

## Not found

- An unknown path in `index.html` or the console shows a not-found page with a link to `/` (console: `/console/live`).
- An item the person cannot see, or that does not exist, shows the existing "missing or no longer accessible" state in its view; the API answers 404 for both, so they cannot be told apart.
- A path for another role (for example `/admin/staff` for an agent) shows the not-found page.
- An unknown help locale or article shows a not-found state with a link to the help home.

## Serving

| Where | Rule |
|---|---|
| Embedded Web server (`internal/httpserver/web.go`) | Serves `/console/*`, `/help/*`, hashed assets and workbench routes, and issues the legacy 301 redirects. Nginx in Compose forwards requests to the server. |
| Vite dev server and `vite preview` (`web/vite.config.js`) | A small plugin applies the same fallback, so deep links work during development. |
| Electron desktop | Loads the configured http or https origin, so deep links go through the same server. |

## API

`GET /v1/conversations/{id}` (operationId `getConversation`) returns the inbox item of one conversation, with the same fields and the same visibility as the inbox list for the caller's session. A conversation the caller cannot see, or one from another organization, answers 404.

`PUT /v1/conversations/{id}/context/item` (operationId `changeConversationItem`, Web SDK `changeConversationItem`) replaces the item of the requester's own open conversation, validated like the item in `POST /v1/conversations`. Agents receive 403, other requesters and organizations 404, and a closed conversation 409. See [Visitor context](visitor-context.md).

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | The current views and their state in `web/src/main.ts`, `web/src/console.ts` and `web/src/help.ts`; the handoff redemption in `web/src/main.ts`; roles from `GET /v1/session`; the inbox visibility rules in `internal/support`; article and section IDs in `web/src/help/*.ts`. |
| Scope | See Scope. |
| Rollout | Ships with the Web client and the gateway image together. No flag. |
| Workflow | Transitions are the links and actions of each view; each pushes or replaces one entry as described above. A path that is invalid for the role or unknown shows not-found; an item that cannot be loaded shows the missing state. A guard that rewrites a path (parent paths, staff and customer conversation paths) uses replace, so back never loops. |
| Exceptions | Expired or reused handoff code: the existing sign-in error, then the entry form. Signed out on a deep link: the sign-in form, then the deep link. Remembered location no longer valid: the default view. A very long query value is cut to its limit. Unreadable `localStorage`: no remembered location. |
| Audit | None. Navigation is not recorded. |
| Deletion and retention | The remembered location stays in the browser's `localStorage` until it is overwritten or site data is cleared. Nothing is stored on the server. |
| Access control | The address never grants access. The API decides every item with the session's organization and role, and answers 404 otherwise. Remembered locations are keyed by organization and person. |
| Calculations | None. |
| Modes | List, view, new and edit modes each have their own path as listed in the URL map. |
| Field dependencies | `from` and `to` must be valid `YYYY-MM-DD` dates; an invalid value is dropped and the report's default applies. `owner` defaults to all quick replies. `range` defaults to `1h`. `tenant` in the console defaults to the person's own organization. |
| State actions | None beyond navigation. Leaving an editor with unsaved changes follows the editor's existing behavior. |
| Validation | A path segment is at most 100 characters of valid percent-encoding; anything else, or extra segments, is not found. An `{id}` that does not exist shows the missing state. Query text is trimmed and cut to its limit (`q` and `queue` 64 characters, `tenant` 100). `status`, `owner`, `range` and `customized` accept only the listed values; other values are dropped. `{locale}` is one of the three languages. `{queue}` is `default` or an ID; `{name}` is a setting name from the catalog. |
| Data model | None. |
| Time audit | None. |
| Indexes | None. `GET /v1/conversations/{id}` reads by primary key. |
| DDL | None. |
| Localization | Not-found copy and titles exist in zh-CN, en-US and ms-MY. Paths and query names are not translated. |
| Configuration | None. The brand in titles is the existing localized page copy. |
| States | Loading while the deep-linked item is fetched; not found; missing or no longer accessible; signed out. |
| Core workflow impact | Navigation in all three pages. Sign-in now continues to the requested address. |
| Existing data impact | None. |
| Provider dependencies | None. |
| Compatibility | Forced upgrade of the page addresses: old hash addresses are not read. `/console.html` and `/help.html` keep working through the 301. Integrators keep opening `/#handoff=<code>` and `/console#handoff=<code>`. |
| Conflicts | A remembered location never overrides a deep link or an item-context entry. |
| Testability | `web/test/routes.mjs` parses and serializes every path in the URL map, including parent replacements, role swaps, invalid IDs and dropped query values. Go: `getConversation` returns the inbox item for a visible conversation and 404 for one in another organization or outside the caller's visibility. Browser: deep link after sign-in, back and forward through list, item and drawer, scroll restored after reload, open in new tab, and the 301 redirects through Nginx. |
| Acceptance traceability | Each URL map row maps to a `web/test/routes.mjs` case; entry, scroll and not-found rules map to the browser checks above. There are no Figma designs; no new screens except the not-found state. |
| Responsive delivery | Desktop and tablet show list and detail side by side under one address per selected item. Phone shows one of them at a time; list and detail are separate history entries. The not-found page is a single column at every width. |
| Precision | Scroll positions are restored to the stored pixel offset after the content renders, measured from the top for lists and articles and from the bottom for the message log; if the content is shorter, the view stops at its end. |
