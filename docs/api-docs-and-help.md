# API documentation, Spring Boot integration guide and help center

[简体中文](api-docs-and-help.zh-CN.md)

Integrators of a B2B2C platform, usually a Spring Boot backend, need an API reference and a step-by-step integration guide served by the product itself. Agents, administrators and operators need usage documentation inside the Web app. This page defines the API documentation site, the OpenAPI contract checks, the metrics additions taken from 7link-platform, and the Web help center.

Decisions by the user on 2026-12-09:

- Copy how 7link-platform provides API docs and metrics.
- Metrics stay on the separate internal port (`IM_METRICS_ADDR`). They gain the 7link-platform HTTP metrics and are listed in the docs. The public gateway does not proxy `/metrics`.
- The API documentation is public, like 7link-platform, and `IM_API_DOCS=off` turns it off.
- Usage and workflow documentation lives in a Web help page.

## Scope

Included:

1. **API documentation site.**
   - Serve the embedded site from `pkg/extension/huma/docs` at `/docs`. Scalar is the default viewer; Swagger UI, ReDoc and RapiDoc are the other choices. All assets are embedded and there is no CDN.
   - Serve the specification at `/openapi.json` and `/openapi.yaml`. Serve the API landing page at `/` on the Go port.
   - Keep the plain response contract: no `{code,message,meta,data}` envelope.
   - Expose it through the gateway with `/docs`, `/docs/*` and `/openapi.*` proxied to the Go replicas.
2. **OpenAPI content.**
   - `info.description` gives the integration overview in Markdown, linking to the help center guide.
   - Every operation gets one tag from a fixed list, and every tag has a description:
     - Integration: requester sessions, revoke, guest sessions, inbound mail.
     - Sessions, Conversations, Queue experience, Tickets, Knowledge base.
     - Routing and queues, Staff, Reports, Operations console, Calls, Realtime, Health.
   - The integration operations get summaries, descriptions, request examples and `x-codeSamples`: Java for Spring Boot 3 `RestClient`, and curl.
3. **Contract checks**, as in 7link-platform:
   - The `7link-im openapi --out FILE [--format json|yaml]` command writes the document without listening. The write is atomic, and the version is fixed to `0.0.0` so the output is stable.
   - `docs/openapi.json` is committed. The Go test `TestPublishedOpenAPI` fails when the served document differs from it, with the message "run `go run ./cmd/7link-im openapi --out docs/openapi.json` and commit the result".
   - Lint tests:
     - The output is identical on repeated runs.
     - operationIds are unique and in lowerCamelCase.
     - Every operation has exactly one tag from the list, and every tag has a description.
     - Every path parameter appears in the path template.
     - Every integration operation has a summary and code samples.
4. **Metrics from 7link-platform:**
   - `http_server_requests_total` (counter), `http_server_request_duration_seconds` (histogram, default buckets) and `http_server_response_size_bytes` (histogram, buckets 128 × 2ⁿ for 16 steps), with labels `method`, `route` and `status`.
   - `route` is the router pattern, such as `/v1/conversations/{id}`, or `unmatched` when no route matched. It is never the raw path.
   - Recorded by the outermost router middleware, so 404s and requests rejected before Huma are counted too.
   - `im_http_request_duration_seconds` stays, because the existing dashboard and alerts use it.
   - The endpoint also serves the OpenMetrics format.
   - `docs/metrics.md` lists every metric with its labels and meaning.
   - The dashboard gets request-rate and error-ratio panels. The existing `IMHighAPIErrorRate` alert already covers the 5xx ratio, so no rule is added.
5. **Help center.**
   - `/help.html` is a public Vite page with a table of contents, in zh-CN, en-US and ms-MY. Chapters:
     - Overview and roles.
     - Visitor (guest) workflow.
     - Signed-in customer and merchant workflow (B2B2C).
     - Agent workbench.
     - Queue experience.
     - Administration.
     - Operations console.
     - Spring Boot integration guide.
     - Email, push and calls.
     - Monitoring and metrics.
     - Troubleshooting.
   - The main app header and the console navigation link to it.
   - Architecture diagrams (network zones, end-to-end sequences, deployment) are Mermaid sources from `docs/b2b2c-integration.md`. Mermaid is an npm dependency bundled by Vite and loaded only when a diagram is on screen; there is no CDN.

Excluded:

- Authentication on `/docs`, which is public by decision.
- Generating Java client code (OpenAPI Generator). The guide uses hand-written `RestClient` calls, because only the integration endpoints are called server-side; clients use the Web, Android and iOS SDKs.
- Translating the OpenAPI descriptions. The API reference is English, like 7link-platform; the help center is localized.
- Markdown rendering libraries. Help content is structured TypeScript data rendered with DOM nodes, with no `innerHTML` except the SVG Mermaid returns for diagram sources shipped with the page (`securityLevel: strict`).
- Moving metrics to the main port.

## Rollout

- `IM_API_DOCS` is `on` by default. With `off`, `/`, `/docs*` and `/openapi.*` return 404 on the Go port, and the gateway paths then also return 404.
- The gateway image adds the three `location` blocks. Older gateways keep working without docs.
- No migration.

## Workflow

The docs are read-only and the help center is static, so there are no state transitions.

The integration workflow documented in the guide:

1. A user signs in to the Spring Boot platform. The platform decides the destination:
   - Customer asking a shop: the shop's support tenant.
   - Customer or merchant asking the platform: the platform tenant.
   - For a merchant member, the platform also checks the member's right to represent the shop.
2. The backend calls `POST /v1/tenants/{slug}/requester-sessions` with the tenant secret. The body carries `kind`, `subject`, `shop`, `display_name`, an optional `queue_id` and up to 12 `attributes`. The response is a session with `token` and `expires_at` (1 hour).
3. The backend returns the token to the browser or app, never the secret. The client hands the token to the Web, Android or iOS SDK. To open the support page instead, the backend exchanges the token for a one-time code with `POST /v1/session/handoffs` and the client opens the page with `#handoff=<code>`; the code works once, within one minute. `#requester=<token>` links are no longer accepted.
4. On sign-out or account suspension, the backend calls `POST /v1/tenants/{slug}/requester-sessions/revoke` with the same identity, which disconnects the realtime connections.
5. Before the hour ends, the client asks the backend for a new session. The identity, and therefore the conversation history, is the same for the same tenant, kind, subject and shop.

Errors and how the guide handles them:

| Status | Meaning | Guide handling |
|---|---|---|
| 400 | Invalid body (field lengths, kind, too many attributes) | Fix the request; do not retry |
| 401 | Wrong secret | Alert; check secret rotation |
| 404 | Unknown tenant slug | Fix configuration |
| 429 | Rate limited | Retry with backoff |
| 5xx | Server unavailable | Retry up to 3 times with backoff |

The same session request is idempotent.

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | `pkg/extension/huma/docs` (embedded site from 7link-platform) and `pkg/extension/huma/huma.go`: `PlainResponses` returns before `docs.Register`, so `/docs` is off today and operations have no tags. `internal/httpserver/monitor.go` has `im_http_request_duration_seconds` by operation and a separate metrics listener. `deploy/monitoring` has the dashboard, the alerts and promtool tests. The 7link-platform research: `/docs` and `/openapi.*` public, the export CLI, the `openapi-check` drift test, lint in `openapi_test.go`, HTTP metrics labelled by chi route pattern, and no help page or Spring Boot guide there. Requester session API in `internal/support/requester_sessions.go`, and the `#requester=` handoff in `web/src/main.ts`. User decisions above. |
| Scope | See Scope. |
| Rollout | See Rollout. |
| Workflow | See Workflow. |
| Exceptions | Docs off: 404. Unknown help chapter anchor: the page opens at the top. Unsupported locale: falls back to en-US. Old browsers without JavaScript: the help page shows a notice to enable JavaScript. |
| Audit | None. The pages are read-only; access appears in gateway logs. |
| Deletion and retention | None. |
| Access control | `/docs`, `/openapi.*` and `/help.html` are public and contain no secrets or tenant data. `/metrics` stays on the internal port. The guide tells integrators to keep the tenant secret on the server. |
| Calculations | Metrics only: the error ratio is `sum(rate(http_server_requests_total{status=~"5.."}[5m])) / sum(rate(http_server_requests_total[5m]))`. |
| Modes | Docs: view and try requests in Scalar (calls go to the same origin). Help: view only, with a table of contents and a language switch. |
| Field dependencies | None. |
| State actions | Help: copy buttons on code blocks show "Copied" for 2 seconds. A failed copy shows "Copy failed, select the text". |
| Validation | `IM_API_DOCS`: `on` or `off`; anything else stops start-up with an error. The export command accepts `json` or `yaml`, and an empty document (no paths) is an error. |
| Data model | None. |
| Time audit | None. |
| Indexes | None. |
| DDL | None. |
| Localization | Help center: complete zh-CN, en-US and ms-MY text. Code samples are not translated. The OpenAPI reference is English. |
| Configuration | `IM_API_DOCS` (environment, operators, on/off, default on). |
| States | Help: loaded and language switched. Docs: Scalar default, other viewers through links on `/docs`. |
| Core workflow impact | None. The new middleware only observes requests. |
| Existing data impact | None. |
| Provider dependencies | None at run time. The docs site is already built and embedded. Mermaid is bundled at build time. |
| Compatibility | Compatible. The API is unchanged; tags and descriptions are additive. Dashboards keep the old metric. |
| Conflicts | `/` on the gateway is the Web app, so the API landing page is only on the Go port. The docs are reached at `/docs` through the gateway. |
| Testability | Go: docs on and off routes, OpenAPI drift, lint rules, metrics middleware labels (route pattern, `unmatched`, status), export command. promtool: the existing rules. Web: build includes `help.html`; browser checks of the help page in three locales at 1440, 768 and 390 px, the copy button, and links from the app and console; Scalar opening through the Vite proxy. |
| Acceptance traceability | Each Scope item maps to the tests above. There are no Figma designs; the layout below is the contract. |
| Responsive delivery | Help at 1200 px and wider: a sticky table of contents on the left and content up to 760 px wide. At 768–1199 px: the table of contents collapses into a menu at the top. Below 768 px: a single column, code blocks scroll horizontally, and tables become cards. |
| Precision | Metric names, labels and buckets as listed. The docs paths are exactly `/docs`, `/docs/*`, `/openapi.json` and `/openapi.yaml`. |
