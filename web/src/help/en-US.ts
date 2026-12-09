import * as s from "./samples";
import { a, b, c, type HelpContent } from "./types";

const content: HelpContent = {
  locale: "en-US",
  ui: {
    title: "Help center",
    tagline: "How visitors, customers, merchants, agents, administrators and operators use 7link Support, and how to integrate it from a Spring Boot backend.",
    brand: "7link Support",
    language: "Language",
    contents: "Contents",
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
  },
  chapters: [
    {
      id: "overview",
      title: "Overview and roles",
      intro: [
        { type: "p", text: "7link Support (Mercury) is a multi-tenant customer support service for marketplaces and SaaS applications. It provides live chat with agent queues, tickets with SLA tracking, a knowledge base, email conversations, mobile notifications and optional voice calls. The Go service runs as several replicas backed by MySQL and Redis." },
      ],
      sections: [
        {
          id: "roles",
          title: "Roles",
          blocks: [
            { type: "table", head: ["Role", "Who", "Where they work"], rows: [
              ["Visitor (guest)", "Someone who is not signed in and enters a tenant as a guest", ["The support app (", c("/"), ")"]],
              ["Signed-in customer", "A user of your platform, signed in to your platform, sent to support with a requester session", "The support app, an embedded Web SDK, or the Android and iOS SDKs"],
              ["Merchant member", "A member of a shop who contacts the platform on behalf of the shop", "The support app with a merchant requester session, or Contact platform support in the merchant workbench"],
              ["Agent", "A staff member of a tenant who answers conversations", "The agent workbench in the support app"],
              ["Tenant admin", "An administrator of a tenant", "The workbench (staff, queues, shifts, capacity) and the operations console for their own tenant"],
              ["Platform operator", ["An administrator of the top organization your platform created (or of the tenant named by ", c("IM_OPERATOR_TENANT"), ")"], "The operations console for every tenant, the platform overview and runtime settings"],
            ] },
          ],
        },
        {
          id: "tenants",
          title: "Tenants",
          blocks: [
            { type: "p", text: "Every conversation, agent, queue and setting belongs to a tenant, identified by a short slug such as demo or shop-7. A B2B2C platform usually runs two kinds of tenant:" },
            { type: "list", items: [
              [b("Platform tenant"), " — staffed by the platform's own team. Customers and merchants ask the platform here."],
              [b("Shop (merchant) support tenants"), " — one per merchant. Customers asking a shop talk to the shop's own agents here."],
            ] },
            { type: "note", tone: "note", text: ["Organizations form a tree of any depth: platform, merchants, agencies, property offices or any type you name. They are created the first time your platform's signed assertion names them, and agents of any organization with a parent can contact it from their workbench."] },
          ],
        },
      ],
    },
    {
      id: "visitor",
      title: "Visitor (guest) workflow",
      sections: [
        {
          id: "visitor-start",
          title: "Start a conversation",
          blocks: [
            { type: "steps", items: [
              ["Open the support app. A link with ", c("?tenant=<slug>"), " pre-fills the tenant; otherwise enter the tenant ID."],
              "Select Continue as guest.",
              "Enter a subject and select New conversation. The conversation waits in the queue until an agent picks it up.",
            ] },
            { type: "p", text: ["A link can also describe the item being discussed with ", c("item_type"), ", ", c("item_id"), ", ", c("item_title"), ", ", c("item_url"), " and ", c("item_price"), ". Agents see it in the visitor panel."] },
            { type: "code", sample: s.itemLink },
            { type: "note", tone: "note", text: ["Guest entry is available only for tenants that accept anonymous requests. A tenant configured with ", c("require_routed_requesters"), " does not issue guest sessions."] },
          ],
        },
        {
          id: "visitor-waiting",
          title: "While waiting",
          blocks: [
            { type: "p", text: "A banner above the messages shows where the visitor stands:" },
            { type: "list", items: [
              "the position in the queue and the number of people waiting;",
              "the estimated wait, labelled \"about\", or \"more than 2 hours\" for long waits;",
              "\"No agent is available right now\" when nobody is accepting chats; the position and the count still show.",
            ] },
            { type: "p", text: ["A bot posts a welcome with the position and the estimated wait. Bot messages carry a ", b("Bot"), " label and start with ", c("[Auto-reply]"), " (", c("【自动回复】"), " in Chinese, ", c("[Balasan automatik]"), " in Malay)."] },
            { type: "p", text: "When the visitor writes while waiting, the bot may suggest up to 3 published knowledge-base articles that match the message. The visitor can open a suggested article from the conversation. When nothing matches, the bot stays silent." },
          ],
        },
        {
          id: "visitor-leave-message",
          title: "Leave a message",
          blocks: [
            { type: "p", text: "Instead of waiting, the visitor can leave a message at any time with the Leave a message instead link. After a long wait (15 minutes by default) the bot also offers it once." },
            { type: "list", items: [
              "Email or phone is required (at least one). Name and note are optional.",
              "The conversation stays in its queue and an agent picks it up as usual; it is never closed as abandoned.",
              "Agents see a Message badge and the contact details in the visitor panel.",
            ] },
          ],
        },
        {
          id: "visitor-end",
          title: "Agent joins and closing",
          blocks: [
            { type: "list", items: [
              "When an agent picks up the conversation, the bot posts \"An agent has joined\" and the banner disappears.",
              "The visitor or the agent can close the conversation.",
              "If the visitor goes offline while still waiting, the conversation is closed as abandoned after 10 minutes by default, and the bot posts a closing note. Requesters with a registered mobile push device are exempt.",
            ] },
          ],
        },
      ],
    },
    {
      id: "b2b2c",
      title: "Signed-in customer and merchant workflow (B2B2C)",
      intro: [
        { type: "p", text: "Signed-in users never see a support password. Your platform backend vouches for them with a requester session." },
        { type: "flow", label: "Requester session flow", steps: [
          { title: "Platform user", detail: "Signs in to your platform" },
          { title: "Spring Boot backend", detail: "Authenticates and authorizes the destination" },
          { title: "POST platform/sessions", detail: "With a signed assertion" },
          { title: "Token", detail: "Valid for one hour" },
          { title: "Client", detail: "#requester=<token> or an SDK" },
          { title: "Conversation", detail: "In the shop tenant or the platform tenant" },
        ] },
      ],
      sections: [
        {
          id: "b2b2c-destinations",
          title: "Who talks to whom",
          blocks: [
            { type: "table", head: ["Requester", "Destination", "Session body"], rows: [
              ["Customer asking a shop", "The shop's support tenant", ["kind ", c("customer"), ", subject = the customer's account ID"]],
              ["Customer asking the platform", "The platform tenant", ["kind ", c("customer"), ", optionally a customer ", c("queue_id")]],
              ["Merchant member asking the platform", "The platform tenant", ["kind ", c("merchant"), ", subject = member ID, ", c("shop"), " = the shop, after checking the member may represent the shop"]],
              ["Merchant agent asking the platform", "The linked platform tenant", "Contact platform support in the workbench (no backend call)"],
            ] },
            { type: "p", text: "The identity — and therefore the conversation history — stays the same for the same tenant, kind, subject and shop." },
          ],
        },
        {
          id: "b2b2c-queues",
          title: "Queue binding",
          blocks: [
            { type: "list", items: [
              ["Pass ", c("queue_id"), " when your backend chooses a named queue. Mercury checks that the queue belongs to the tenant, and the session then uses it for new conversations even when the client omits it."],
              "Creating a conversation in a different queue with that session returns HTTP 403.",
              ["With ", c("\"require_routed_requesters\": true"), " in the tenant's entry, ", c("queue_id"), " is required, and guest sessions are disabled for that tenant."],
              "Give platform customer and merchant inquiries separate named queues when different staff handle them.",
            ] },
          ],
        },
        {
          id: "b2b2c-context",
          title: "Verified attributes and item context",
          blocks: [
            { type: "list", items: [
              [c("display_name"), " (up to 160 characters) tells agents who the requester is. A later session without it keeps the stored name."],
              [c("attributes"), ": up to 12 verified facts such as membership level; each label up to 32 and each value up to 200 characters. Agents see them as verified details. Sending attributes replaces the stored set; omitting them keeps it."],
              ["The item being discussed comes from the support link: ", c("?item_type=&item_id=&item_title=&item_url=&item_price="), ". It is reported by the client, so agents see it as unverified."],
            ] },
          ],
        },
        {
          id: "b2b2c-revoke",
          title: "Sign-out and revocation",
          blocks: [
            { type: "p", text: ["When the user signs out, is suspended, or a member loses access to a shop, call ", c("POST /v1/tenants/{slug}/requester-sessions/revoke"), " with the same kind, subject and shop. It invalidates every outstanding token for that identity and disconnects its realtime connections on all replicas. The call is idempotent."] },
            { type: "p", text: "Before the hour ends, the client asks your backend for a new session." },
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
              "Open the support app and sign in with Staff sign-in (tenant, username and password).",
              "Select Start accepting chats. The workbench refreshes your availability every 15 seconds; if it stops (for example the tab closes), your availability lapses after 45 seconds.",
              "Select Pause new chats to stop receiving new conversations while you finish current ones.",
            ] },
            { type: "p", text: "Automatic assignment gives an available agent with remaining capacity the oldest eligible conversation in the queues they belong to. You can also select a waiting conversation and Claim it. Manual claims and handoffs also respect capacity." },
          ],
        },
        {
          id: "workbench-conversation",
          title: "Working on a conversation",
          blocks: [
            { type: "list", items: [
              "Transfer: hand the conversation to another agent. In a named queue, only members of that queue can receive it.",
              "Visitor panel: IP address and approximate location, device and channel, language and time zone, the page and the item being discussed, sign-in state, verified attributes, online status and last seen, and the contact details of a left message.",
              "Attachments up to 10 MiB and voice notes up to 60 seconds. Images and PDF files are previewed; audio and video play in place.",
              "Knowledge base: search published articles and insert one into your reply.",
              "Tickets: turn a conversation into a ticket with assignment, priority, internal notes and resolution history; a resolved ticket can be reopened.",
              "Close the conversation when it is done.",
            ] },
          ],
        },
        {
          id: "workbench-more",
          title: "Reports and platform support",
          blocks: [
            { type: "list", items: [
              "Reports: the operations report covers a date range per queue, with staffing and support figures.",
              "SLA: queue policies set first-response and resolution targets, business hours and automatic escalation.",
              "Merchant agents: when the merchant tenant is linked to a platform tenant, Contact platform support opens a one-hour platform session in a new window as a merchant requester for the linked shop. Allow pop-ups for the support site.",
            ] },
          ],
        },
      ],
    },
    {
      id: "queue-experience",
      title: "Queue experience",
      sections: [
        {
          id: "queue-states",
          title: "Conversation states",
          blocks: [
            { type: "table", head: ["State", "Meaning"], rows: [
              ["waiting", "Not assigned, not closed, no message left"],
              ["message", "Not assigned, not closed, the requester left a message"],
              ["assigned", "An agent has it"],
              ["closed", ["Closed, with the reason ", c("closed"), " or ", c("abandoned")]],
            ] },
            { type: "p", text: "Leaving a message is allowed only while waiting; on an assigned or closed conversation, or a second time, it returns 409 \"The conversation is not waiting\"." },
          ],
        },
        {
          id: "queue-calculations",
          title: "How the figures are calculated",
          blocks: [
            { type: "list", items: [
              [b("Position"), ": 1 + the waiting and message conversations created earlier in the same tenant and queue, in routing order."],
              [b("Waiting"), ": the waiting and message conversations in that queue."],
              [b("Handle time"), ": the average of closed − first assigned over conversations of the queue closed in the last 24 hours; with fewer than 3, it is 300 seconds."],
              [b("Estimated wait"), ": ceil(position ÷ max(1, accepting agents)) × handle time, rounded up to whole minutes. Accepting agents are enabled, on shift, present and members of the queue (any agent for the default queue)."],
              "With no accepting agents there is no estimate, and the requester sees \"No agent is available right now\".",
            ] },
            { type: "code", sample: s.queueStatus, caption: "GET /v1/conversations/{id}/queue" },
          ],
        },
        {
          id: "queue-bot",
          title: "Bot rules",
          blocks: [
            { type: "list", items: [
              "The bot uses no external language model. It posts a welcome, article suggestions, the agent-joined note, the leave-message offer and the abandoned note.",
              "At most 10 bot messages per conversation, and at most 1 suggestion reply per 30 seconds.",
              "Suggestions list up to 3 published article titles. Messages shorter than 2 characters are not searched.",
            ] },
          ],
        },
        {
          id: "queue-settings",
          title: "Settings",
          blocks: [
            { type: "table", head: ["Runtime setting", "Default", "Meaning"], rows: [
              [[c("queue.abandon_minutes")], "10", "Close a waiting conversation after the requester has been offline this long (0–1440)"],
              [[c("queue.message_minutes")], "15", "Offer to leave a message after this long waiting (0–1440)"],
              [[c("queue.bot")], "true", "Bot on or off"],
            ] },
            { type: "p", text: ["Platform operators change the defaults in the console's runtime settings. Tenant admins override them per queue, including the default queue, on the console page Queue settings, and can set a welcome text of up to 500 characters. Setting a time to ", b("0"), " turns that feature off. Changes take effect within 30 seconds."] },
            { type: "code", sample: s.queuePolicy },
            { type: "note", tone: "warning", text: "Abandonment needs realtime presence (Redis). Without it, the job does not run and the console shows no abandon figures." },
          ],
        },
      ],
    },
    {
      id: "administration",
      title: "Administration",
      sections: [
        {
          id: "admin-bootstrap",
          title: "First administrator",
          blocks: [
            { type: "p", text: ["With a platform, administrators come from it: a staff assertion with role admin. Without one, open the console after the first start: it offers a one-time form for the organization and its first administrator, asking for the setup code printed in the server log. For scripted installs, set ", c("IM_BOOTSTRAP_PASSWORD"), " to an initial password of at least 12 bytes and run the command below."] },
            { type: "code", sample: s.bootstrapAdmin },
          ],
        },
        {
          id: "admin-staff",
          title: "Staff accounts",
          blocks: [
            { type: "steps", items: [
              "In Manage staff, enter the username to invite and select Generate invitation.",
              "Give the single-use invitation code to the new agent. It is valid for 24 hours.",
              "The agent selects Accept invitation, enters the code and sets a password, then signs in.",
            ] },
            { type: "p", text: "Disable removes a staff member's access and revokes their sessions; their open realtime connections close on every replica." },
          ],
        },
        {
          id: "admin-queues",
          title: "Queues, shifts and capacity",
          blocks: [
            { type: "list", items: [
              "Manage queues: create named queues and add or remove agents. Named queues restrict claiming and handoffs to members; the default queue is open to every enabled agent. Resolve or transfer an agent's active conversations in a queue before removing them.",
              "Each queue can have SLA targets (first response and resolution in minutes; 0 disables) and automatic escalation of overdue conversations and tickets.",
              "Staff schedule: weekly shifts in UTC. Turn on \"Use shifts for automatic assignment\" to route only to agents on shift.",
              "Chat capacity: the maximum number of active conversations per agent. Automatic assignment, claims and handoffs respect it.",
            ] },
          ],
        },
      ],
    },
    {
      id: "console",
      title: "Operations console",
      intro: [
        { type: "p", text: ["The console at ", a("console.html", "./console.html"), " shows live state and rolling 24-hour figures. Date-range reports stay in the workbench."] },
      ],
      sections: [
        {
          id: "console-access",
          title: "Who sees what",
          blocks: [
            { type: "table", head: ["Role", "Access"], rows: [
              ["Tenant admin", "The live dashboard and Queue settings of their own tenant"],
              [["Platform operator (admin of the top organization, or of ", c("IM_OPERATOR_TENANT"), ")"], "Any tenant or All tenants, the platform overview, runtime settings and change history"],
              ["Other staff and requesters", "No access"],
            ] },
          ],
        },
        {
          id: "console-live",
          title: "Live dashboard",
          blocks: [
            { type: "list", items: [
              "The live band: waiting (with the oldest wait), active, agents accepting, users online, and messages per second with a 60-minute sparkline.",
              "Conversations per queue, wait and handling times, the last 24 hours (opened, closed, average duration, first response, breaches, abandoned and messages left), agents with their load, and online users by role.",
              "The page polls every 5 seconds while visible.",
            ] },
            { type: "p", text: "Alarms are derived from the live figures:" },
            { type: "table", head: ["Alarm", "Level", "Rule"], rows: [
              ["No agents accepting", "Critical", "Waiting conversations and no agent accepting"],
              ["Long wait", "Warning", "Oldest wait over 5 minutes"],
              ["First-response breaches", "Warning", "Any breach in the last 24 hours"],
              ["High load", "Warning", "Active conversations at 90% or more of capacity"],
              ["Abandonment", "Warning", "Abandoned at 20% or more of conversations closed in 24 hours"],
              ["Realtime", "Warning", "Realtime unavailable or a partial survey"],
            ] },
            { type: "p", text: "Trends chart waiting, active, online users, agents and messages over 1 hour, 6 hours or 24 hours. A gap means the minute was not sampled (for example while no replica was running), not zero." },
          ],
        },
        {
          id: "console-overview",
          title: "Platform overview",
          blocks: [
            { type: "p", text: "Operators see totals across tenants, up to 100 tenants filterable by slug, replicas with their connections, dependency probes, the outbox and GeoIP feeds. Its alarms:" },
            { type: "table", head: ["Alarm", "Level", "Rule"], rows: [
              ["Dependency down", "Critical", "A dependency probe failed"],
              ["Unattended tenants", "Warning", "Tenants with visitors waiting and no agent connected"],
              ["Realtime", "Warning", "The cross-replica survey failed"],
              ["Outbox", "Warning", "Oldest realtime delivery older than 60 seconds"],
              ["GeoIP", "Info", "A GeoIP feed is not loaded"],
            ] },
          ],
        },
        {
          id: "console-settings",
          title: "Runtime settings and change history",
          blocks: [
            { type: "list", items: [
              "Operators change realtime limits, visitor IP capture, GeoIP downloads, per-tenant metric labels and the queue defaults without a restart. Every replica applies a change within 5 seconds.",
              "Save and Reset need a reason (1–200 characters). Each row shows its source: console, environment or default.",
              "A save based on an old revision is refused with 409 and the row reloads, so two operators cannot overwrite each other.",
              ["Secret settings are write-only and need ", c("IM_SETTINGS_KEY"), " (32 bytes, base64)."],
              "Change history lists every change with old and new value (secrets masked), reason, operator and time.",
            ] },
          ],
        },
        {
          id: "console-storage",
          title: "Message storage and retention",
          blocks: [
            { type: "p", text: "Messages of recent conversations live in the database. Older closed conversations move automatically to one compressed file each in object storage (the attachment bucket), so the database stays the same size however long the platform runs. Nothing changes for agents or requesters: history, search results and attachment downloads read the archive transparently." },
            { type: "table", head: ["Runtime setting", "Default", "Meaning"], rows: [
              [[c("archive.hot_days")], "90", "Move a conversation to the archive this many days after it closed (7–3650)"],
              [[c("archive.retention_months")], "0", "Delete a conversation, its messages, attachments and archive this many months after it closed; 0 keeps everything (0–600)"],
            ] },
            { type: "list", items: [
              "Archiving runs every minute on one replica, oldest first. A copy is written, read back and checked before any row is deleted.",
              "A conversation is archived only after its pushes have expired and its calls have ended. A conversation with a ticket that is not resolved is never deleted.",
              "Search covers conversation subjects everywhere and message text for the hot window. A search that takes more than 3 seconds returns subject matches and says so.",
              ["Archiving needs object storage (", c("IM_S3_ENDPOINT"), "). Without it, all messages stay in the database."],
            ] },
            { type: "note", tone: "warning", text: "Deletion after the retention period cannot be undone. Agree the period with each tenant's data-protection requirements before setting it." },
          ],
        },
      ],
    },
    {
      id: "spring-boot",
      title: "Spring Boot integration guide",
      intro: [
        { type: "p", text: ["This guide connects a Spring Boot 3 backend (Java 17+) to Mercury. Your backend signs a short assertion for each call with its own private key; Mercury checks it with your public keys. Nothing is registered per shop, per queue or per staff member: they are created the first time an assertion names them. The full contract is in the ", a("API reference", "/docs"), "."] },
      ],
      sections: [
        {
          id: "spring-prerequisites",
          title: "What you need",
          blocks: [
            { type: "list", items: [
              "An RSA key pair (2048 bits or more) kept in your secret manager. Only your backend holds the private key.",
              ["A public URL on your backend that serves the public key as a JWKS document, and ", c("IM_PLATFORM_JWKS_URL"), " set to it on every Mercury replica. That is the whole server-side setup."],
              "Your organization IDs: snowflake IDs as text work as they are. Shops, agencies, property offices and queues need no registration.",
            ] },
            { type: "code", sample: s.platformEnv, caption: "Mercury" },
          ],
        },
        {
          id: "spring-config",
          title: "Configuration and keys",
          blocks: [
            { type: "p", text: ["The dependency below brings Nimbus JOSE + JWT, the library Spring Security already uses for OAuth2. ", c("SupportKeys"), " loads the private key and publishes the public half."] },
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
            { type: "p", text: ["Every call signs a fresh assertion: ", c("aud"), " ", c("7link-im"), ", a lifetime of at most 5 minutes and a unique ", c("jti"), ", which Mercury accepts once. ", c("tenant"), " names the organization with its parents to any depth; ", c("type"), " is your own label."] },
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
              ["For shop staff, send a staff assertion with the name, ", c("role"), " (", c("agent"), " or ", c("admin"), "), ", c("position"), " and ", c("queues"), ". The account, the queues and the memberships follow."],
              "Return only the token, the expiry and the support URL.",
            ] },
            { type: "code", sample: s.supportController },
          ],
        },
        {
          id: "spring-logout",
          title: "Revoke on sign-out",
          blocks: [
            { type: "code", sample: s.logoutHandler },
            { type: "note", tone: "note", text: ["A ", c("revoke"), " assertion takes ", c("target"), " (", c("requester"), " or ", c("staff"), "), ", c("sub"), " and, for a member speaking for a shop, ", c("org"), ". It ends sessions and connections on every replica. A revoked staff member stays disabled until the next ", c("staff"), " assertion. To close a shop, send ", c("tenant"), " with ", c("disabled"), " true; everything under it stops too, and the data is kept."] },
          ],
        },
        {
          id: "spring-errors",
          title: "Errors and retries",
          blocks: [
            { type: "table", head: ["Status", "Meaning", "What to do"], rows: [
              ["400", "Invalid claims: an ID, label or name out of range, too many queues, or a parent chain that loops", "Fix the claims; do not retry"],
              ["401", "Bad signature, unknown key, wrong audience, expired, or a jti used before", "Check the clock and the key ID; sign a new assertion"],
              ["403", "The organization or one of its parents is disabled", "Do not retry until it is restored"],
              ["503", "Mercury could not load your JWKS and has no cached key", "Retry with backoff; check that the JWKS URL is reachable"],
              ["5xx", "Service unavailable", "Retry up to 3 times with a new assertion each time"],
            ] },
            { type: "p", text: "Opening a session again for the same person is safe: the identity and its history stay the same." },
          ],
        },
        {
          id: "spring-rotation",
          title: "Key rotation",
          blocks: [
            { type: "p", text: "Rotation needs no restart on either side." },
            { type: "steps", items: [
              ["Generate a new key with a new ", c("kid"), " and publish both keys in the JWKS document."],
              ["Switch signing to the new key. Mercury fetches the JWKS again when it sees an unknown ", c("kid"), "."],
              "After 5 minutes no assertion signed with the old key is valid; remove it from the JWKS document.",
            ] },
          ],
        },
        {
          id: "spring-client-side",
          title: "Open support from the client",
          blocks: [
            { type: "p", text: ["The simplest client opens the support app with the token in the fragment. The fragment is not sent to servers, and the app removes it from the address bar. Staff open the workbench with ", c("#staff="), ", and administrators the console with ", c("/console.html#staff="), "."] },
            { type: "code", sample: s.frontendOpen },
            { type: "p", text: ["Or embed the Web SDK and drive the conversation yourself. Serve ", c("/v1"), " and ", c("/connection"), " from the support origin through your gateway."] },
            { type: "code", sample: s.sdkOpen },
            { type: "p", text: "Android and iOS clients pass the session to the SDK's authenticated method or validate a token with resumeRequester." },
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
        {
          id: "spring-legacy",
          title: "Earlier tenant secrets",
          blocks: [
            { type: "p", text: ["Deployments that use ", c("IM_REQUESTER_CONFIG"), " and ", c("POST /v1/tenants/{slug}/requester-sessions"), " keep working unchanged; both paths can serve the same tenant. New integrations should use assertions: no per-shop secrets, files or restarts."] },
          ],
        },
      ],
    },
    {
      id: "clients",
      title: "Client apps",
      intro: [
        { type: "p", text: "Every client uses the same service address and the same tokens. Your backend exchanges requester tokens (see the Spring Boot guide); anonymous guests open a session with the tenant slug. Clients only draw the interface: messages, queues, the bot, call signalling and attachment rules all run on the server." },
      ],
      sections: [
        {
          id: "clients-matrix",
          title: "Clients at a glance",
          blocks: [
            { type: "table", head: ["Client", "Used by", "How to integrate", "Realtime", "Alerts when away"], rows: [
              ["Web workbench", "Agents, admins", ["Open the service address in a browser and sign in"], "WebSocket (JSON)", "—"],
              ["Web / H5 requester page", "Customers, merchants", ["Open ", c("support_url#requester=token"), "; no development"], "WebSocket (JSON)", "—"],
              ["Your own Web / H5 interface", "Customers, merchants", [c("@sevenlink/support-sdk"), " (TypeScript)"], "WebSocket (JSON)", "—"],
              ["Android", "Customers, merchants, agents", ["Kotlin SDK (AAR)"], "WebSocket (Protobuf)", "FCM"],
              ["iOS", "Customers, merchants, agents", ["Swift Package ", c("SevenLinkSupport")], "WebSocket (Protobuf)", "APNs, PushKit calls"],
              ["Desktop (Windows, macOS, Linux)", "Agents", ["Electron shell around the Web workbench"], "As Web", "—"],
              ["Your backend", "—", ["REST with signed assertions; see the Spring Boot guide"], "—", "—"],
            ] },
          ],
        },
        {
          id: "clients-rules",
          title: "Rules for every client",
          blocks: [
            { type: "list", items: [
              ["The realtime channel sends only ", c("{\"type\":\"sync\"}"), " signals, never content. On a signal, a connect or a reconnect, fetch ", c("history(after = sequence)"), " from the last sequence you handled and de-duplicate by sequence."],
              "Creating a conversation, sending a message and uploading an attachment take a request key (a UUID). Retries must reuse the same key; the server writes once.",
              "Requester tokens last 1 hour. Your backend issues a new one before expiry; the same tenant + kind + subject + shop returns the same requester and all history.",
              "Report the read sequence after showing new messages, so the other side sees Read.",
              "Attachments are up to 10 MiB each; voice notes may be WebM, Ogg, MP4, MP3, WAV or AAC.",
              "Close the realtime watch when the app goes to the background; watch again and catch up when it returns. Push only wakes and alerts.",
            ] },
          ],
        },
        {
          id: "clients-web",
          title: "Web and H5",
          blocks: [
            { type: "list", items: [
              ["Fastest: after your backend gets a token, open ", c("support_url"), " with the token in the ", c("#requester="), " fragment (fragments never reach server logs). Pass the item with ", c("item_*"), " parameters."],
              ["Your own interface: use the TypeScript SDK. Run ", c("npm run build:sdk"), " in ", c("web"), " and ", c("npm pack"), " in ", c("web/sdk"), ", then install the .tgz in your front end."],
              ["The SDK's ", c("pageContext()"), " reports the page, referrer, language and time zone for the agent's visitor panel."],
            ] },
            { type: "p", text: ["Code samples are in ", a("Open support from the client", "#spring-client-side"), "."] },
          ],
        },
        {
          id: "clients-android",
          title: "Android",
          blocks: [
            { type: "list", items: [
              ["Needs JDK 17 and Android SDK 36. ", c(":sdk:assembleRelease"), " builds the AAR; the app also depends on ", c("centrifuge-java 0.8.1"), "."],
              "SDK calls are blocking: run them on a worker thread. Watch callbacks run on the Centrifuge thread, so switch to the main thread for UI updates.",
              ["Calls and message alerts use FCM: add ", c("google-services.json"), " to the app and call ", c("registerDevice"), " after sign-in."],
            ] },
            { type: "code", sample: s.androidClient },
          ],
        },
        {
          id: "clients-ios",
          title: "iOS",
          blocks: [
            { type: "list", items: [
              "Needs Xcode 26.1 and Swift 6.2, iOS 16 or macOS 13 and later. Add the local Swift Package (the ios directory) in Xcode and link SevenLinkSupport.",
              "Hold the object watch() returns while in the foreground, call close() in the background, and watch again and catch up on return.",
              ["Message alerts use APNs, calls use PushKit with CallKit: call ", c("registerDevice"), " after sign-in, with the server's APNs configuration on the same bundle ID."],
            ] },
            { type: "code", sample: s.iosClient },
          ],
        },
        {
          id: "clients-desktop",
          title: "Desktop",
          blocks: [
            { type: "p", text: ["The desktop app is an Electron shell that loads the Web workbench, with the same features, sandboxing and context isolation. Point ", c("IM_DESKTOP_URL"), " at your deployment and run ", c("npm run package"), " on the target system to build the installer."] },
            { type: "code", sample: s.desktopClient },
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
              ["Outbound: the mailbox's ", c("outbound"), " object (", c("url"), ", ", c("token"), ", ", c("message_id_domain"), ") sends agent replies to the gateway. The workbench shows Queued, Gateway accepted or Delivery failed; the gateway handles final delivery and bounces."],
            ] },
            { type: "code", sample: s.mailConfig },
          ],
        },
        {
          id: "channels-push",
          title: "Mobile notifications",
          blocks: [
            { type: "p", text: ["Set ", c("IM_PUSH_CONFIG"), " to the path of the provider configuration. APNs uses ", c("key_file"), ", ", c("key_id"), ", ", c("team_id"), ", ", c("topic"), " and ", c("sandbox"), "; enable ", c("pushkit"), " for background calls. FCM uses ", c("credentials_file"), " and ", c("project_id"), ". Clients register device tokens with a signed-in session."] },
            { type: "code", sample: s.pushConfig },
          ],
        },
        {
          id: "channels-calls",
          title: "Voice calls",
          blocks: [
            { type: "p", text: ["Set ", c("IM_AGORA_APP_ID"), " and ", c("IM_AGORA_APP_CERTIFICATE"), " to enable voice for every tenant. For several providers or versions, set ", c("IM_RTC_CONFIG"), " to the path of an RTC configuration instead; use the same file on every replica and keep the previous provider version until its calls finish."] },
            { type: "code", sample: s.rtcConfig },
            { type: "p", text: "Calls ring for up to 45 seconds, an accepted call can last up to two hours, and a join credential lasts at most two minutes. Text chat and tickets work without voice." },
          ],
        },
      ],
    },
    {
      id: "monitoring",
      title: "Monitoring and metrics",
      sections: [
        {
          id: "monitoring-setup",
          title: "Metrics endpoint",
          blocks: [
            { type: "p", text: ["Set ", c("IM_METRICS_ADDR"), " to serve Prometheus metrics at ", c("/metrics"), " on a separate internal listener. The public gateway does not proxy it; scrape each replica directly. ", c("/livez"), " and ", c("/readyz"), " are the health checks."] },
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
              [[c("http_server_response_size_bytes")], "histogram", "method, route, status", "Response size (buckets 128 × 2ⁿ)"],
              [[c("im_http_request_duration_seconds")], "histogram", "operation, status", "API request duration by OpenAPI operation"],
              [[c("im_dependency_up")], "gauge", "dependency", "Whether the latest dependency probe succeeded"],
              [[c("im_realtime_outbox_pending")], "gauge", "—", "Shared outbox depth (use max across replicas)"],
              [[c("im_realtime_outbox_oldest_seconds")], "gauge", "—", "Age of the oldest outbox entry"],
              [[c("im_realtime_outbox_sample_up")], "gauge", "—", "Whether the latest outbox sample succeeded"],
              [[c("im_websocket_connections")], "gauge", "—", "Authenticated realtime connections on the replica"],
              [[c("im_websocket_limited_total")], "counter", "—", "Handshakes, connections and commands refused by limits"],
              [[c("im_websocket_disconnects_total")], "counter", "code", "Realtime disconnects by protocol code"],
              [[c("im_websocket_tenant_connections")], "gauge", "tenant", ["Connections per tenant, only with ", c("metrics.tenant_labels"), " on"]],
            ] },
            { type: "p", text: ["The ", c("route"), " label is the router pattern such as ", c("/v1/conversations/{id}"), ", or ", c("unmatched"), "; never the raw path. Go runtime, process and MySQL connection pool metrics are also exported. The 5xx error ratio:"] },
            { type: "code", sample: s.errorRatio },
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
              ["\"migrate database\" fails at start-up", ["Each replica applies pending migrations when it starts. If the database account may not change the schema, set ", c("IM_AUTO_MIGRATE=off"), " and run ", c("7link-im migrate"), " with an account that may."]],
              [["401 from ", c("platform/sessions")], ["The signature, key ID, audience or expiry is wrong, or the jti was used before. Check the server clock and that ", c("IM_PLATFORM_JWKS_URL"), " serves the key your backend signs with."]],
              ["403 when creating a conversation", ["The session is bound to a queue and the request named another ", c("queue_id"), ". Omit it or use the bound queue."]],
              ["No live updates, \"Realtime unavailable\" in the console", ["Redis is not configured or unreachable (", c("IM_REDIS_URL"), "). Without it there is no realtime, presence, abandonment or online-user figures."]],
              [[c("/docs"), " returns 404"], ["API docs are turned off with ", c("IM_API_DOCS=off"), "."]],
              ["Trends are empty right after start", "Samples are taken once a minute; the first points appear after a minute or two. Earlier minutes show as gaps."],
              ["Contact platform support does nothing", "The browser blocked the new window. Allow pop-ups for the support site."],
            ] },
          ],
        },
      ],
    },
  ],
};

export default content;
