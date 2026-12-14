import * as s from "./samples";
import { a, b, c, type HelpContent } from "./types";

const content: HelpContent = {
  locale: "en-US",
  ui: {
    title: "Help center",
    tagline: "How to run 7link Support, connect your platform to it, and use it from every client.",
    brand: "7link Support",
    language: "Language",
    contents: "Menu",
    openApp: "Open support app",
    console: "Operations console",
    apiReference: "API reference",
    skip: "Skip to content",
    copy: "Copy",
    copied: "Copied",
    copyFailed: "Copy failed, select the text",
    copyLabel: "Copy {lang} code",
    note: "Note",
    warning: "Warning",
    backToTop: "Back to top",
    onThisPage: "On this page",
    previous: "Previous",
    next: "Next",
    releaseLabel: "Release {version}: release notes",
    releasePublished: "Version {version}, published on {date} (UTC).",
    releaseFilesElsewhere: "Version {version}. Its downloads are on the release page.",
    releaseDevelopment: "This is a development build ({version}). Released versions and their downloads are listed under all releases.",
    releaseNotes: "Release notes",
    releaseAll: "All releases",
    releaseImage: "Server image",
    releaseFile: "File",
    releaseSize: "Size",
    releaseChecksums: "Check every download against SHA256SUMS from the same release.",
  },
  groups: [
    {
      id: "get-started",
      title: "Getting started",
      articles: [
        {
          id: "introduction",
          title: "Introduction",
          intro: [
            { type: "p", text: "7link Support (Mercury) is a multi-tenant customer support service for marketplaces and SaaS applications: live chat with agent queues, tickets with SLA tracking, a knowledge base, email conversations, mobile notifications and optional voice calls. The Go service runs as several replicas backed by MySQL and Redis." },
            { type: "p", text: "The menu follows the order you need it: getting started, deployment, business backend integration, client SDKs and apps, everyday use, maintenance and security, and a reference of settings and assertions." },
          ],
          sections: [
            {
              id: "roles",
              title: "Roles",
              blocks: [
                { type: "table", head: ["Role", "Who", "Where they work"], rows: [
                  ["Visitor (guest)", "Someone who is not signed in", ["The support app (", c("/"), "), where the organization allows anonymous chat"]],
                  ["Signed-in customer", "A user of your platform, sent to support by your backend", "The support app, the Web SDK, or the Android and iOS SDKs"],
                  ["Merchant member", "On a multi-shop platform, a member of a shop who contacts the platform on behalf of the shop", "The support app, or Contact platform support in the merchant workbench"],
                  ["Agent", "A staff member of an organization who answers conversations", "The agent workbench (web or desktop)"],
                  ["Organization admin", "An administrator of an organization", "The workbench (staff, queues, shifts, capacity) and the console for their own organization"],
                  ["Platform operator", "An administrator of the operator organization", "The console for every organization, the platform overview and runtime settings"],
                ] },
              ],
            },
            {
              id: "tenants",
              title: "Organizations (tenants)",
              blocks: [
                { type: "p", text: "Every conversation, agent, queue and setting belongs to an organization, also called a tenant, identified by a short ID such as shop-7. Organizations form a tree of any depth: the platform, merchants, agencies, property offices or any type you name." },
                { type: "p", text: "A single business needs only one organization. A marketplace, for example, is usually split like this:" },
                { type: "list", items: [
                  [b("Platform organization"), ": staffed by the platform's own team. Customers and merchants ask the platform here."],
                  [b("Shop organizations"), ": one per merchant. Customers asking a shop talk to the shop's own agents."],
                ] },
                { type: "p", text: "Organizations are created automatically the first time your backend's signed assertion names them. A parent sees its direct children's statistics, never their conversations, and disabling a parent stops everything beneath it." },
              ],
            },
          ],
        },
        {
          id: "how-it-works",
          title: "How it works",
          intro: [
            { type: "p", text: "Three parties take part: the person (visitor, customer or agent) in a client, your business backend, and the IM server. Your backend never shares a password or secret with IM: it signs a short-lived assertion with its own private key, and IM checks it with your public key." },
          ],
          sections: [
            {
              id: "flow-customer",
              title: "A customer asks for help",
              blocks: [
                { type: "flow", label: "Customer flow", steps: [
                  { title: "Sign in", detail: "The customer signs in to your platform" },
                  { title: "Your backend", detail: "Signs an assertion and posts it to IM" },
                  { title: "IM", detail: "Creates the organization, queue and person if new; returns a session and a one-time code" },
                  { title: "Client", detail: "Opens the support page with #handoff=<code>, or gives the session to an SDK" },
                  { title: "Queue", detail: "The conversation waits; the bot answers with the position and the expected wait" },
                  { title: "Agent", detail: "Picks it up in the workbench and replies in real time" },
                ] },
              ],
            },
            {
              id: "flow-agent",
              title: "An agent goes to work",
              blocks: [
                { type: "flow", label: "Agent flow", steps: [
                  { title: "Sign in", detail: "Through your platform (no IM password), or with an IM account" },
                  { title: "Workbench", detail: "Start accepting chats" },
                  { title: "Assignment", detail: "The oldest waiting conversation goes to an available agent with free capacity" },
                  { title: "Conversation", detail: "Reply, attach files, call, transfer, create a ticket" },
                  { title: "Close", detail: "Statistics appear in the console" },
                ] },
              ],
            },
            {
              id: "clients-matrix",
              title: "Clients at a glance",
              blocks: [
                { type: "table", head: ["Client", "Used by", "How to integrate", "Alerts when away"], rows: [
                  ["Support page (web, H5)", "Visitors, customers, merchants, agents", ["Open the service address; your platform opens it with ", c("#handoff=<code>")], "—"],
                  ["Web SDK", "Customers, merchants", [c("@sevenlink/support-sdk"), " (TypeScript) in your own interface"], "—"],
                  ["Android SDK", "Customers, merchants, agents", "Kotlin library (AAR)", "FCM"],
                  ["iOS SDK", "Customers, merchants, agents", ["Swift Package ", c("SevenLinkSupport")], "APNs, PushKit for calls"],
                  ["Desktop", "Agents", "Electron app around the web workbench (Windows, macOS, Linux)", "—"],
                  ["Your backend", "—", "REST with signed assertions", "—"],
                ] },
              ],
            },
          ],
        },
        {
          id: "quick-start",
          title: "Quick start",
          intro: [
            { type: "p", text: "Try the service on your own computer in about ten minutes. You need Go 1.26, Node.js 22 and an empty MySQL 8.4 database; Redis is optional." },
          ],
          sections: [
            {
              id: "quick-run",
              title: "Run it",
              blocks: [
                { type: "code", sample: s.quickStart },
                { type: "p", text: "The server creates the tables at start and prints a one-time setup code in its log." },
              ],
            },
            {
              id: "quick-first-chat",
              title: "First conversation",
              blocks: [
                { type: "steps", items: [
                  ["Open ", c("/console"), " on the web address Vite printed, enter the setup code, your organization and the first administrator."],
                  "Open the support app in one window and sign in as that administrator; select Start accepting chats.",
                  ["In the console, on Queue settings, turn on Anonymous visitors if you use a platform; without a platform anyone may chat."],
                  ["In a private window, open ", c("/?tenant=<your organization ID>"), ", continue as a guest and start a conversation. It appears in the workbench."],
                ] },
                { type: "p", text: ["Next: ", a("Start the server", "#server-start"), " for production, and ", a("Integration principle", "#integration-principle"), " to connect your platform."] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "deployment",
      title: "Deployment",
      articles: [
        {
          id: "server-start",
          title: "Start the server",
          sections: [
            {
              id: "release-downloads",
              title: "Current release and downloads",
              blocks: [{ type: "release" }],
            },
            {
              id: "start-images",
              title: "Prebuilt images",
              blocks: [
                { type: "p", text: [c("ghcr.io/7link-team/mercury-server"), " contains the API, WebSocket endpoint, migrations, background jobs and built-in Web pages. The public image supports Linux amd64 and arm64. Use the exact version tag listed in ", a("GitHub Releases", "https://github.com/7link-team/mercury/releases"), "."] },
                { type: "p", text: ["Extract ", c("mercury-compose.tar.gz"), " from the same release and create ", c("deploy/im.env"), " with external MySQL and Redis settings. Compose starts ", c("im-a"), " and ", c("im-b"), " behind ", c("nginx:1.28-alpine"), ". Both replicas share MySQL and Redis. A single server is sufficient for the local quick start."] },
                { type: "code", sample: s.composeStart },
              ],
            },
            {
              id: "start-binary",
              title: "From source",
              blocks: [
                { type: "code", sample: s.runLocally },
                { type: "p", text: ["For local development, run ", c("npm run dev"), " in ", c("web"), " alongside the Go service. Set ", c("IM_WEB=off"), " to disable the server’s built-in pages."] },
              ],
            },
            {
              id: "admin-bootstrap",
              title: "First administrator",
              blocks: [
                { type: "p", text: "With a platform, administrators come from it: a staff assertion with role admin. Without one:" },
                { type: "steps", items: [
                  ["Open ", c("/console"), ". It offers a one-time setup form while no administrator exists."],
                  "Enter the setup code from the server log (every replica prints the same code), the organization name and ID, and the administrator's username and password.",
                  "That organization becomes the operator organization. The code stops working once the administrator exists.",
                ] },
                { type: "p", text: ["For scripted installs, set ", c("IM_BOOTSTRAP_PASSWORD"), " to at least 12 bytes and run:"] },
                { type: "code", sample: s.bootstrapAdmin },
              ],
            },
            {
              id: "start-health",
              title: "Check it is up",
              blocks: [
                { type: "list", items: [
                  [c("/livez"), ": the process is running."],
                  [c("/readyz"), ": MySQL answers; 503 otherwise. Load balancers should use this one."],
                  [c("/docs"), ": the API reference (off with ", c("IM_API_DOCS=off"), ")."],
                ] },
              ],
            },
          ],
        },
        {
          id: "server-deploy",
          title: "Deployment and upgrades",
          sections: [
            {
              id: "deploy-layout",
              title: "Production layout",
              blocks: [
                { type: "code", sample: s.productionLayout("en-US") },
                { type: "list", items: [
                  ["Terminate HTTPS at the ingress and forward ", c("/v1"), " and ", c("/connection"), " on the same origin, keeping ", c("Host"), " and ", c("Origin"), " for WebSockets."],
                  ["Add the ingress and gateway ranges to ", c("IM_TRUSTED_PROXY_CIDRS"), "."],
                  "Use the same Redis prefix on every replica of an environment and a different one per environment.",
                  ["The gateway sends security headers (content security policy, no framing, no sniffing) and hides its version. The containers run read-only without extra privileges."],
                ] },
              ],
            },
            {
              id: "deploy-database",
              title: "Database accounts and TLS",
              blocks: [
                { type: "list", items: [
                  ["Give the serving account (", c("IM_MYSQL_DSN"), ") only data rights, and put an account that may change tables in ", c("IM_MIGRATE_DSN"), ". Migrations still run automatically at start."],
                  ["For RDS with a private CA, set ", c("IM_MYSQL_TLS_CA_FILE"), " and use the hostname from the certificate. With compose, add ", c("-f deploy/compose.rds-tls.yml"), " and set ", c("IM_RDS_CA_FILE"), " on the host."],
                ] },
              ],
            },
            {
              id: "deploy-upgrade",
              title: "Upgrades",
              blocks: [
                { type: "steps", items: [
                  "Back up MySQL.",
                  ["Set the new image versions and run ", c("docker compose -f deploy/compose.yml up --no-build -d --wait"), ". Replicas take turns migrating under a database lock."],
                  "To roll back, restore the backup before starting the previous version.",
                ] },
                { type: "code", sample: s.migrate },
                { type: "note", tone: "warning", text: ["Retention is on by default: closed conversations are deleted after 24 months and visitor IP addresses cleared after 90 days. Set ", c("IM_ARCHIVE_RETENTION_MONTHS=0"), " to keep everything."] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "integration",
      title: "Business backend integration",
      articles: [
        {
          id: "integration-principle",
          title: "Integration principle",
          intro: [
            { type: "p", text: "Your backend vouches for its users the way single sign-on (OpenID Connect) works: it signs a short-lived assertion with its private key, and IM verifies it with the public keys your backend publishes. Nothing secret is shared, and nothing is configured per shop, queue or staff member." },
          ],
          sections: [
            {
              id: "spring-prerequisites",
              title: "What you need",
              blocks: [
                { type: "list", items: [
                  "An RSA key pair (2048 bits or more), or an EC P-256 or Ed25519 key, kept in your secret manager. Only your backend holds the private key.",
                  ["A public HTTPS address on your backend that serves the public key as a JWKS document, and ", c("IM_PLATFORM_JWKS_URL"), " set to it on every IM replica. That is the whole IM-side setup."],
                  "Your organization IDs: snowflake IDs as text work as they are. Shops, agencies and queues need no registration.",
                ] },
                { type: "code", sample: s.platformEnv, caption: "IM" },
              ],
            },
            {
              id: "integration-calls",
              title: "The calls your backend makes",
              blocks: [
                { type: "table", head: ["When", "Call", "Result"], rows: [
                  ["A customer or merchant opens support", [c("POST /v1/platform/sessions"), " with a ", c("requester"), " assertion"], "A one-hour session and a one-time code"],
                  ["A staff member opens the workbench", [c("POST /v1/platform/sessions"), " with a ", c("staff"), " assertion"], "An eight-hour session and a one-time code"],
                  ["Someone signs out or loses access", [c("POST /v1/platform/revocations"), " with a ", c("revoke"), " assertion"], "Their sessions and connections end"],
                  ["An organization closes or reopens", [c("POST /v1/platform/tenant-states"), " with a ", c("tenant"), " assertion"], "Everything beneath it stops or resumes; data is kept"],
                  ["Something happens that a person should hear about", [c("POST /v1/platform/notifications"), " with a ", c("notify"), " assertion"], "Push to each of their devices, an in-app inbox item, SMS, email or WhatsApp, with fallback"],
                ] },
              ],
            },
            {
              id: "operator",
              title: "The operator organization",
              blocks: [
                { type: "p", text: ["The first top-level organization that an assertion declares with ", c("type"), " ", c("platform"), " becomes the operator organization; its administrators see every organization in the console. Only one organization holds the role. To name it explicitly instead, set ", c("IM_OPERATOR_TENANT"), " to its ID."] },
              ],
            },
          ],
        },
        {
          id: "spring-boot",
          title: "Spring Boot example",
          intro: [
            { type: "p", text: ["A complete Spring Boot 3 (Java 17+) integration. The full API contract is in the ", a("API reference", "/docs"), "."] },
          ],
          sections: [
            {
              id: "spring-config",
              title: "Configuration and keys",
              blocks: [
                { type: "p", text: ["The dependency brings Nimbus JOSE + JWT, the library Spring Security already uses for OAuth2. ", c("SupportKeys"), " loads the private key and publishes the public half."] },
                { type: "code", sample: s.pomDependency, caption: "pom.xml" },
                { type: "code", sample: s.applicationYml, caption: "application.yml" },
                { type: "code", sample: s.supportProperties },
                { type: "code", sample: s.supportKeys },
              ],
            },
            {
              id: "spring-client",
              title: "Assertion client",
              blocks: [
                { type: "code", sample: s.supportModels },
                { type: "code", sample: s.supportClient },
              ],
            },
            {
              id: "spring-endpoint",
              title: "Session endpoints",
              blocks: [
                { type: "steps", items: [
                  "Authenticate the current user with Spring Security.",
                  "Decide the organization: the shop, or the platform itself. Build it with its parent chain.",
                  ["For a merchant member asking the platform, check the right to represent the shop, then send it as ", c("org"), "."],
                  ["For shop staff, send a staff assertion with the name, ", c("role"), ", ", c("position"), " and ", c("queues"), "."],
                  "Return the one-time code and the support address to the browser; keep the session token on the server or hand it to an SDK.",
                ] },
                { type: "code", sample: s.supportController },
              ],
            },
            {
              id: "spring-logout",
              title: "Revoke on sign-out",
              blocks: [
                { type: "code", sample: s.logoutHandler },
              ],
            },
            {
              id: "spring-curl",
              title: "curl equivalent",
              blocks: [
                { type: "code", sample: s.curlOpen },
                { type: "code", sample: s.sessionResponse, caption: "Response" },
              ],
            },
          ],
        },
        {
          id: "open-support",
          title: "Open support and sign out",
          sections: [
            {
              id: "spring-client-side",
              title: "Open the support page",
              blocks: [
                { type: "p", text: ["The session response carries ", c("handoff.code"), ". Open the support page with ", c("#handoff=<code>"), ": the code works once, within one minute, and the page exchanges it for its own session. Staff open the workbench the same way, and administrators ", c("/console#handoff=<code>"), "."] },
                { type: "code", sample: s.frontendOpen },
                { type: "note", tone: "warning", text: "Never put a session token in a link. A token in a link could be reused from browser history, or sent to someone else to put them in the wrong conversation." },
              ],
            },
            {
              id: "open-sdk",
              title: "Or use an SDK",
              blocks: [
                { type: "p", text: ["Apps and your own web interface pass the session token to the SDK instead; see ", a("Web SDK", "#web-sdk"), ", ", a("Android", "#android"), " and ", a("iOS", "#ios"), ". Before the hour ends, the client asks your backend for a new session."] },
              ],
            },
            {
              id: "revoke",
              title: "Sign-out and revocation",
              blocks: [
                { type: "p", text: "When the user signs out, is suspended, or a member loses access to a shop, post a revoke assertion with the same subject and shop. It ends every session of that identity and disconnects it on all replicas. The call is idempotent." },
              ],
            },
          ],
        },
        {
          id: "orgs-queues-context",
          title: "Organizations, queues and context",
          sections: [
            {
              id: "who-talks",
              title: "Who talks to whom",
              blocks: [
                { type: "table", head: ["Requester", "Organization in the assertion", "Claims"], rows: [
                  ["Customer asking a shop", "The shop", [c("kind"), " customer, ", c("sub"), " = the customer's account ID"]],
                  ["Customer asking the platform", "The platform", [c("kind"), " customer, optionally ", c("queue")]],
                  ["Merchant member asking the platform", "The platform", [c("sub"), " = member ID, ", c("org"), " = the shop, after checking the member may represent it"]],
                  ["Merchant agent asking the platform", "—", "Contact platform support in the workbench; no backend call"],
                ] },
                { type: "p", text: "The identity, and therefore the conversation history, stays the same for the same organization, subject and shop." },
              ],
            },
            {
              id: "queue-routing",
              title: "Queues",
              blocks: [
                { type: "list", items: [
                  [c("queue"), " names a queue such as After-sales; it is created on first use, and the session uses it for new conversations."],
                  ["A staff assertion's ", c("queues"), " sets the person's memberships; named queues restrict claiming and transfers to members."],
                  "Give customer and merchant inquiries separate queues when different staff handle them.",
                ] },
              ],
            },
            {
              id: "item-context",
              title: "Verified attributes and item context",
              blocks: [
                { type: "list", items: [
                  [c("name"), " tells agents who the requester is; ", c("attributes"), " carries up to 12 verified facts such as membership level (labels up to 32, values up to 200 characters). Agents see them as verified."],
                  ["The item being discussed comes from the support link: ", c("?item_type=&item_id=&item_title=&item_url=&item_price="), ". The client reports it, so agents see it as unverified."],
                  ["A product variant (SKU) is ", c("item.variant_id"), " (up to 128 characters) with ", c("item.variant"), " describing it, such as \"Colour: Red / Size: L\" (up to 120), in the conversation context or in the SDK's ", c("pageContext({ item })"), ". Agents see it as unverified too."],
                ] },
                { type: "code", sample: s.itemLink },
              ],
            },
            {
              id: "product-cards",
              title: "Product cards",
              blocks: [
                { type: "p", text: "When a customer opens support from a product page, they continue their open conversation, or start one named after the product, and a \"You are asking about\" bar above the message box shows the product and the variant they chose. Nothing is sent until they select Send product. The bar comes back on each visit until the last card in the conversation is that product and variant, or until they select Not now for it. The card then appears to both sides with the image, title, price, details and a link to the item." },
                { type: "list", items: [
                  ["Add ", c("item_image"), " (https) and up to four ", c("item_field=Label:Value"), " to the support link. A card needs ", c("item_title"), "; only ", c("item_type=product"), " (or no type) is offered as a card."],
                  "Title up to 120 characters, price up to 32, field labels up to 32 and values up to 120. Images and links must be https.",
                  "The customer's browser supplies the card, so agents see \"Provided by the customer, not verified\". Check prices and stock in your own system.",
                  "The server never downloads the image or the page: the browser loads the image from your CDN without a referrer. The gateway allows https images for this.",
                ] },
                { type: "code", sample: s.cardLink },
                { type: "p", text: ["In your own interface or app, call ", c("sendCard"), " (Web SDK), ", c("sendCard"), " (Android) or ", c("sendCard(conversationId:card:requestKey:)"), " (iOS)."] },
                { type: "code", sample: s.sendCard },
              ],
            },
            {
              id: "quick-replies-sync",
              title: "Quick replies from your catalogue",
              blocks: [
                { type: "p", text: "Agents insert quick replies into their messages. Organization administrators keep shared replies and every agent can keep personal ones. Your backend can also keep shared replies in step with your product catalogue or FAQ, under your own keys." },
                { type: "list", items: [
                  ["Open an admin staff session (", c("act"), " staff, ", c("role"), " admin) and call ", c("PUT /v1/quick-replies/external"), " with its token. Up to 100 items per call, all or none, 60 calls a minute per organization."],
                  ["Each item has ", c("external_key"), ", ", c("title"), " (up to 80), ", c("texts"), " in zh-CN, en-US and ms-MY (up to 2,000 each, at least one) and an optional ", c("shortcut"), "."],
                  ["Scope: ", c("item_id"), " (with an optional ", c("variant_id"), "), ", c("queue"), " (a name, created if missing) or ", c("queue_id"), ", or none for the whole organization. Give at most one."],
                  ["The same key updates the reply in place and keeps its use count; the same items sent again report ", c("unchanged"), ". A shortcut already used by another shared reply answers 409."],
                  ["Delete with ", c("POST /v1/quick-replies/external/deletions"), " and up to 100 ", c("external_keys"), "; unknown keys are ignored, so retries are safe."],
                  ["Texts may hold ", c("{customer_name}"), ", ", c("{agent_name}"), ", ", c("{product_title}"), " and ", c("{organization_name}"), ". The agent's client fills them in when the reply is inserted; other braces are refused."],
                ] },
                { type: "p", text: "When an agent opens a conversation, replies for the customer's variant come first, then the product, then the queue, then the whole organization. Within each level, personal replies come before shared ones, then the most used, then by title. A variant reply never shows for another variant of the same product." },
                { type: "code", sample: s.quickReplySync },
              ],
            },
          ],
        },
        {
          id: "product-catalog",
          title: "Product catalog",
          intro: [
            { type: "p", text: "Agents search your products live and send product cards that IM builds from your data, with the variant the customer asks about. IM keeps no copy of your catalog: it calls two read-only endpoints on your backend, signed with its own key." },
          ],
          sections: [
            {
              id: "catalog-setup",
              title: "Turn it on",
              blocks: [
                { type: "steps", items: [
                  ["Serve the two endpoints below on your backend, accepting only requests IM signed."],
                  ["Set ", c("IM_PLATFORM_CATALOG_URL"), " to their base URL and ", c("IM_SETTINGS_KEY"), " on every IM replica, then restart."],
                  ["Clients see ", c("catalog"), " true in ", c("GET /v1/capabilities"), ". Without the URL the feature is off and the catalog endpoints answer 404."],
                ] },
                { type: "code", sample: s.catalogEnv, caption: "IM" },
              ],
            },
            {
              id: "catalog-auth",
              title: "Verify IM's calls",
              blocks: [
                { type: "p", text: ["Every call carries ", c("Authorization: Bearer <JWT>"), " signed with IM's Ed25519 key (", c("alg"), " EdDSA). IM creates the key on first need and publishes the public half at ", c("GET /v1/platform/jwks.json"), " (public, cache it for 5 minutes). ", c("Accept-Language"), " carries the language of the conversation or of the user."] },
                { type: "table", head: ["Claim", "Value"], rows: [
                  [[c("iss")], [c("7link-im")]],
                  [[c("aud")], ["The origin of ", c("IM_PLATFORM_CATALOG_URL"), ", such as ", c("https://platform.example.com")]],
                  [[c("iat"), ", ", c("exp")], "Issue time and expiry, 60 seconds apart"],
                  [[c("jti")], "Unique per call"],
                  [[c("tenant")], "The organization ID your assertions use; return only that organization's products"],
                  [[c("sub")], "The IM actor ID of the agent or requester"],
                  [[c("role")], [c("agent"), " or ", c("requester")]],
                ] },
                { type: "code", sample: s.catalogToken },
              ],
            },
            {
              id: "catalog-contract",
              title: "The endpoints IM calls",
              blocks: [
                { type: "table", head: ["Call", "Answer"], rows: [
                  [[c("GET {base}/products?q=&cursor=&limit=")], [c("{items: [product], next_cursor}"), "; ", c("limit"), " is 1 to 50, ", c("next_cursor"), " up to 512 printable characters, absent on the last page. Agents only."]],
                  [[c("GET {base}/products/{id}")], ["A product, or 404 when it does not exist. Agents, and requesters for the product of their own conversation."]],
                ] },
                { type: "table", head: ["Field", "Rule"], rows: [
                  [[c("id")], "Required, up to 128 characters"],
                  [[c("title")], "Required, up to 120 characters"],
                  [[c("price")], "Optional display text up to 32 characters, such as RM 59.00"],
                  [[c("image"), ", ", c("url")], "Optional, https only, no user name or password"],
                  [[c("options")], ["Up to 3 of ", c("{name, values}"), ": name up to 32 characters, 1 to 100 distinct values of up to 120"]],
                  [[c("variants")], ["Up to 100 of ", c("{id, title?, options, price?, image?, url?, available}"), ": ", c("options"), " names one listed value of every option; ", c("available"), " false means out of stock"]],
                ] },
                { type: "list", items: [
                  "Text may not contain control or text-direction characters. IM leaves out a variant or a search result that breaks these rules; a product whose variants are all invalid, or a product lookup that breaks them, is treated as a failure.",
                  ["IM waits at most 3 seconds, reads at most 1 MiB, and follows redirects only on the same origin. A failure answers 503 with ", c("catalog_unavailable"), " to the client and is logged; your 404 answers 404."],
                  "IM caches a product for up to 30 seconds per organization and language, so do not vary a product by user.",
                ] },
                { type: "code", sample: s.catalogProduct },
              ],
            },
            {
              id: "catalog-cards",
              title: "Cards with variants",
              blocks: [
                { type: "list", items: [
                  ["The assigned agent sends ", c("POST /v1/conversations/{id}/catalog-cards"), " with ", c("product_id"), " and ", c("variant_id"), ". IM fetches the product and builds the card: the title, the variant's option values as fields, and the variant's price, image and link in place of the product's. The card carries ", c("source"), " catalog and clients show it as verified."],
                  ["A product with variants needs one: without it the answer is 400 ", c("variant_required"), "; a variant the product does not list answers 400 ", c("unknown_variant"), ". A variant that is not available can still be sent; the card shows it out of stock."],
                  ["A customer's card still comes from the client and stays unverified. When the product page gives a complete variant, the client sends it with ", c("variant_id"), "; otherwise it fetches ", c("GET /v1/catalog/products/{id}?conversation_id="), " and asks the customer to choose. With the catalog configured, IM checks that the variant exists."],
                ] },
                { type: "code", sample: s.catalogSdk },
              ],
            },
            {
              id: "catalog-spring",
              title: "Spring Boot example",
              blocks: [
                { type: "p", text: ["The resource server verifies IM's tokens; the controller answers from your own product service in the caller's language. ", c("SupportProperties"), " is the configuration from the session example."] },
                { type: "code", sample: s.catalogDependency, caption: "pom.xml" },
                { type: "code", sample: s.catalogSecurity },
                { type: "code", sample: s.catalogController },
              ],
            },
          ],
        },
        {
          id: "channels",
          title: "Email, push and calls",
          sections: [
            {
              id: "channels-email",
              title: "Email",
              blocks: [
                { type: "p", text: ["Set ", c("IM_MAIL_CONFIG"), " to the path of a JSON mailbox array. Each mailbox has ", c("id"), ", ", c("tenant"), ", an optional ", c("queue_id"), " and a ", c("token"), " of at least 32 bytes."] },
                { type: "list", items: [
                  ["Inbound: a trusted mail gateway posts messages to ", c("/v1/mail/inbound/{mailbox}"), " with the ", c("X-IM-Mail-Token"), " header."],
                  ["Outbound: the mailbox's ", c("outbound"), " object (", c("url"), ", ", c("token"), ", ", c("message_id_domain"), ") sends agent replies to the gateway."],
                ] },
                { type: "code", sample: s.mailConfig },
              ],
            },
            {
              id: "channels-push",
              title: "Mobile notifications",
              blocks: [
                { type: "p", text: [c("IM_PUSH_CONFIG"), " is the path of a JSON file with the push credentials of each app: ", c("apps"), " maps an app ID (lowercase letters, digits, ", c("_"), " and ", c("-"), ") to its ", c("apns"), " and ", c("fcm"), " settings, for 1 to 32 apps. APNs uses ", c("key_file"), ", ", c("key_id"), ", ", c("team_id"), ", ", c("topic"), " and ", c("sandbox"), "; enable ", c("pushkit"), " for background calls. FCM uses ", c("credentials_file"), " and ", c("project_id"), "."] },
                { type: "code", sample: s.pushConfig },
                { type: "note", tone: "note", text: ["The earlier single-app file, with ", c("apns"), " and ", c("fcm"), " at the top level, still works and becomes the app ", c("default"), ". One file cannot mix both forms. The same file also configures SMS, email and WhatsApp: see ", a("SMS, email and WhatsApp", "#channels-messaging"), ". Operators can also set up push apps in the console, with the key files uploaded: see ", a("Integrations", "#console-integrations"), "."] },
                { type: "p", text: ["A device belongs to the signed-in person, once per organization, not to the session that registered it. Register it with ", c("PUT /v1/devices/{installation_id}/{platform}"), " (", c("apns"), ", ", c("pushkit"), " or ", c("fcm"), "). Besides ", c("token"), ", the body takes optional ", c("app_id"), " (default ", c("default"), "; any other app must be in the configuration), ", c("locale"), " (BCP 47; picks the language of notifications) and ", c("time_zone"), " (IANA). The SDKs' ", c("registerDevice"), " sends the token only, so those devices use the app ", c("default"), "."] },
                { type: "code", sample: s.deviceRegistration },
                { type: "list", items: [
                  "A registration lasts 90 days and is renewed by registering again; the person keeps getting alerts after their session expires.",
                  "Signing out removes the devices that session registered. A revoke or a disabled staff member removes all of the person's devices, and so does a token APNs or FCM reports as invalid.",
                  "A token that another person of the same organization registered in the same app moves to the new owner.",
                ] },
                { type: "p", text: ["Support alerts use two categories that IM provides for every organization and app: ", c("im.message"), " for new messages, which people may switch off, and ", c("im.call"), " for incoming calls, which is locked. An alert goes out only while the message is unread or the call is still ringing. To send your own notifications, see ", a("Notifications from your backend", "#notifications"), "."] },
              ],
            },
            {
              id: "channels-messaging",
              title: "SMS, email and WhatsApp",
              blocks: [
                { type: "p", text: ["Notifications from your backend can also go out as SMS, email and WhatsApp template messages. Operators configure the providers in the operations console under ", a("Integrations", "#console-integrations"), ", tested and applied on every replica without a restart. They can also, or instead, sit in the same ", c("IM_PUSH_CONFIG"), " file, next to ", c("apps"), ", in the optional sections ", c("sms"), ", ", c("email"), " and ", c("whatsapp"), ", described below with the same fields; the file gives the starting values, a console value overrides an item, and Reset returns to the file. A notification that asks for a channel without a provider answers 503; a section that is invalid stops the server at startup."] },
                { type: "code", sample: s.messagingConfig },
                { type: "table", head: ["Section", "Fields"], rows: [
                  [[c("sms.providers")], ["1–16 named providers. ", c("type"), " ", c("aliyun"), " needs ", c("access_key_id"), ", ", c("access_key_secret"), " and ", c("sign_name"), " (the approved signature); numbers in +86 are sent without the country code. ", c("type"), " ", c("onewaysms"), " needs ", c("username"), ", ", c("password"), " and ", c("sender_id"), ", with an optional ", c("prefix"), " put before every message, such as ", c("RM0.00 "), " in Malaysia. Both take an optional ", c("endpoint"), " and a ", c("callback_key"), " of 32–256 printable characters, part of the provider's own report URL below."]],
                  [[c("sms.routes")], ["1–256 routes from a dialing prefix (1–8 digits) to a provider. The longest matching prefix wins and ", c("*"), " takes every other number; a number that no route matches is skipped with ", c("no_route"), ". A new country or provider is a configuration change only."]],
                  [[c("sms.callback_key")], ["Optional and deprecated: the key shared by every provider in the v2.1.0 report URLs. A provider without its own ", c("callback_key"), " needs it."]],
                  [[c("email")], [c("url"), " and ", c("token"), " (32+ characters) of an HTTP mail gateway that speaks the outbound protocol of ", c("IM_MAIL_CONFIG"), ", the ", c("from"), " address, ", c("message_id_domain"), ", ", c("public_url"), " (this server's public https address, used in unsubscribe links) and ", c("callback_key"), " (32+ characters). It is separate from the support mailboxes."]],
                  [[c("whatsapp")], [c("phone_number_id"), " and ", c("access_token"), " of the WhatsApp Cloud API, the Meta ", c("app_secret"), " (32+ characters; checks report signatures) and a ", c("verify_token"), " of 16+ characters; optional ", c("api_version"), " (default ", c("v21.0"), ")."]],
                ] },
                { type: "p", text: ["Provider reports move a message from accepted to delivered or rejected, and a failure starts the next fallback step. Enter these addresses at each provider, with this server's public https host. For SMS providers and the mail gateway saved in the console the key is generated on the first save: copy the full URL from ", a("Integrations", "#console-integrations"), " and paste it at the provider; Rotate key replaces it, and the old URL stops working at once."] },
                { type: "table", head: ["Provider", "Where", "Report URL"], rows: [
                  ["Aliyun SMS", "SMS console, 通用设置 → 回执消息: SmsReport by HTTP batch push", [c("POST /v1/notification-callbacks/sms/{provider}/{callback_key}")]],
                  ["OneWaySMS", ["Delivery report URL of the account; OneWaySMS adds ", c("mtid"), " and ", c("status")], [c("GET /v1/notification-callbacks/sms/{provider}/{callback_key}")]],
                  ["Meta (WhatsApp)", ["App dashboard, WhatsApp configuration: callback URL and ", c("verify_token"), "; subscribe to the messages field"], [c("GET"), " and ", c("POST /v1/notification-callbacks/whatsapp")]],
                  ["Mail gateway", ["Posts ", c("{events: [{message_id, event}]}"), ", event ", c("delivered"), ", ", c("bounced"), ", ", c("complained"), " or ", c("failed"), ", up to 500 per call"], [c("POST /v1/notification-callbacks/email/{email.callback_key}")]],
                ] },
                { type: "note", tone: "note", text: [c("{provider}"), " is the provider's name in ", c("sms.providers"), ". A report changes only that provider's messages, so two accounts of one provider can share message IDs. Each type answers on its own method only; anything else is 404. The v2.1.0 URLs ", c("POST /v1/notification-callbacks/aliyun/{sms.callback_key}"), " and ", c("GET /v1/notification-callbacks/onewaysms/{sms.callback_key}"), " keep working but are deprecated: they match a report among every provider's messages."] },
                { type: "note", tone: "note", text: ["OneWaySMS status 0 and 1 count as delivered, 100 is interim and ignored, anything else failed; confirm this with OneWaySMS on your live account. A bounced or complained email also blocks the address: see ", a("Suppressions and unsubscribe", "#notify-suppressions"), "."] },
              ],
            },
            {
              id: "channels-calls",
              title: "Voice calls",
              blocks: [
                { type: "p", text: ["Set ", c("IM_AGORA_APP_ID"), " and ", c("IM_AGORA_APP_CERTIFICATE"), " to enable voice for every organization. For several providers or versions, set ", c("IM_RTC_CONFIG"), " instead, with the same file on every replica."] },
                { type: "code", sample: s.rtcConfig },
                { type: "p", text: "Calls ring for up to 45 seconds and last up to two hours; a join credential lasts at most two minutes." },
              ],
            },
          ],
        },
        {
          id: "notifications",
          title: "Notifications from your backend",
          intro: [
            { type: "p", text: ["The module that alerts people to support messages and calls also delivers your own notifications, such as an order that shipped: as push to their phones over APNs and FCM, to an in-app inbox, and as SMS, email or WhatsApp messages, falling back from one channel to the next. Your backend decides the content and the recipients and signs each call with an assertion, as for sessions; IM records every send. Configure the channels first: see ", a("Email, push and calls", "#channels"), "."] },
          ],
          sections: [
            {
              id: "notify-categories",
              title: "Register categories",
              blocks: [
                { type: "p", text: ["Every notification names a category, and people switch categories on or off in their notification settings. Register each category once with ", c("act"), " ", c("notify.category"), " at ", c("POST /v1/platform/notification-categories"), "; sending the same key again changes it."] },
                { type: "table", head: ["Field", "Rule"], rows: [
                  [[c("key")], ["Lowercase letters, digits, ", c("."), ", ", c("_"), " and ", c("-"), ", starting with a letter, up to 64 characters. Keys starting with ", c("im."), " belong to IM"]],
                  [[c("kind")], [c("transactional"), " or ", c("marketing"), ". A person can turn off every marketing category with one switch"]],
                  [[c("names"), ", ", c("descriptions")], "Text per locale, up to 60 and 200 characters, shown in the settings list"],
                  [[c("default_enabled")], "Applies until the person chooses; true when omitted"],
                  [[c("locked")], ["Cannot be switched off; needs ", c("default_enabled"), " true"]],
                  [[c("app"), ", ", c("position"), ", ", c("disabled")], ["One app only (default every app), the order in the list (−1000 to 1000), and ", c("true"), " to stop using the category"]],
                  [[c("shared")], ["Makes the category available to every organization. Accepted only from the ", a("operator organization", "#operator"), "; any other organization gets 403"]],
                ] },
                { type: "p", text: "A person sees the most specific version of a key: their organization's own before a shared one, and one for their app before one for every app." },
              ],
            },
            {
              id: "notify-send",
              title: "Send a notification",
              blocks: [
                { type: "p", text: [c("act"), " ", c("notify"), " at ", c("POST /v1/platform/notifications"), " sends to 1–100 people. The claim ", c("notification"), " holds:"] },
                { type: "list", items: [
                  [c("client_ref"), ": your own reference, 1–64 printable ASCII characters. It makes the call idempotent: sending it again returns the first notification with ", c("duplicate"), " true and sends nothing, so a retry after a timeout is safe."],
                  [c("category"), " (registered and enabled) and ", c("app"), " (an app of the push configuration, default ", c("default"), ")."],
                  [c("targets"), ": ", c("{sub}"), " for a customer, ", c("{sub, org}"), " for someone speaking for a shop, or ", c("{sub, staff: true}"), " for a staff member, with the same IDs as in session assertions. A transactional category also takes a bare ", c("{phone}"), " or ", c("{email}"), ": see ", a("Contacts and direct addresses", "#notify-contacts"), "."],
                  [c("content"), ": ", c("title"), " and ", c("body"), " per locale (up to 100 and 1000 characters), or ", c("loc_key"), " with ", c("loc_args"), " for text the app translates; optional ", c("link"), ", ", c("data"), " (up to 20 strings), ", c("badge"), ", ", c("sound"), " and an https ", c("image"), ". Each device gets the text of its locale, then of its language, then en-US."],
                  [c("ttl_seconds"), " 0–604800 (default 86400), ", c("priority"), " ", c("normal"), " or ", c("high"), ", and an optional ", c("collapse_key"), "."],
                  [c("channels"), " (default ", c("push"), " only) and up to three ", c("fallback"), " channels, from ", c("push"), ", ", c("inbox"), ", ", c("sms"), ", ", c("email"), " and ", c("whatsapp"), ", each named once: see ", a("Channels and fallback", "#notify-channels"), "."],
                  [c("template"), " ", c("{key, vars}"), " in place of the text of ", c("content"), "; SMS and WhatsApp need one. ", c("link"), ", ", c("data"), " and the other extras of ", c("content"), " still apply. ", c("locale"), " is the language for bare addresses and for people whose contact has none: see ", a("Templates", "#notify-templates"), "."],
                  [c("topic"), " or ", c("audience"), " in place of ", c("targets"), ", and ", c("send_at"), " to send later: see ", a("Topic and broadcast sends", "#notify-broadcast"), " and ", a("Scheduled send and cancel", "#notify-schedule"), "."],
                ] },
                { type: "code", sample: s.notifyClient },
                { type: "code", sample: s.notifyCurl },
                { type: "p", text: ["The response tells you at once what happened: ", c("queued"), " deliveries (one per device or address; an inbox item counts as delivered at once), ", c("skipped"), " deliveries not made (no device or address, switched off, suppressed or over the per-address limit), ", c("unknown"), " targets IM has never seen (nothing is sent to them), ", c("duplicate"), ", and ", c("scheduled"), ", true when the deliveries are queued later and the counts are 0."] },
                { type: "code", sample: s.notifySent, caption: "Response" },
              ],
            },
            {
              id: "notify-channels",
              title: "Channels and fallback",
              blocks: [
                { type: "p", text: ["Every channel in ", c("channels"), " is tried for every target at once. The ", c("fallback"), " channels are tried one at a time, per person, while nothing so far was accepted: the person had no device or address, switched the category off for that channel, the address was suppressed or over its limit, the provider rejected the message, or its delivery report said it failed. The inbox never counts as reaching someone."] },
                { type: "table", head: ["Channel", "Goes to", "Content"], rows: [
                  [[c("push")], ["Each registered device of the person in the notification's ", c("app")], "Text or template"],
                  [[c("inbox")], ["The person's inbox in the app: see ", a("In-app inbox", "#notify-inbox")], "Text or template; a missing inbox template uses the push one"],
                  [[c("sms"), ", ", c("whatsapp")], "The contact phone of a known person, or a bare phone target", "Template only"],
                  [[c("email")], "The contact email of a known person, or a bare email target", "Text or template; the category name is the subject when there is none"],
                ] },
                { type: "code", sample: s.notifyChannels },
                { type: "p", text: ["Above, the known person gets push and an inbox item, then WhatsApp, SMS and email in turn if push reached no device. The bare phone number skips push and the inbox and goes straight to WhatsApp, then SMS. Each SMS, email and WhatsApp message is rendered just before it is sent, so a template fixed in the meantime applies; retries follow push."] },
              ],
            },
            {
              id: "notify-templates",
              title: "Templates",
              blocks: [
                { type: "p", text: ["Register text once per key, channel and locale with ", c("act"), " ", c("notify.template"), " at ", c("POST /v1/platform/notification-templates"), "; sending the same key, channel and locale again replaces it. A send names the key in ", c("template"), " and fills its variables from ", c("vars"), " (up to 20, each up to 200 characters)."] },
                { type: "table", head: ["Field", "Rule"], rows: [
                  [[c("key"), ", ", c("channel")], ["A key like a category key; ", c("push"), ", ", c("inbox"), ", ", c("sms"), ", ", c("email"), " or ", c("whatsapp")]],
                  [[c("locale")], ["A BCP 47 tag, or ", c("*"), " (the default) for any language"]],
                  [[c("body"), ", ", c("subject"), ", ", c("html")], ["Text up to 10,000 characters with ", c("{{name}}"), " placeholders. ", c("subject"), " (up to 200) is the push or inbox title and is required for email; ", c("html"), " is email only. SMS and WhatsApp take ", c("body"), " alone"]],
                  [[c("variables")], ["Up to 20 names; every placeholder must be listed. Values are HTML-escaped in ", c("html")]],
                  [[c("provider_refs")], ["The provider's own approved template, by provider name: an Aliyun SMS provider of ", c("sms.providers"), " maps to its template code (", c("SMS_…"), "), ", c("whatsapp"), " to the approved WhatsApp template name. The variables are passed in the order of ", c("variables"), ". OneWaySMS needs none: it sends the rendered ", c("body"), "."]],
                  [[c("disabled"), ", ", c("shared")], [c("true"), " stops using the template; ", c("shared"), " makes it available to every organization and is accepted only from the ", a("operator organization", "#operator")]],
                ] },
                { type: "code", sample: s.notifyTemplates },
                { type: "p", text: ["A send uses the organization's own templates of the key if it has any, otherwise the shared ones; then the exact locale, the language, ", c("*"), ", en-US and finally any. An SMS or WhatsApp message whose template has no entry for the chosen provider is rejected with ", c("template_unmapped"), ", and one with no template at all with ", c("template_missing"), "; both start the next fallback step. Register WhatsApp templates per language, because Meta approves each language separately."] },
              ],
            },
            {
              id: "notify-contacts",
              title: "Contacts and direct addresses",
              blocks: [
                { type: "p", text: ["IM learns people's phone numbers and email addresses only from your backend. Set them with ", c("act"), " ", c("notify.contact"), " at ", c("POST /v1/platform/notification-contacts"), ": ", c("contacts"), " lists up to 100 ", c("{target, phone, email, locale}"), ", with ", c("target"), " written like a send target. A field left out stays as it is and an empty string removes it. Phones are E.164 (", c("+60123456789"), "; spaces, dashes, dots and brackets are removed). The response lists the ", c("unknown"), " targets IM has never seen; their contacts are not stored."] },
                { type: "code", sample: s.notifyContacts },
                { type: "list", items: [
                  ["A known person gets SMS and WhatsApp at the contact phone and email at the contact email, in the contact's ", c("locale"), ", else the send's ", c("locale"), "."],
                  ["A target may instead be a bare ", c("{phone}"), " or ", c("{email}"), ", for someone who has no account yet, such as a sign-up code. Only transactional categories accept them (otherwise 400), the send's ", c("locale"), " picks the language, and there are no preferences to check; suppressions and the address limit still apply."],
                  "Revoking a person removes their contacts and inbox along with their devices. Contact changes are audited with the address masked.",
                ] },
              ],
            },
            {
              id: "notify-inbox",
              title: "In-app inbox",
              blocks: [
                { type: "p", text: [c("inbox"), " in ", c("channels"), " keeps the notification in the inbox of each known person who has not switched the category off, so the app can show it after a push was missed. Apps read it with the person's session token; the text is rendered in the reader's ", c("locale"), " (default Accept-Language) when listed. Items are kept for ", c("notify.inbox_days"), " (90 days by default)."] },
                { type: "table", head: ["Endpoint", "Effect"], rows: [
                  [[c("GET /v1/notification-inbox")], ["Items of one ", c("app"), " (default ", c("default"), "), newest first, with ", c("unread"), " (the count) and a ", c("next"), " cursor; ", c("unread=true"), " lists unread items only; ", c("limit"), " up to 100"]],
                  [[c("POST /v1/notification-inbox/read")], [c("ids"), " (up to 100) or ", c("all"), " marks items read; the answer says how many changed"]],
                  [[c("DELETE /v1/notification-inbox/{id}")], "Removes one item"],
                ] },
                { type: "code", sample: s.notificationInbox },
              ],
            },
            {
              id: "notify-suppressions",
              title: "Suppressions and unsubscribe",
              blocks: [
                { type: "p", text: ["A suppressed address gets nothing on that channel from your organization; the delivery is skipped with ", c("suppressed"), ". Block or unblock an address with ", c("act"), " ", c("notify.suppression"), " at ", c("POST /v1/platform/notification-suppressions"), ": ", c("suppression"), " is ", c("{channel, address, reason, remove}"), ", with ", c("channel"), " ", c("sms"), ", ", c("email"), " or ", c("whatsapp"), "."] },
                { type: "table", head: ["Reason", "Set by", "Blocks"], rows: [
                  [[c("manual")], "Your backend (the default)", "Every category"],
                  [[c("bounced"), ", ", c("complained")], "Mail gateway reports, or your backend", "Every category"],
                  [[c("unsubscribed")], "Your backend", ["Marketing categories only; a later ", c("bounced"), ", ", c("complained"), " or ", c("manual"), " replaces it"]],
                ] },
                { type: "p", text: ["Marketing email to a known person carries a signed one-click unsubscribe link (", c("List-Unsubscribe"), ", RFC 8058) to ", c("/v1/notification-unsubscribe"), " on the ", c("public_url"), " of the email configuration. Opening it shows a confirmation page in the reader's language; confirming switches that category off for email only, as if the person had done it in the app. The link is signed with a key derived from the mail gateway token, so there is nothing more to configure."] },
              ],
            },
            {
              id: "notify-topics",
              title: "Topics",
              blocks: [
                { type: "p", text: ["A topic is a named group of people in one app, such as those who want price alerts. Topics need no registration; the key follows the rule for category keys. Add or remove people with ", c("act"), " ", c("notify.topic"), " at ", c("POST /v1/platform/notification-topics"), ": ", c("topic"), " is ", c("{app, topic, add, remove}"), ", with up to 100 people in each of ", c("add"), " and ", c("remove"), ", written ", c("{sub}"), ", ", c("{sub, org}"), " or ", c("{sub, staff: true}"), ". People already in or out are left alone. The response counts ", c("added"), " and ", c("removed"), " and lists the ", c("unknown"), " people IM has never seen; they are not added."] },
                { type: "code", sample: s.notifyTopics },
                { type: "p", text: ["Only your backend adds people. A person lists their own topics and may leave one with their session token: ", c("GET /v1/notification-topics"), " returns ", c("topics"), " ", c("[{topic, subscribed_at}]"), " of one ", c("app"), " (default ", c("default"), ") in key order, and ", c("DELETE /v1/notification-topics/{app}/{topic}"), " leaves one (404 when they are not in it). The Web, Android and iOS SDKs call these ", c("notificationTopics"), " and ", c("leaveNotificationTopic"), ". Every change is audited with the entity ", c("topic"), "."] },
                { type: "code", sample: s.notificationTopics },
              ],
            },
            {
              id: "notify-broadcast",
              title: "Topic and broadcast sends",
              blocks: [
                { type: "p", text: ["Instead of ", c("targets"), ", a send may name a ", c("topic"), ", for everyone in that topic of the notification's ", c("app"), ", or an ", c("audience"), ": ", c("customers"), " for everyone who signed in through your platform as a requester of the organization, or ", c("staff"), " for its staff. A send names exactly one of ", c("targets"), ", ", c("topic"), " and ", c("audience"), "; anything else answers 400. Disabled people are left out."] },
                { type: "code", sample: s.notifyBroadcast },
                { type: "p", text: ["Such a send answers at once with ", c("scheduled"), " true and ", c("queued"), " and ", c("skipped"), " 0. IM expands it in the background, 500 people per step, so a large audience never holds your request. Preferences, policies and fallback apply to each person as for a direct send."] },
              ],
            },
            {
              id: "notify-schedule",
              title: "Scheduled send and cancel",
              blocks: [
                { type: "p", text: [c("send_at"), " (RFC 3339 with an offset, such as ", c("2026-12-20T09:00:00+08:00"), ") holds the whole send until that time, at most 30 days ahead; later answers 400. An empty or past ", c("send_at"), " sends now. A scheduled send answers ", c("scheduled"), " true with zero counts, and ", c("ttl_seconds"), " counts from ", c("send_at"), "."] },
                { type: "p", text: ["Cancel a notification with ", c("act"), " ", c("notify.cancel"), " at ", c("POST /v1/platform/notification-cancellations"), ": ", c("query"), " is ", c("{id}"), " or ", c("{client_ref}"), ", not both. Deliveries still queued become ", c("canceled"), " and a pending schedule or background expansion stops; ", c("canceled"), " in the answer counts the deliveries stopped. A delivery a provider already accepted is not recalled, and one being sent at that moment may still arrive. Canceling again answers ", c("already"), " true; an unknown notification answers 404."] },
                { type: "code", sample: s.notifyCancel },
              ],
            },
            {
              id: "notify-policies",
              title: "Sending policies",
              blocks: [
                { type: "p", text: ["A policy limits what an organization sends. Set it with ", c("act"), " ", c("notify.policy"), " at ", c("POST /v1/platform/notification-policies"), ". The call replaces the organization's whole policy; a field left out inherits the platform default, and a field the default also leaves out has no limit. With ", c("shared"), " true the call sets the platform default instead, which only the ", a("operator organization", "#operator"), " may do (any other organization gets 403). Without any policy nothing is limited. Every change is audited with the entity ", c("policy"), "."] },
                { type: "table", head: ["Field", "Rule", "Effect"], rows: [
                  [[c("quiet_start"), ", ", c("quiet_end")], ["Minutes after local midnight, 0–1439, both or neither, not equal; an end before the start spans midnight (1320 and 480 mean 22:00 to 08:00)"], ["Marketing categories only. A delivery inside quiet hours waits until they end in the person's time zone (their device's, else ", c("time_zone"), ", else UTC) without using an attempt, and is skipped with ", c("quiet_hours"), " if they end after it expires"]],
                  [[c("time_zone")], "An IANA zone, such as Asia/Kuala_Lumpur", "Quiet hours of people whose device sent no time zone"],
                  [[c("marketing_daily")], [c("{push, sms, email, whatsapp}"), ", each 0–1000; an organization's channels replace the default's one by one"], ["Marketing notifications per person, channel and UTC day; a push to several devices counts once. Over it the delivery is skipped with ", c("capped"), " and falls back"]],
                  [[c("sms_daily")], "0–10,000,000", ["SMS per organization and UTC day, in every category. Over it the delivery is skipped with ", c("tenant_cap"), " and falls back"]],
                  [[c("sends_per_minute")], "0–10,000,000", ["Platform sends per organization in the last minute. Over it ", c("POST /v1/platform/notifications"), " answers 429 with ", c("Retry-After: 60"), " and stores nothing"]],
                ] },
                { type: "code", sample: s.notifyPolicy },
                { type: "p", text: ["Administrators see their organization's own policy and the one in effect at ", c("GET /v1/console/notification-policy"), " (", c("{own, effective}"), "); operators may pass ", c("tenant"), " for another organization."] },
                { type: "p", text: ["Operators can also edit the platform default in the console: Notifications → Policy on the platform's own organization, then Edit platform default. An empty field means no limit. Save asks for a reason of 1 to 200 characters and a confirmation, and the change is audited with the entity ", c("policy"), " and the source ", c("console"), ". Organizations' own policies stay theirs. The API is ", c("PUT /v1/console/notification-policy"), " with ", c("{policy, reason}"), ", and ", c("GET"), " also returns ", c("default"), ", the platform default itself."] },
                { type: "code", sample: s.notificationPolicy },
              ],
            },
            {
              id: "notify-status",
              title: "Delivery status",
              blocks: [
                { type: "p", text: [c("act"), " ", c("notify.read"), " at ", c("POST /v1/platform/notification-queries"), " with ", c("query"), " ", c("{client_ref}"), " or ", c("{id}"), " returns the notification, its content, counts per state and every delivery of each target."] },
                { type: "table", head: ["State", "Meaning"], rows: [
                  [[c("queued")], "Waiting to be sent or retried (after 3, 6, 12, 24 and 48 seconds; at most six attempts)"],
                  [[c("accepted")], "The provider accepted it. Push stops here; SMS, email and WhatsApp move on when the provider reports"],
                  [[c("delivered")], "The provider reported delivery (SMS, email, WhatsApp), or the item is in the inbox"],
                  [[c("rejected"), ", ", c("invalid_endpoint")], ["The provider refused it or reported a failure (", c("template_missing"), " and ", c("template_unmapped"), " when there is no usable template), or the device token, number or address is not valid (an invalid device is removed)"]],
                  [[c("expired")], ["Not sent within ", c("ttl_seconds")]],
                  [[c("skipped")], ["Reason ", c("no_endpoint"), " (no device or address), ", c("opted_out"), " (switched off), ", c("suppressed"), ", ", c("rate_limited"), " (over the address limit), ", c("no_route"), " (no SMS route for the number), or ", c("capped"), ", ", c("tenant_cap"), " and ", c("quiet_hours"), " (see ", a("Sending policies", "#notify-policies"), ")"]],
                  [[c("canceled")], ["Stopped by ", a("cancel", "#notify-schedule"), " while still queued"]],
                ] },
                { type: "p", text: ["One address gets at most ", c("notify.address_hourly"), " messages per hour on each of SMS, email and WhatsApp (10 by default, counted across all organizations); more are skipped as ", c("rate_limited"), " and fall back. Records are kept for ", c("notify.record_days"), " (30 days by default); a query after that answers 404."] },
              ],
            },
            {
              id: "notify-usage",
              title: "Daily usage",
              blocks: [
                { type: "p", text: ["Every final delivery state is counted per UTC day, organization, channel, provider and dialing region, so you can reconcile provider bills. SMS parts are counted from the text: 160 characters, or 153 per part when split, for plain GSM text, and 70 or 67 for other text. Administrators read their own organization at ", c("GET /v1/console/notification-usage"), " (", c("from"), " and ", c("to"), " as UTC dates, 30 days by default and at most 400; optional ", c("channel"), "); operators may pass ", c("tenant"), ", or ", c("*"), " for every organization. Counts are kept for ", c("notify.usage_days"), " (400 days by default)."] },
                { type: "code", sample: s.notificationUsage },
              ],
            },
            {
              id: "notify-preferences",
              title: "People's choices",
              blocks: [
                { type: "p", text: "A person gets a notification when its category is locked; otherwise when they switched it on; otherwise when the category is on by default. For a marketing category, turning off all marketing wins. Choices are checked when a notification is queued and again just before sending, so switching off also stops what is still waiting." },
                { type: "p", text: ["Apps show and change the choices of the signed-in person with their session token. ", c("app"), " defaults to ", c("default"), " and ", c("locale"), " to the Accept-Language header. ", c("*"), " in place of a category switches every marketing category; ", c("channel"), " is ", c("push"), ", ", c("sms"), ", ", c("email"), ", ", c("whatsapp"), " or ", c("*"), " (the default, every channel). The inbox follows the ", c("*"), " choice."] },
                { type: "code", sample: s.notificationPreferences },
                { type: "p", text: ["When the settings page is in your own app instead, change a choice on the person's behalf with ", c("act"), " ", c("notify.preference"), " at ", c("POST /v1/platform/notification-preferences"), ": ", c("preference"), " is ", c("{target, app, category, channel, enabled}"), ", with ", c("target"), " written like a send target."] },
              ],
            },
            {
              id: "notify-errors",
              title: "Limits and errors",
              blocks: [
                { type: "table", head: ["Status", "Meaning"], rows: [
                  ["400", ["Invalid claims: an unknown or disabled category, an app that is not configured, more than 100 targets, ", c("ttl_seconds"), " out of range, content over 8,000 bytes as JSON, a ", c("client_ref"), " that is not printable ASCII, SMS or WhatsApp without a template, a channel named twice, a bare phone or email for a marketing category, not exactly one of ", c("targets"), ", ", c("topic"), " and ", c("audience"), ", a ", c("send_at"), " more than 30 days ahead, or an invalid phone, email, template, suppression, topic or policy"]],
                  ["403", "A shared category, template or policy from an organization other than the operator, or a disabled organization"],
                  ["404", "Unknown organization, notification or person (status, cancel, preference and suppression calls), or an inbox item or topic that is not the caller's"],
                  ["409", "The category is locked and cannot be switched off"],
                  ["429", ["More sends this minute than the organization's ", c("sends_per_minute"), "; nothing was stored. Send again after ", c("Retry-After"), " (60 seconds) with the same ", c("client_ref")]],
                  ["503", "A requested channel has no provider configured; retry once it has"],
                ] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "clients",
      title: "Client SDKs and apps",
      articles: [
        {
          id: "web-sdk",
          title: "Web SDK",
          intro: [
            { type: "p", text: "Build your own chat interface in a web page or H5 app. The SDK is TypeScript with no dependencies besides the browser." },
          ],
          sections: [
            {
              id: "clients-web",
              title: "Install",
              blocks: [
                { type: "code", sample: s.webInstall },
                { type: "p", text: ["Serve ", c("/v1"), " and ", c("/connection"), " from the support origin; the SDK takes that origin as its base address."] },
              ],
            },
            {
              id: "web-init",
              title: "Initialize",
              blocks: [
                { type: "p", text: ["Ask your backend for a session (see ", a("Spring Boot example", "#spring-boot"), "), then create a client with the token. Anonymous visitors call ", c("openGuest(tenant)"), " with the organization ID instead, where the organization allows it."] },
                { type: "code", sample: s.sdkOpen },
              ],
            },
            {
              id: "clients-rules",
              title: "Use it correctly",
              blocks: [
                { type: "list", items: [
                  ["The realtime channel sends only sync signals, never content. On a signal, a connect or a reconnect, fetch ", c("history(id, after)"), " from the last sequence you showed and de-duplicate by sequence."],
                  "Creating a conversation, sending a message and uploading take a request key (a UUID). Retries must reuse the same key; the server writes once.",
                  "Requester sessions last 1 hour. Ask your backend for a new one before expiry; history stays.",
                  [c("markRead(id, sequence)"), " after showing new messages, so the agent sees Read."],
                  "Attachments up to 10 MiB; voice notes in WebM, Ogg, MP4, MP3, WAV or AAC.",
                  ["Stop the watch when the page is hidden; watch again and catch up when it returns. ", c("pageContext()"), " reports the page, language and time zone for the agent."],
                ] },
              ],
            },
          ],
        },
        {
          id: "android",
          title: "Android SDK",
          sections: [
            {
              id: "clients-android",
              title: "Integrate",
              blocks: [
                { type: "list", items: [
                  ["Needs JDK 17 and Android SDK 36. ", c(":sdk:assembleRelease"), " builds the AAR; also depend on ", c("centrifuge-java 0.8.1"), "."],
                  ["For calls and message alerts, add ", c("google-services.json"), " (FCM) to the app."],
                ] },
              ],
            },
            {
              id: "android-init",
              title: "Initialize and use",
              blocks: [
                { type: "list", items: [
                  "SDK calls are blocking: run them on a worker thread. Watch callbacks run on the realtime thread, so switch to the main thread for UI updates.",
                  [c("resumeRequester(token)"), " checks a session from your backend; ", c("authenticated(session)"), " gives the client. Call ", c("registerDevice"), " after sign-in for push."],
                  "Close the watch in onStop and catch up in onStart.",
                ] },
                { type: "code", sample: s.androidClient },
              ],
            },
          ],
        },
        {
          id: "ios",
          title: "iOS SDK",
          sections: [
            {
              id: "clients-ios",
              title: "Integrate",
              blocks: [
                { type: "list", items: [
                  "Needs Xcode 26.1 and Swift 6.2, iOS 16 or macOS 13 and later. Add the local Swift Package (the ios directory) and link SevenLinkSupport.",
                  "Message alerts use APNs, calls PushKit with CallKit; the server's APNs configuration must use the same bundle ID.",
                ] },
              ],
            },
            {
              id: "ios-init",
              title: "Initialize and use",
              blocks: [
                { type: "list", items: [
                  [c("resumeRequester(token:)"), " checks a session from your backend; ", c("authenticated(_:)"), " gives the client. Call ", c("registerDevice"), " after sign-in."],
                  [c("watch()"), " returns an object to hold in the foreground; call ", c("close()"), " in the background and catch up on return."],
                ] },
                { type: "code", sample: s.iosClient },
              ],
            },
          ],
        },
        {
          id: "desktop",
          title: "Desktop app",
          sections: [
            {
              id: "clients-desktop",
              title: "Build and configure",
              blocks: [
                { type: "p", text: ["The desktop app is an Electron shell that loads the web workbench, with the same features, sandboxing and context isolation. Point ", c("IM_DESKTOP_URL"), " at your deployment and run ", c("npm run package"), " on the target system to build the installer."] },
                { type: "code", sample: s.desktopClient },
                { type: "p", text: ["Agents use it exactly like the ", a("agent workbench", "#workbench"), "."] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "daily-use",
      title: "Everyday use",
      articles: [
        {
          id: "visitor",
          title: "Visitor support page",
          sections: [
            {
              id: "visitor-start",
              title: "Start a conversation",
              blocks: [
                { type: "steps", items: [
                  ["A signed-in customer arrives from your platform through a ", c("#handoff="), " link and is in their own conversations at once."],
                  ["An anonymous visitor opens ", c("/?tenant=<organization ID>"), " and selects Continue as guest, where the organization allows anonymous visitors."],
                  "Enter a subject and select New conversation. It waits in the queue until an agent picks it up.",
                ] },
              ],
            },
            {
              id: "visitor-waiting",
              title: "While waiting",
              blocks: [
                { type: "list", items: [
                  "A banner shows the position in the queue, the number of people waiting and the estimated wait.",
                  "\"No agent is available right now\" appears when nobody is accepting chats.",
                  ["The bot posts a welcome and may suggest up to 3 published knowledge-base articles. Bot messages carry a ", b("Bot"), " label."],
                ] },
              ],
            },
            {
              id: "visitor-leave-message",
              title: "Leave a message",
              blocks: [
                { type: "p", text: "Instead of waiting, the visitor can leave a message with an email or phone number. After a long wait (15 minutes by default) the bot offers it once. The conversation stays in its queue and is never closed as abandoned." },
              ],
            },
            {
              id: "visitor-end",
              title: "Agent joins and closing",
              blocks: [
                { type: "list", items: [
                  "When an agent picks up the conversation, the bot posts \"An agent has joined\".",
                  "Either side can close it. A visitor who goes offline while waiting is closed as abandoned after 10 minutes by default.",
                ] },
              ],
            },
            {
              id: "queue-calculations",
              title: "How the queue figures are calculated",
              blocks: [
                { type: "list", items: [
                  [b("Position"), ": 1 + the waiting conversations created earlier in the same organization and queue."],
                  [b("Handle time"), ": the average of closed minus first assigned over the last 24 hours; 300 seconds with fewer than 3."],
                  [b("Estimated wait"), ": ceil(position ÷ accepting agents) × handle time, in whole minutes."],
                ] },
                { type: "code", sample: s.queueStatus, caption: "GET /v1/conversations/{id}/queue" },
              ],
            },
          ],
        },
        {
          id: "workbench",
          title: "Agent workbench",
          sections: [
            {
              id: "workbench-start",
              title: "Sign in and accept chats",
              blocks: [
                { type: "steps", items: [
                  "Arrive from your platform through a #handoff= link, or sign in with Staff sign-in (organization, username and password).",
                  "Select Start accepting chats. Availability lapses 45 seconds after the tab closes.",
                  "Select Pause new chats to finish current conversations without new ones.",
                ] },
                { type: "p", text: "The oldest eligible conversation goes to an available agent with remaining capacity. You can also Claim a waiting conversation." },
              ],
            },
            {
              id: "workbench-conversation",
              title: "Working on a conversation",
              blocks: [
                { type: "list", items: [
                  "Transfer to another agent; in a named queue, only its members.",
                  "Visitor panel: location, device, language, page and item, sign-in state, verified attributes, online status and left-message contacts.",
                  "Attachments up to 10 MiB and voice notes up to 60 seconds, previewed in place.",
                  "Knowledge base: search published articles and insert one into your reply.",
                  "Tickets with assignment, priority, internal notes and SLA; a resolved ticket can be reopened.",
                ] },
              ],
            },
            {
              id: "admin-staff",
              title: "Staff, queues and shifts (admins)",
              blocks: [
                { type: "list", items: [
                  "Manage staff: invite by username (a single-use code valid for 24 hours) or disable access. With a platform, staff come from it.",
                  "Manage queues: create named queues and add or remove members; set SLA targets and automatic escalation.",
                  "Staff schedule: weekly shifts in UTC; Chat capacity: the maximum active conversations per agent.",
                  "Reports: the operations report per queue and date range.",
                ] },
              ],
            },
            {
              id: "workbench-more",
              title: "Contact platform support",
              blocks: [
                { type: "p", text: "Agents of a shop with a parent organization can contact it: Contact platform support opens a platform conversation in a new window as a merchant requester. Allow pop-ups for the support site." },
              ],
            },
          ],
        },
        {
          id: "console",
          title: "Operations console",
          intro: [
            { type: "p", text: ["The console at ", a("/console", "/console"), " shows live state and rolling 24-hour figures. Administrators open it from your platform with ", c("#handoff="), ", or sign in."] },
          ],
          sections: [
            {
              id: "console-access",
              title: "Who sees what",
              blocks: [
                { type: "table", head: ["Role", "Access"], rows: [
                  ["Organization admin", "The live dashboard and Queue settings of their organization, and its direct children's figures"],
                  ["Platform operator", "Every organization, the platform overview, runtime settings and change history, and Integrations"],
                  ["Other staff and requesters", "No access"],
                ] },
              ],
            },
            {
              id: "console-live",
              title: "Live dashboard",
              blocks: [
                { type: "list", items: [
                  "Waiting (with the oldest wait), active, agents accepting, users online and messages per second.",
                  "Conversations for the 50 busiest queues with open conversations, the last 24 hours, agents with their load, and online users by role. The page refreshes every 5 seconds.",
                  "Alarms: no agents accepting, long waits, first-response breaches, high load, abandonment and realtime problems.",
                  "Trends over 1, 6 or 24 hours; a gap means the minute was not sampled.",
                ] },
              ],
            },
            {
              id: "queue-settings",
              title: "Queue settings and anonymous visitors",
              blocks: [
                { type: "p", text: "Administrators set the organization default and override it per queue: leave-message offer, abandonment, bot on or off, and the automatic replies. 0 turns a timer off. With a platform, the Anonymous visitors switch decides whether people who are not signed in may chat." },
                { type: "p", text: "The organization default sits at the top. Below it, each queue is one row with its name and what it sets itself, or \"Uses the organization default\". An organization can have thousands of queues, so the list loads 50 at a time: search by any part of the name, choose Customized to see only queues with their own values, and use Load more for the next 50. Edit opens the queue in a side panel (full screen on a phone); a field left empty uses the organization default." },
                { type: "p", text: "The welcome and the no-agent text can be written in Chinese, English and Malay. A visitor gets the language their conversation started in; any other language gets English. A language left empty uses the organization default, then the system default from runtime settings, then the built-in text. Apps pass the language as context.locale when they start a conversation: the language the user chose, otherwise the device language." },
                { type: "table", head: ["Runtime setting", "Default", "Meaning"], rows: [
                  [[c("queue.abandon_minutes")], "10", "Close a waiting conversation after the requester has been offline this long (0–1440)"],
                  [[c("queue.message_minutes")], "15", "Offer to leave a message after this long waiting (0–1440)"],
                  [[c("queue.bot")], "true", "Bot on or off"],
                ] },
                { type: "code", sample: s.queuePolicy },
              ],
            },
            {
              id: "console-overview",
              title: "Platform overview",
              blocks: [
                { type: "p", text: "Operators see totals across organizations, replicas with their connections, dependency probes, the delivery outbox and GeoIP feeds, with alarms for each." },
              ],
            },
            {
              id: "console-settings",
              title: "Runtime settings and change history",
              blocks: [
                { type: "list", items: [
                  "Operators change limits, visitor IP capture, GeoIP, retention and queue defaults without a restart; every replica applies a change within 5 seconds.",
                  "Save and Reset need a reason of 1 to 200 characters; a save based on an old revision is refused, so two operators cannot overwrite each other.",
                  ["Secret settings are write-only and need ", c("IM_SETTINGS_KEY"), "."],
                  "Change history lists every change with old and new value (secrets masked), reason, operator and time.",
                ] },
              ],
            },
            {
              id: "console-integrations",
              title: "Integrations (notification providers)",
              blocks: [
                { type: "p", text: ["Operators configure the notification providers at ", a("/console/integrations", "/console/integrations"), " instead of editing ", c("IM_PUSH_CONFIG"), " and restarting. Tabs: Push apps, SMS, SMS routes, Email, WhatsApp and Changes. Organization administrators do not see the page."] },
                { type: "list", items: [
                  ["Push apps: APNs (key ID, team ID, topic, PushKit, sandbox) and FCM (project ID), each behind a switch. Upload the ", c(".p8"), " key and the service-account JSON (at most 64 KB) or paste their text; the console does not take file paths."],
                  ["SMS: one Aliyun or OneWaySMS account per provider name. SMS routes: a dialing prefix of 1–8 digits to an enabled provider, and ", c("*"), " for every other number. Providers saved before any routes exist do not send."],
                  "Email: the HTTP mail gateway (URL, token, from address, Message-ID domain, public URL). WhatsApp: phone number ID, access token, app secret and verify token.",
                  "Secrets are write-only: they show Set or Not set and are replaced by typing or uploading a new value. They are never returned.",
                  "Test sends one push, SMS, WhatsApp message or email with the values in the form, saved or not. Nothing is saved; the test is recorded.",
                  ["Save, the Enabled switch and Reset ask for a reason of 1 to 200 characters and a confirmation; a save based on an old revision is refused. Changes lists every save, disable, reset and test with the operator, the reason and the documents with secrets as ", c("***"), "."],
                  "Every replica applies a saved change within 5 seconds without a restart; a delivery already in progress finishes with the providers it started with.",
                ] },
                { type: "steps", items: [
                  "Save the SMS provider or the email gateway. Its delivery report key is generated on the first save.",
                  ["Copy the Delivery report URL from its editor: ", c("/v1/notification-callbacks/sms/{provider}/{key}"), " or ", c("/v1/notification-callbacks/email/{key}"), " after the console's address, which must be this server's public https origin."],
                  ["Paste it at the provider; where is listed under ", a("SMS, email and WhatsApp", "#channels-messaging"), ". The URL contains the key: share it only with that provider."],
                  "Rotate key (with a reason) replaces the key. The old URL stops working at once, so paste the new one at the provider right away.",
                ] },
                { type: "table", head: ["Variable", "Effect on the page"], rows: [
                  [[c("IM_SETTINGS_KEY")], "Required to save: it seals the secrets. Without it the page is read-only with a notice, and tests still work. Use the same key on every replica; if stored secrets no longer decrypt, the item is marked unreadable, the environment value stays in effect, and every secret has to be entered again."],
                  [[c("IM_PUSH_CONFIG")], ["The starting value of each item (source Environment). A console value overrides that item; Reset to environment value removes the console value. An item that exists only in the console is removed instead. See ", a("Email, push and calls", "#channels"), "."]],
                  [[c("IM_CONSOLE_LOCK")], ["Comma-separated kinds kept in the environment: ", c("push"), ", ", c("sms"), " (with its routes), ", c("sms_routes"), ", ", c("email"), ", ", c("whatsapp"), ". A locked kind is read-only (save and reset answer 409) and its stored console values are ignored; tests still work. An unknown kind stops the server at startup."]],
                ] },
                { type: "note", tone: "note", text: ["The v2.1.0 report URLs ", c("/v1/notification-callbacks/aliyun/{key}"), " and ", c("/onewaysms/{key}"), ", with the shared ", c("sms.callback_key"), " of ", c("IM_PUSH_CONFIG"), ", keep working but are deprecated. Save each provider in Integrations and move the provider to its own URL."] },
              ],
            },
            {
              id: "console-storage",
              title: "Message storage and retention",
              blocks: [
                { type: "p", text: "Older closed conversations move to compressed files in object storage, so the database stays the same size; history and search read the archive transparently." },
                { type: "table", head: ["Runtime setting", "Default", "Meaning"], rows: [
                  [[c("archive.hot_days")], "90", "Move a conversation to the archive this many days after it closed (7–3650)"],
                  [[c("archive.retention_months")], "24", "Delete a conversation, its messages, attachments and archive this many months after it closed; 0 keeps everything (0–600)"],
                  [[c("archive.client_ip_days")], "90", "Clear the visitor IP address this many days after a conversation started; the rest of the visitor details stay; 0 keeps it (0–3650)"],
                  [[c("notify.record_days")], "30", "Delete your backend's notifications, with their deliveries and provider attempts, this many days after they were sent; 0 keeps them (0–3650)"],
                  [[c("notify.im_record_days")], "7", "Delete the push records of support messages and calls this many days after they were queued; 0 keeps them (0–3650)"],
                  [[c("notify.audit_days")], "180", "Delete notification audit events this many days after the change; 0 keeps them (0–3650)"],
                  [[c("notify.inbox_days")], "90", "Delete in-app inbox items this many days after they arrived; 0 keeps them (0–3650)"],
                  [[c("notify.usage_days")], "400", "Delete daily notification usage counts this many days later; 0 keeps them (0–3650)"],
                  [[c("notify.address_hourly")], "10", "Most SMS, email or WhatsApp messages one address gets per hour on each channel, across organizations (1–1000); not a retention period"],
                ] },
                { type: "note", tone: "warning", text: "Deletion after the retention period cannot be undone." },
              ],
            },
            {
              id: "console-notifications",
              title: "Notification records and audit",
              blocks: [
                { type: "p", text: "Every notification, every delivery to a device, address or inbox and every provider attempt is recorded, and every change to devices, categories, preferences, notifications, contacts, templates, suppressions, topics and policies is audited with the values before and after, the source and who made it. Device tokens show only their last four characters, phone numbers their last four digits and email addresses their domain. The console shows them under Notifications (records, deliveries, audit, usage and policy); the same data is in the console API with an administrator session." },
                { type: "table", head: ["Endpoint", "Lists"], rows: [
                  [[c("GET /v1/console/notifications"), ", ", c("/{id}")], ["Your backend's notifications with counts per state; one notification shows its content and each person's deliveries. Filters: ", c("from"), ", ", c("to"), ", ", c("category")]],
                  [[c("GET /v1/console/notification-deliveries"), ", ", c("/{id}")], ["Deliveries from every source (", c("im_message"), ", ", c("im_call"), ", ", c("business"), "); one delivery shows every provider attempt. Filters: ", c("state"), ", ", c("channel"), ", ", c("source"), ", time"]],
                  [[c("GET /v1/console/notification-audit")], ["Changes, filtered by ", c("entity"), ", ", c("source"), " and time"]],
                  [[c("GET /v1/console/notification-usage")], ["Daily counts per channel, provider and region: see ", a("Daily usage", "#notify-usage")]],
                ] },
                { type: "code", sample: s.notificationRecords },
                { type: "p", text: ["Times are RFC 3339. Lists return up to ", c("limit"), " items (at most 100) and a ", c("next"), " cursor. Administrators see their own organization only, not its children, because records name people and carry content; operators may pass ", c("tenant"), ". How long records are kept is set under ", a("Message storage and retention", "#console-storage"), "."] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "maintenance",
      title: "Maintenance and security",
      articles: [
        {
          id: "monitoring",
          title: "Monitoring",
          sections: [
            {
              id: "monitoring-setup",
              title: "Metrics endpoint",
              blocks: [
                { type: "p", text: ["Set ", c("IM_METRICS_ADDR"), " to serve Prometheus metrics at ", c("/metrics"), " on a separate internal listener. The public gateway does not proxy it; scrape each replica directly."] },
                { type: "p", text: [c("deploy/monitoring"), " has ", c("prometheus.yml"), " (scrape configuration), ", c("alerts.yml"), " (alert rules with promtool tests) and ", c("dashboard.json"), " (a Grafana dashboard)."] },
                { type: "code", sample: s.prometheus },
              ],
            },
            {
              id: "monitoring-metrics",
              title: "Metrics",
              blocks: [
                { type: "table", head: ["Metric", "Type", "Labels", "Meaning"], rows: [
                  [[c("http_server_requests_total")], "counter", "method, route, status", "HTTP requests by router pattern"],
                  [[c("http_server_request_duration_seconds")], "histogram", "method, route, status", "HTTP request duration"],
                  [[c("im_http_request_duration_seconds")], "histogram", "operation, status", "API request duration by operation"],
                  [[c("im_dependency_up")], "gauge", "dependency", "Whether the latest dependency probe succeeded"],
                  [[c("im_realtime_outbox_pending")], "gauge", "—", "Shared outbox depth (use max across replicas)"],
                  [[c("im_realtime_outbox_oldest_seconds")], "gauge", "—", "Age of the oldest outbox entry"],
                  [[c("im_websocket_connections")], "gauge", "—", "Authenticated realtime connections on the replica"],
                  [[c("im_websocket_limited_total")], "counter", "—", "Handshakes, connections and commands refused by limits"],
                  [[c("im_websocket_tenant_connections")], "gauge", "tenant", ["Connections per organization, only with ", c("metrics.tenant_labels"), " on"]],
                ] },
                { type: "p", text: "The 5xx error ratio:" },
                { type: "code", sample: s.errorRatio },
              ],
            },
          ],
        },
        {
          id: "server-security",
          title: "Security and data retention",
          sections: [
            {
              id: "security-limits",
              title: "Rate limits and quotas",
              blocks: [
                { type: "table", head: ["What", "Limit per minute"], rows: [
                  ["Guest sessions per address", "30"],
                  ["Staff sign-in per address / per account from one address / per account in total", "12 / 10 / 100"],
                  ["Anonymous visitor: reads / writes per session", "240 / 120"],
                  ["Anonymous visitor: new conversations per session / per address", "10 / 30"],
                  ["Anonymous visitor: attachments per session", "10"],
                  ["WebSocket handshakes per address and replica", "60 (runtime)"],
                ] },
                { type: "p", text: "IPv6 addresses count by their /64 network. Any API request can be answered with HTTP 429 Too Many Requests when a limit is reached: wait the number of seconds in its Retry-After header, then try again." },
              ],
            },
            {
              id: "security-guests",
              title: "Anonymous visitors",
              blocks: [
                { type: "p", text: "With a platform, customers come signed in through it, so anonymous chat is closed for every organization until its administrator turns on Anonymous visitors in the console (Queue settings). A closed organization answers like an unknown one. Without a platform, anonymous chat is always open." },
              ],
            },
            {
              id: "security-retention",
              title: "Personal data retention",
              blocks: [
                { type: "table", head: ["Data", "Kept for", "Setting"], rows: [
                  ["Closed conversations with messages and attachments", "24 months", [c("archive.retention_months")]],
                  ["Visitor IP addresses", "90 days", [c("archive.client_ip_days")]],
                  ["Notifications from your backend, with their deliveries", "30 days", [c("notify.record_days")]],
                  ["Push records of support messages and calls", "7 days", [c("notify.im_record_days")]],
                  ["Notification audit trail", "180 days", [c("notify.audit_days")]],
                  ["In-app inbox items", "90 days", [c("notify.inbox_days")]],
                  ["Daily notification usage counts", "400 days", [c("notify.usage_days")]],
                  ["Phone numbers and email addresses your backend set for notifications", "Until your backend clears them or revokes the person", "—"],
                  ["Push devices", "90 days after the last registration, or until sign-out", "—"],
                  ["Rate-limit counters", "A few minutes", "—"],
                ] },
                { type: "p", text: "Retention runs every ten minutes on one replica, also without object storage. A conversation with an unresolved ticket is never deleted. Agree the periods with your data-protection obligations (PDPA) before changing them." },
              ],
            },
            {
              id: "security-tokens",
              title: "Sessions and links",
              blocks: [
                { type: "list", items: [
                  "Session tokens are random, stored only as hashes, and never put in links. Pages are opened with a one-time code that works once, within one minute.",
                  "Signing out or a revoke ends the sessions and the live connections of that person on every replica.",
                  "Disabling an organization ends everything beneath it.",
                ] },
              ],
            },
          ],
        },
        {
          id: "troubleshooting",
          title: "Troubleshooting",
          sections: [
            {
              id: "troubleshooting-common",
              title: "Common problems",
              blocks: [
                { type: "table", head: ["Symptom", "Cause and fix"], rows: [
                  ["The server stops with a certificate error at start", ["The database is on another host and its certificate cannot be verified. Set ", c("IM_MYSQL_TLS_CA_FILE"), " to the CA, or ", c("IM_MYSQL_TLS=off"), " inside a trusted private network."]],
                  ["\"migrate database\" fails at start-up", ["The account may not change tables. Set ", c("IM_MIGRATE_DSN"), " to an account that may."]],
                  [["401 from ", c("platform/sessions")], ["The signature, key ID, audience or expiry is wrong, or the jti was used before. Check the server clock and that ", c("IM_PLATFORM_JWKS_URL"), " serves the key your backend signs with."]],
                  ["\"This link has expired or was already used\"", "The one-time code is older than a minute or was opened before. Open support again from the platform."],
                  ["Guests get \"not found\" for an organization", "With a platform, anonymous chat is closed until the organization's administrator turns on Anonymous visitors."],
                  ["429 Too Many Requests", ["A rate limit; retry after the seconds in the Retry-After header. If every client is limited at once, the proxy address is not in ", c("IM_TRUSTED_PROXY_CIDRS"), "."]],
                  ["No live updates, \"Realtime unavailable\" in the console", ["Redis is not configured or unreachable (", c("IM_REDIS_URL"), ")."]],
                  [[c("/docs"), " returns 404"], ["API docs are off with ", c("IM_API_DOCS=off"), "."]],
                  ["Trends are empty right after start", "Samples are taken once a minute; the first points appear after a minute or two."],
                  ["Contact platform support does nothing", "The browser blocked the new window. Allow pop-ups for the support site."],
                ] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "reference",
      title: "Reference",
      articles: [
        {
          id: "server-config",
          title: "Configuration",
          intro: [
            { type: "p", text: ["Configuration is environment variables. Only the database is required; everything else has a default. Settings marked ", b("runtime"), " can also be changed in the console without a restart; a console value wins over the environment."] },
          ],
          sections: [
            {
              id: "config-required",
              title: "Database",
              blocks: [
                { type: "table", head: ["Variable", "Default", "Meaning"], rows: [
                  [[c("IM_MYSQL_DSN")], "required", ["MySQL 8.4 connection, for example ", c("im:password@tcp(db.example:3306)/im")]],
                  [[c("IM_MYSQL_TLS")], [c("verify")], ["A server on another host is reached over TLS with its certificate verified. ", c("off"), " allows clear text; use it only inside a trusted private network."]],
                  [[c("IM_MYSQL_TLS_CA_FILE")], "system roots", "PEM file of a private CA, such as the RDS certificate authority"],
                  [[c("IM_MIGRATE_DSN")], [c("IM_MYSQL_DSN")], "Account that changes tables. With it, the account in IM_MYSQL_DSN needs no schema rights"],
                  [[c("IM_AUTO_MIGRATE")], [c("on")], [c("off"), " migrates only with ", c("7link-im migrate")]],
                ] },
              ],
            },
            {
              id: "config-recommended",
              title: "Recommended",
              blocks: [
                { type: "table", head: ["Variable", "Default", "Meaning"], rows: [
                  [[c("IM_REDIS_URL"), ", ", c("IM_REDIS_PREFIX")], "none", ["Live updates, presence and queue abandonment across replicas (", c("redis://"), ", ", c("rediss://"), ", ", c("redis+cluster://"), ")"]],
                  [[c("IM_PLATFORM_JWKS_URL")], "none", "HTTPS address of your platform's public keys; turns on platform integration"],
                  [[c("IM_S3_ENDPOINT"), ", ", c("IM_S3_BUCKET"), ", ", c("IM_S3_ACCESS_KEY"), ", ", c("IM_S3_SECRET_KEY")], "none", ["Attachments and the message archive (", c("IM_S3_REGION"), ", ", c("IM_S3_SESSION_TOKEN"), " optional)"]],
                  [[c("IM_TRUSTED_PROXY_CIDRS")], "none", ["Proxies allowed to send ", c("X-Forwarded-For"), ". List every gateway and load balancer, or all clients share one rate limit"]],
                  [[c("IM_SETTINGS_KEY")], "none", ["32 bytes in base64; encrypts secret runtime settings and the provider secrets saved under ", a("Integrations", "#console-integrations"), ", which cannot be saved without it"]],
                ] },
              ],
            },
            {
              id: "config-optional",
              title: "Optional",
              blocks: [
                { type: "table", head: ["Variable", "Default", "Meaning"], rows: [
                  [[c("IM_HTTP_ADDR")], [c("127.0.0.1:8080")], "Listen address"],
                  [[c("IM_OPERATOR_TENANT")], "setup or platform organization", "Organization whose administrators are operators"],
                  [[c("IM_PLATFORM_CATALOG_URL")], "none", ["Base URL of your platform's product catalog API; lets agents search products and send catalog cards. Needs ", c("IM_SETTINGS_KEY"), "; see ", a("Product catalog", "#product-catalog")]],
                  [[c("IM_AGORA_APP_ID"), ", ", c("IM_AGORA_APP_CERTIFICATE")], "none", "Voice calls for every organization"],
                  [[c("IM_RTC_CONFIG"), ", ", c("IM_PUSH_CONFIG"), ", ", c("IM_MAIL_CONFIG")], "none", ["Files for several voice providers, notifications (push apps and the optional ", c("sms"), ", ", c("email"), " and ", c("whatsapp"), " sections, the starting value of each provider, which operators may replace in ", a("Integrations", "#console-integrations"), ") and email; see ", a("Email, push and calls", "#channels")]],
                  [[c("IM_CONSOLE_LOCK")], "none", ["Comma-separated provider kinds kept in the environment and read-only in the console: ", c("push"), ", ", c("sms"), " (with its routes), ", c("sms_routes"), ", ", c("email"), ", ", c("whatsapp")]],
                  [[c("IM_ARCHIVE_HOT_DAYS")], "90", "Days before a closed conversation moves to the archive, runtime"],
                  [[c("IM_ARCHIVE_RETENTION_MONTHS")], "24", "Months before a closed conversation is deleted; 0 keeps it, runtime"],
                  [[c("IM_ARCHIVE_CLIENT_IP_DAYS")], "90", "Days before a visitor's IP address is cleared; 0 keeps it, runtime"],
                  [[c("IM_NOTIFY_RECORD_DAYS")], "30", "Days before your backend's notification records are deleted; 0 keeps them, runtime"],
                  [[c("IM_NOTIFY_IM_RECORD_DAYS")], "7", "Days before push records of support messages and calls are deleted; 0 keeps them, runtime"],
                  [[c("IM_NOTIFY_AUDIT_DAYS")], "180", "Days before notification audit events are deleted; 0 keeps them, runtime"],
                  [[c("IM_NOTIFY_INBOX_DAYS")], "90", "Days before in-app inbox items are deleted; 0 keeps them, runtime"],
                  [[c("IM_NOTIFY_USAGE_DAYS")], "400", "Days before daily notification usage counts are deleted; 0 keeps them, runtime"],
                  [[c("IM_NOTIFY_ADDRESS_HOURLY")], "10", "SMS, email or WhatsApp messages one address may get per hour on each channel (1–1000), runtime"],
                  [[c("IM_VISITOR_IP")], [c("on")], [c("off"), " stops recording visitor IP addresses, runtime"]],
                  [[c("IM_GEOIP_DIR"), ", ", c("IM_GEOIP_SOURCES"), ", ", c("IM_GEOIP_DB")], "none", "Approximate visitor location, runtime"],
                  [[c("IM_QUEUE_ABANDON_MINUTES"), ", ", c("IM_QUEUE_MESSAGE_MINUTES"), ", ", c("IM_QUEUE_BOT")], "10, 15, on", "Queue defaults, runtime"],
                  [[c("IM_QUEUE_WELCOME_ZH_CN"), ", ", c("IM_QUEUE_WELCOME_EN_US"), ", ", c("IM_QUEUE_WELCOME_MS_MY"), ", ", c("IM_QUEUE_OFFLINE_*")], "empty", "System automatic replies per language; empty uses the built-in text, runtime"],
                  [[c("IM_REALTIME_*")], "see the console", "WebSocket limits per user and address, runtime"],
                  [[c("IM_METRICS_ADDR")], "off", "Prometheus listener on a private address"],
                  [[c("IM_API_DOCS")], [c("on")], [c("/docs"), " and ", c("/openapi.json")]],
                ] },
              ],
            },
          ],
        },
        {
          id: "assertion-reference",
          title: "Assertion reference",
          intro: [
            { type: "p", text: ["Every assertion is a JWT signed with RS256, ES256 or EdDSA, with a ", c("kid"), " header naming the key. Common claims: ", c("aud"), " ", c("7link-im"), ", ", c("iat"), ", ", c("exp"), " at most 5 minutes later, a unique ", c("jti"), " of 8 to 128 characters (accepted once), and ", c("act"), "."] },
          ],
          sections: [
            {
              id: "assertion-tenant",
              title: "The organization",
              blocks: [
                { type: "p", text: [c("tenant"), " names the organization and its parents up to the root: ", c("{id, name, type, parent}"), ". The ID is up to 63 lowercase letters, digits and hyphens; ", c("type"), " is your own label such as merchant, agency or platform."] },
              ],
            },
            {
              id: "assertion-acts",
              title: "Claims by act",
              blocks: [
                { type: "table", head: ["act", "Claims", "Effect"], rows: [
                  [[c("requester")], [c("sub"), " (your user ID), ", c("kind"), " (customer, resident...), ", c("name"), ", ", c("org"), " (shop a merchant member speaks for), ", c("queue"), " (name), ", c("attributes"), " (up to 12 verified facts)"], "Requester session, 1 hour"],
                  [[c("staff")], [c("sub"), ", ", c("name"), ", ", c("role"), " (agent or admin), ", c("position"), " (label), ", c("queues"), " (names)"], "Staff session, 8 hours; account, queues and memberships follow"],
                  [[c("revoke")], [c("target"), " (requester or staff), ", c("sub"), ", ", c("org")], "Ends sessions and connections"],
                  [[c("tenant")], [c("disabled"), " (true or false)"], "Closes or reopens the organization and everything beneath it"],
                  [[c("notify")], [c("notification"), " ", c("{client_ref, app, category, priority, collapse_key, ttl_seconds, channels, fallback, targets | topic | audience, content, template, locale, send_at}")], ["Sends to up to 100 people, a topic or everyone; see ", a("Notifications from your backend", "#notifications")]],
                  [[c("notify.read")], [c("query"), " ", c("{id}"), " or ", c("{client_ref}")], "Delivery status"],
                  [[c("notify.category")], [c("category"), " ", c("{key, kind, names, descriptions, default_enabled, locked, position, app, disabled, shared}")], "Creates, changes or disables a category"],
                  [[c("notify.preference")], [c("preference"), " ", c("{target, app, category, channel, enabled}")], "Changes a person's choice"],
                  [[c("notify.contact")], [c("contacts"), " ", c("[{target, phone, email, locale}]"), " (up to 100)"], ["Sets or clears people's phone, email and locale; see ", a("Contacts and direct addresses", "#notify-contacts")]],
                  [[c("notify.template")], [c("template"), " ", c("{key, channel, locale, subject, body, html, variables, provider_refs, disabled, shared}")], ["Creates, replaces or disables a template; see ", a("Templates", "#notify-templates")]],
                  [[c("notify.suppression")], [c("suppression"), " ", c("{channel, address, reason, remove}")], ["Blocks or unblocks an address; see ", a("Suppressions and unsubscribe", "#notify-suppressions")]],
                  [[c("notify.topic")], [c("topic"), " ", c("{app, topic, add, remove}"), " (up to 100 each)"], ["Adds or removes people in a topic; see ", a("Topics", "#notify-topics")]],
                  [[c("notify.cancel")], [c("query"), " ", c("{id}"), " or ", c("{client_ref}")], ["Cancels a notification; see ", a("Scheduled send and cancel", "#notify-schedule")]],
                  [[c("notify.policy")], [c("policy"), " ", c("{quiet_start, quiet_end, time_zone, marketing_daily, sms_daily, sends_per_minute, shared}")], ["Sets the sending policy; see ", a("Sending policies", "#notify-policies")]],
                ] },
                { type: "p", text: "A staff member an IM administrator disabled stays disabled when your platform signs them in again; one your platform revoked is enabled again by the next staff assertion." },
              ],
            },
            {
              id: "spring-errors",
              title: "Errors and retries",
              blocks: [
                { type: "table", head: ["Status", "Meaning", "What to do"], rows: [
                  ["400", "Invalid claims: an ID, label or name out of range, too many queues, or a parent chain that loops", "Fix the claims; do not retry"],
                  ["401", "Bad signature, unknown key, wrong audience, expired, or a jti used before", "Check the clock and the key ID; sign a new assertion"],
                  ["403", "The organization or a parent is disabled, or an IM administrator disabled this staff member", "Do not retry until it is restored"],
                  ["503", "IM could not load your JWKS and has no cached key", "Retry with backoff; check that the JWKS address is reachable"],
                ] },
                { type: "p", text: "Opening a session again for the same person is safe: the identity and its history stay the same." },
              ],
            },
            {
              id: "spring-rotation",
              title: "Key rotation",
              blocks: [
                { type: "steps", items: [
                  ["Generate a new key with a new ", c("kid"), " and publish both keys in the JWKS document."],
                  ["Switch signing to the new key. IM fetches the JWKS again when it sees an unknown ", c("kid"), "."],
                  "After 5 minutes no assertion signed with the old key is valid; remove it from the JWKS document.",
                ] },
                { type: "p", text: "IM keeps using cached keys for at most an hour while your JWKS address is unreachable." },
              ],
            },
          ],
        },
      ],
    },
  ],
};

export default content;
