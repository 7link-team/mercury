import { a, b, c, type Chapter, type HelpLocale } from "./types";

/**
 * Integration architecture chapter: network zones, end-to-end sequences,
 * deployment, security and performance. The Mermaid sources mirror
 * docs/integration-architecture.md and are generated from one label table per locale,
 * so the three languages always draw the same diagram.
 */

interface Labels {
  internet: string; platformNet: string; imNet: string; providers: string;
  web: string; apps: string; staff: string;
  springBoot: string; secrets: string; jwks: string; gateway: string; replica: string;
  bucket: string; mail: string; voice: string;
  askSession: string; serverToServer: string; fetchKeys: string; sessionToken: string; scrape: string; outbound: string; replies: string;
  customer: string; app: string; signIn: string; decide: string; sign: string; verify: string; upsert: string; issued: string;
  open: string; redeem: string; newCode: string;
  joinPresence: string; createTx: string; publish: string; noContent: string;
  getSession: string; background: string; notify: string; renew: string; fetchAfter: string;
  region: string; hosts: string; migrate: string; rds: string; redis: string; oss: string; monitoring: string;
  integratorVpc: string; springCluster: string; clients: string; httpsOrPeering: string;
}

const labels: Record<HelpLocale, Labels> = {
  "zh-CN": {
    internet: "公网", platformNet: "集成方内网", imNet: "7link-IM 内网", providers: "外部服务商",
    web: "Web / H5 / 小程序", apps: "Android / iOS / 桌面应用", staff: "坐席和管理员",
    springBoot: "Spring Boot 后端", secrets: "签名私钥<br/>只在后端", jwks: "JWKS 地址<br/>公开的公钥",
    gateway: "Nginx 网关 x2", replica: "IM 副本", bucket: "私有存储桶", mail: "邮件网关", voice: "声网",
    askSession: "HTTPS：登录、申请客服会话", serverToServer: "服务端到服务端<br/>签名断言",
    fetchKeys: "HTTPS 读取公钥（缓存）",
    sessionToken: "HTTPS /v1 + WSS<br/>Bearer 会话令牌", scrape: "抓取", outbound: "出站", replies: "出站回复",
    customer: "顾客（浏览器）", app: "应用（SDK）", signIn: "登录平台", decide: "认证用户，选择组织和队列",
    sign: "用私钥签发 requester 断言，5 分钟内有效", verify: "用 JWKS 公钥校验签名、受众、有效期和一次性 jti",
    upsert: "按需创建组织、队列和访客身份，签发 1 小时会话", issued: "令牌 + 一次性交接码",
    open: "打开 supportUrl#handoff=交接码", redeem: "POST /v1/session/handoffs/redeem<br/>交接码一分钟内只能用一次，换取页面自己的会话",
    newCode: "已缓存会话时，后端用会话令牌调用 POST /v1/session/handoffs 获取新的交接码",
    joinPresence: "加入在线状态和用户频道", createTx: "会话 + 欢迎语 + outbox（同一事务）",
    publish: "发布 {type: sync}", noContent: "实时通道不带消息内容，客户端通过鉴权 API 读取",
    getSession: "获取客服会话", background: "应用进入后台，连接断开",
    notify: "通知：新消息键、会话 ID、序号，不含正文", renew: "令牌过期则重新获取", fetchAfter: "读取上次序号之后的消息",
    region: "阿里云地域（VPC）", hosts: "容器主机", migrate: "迁移任务（发布前）", rds: "RDS MySQL 8<br/>主备，TLS",
    redis: "Redis Cluster<br/>代理、在线、计数", oss: "OSS 私有存储桶", monitoring: "Prometheus + Grafana",
    integratorVpc: "集成方 VPC", springCluster: "Spring Boot 集群", clients: "客户端", httpsOrPeering: "HTTPS（公网或 VPC 对等）",
  },
  "en-US": {
    internet: "Public internet", platformNet: "Integrator private network", imNet: "7link-IM private network", providers: "External providers",
    web: "Web / H5 / mini program", apps: "Android / iOS / desktop apps", staff: "Agents and admins",
    springBoot: "Spring Boot backend", secrets: "Signing key<br/>private, backend only", jwks: "JWKS address<br/>public keys",
    gateway: "Nginx gateway x2", replica: "IM replica", bucket: "Private bucket", mail: "Mail gateway", voice: "Agora",
    askSession: "HTTPS: sign-in, ask for a support session", serverToServer: "Server to server<br/>signed assertion",
    fetchKeys: "HTTPS: read public keys (cached)",
    sessionToken: "HTTPS /v1 + WSS<br/>Bearer session token", scrape: "scrape", outbound: "outbound", replies: "outbound replies",
    customer: "Customer (browser)", app: "App (SDK)", signIn: "Sign in to the platform", decide: "Authenticate, choose organization and queue",
    sign: "Sign a requester assertion with the private key, valid for up to 5 minutes", verify: "Check signature, audience, expiry and one-time jti with the JWKS public keys",
    upsert: "Create organization, queue and requester if new, issue a 1-hour session", issued: "token + one-time hand-off code",
    open: "Open supportUrl#handoff=code", redeem: "POST /v1/session/handoffs/redeem<br/>the code works once, within a minute, for the page's own session",
    newCode: "For a cached session, the backend gets a new code with POST /v1/session/handoffs and the session token",
    joinPresence: "Join presence and user channel", createTx: "Conversation + welcome + outbox (one transaction)",
    publish: "Publish {type: sync}", noContent: "Realtime carries no message content; clients read through the authenticated API",
    getSession: "Get a support session", background: "App goes to background, socket closes",
    notify: "Notification: new-message key, conversation ID, sequence, no text", renew: "Token expired? Get a new one", fetchAfter: "Read messages after the last sequence",
    region: "Alibaba Cloud region (VPC)", hosts: "Container hosts", migrate: "Migrate job (before release)", rds: "RDS MySQL 8<br/>primary + standby, TLS",
    redis: "Redis Cluster<br/>broker, presence, counters", oss: "OSS private bucket", monitoring: "Prometheus + Grafana",
    integratorVpc: "Integrator VPC", springCluster: "Spring Boot cluster", clients: "Clients", httpsOrPeering: "HTTPS (public or VPC peering)",
  },
  "ms-MY": {
    internet: "Internet awam", platformNet: "Rangkaian peribadi pengintegrasi", imNet: "Rangkaian peribadi 7link-IM", providers: "Penyedia luaran",
    web: "Web / H5 / program mini", apps: "Aplikasi Android / iOS / desktop", staff: "Ejen dan pentadbir",
    springBoot: "Backend Spring Boot", secrets: "Kunci tandatangan<br/>peribadi, backend sahaja", jwks: "Alamat JWKS<br/>kunci awam",
    gateway: "Get laluan Nginx x2", replica: "Replika IM", bucket: "Baldi peribadi", mail: "Get laluan e-mel", voice: "Agora",
    askSession: "HTTPS: log masuk, minta sesi sokongan", serverToServer: "Pelayan ke pelayan<br/>penegasan bertandatangan",
    fetchKeys: "HTTPS: baca kunci awam (dicache)",
    sessionToken: "HTTPS /v1 + WSS<br/>Bearer token sesi", scrape: "kikis", outbound: "keluar", replies: "balasan keluar",
    customer: "Pelanggan (pelayar)", app: "Aplikasi (SDK)", signIn: "Log masuk ke platform", decide: "Sahkan, pilih organisasi dan giliran",
    sign: "Tandatangani penegasan requester dengan kunci peribadi, sah hingga 5 minit", verify: "Semak tandatangan, audiens, tamat tempoh dan jti sekali guna dengan kunci awam JWKS",
    upsert: "Cipta organisasi, giliran dan peminta jika baharu, keluarkan sesi 1 jam", issued: "token + kod serah sekali guna",
    open: "Buka supportUrl#handoff=kod", redeem: "POST /v1/session/handoffs/redeem<br/>kod berfungsi sekali, dalam satu minit, untuk sesi halaman itu sendiri",
    newCode: "Untuk sesi yang dicache, backend mendapatkan kod baharu dengan POST /v1/session/handoffs dan token sesi",
    joinPresence: "Sertai kehadiran dan saluran pengguna", createTx: "Perbualan + alu-aluan + outbox (satu transaksi)",
    publish: "Terbit {type: sync}", noContent: "Masa nyata tidak membawa kandungan mesej; klien membaca melalui API yang disahkan",
    getSession: "Dapatkan sesi sokongan", background: "Aplikasi ke latar belakang, soket ditutup",
    notify: "Pemberitahuan: kunci mesej baharu, ID perbualan, jujukan, tanpa teks", renew: "Token tamat? Dapatkan yang baharu", fetchAfter: "Baca mesej selepas jujukan terakhir",
    region: "Rantau Alibaba Cloud (VPC)", hosts: "Hos kontena", migrate: "Tugas migrasi (sebelum keluaran)", rds: "RDS MySQL 8<br/>utama + siap sedia, TLS",
    redis: "Redis Cluster<br/>broker, kehadiran, kiraan", oss: "Baldi peribadi OSS", monitoring: "Prometheus + Grafana",
    integratorVpc: "VPC pengintegrasi", springCluster: "Kluster Spring Boot", clients: "Klien", httpsOrPeering: "HTTPS (awam atau VPC peering)",
  },
};

const q = (text: string) => JSON.stringify(text);

function zones(l: Labels) {
  return `flowchart TB
  subgraph Internet[${q(l.internet)}]
    direction LR
    W[${q(l.web)}]
    M[${q(l.apps)}]
    S[${q(l.staff)}]
  end
  subgraph PlatformNet[${q(l.platformNet)}]
    direction LR
    SB[${q(l.springBoot)}]
    SEC[[${q(l.secrets)}]]
    JW[${q(l.jwks)}]
  end
  subgraph IMNet[${q(l.imNet)}]
    direction LR
    GW[${q(l.gateway)}]
    IM[${q(l.replica + " x N")}]
    DATA[("MySQL · Redis · ${l.bucket}")]
    PR["Prometheus :9464"]
  end
  P[${q(l.providers + ": APNs / FCM, " + l.voice + ", " + l.mail)}]
  W -- ${q(l.askSession)} --> SB
  M --> SB
  SB --- SEC
  SB --- JW
  SB -- ${q(l.serverToServer)} --> GW
  IM -. ${q(l.fetchKeys)} .-> JW
  W -- ${q(l.sessionToken)} --> GW
  M --> GW
  S --> GW
  GW --> IM --> DATA
  PR -. ${q(l.scrape)} .-> IM
  IM -- ${q(l.outbound)} --> P`;
}

/**
 * Sequence diagram text cannot contain ";" safely, and "#" starts an entity,
 * so ";" is dropped and "#" is written as its entity code.
 */
const s = (text: string) => text.replace(/;/g, " ").replace(/#/g, "#35;");

function webFlow(l: Labels) {
  return `sequenceDiagram
  autonumber
  actor U as ${s(l.customer)}
  participant SB as ${s(l.springBoot)}
  participant IM as 7link-IM
  participant DB as MySQL
  participant R as Redis
  U->>SB: ${s(l.signIn)}
  U->>SB: POST /api/support/session
  SB->>SB: ${s(l.decide)}
  SB->>SB: ${s(l.sign)}
  SB->>IM: POST /v1/platform/sessions
  IM->>IM: ${s(l.verify)}
  IM->>DB: ${s(l.upsert)}
  IM-->>SB: ${s(l.issued)}
  Note over SB,IM: ${s(l.newCode)}
  SB-->>U: supportUrl, handoff.code
  U->>IM: ${s(l.open)}
  U->>IM: ${s(l.redeem)}
  U->>IM: WSS /connection
  IM->>R: ${s(l.joinPresence)}
  U->>IM: POST /v1/conversations
  IM->>DB: ${s(l.createTx)}
  IM->>R: ${s(l.publish)}
  R-->>U: sync
  U->>IM: GET messages?after=seq
  Note over U,IM: ${s(l.noContent)}`;
}

function mobileFlow(l: Labels) {
  return `sequenceDiagram
  autonumber
  actor A as ${s(l.app)}
  participant SB as ${s(l.springBoot)}
  participant IM as 7link-IM
  participant P as APNs / FCM
  A->>SB: ${s(l.getSession)}
  SB->>IM: POST /v1/platform/sessions
  IM-->>SB: token
  SB-->>A: token
  A->>IM: PUT /v1/devices/…
  A->>IM: WSS /connection
  Note over A,IM: ${s(l.background)}
  IM->>P: ${s(l.notify)}
  P-->>A: push
  A->>SB: ${s(l.renew)}
  A->>IM: ${s(l.fetchAfter)}`;
}

function deployment(l: Labels) {
  return `flowchart TB
  subgraph Region[${q(l.region)}]
    SLB["SLB / HTTPS"]
    subgraph Hosts[${q(l.hosts)}]
      N1["Nginx"]
      N2["Nginx"]
      G1[${q(l.replica + " 1")}]
      G2[${q(l.replica + " 2")}]
      GN[${q(l.replica + " N")}]
      MIG[${q(l.migrate)}]
    end
    RDS[(${q(l.rds)})]
    REDIS[(${q(l.redis)})]
    OSS[(${q(l.oss)})]
    PROM[${q(l.monitoring)}]
  end
  subgraph Platform[${q(l.integratorVpc)}]
    SBC[${q(l.springCluster)}]
  end
  C((${q(l.clients)})) --> SLB
  SBC -- ${q(l.httpsOrPeering)} --> SLB
  SLB --> N1 & N2
  N1 & N2 --> G1 & G2 & GN
  G1 & G2 & GN --> RDS & REDIS & OSS
  MIG --> RDS
  PROM -. ":9464/metrics" .-> G1 & G2 & GN`;
}

interface Copy {
  title: string; intro: string;
  zones: string; zonesText: string; exposure: string; exposureHead: string[]; exposureRows: [string, string, string][];
  never: string;
  flows: string; webTitle: string; mobileTitle: string; flowsNote: string; legacy: [string, string, string];
  deploy: string; deployTitle: string; deployItems: string[];
  security: string; securityHead: string[]; securityRows: [string, string][];
  performance: string; performanceHead: string[]; performanceRows: [string, string][]; capacity: string;
  failures: string; failureHead: string[]; failureRows: [string, string, string][];
  more: string;
}

const copy: Record<HelpLocale, Copy> = {
  "zh-CN": {
    title: "集成架构",
    intro: "本章说明每个客户端如何经过你的业务后端到达 7link-IM，哪些在公网、哪些在内网，以及部署、安全和性能。",
    zones: "网络分区", zonesText: "所有业务调用都由平台和客户端发往 IM。IM 只会通过 HTTPS 读取你公开的 JWKS 公钥（带缓存），从不调用你的业务接口。",
    exposure: "哪些公开、哪些在内网", exposureHead: ["地址或服务", "暴露范围", "凭证"],
    exposureRows: [
      ["/、/console.html、/help.html", "公网", "无"],
      ["/v1/*", "公网", "会话令牌"],
      ["/v1/platform/sessions、/revocations、/tenant-states", "公网路由，仅服务端调用", "签名断言"],
      ["/v1/session/handoffs/redeem", "公网", "一次性交接码"],
      ["/v1/tenants/{slug}/requester-sessions、/revoke（旧方式）", "公网路由，仅服务端调用", "租户密钥"],
      ["/v1/tenants/{slug}/guest-sessions", "公网，每来源每分钟 30 次", "无"],
      ["/connection/websocket", "公网，须同源", "会话令牌"],
      ["/docs、/openapi.json、/openapi.yaml", "公网，IM_API_DOCS=off 可关闭", "无"],
      ["/metrics（IM_METRICS_ADDR）", "仅内网，网关不代理", "网络策略"],
      ["Go 8080 端口、MySQL、Redis、存储桶", "仅内网", "账号密码，RDS 走 TLS"],
    ],
    never: "签名私钥只在 Spring Boot 服务端使用，绝不下发到浏览器、应用或日志；只公开公钥。浏览器只拿到一次性交接码，不拿会话令牌。",
    flows: "端到端链路", webTitle: "顾客从 Web 或 H5 咨询", mobileTitle: "带推送的移动应用",
    legacy: ["这些图是新集成使用的签名断言流程。早期集成使用租户密钥调用 requester-sessions，仍然可用，见", "旧的租户密钥", "。"],
    flowsNote: "商家成员咨询平台时流程相同，只是租户为平台、kind 为 merchant，并由平台先校验成员代表店铺的权限。",
    deploy: "部署架构", deployTitle: "生产部署",
    deployItems: [
      "副本无状态：实时扇出经 Redis，跨副本事件经 MySQL outbox，可以随意增减副本。",
      "每次发布前先运行迁移任务；存在未执行的迁移时副本不会启动。",
      "在入口终止 HTTPS，为 WebSocket 保留 Host 和 Origin，并把 IM_TRUSTED_PROXY_CIDRS 设为网关网段。",
      "Spring Boot 通过公网 HTTPS 域名或 VPC 对等连接访问同一个网关，签名断言都走 TLS；IM 通过 HTTPS 读取你的 JWKS 地址。",
    ],
    security: "安全", securityHead: ["方面", "措施"],
    securityRows: [
      ["签名断言", "用你的私钥签发（RS256、ES256 或 EdDSA），最多 5 分钟有效，每个 jti 只接受一次；IM 用 JWKS 公钥校验。轮换时先把新密钥和旧密钥一起发布，再切换签名。"],
      ["交接码", "浏览器链接只带一次性交接码，一分钟内只能使用一次，不带会话令牌。"],
      ["旧的租户密钥", "仅用于早期集成：每个租户至少 32 个随机字符，轮换需要滚动重启所有副本。"],
      ["访客身份", "IM 信任断言中的组织、kind、subject 和 shop，因此平台必须先认证用户并校验店铺成员关系。"],
      ["会话令牌", "有效期 1 小时；退出或停用时撤销，同时断开所有副本上的连接。"],
      ["队列绑定", "绑定 queue_id 的令牌不能在其他队列创建会话；require_routed_requesters 强制所有会话经过平台。"],
      ["实时通道", "订阅由服务端决定；发布只有 {type: sync}，正文不经过消息代理；WebSocket 要求同源。"],
      ["租户隔离", "每条查询按 tenant_id 限定；坐席只看本租户本队列，访客只看自己的会话。"],
      ["推送", "通知只带新消息键、会话 ID 和序号，不含正文。"],
      ["传输", "入口 HTTPS；RDS 使用 TLS 1.2+ 并校验证书；Redis 可选 TLS。"],
    ],
    performance: "性能", performanceHead: ["链路", "开销与建议"],
    performanceRows: [
      ["会话交换", "一次签名校验（公钥已缓存）、一次 upsert 加一次插入。在平台缓存令牌到过期前几分钟，不要每次打开页面都换。"],
      ["发送消息", "一个事务写消息、会话序号和 outbox；request_key 保证重试安全。"],
      ["读取会话", "主键范围读，不随表变大而变慢。"],
      ["收件箱搜索", "目前扫描可见会话的正文，是规模变大后的已知瓶颈，见 docs/message-storage.zh-CN.md。"],
      ["平台侧调用", "RestClient 连接池，连接超时 2 秒、读取 5 秒，只对 429 和 5xx 退避重试，最多 3 次。"],
    ],
    capacity: "容量数字必须来自实测：上线前在与生产同规格的预发环境运行 web/test/cluster.mjs（IM_TEST_CLUSTER_LOAD=1）。",
    failures: "故障表现", failureHead: ["故障", "影响", "恢复"],
    failureRows: [
      ["一个 IM 副本宕机", "网关转到其他副本，连接自动重连", "自动"],
      ["Redis 宕机", "没有实时和在线状态，HTTP API 继续工作", "恢复 Redis"],
      ["MySQL 宕机", "/readyz 失败，API 返回 503", "RDS 主备切换"],
      ["Spring Boot 宕机", "无法签发新会话，已有令牌在过期前可用", "恢复平台"],
      ["签名密钥或时钟错误", "platform/sessions 返回 401", "在 JWKS 中发布签名所用的密钥、校准时钟，并对 401 告警"],
      ["JWKS 地址不可达", "IM 最多沿用缓存的公钥一小时，之后返回 503", "恢复 JWKS 地址"],
    ],
    more: "完整说明见仓库中的 ",
  },
  "en-US": {
    title: "Integration architecture",
    intro: "How every client reaches 7link-IM through your backend, what is public and what is private, and deployment, security and performance.",
    zones: "Network zones", zonesText: "All business calls go from the platform and the clients to IM. IM only reads your public JWKS keys over HTTPS (cached) and never calls your business API.",
    exposure: "What is public and what is private", exposureHead: ["Endpoint or service", "Exposure", "Credential"],
    exposureRows: [
      ["/, /console.html, /help.html", "Public", "None"],
      ["/v1/*", "Public", "Session token"],
      ["/v1/platform/sessions, /revocations, /tenant-states", "Public route, server-to-server only", "Signed assertion"],
      ["/v1/session/handoffs/redeem", "Public", "One-time hand-off code"],
      ["/v1/tenants/{slug}/requester-sessions, /revoke (earlier method)", "Public route, server-to-server only", "Tenant secret"],
      ["/v1/tenants/{slug}/guest-sessions", "Public, 30 per minute per source", "None"],
      ["/connection/websocket", "Public, same origin", "Session token"],
      ["/docs, /openapi.json, /openapi.yaml", "Public; IM_API_DOCS=off turns off", "None"],
      ["/metrics (IM_METRICS_ADDR)", "Private only, not proxied", "Network policy"],
      ["Go port 8080, MySQL, Redis, bucket", "Private only", "Credentials, TLS for RDS"],
    ],
    never: "The signing private key stays in the Spring Boot backend. Never send it to a browser, an app or a log; only the public key is published. Browsers get a one-time hand-off code, never a session token.",
    flows: "End-to-end flows", webTitle: "Customer asks from Web or H5", mobileTitle: "Mobile app with push",
    legacy: ["These diagrams show the signed-assertion flow for new integrations. Earlier integrations call requester-sessions with a tenant secret, which still works; see ", "Earlier tenant secrets", "."],
    flowsNote: "A merchant member asking the platform follows the same flow with the platform tenant and kind merchant, after the platform checks that the member may represent the shop.",
    deploy: "Deployment architecture", deployTitle: "Production deployment",
    deployItems: [
      "Replicas are stateless: realtime fan-out goes through Redis and cross-replica events through the MySQL outbox, so replicas can be added or removed freely.",
      "Run the migrate job before each release; a pending migration stops replicas from starting.",
      "Terminate HTTPS at the ingress, preserve Host and Origin for WebSockets, and set IM_TRUSTED_PROXY_CIDRS to the gateway range.",
      "Spring Boot reaches the same gateway over the public HTTPS name or VPC peering; either way signed assertions travel over TLS, and IM reads your JWKS address over HTTPS.",
    ],
    security: "Security", securityHead: ["Area", "Measure"],
    securityRows: [
      ["Signed assertions", "Signed with your private key (RS256, ES256 or EdDSA), valid for at most 5 minutes, each jti accepted once; IM checks them with the JWKS public keys. Rotate by publishing the new key next to the old one, then switching signing."],
      ["Hand-off codes", "Browser links carry a one-time hand-off code that works once, within a minute, never a session token."],
      ["Earlier tenant secret", "For earlier integrations only: at least 32 random characters per tenant; rotation needs a rolling restart of every replica."],
      ["Requester identity", "IM trusts the organization, kind, subject and shop in the assertion, so the platform authenticates the user and checks shop membership first."],
      ["Session tokens", "Valid for one hour. Revoke on sign-out or suspension, which also disconnects sockets on every replica."],
      ["Queue binding", "A token bound to queue_id cannot create conversations in another queue. require_routed_requesters forces every conversation through the platform."],
      ["Realtime", "The server decides subscriptions. Publications carry only {type: sync}, so message text never crosses the broker. The WebSocket requires the same origin."],
      ["Tenant isolation", "Every query is scoped by tenant_id. Agents see their tenant and queues; requesters see only their own conversations."],
      ["Push", "Notifications carry the new-message key, conversation ID and sequence, never text."],
      ["Transport", "HTTPS at the ingress; TLS 1.2+ with certificate checks to RDS; optional TLS to Redis."],
    ],
    performance: "Performance", performanceHead: ["Path", "Cost and advice"],
    performanceRows: [
      ["Session exchange", "One signature check (keys cached), one upsert and one insert. Cache the token in the platform until a few minutes before it expires."],
      ["Sending a message", "One transaction for the message, the conversation sequence and the outbox; request_key makes retries safe."],
      ["Reading a conversation", "A primary-key range read that does not slow down as the table grows."],
      ["Inbox search", "Currently scans visible message text; the known bottleneck at scale, see docs/message-storage.md."],
      ["Platform calls", "Pooled RestClient, 2 s connect and 5 s read timeouts, retry only 429 and 5xx with backoff, at most 3 times."],
    ],
    capacity: "Capacity numbers must come from measurement: run web/test/cluster.mjs with IM_TEST_CLUSTER_LOAD=1 against a staging stack sized like production before launch.",
    failures: "Failure behaviour", failureHead: ["Failure", "Effect", "Recovery"],
    failureRows: [
      ["One IM replica down", "The gateway uses the others; sockets reconnect", "Automatic"],
      ["Redis down", "No realtime or presence; the HTTP API keeps working", "Restore Redis"],
      ["MySQL down", "/readyz fails; the API returns 503", "RDS failover"],
      ["Spring Boot down", "No new sessions; existing tokens work until they expire", "Restore the platform"],
      ["Wrong signing key or clock", "platform/sessions returns 401", "Publish the signing key in the JWKS, fix the clock; alert on 401"],
      ["JWKS address unreachable", "IM keeps cached keys for up to an hour, then returns 503", "Restore the JWKS address"],
    ],
    more: "The full text is in the repository at ",
  },
  "ms-MY": {
    title: "Seni bina integrasi",
    intro: "Cara setiap klien sampai ke 7link-IM melalui backend anda, apa yang awam dan apa yang peribadi, serta penempatan, keselamatan dan prestasi.",
    zones: "Zon rangkaian", zonesText: "Semua panggilan perniagaan pergi daripada platform dan klien ke IM. IM hanya membaca kunci awam JWKS anda melalui HTTPS (dicache) dan tidak pernah memanggil API perniagaan anda.",
    exposure: "Apa yang awam dan apa yang peribadi", exposureHead: ["Titik akhir atau perkhidmatan", "Pendedahan", "Kelayakan"],
    exposureRows: [
      ["/, /console.html, /help.html", "Awam", "Tiada"],
      ["/v1/*", "Awam", "Token sesi"],
      ["/v1/platform/sessions, /revocations, /tenant-states", "Laluan awam, pelayan ke pelayan sahaja", "Penegasan bertandatangan"],
      ["/v1/session/handoffs/redeem", "Awam", "Kod serah sekali guna"],
      ["/v1/tenants/{slug}/requester-sessions, /revoke (kaedah terdahulu)", "Laluan awam, pelayan ke pelayan sahaja", "Rahsia penyewa"],
      ["/v1/tenants/{slug}/guest-sessions", "Awam, 30 seminit bagi setiap sumber", "Tiada"],
      ["/connection/websocket", "Awam, asal yang sama", "Token sesi"],
      ["/docs, /openapi.json, /openapi.yaml", "Awam; IM_API_DOCS=off mematikannya", "Tiada"],
      ["/metrics (IM_METRICS_ADDR)", "Peribadi sahaja, tidak diproksi", "Dasar rangkaian"],
      ["Port Go 8080, MySQL, Redis, baldi", "Peribadi sahaja", "Kelayakan, TLS untuk RDS"],
    ],
    never: "Kunci tandatangan peribadi kekal dalam backend Spring Boot. Jangan sekali-kali hantar kepada pelayar, aplikasi atau log; hanya kunci awam diterbitkan. Pelayar mendapat kod serah sekali guna, tidak pernah token sesi.",
    flows: "Aliran hujung ke hujung", webTitle: "Pelanggan bertanya dari Web atau H5", mobileTitle: "Aplikasi mudah alih dengan pemberitahuan",
    legacy: ["Rajah ini menunjukkan aliran penegasan bertandatangan untuk integrasi baharu. Integrasi terdahulu memanggil requester-sessions dengan rahsia penyewa, yang masih berfungsi; lihat ", "Rahsia penyewa terdahulu", "."],
    flowsNote: "Ahli peniaga yang bertanya kepada platform mengikut aliran yang sama dengan penyewa platform dan kind merchant, selepas platform menyemak bahawa ahli itu boleh mewakili kedai.",
    deploy: "Seni bina penempatan", deployTitle: "Penempatan pengeluaran",
    deployItems: [
      "Replika tanpa keadaan: penyebaran masa nyata melalui Redis dan peristiwa antara replika melalui outbox MySQL, jadi replika boleh ditambah atau dibuang dengan bebas.",
      "Jalankan tugas migrasi sebelum setiap keluaran; migrasi tertunggak menghalang replika daripada bermula.",
      "Tamatkan HTTPS di pintu masuk, kekalkan Host dan Origin untuk WebSocket, dan tetapkan IM_TRUSTED_PROXY_CIDRS kepada julat get laluan.",
      "Spring Boot mencapai get laluan yang sama melalui nama HTTPS awam atau VPC peering; penegasan bertandatangan sentiasa melalui TLS, dan IM membaca alamat JWKS anda melalui HTTPS.",
    ],
    security: "Keselamatan", securityHead: ["Bidang", "Langkah"],
    securityRows: [
      ["Penegasan bertandatangan", "Ditandatangani dengan kunci peribadi anda (RS256, ES256 atau EdDSA), sah paling lama 5 minit, setiap jti diterima sekali; IM menyemaknya dengan kunci awam JWKS. Putar dengan menerbitkan kunci baharu bersama kunci lama, kemudian tukar tandatangan."],
      ["Kod serah", "Pautan pelayar membawa kod serah sekali guna yang berfungsi sekali, dalam satu minit, tidak pernah token sesi."],
      ["Rahsia penyewa terdahulu", "Untuk integrasi terdahulu sahaja: sekurang-kurangnya 32 aksara rawak bagi setiap penyewa; putaran memerlukan mula semula berperingkat setiap replika."],
      ["Identiti peminta", "IM mempercayai organisasi, kind, subject dan shop dalam penegasan, jadi platform mesti mengesahkan pengguna dan keahlian kedai dahulu."],
      ["Token sesi", "Sah selama satu jam. Batalkan semasa log keluar atau penggantungan, yang turut memutuskan soket pada setiap replika."],
      ["Pengikatan giliran", "Token yang terikat pada queue_id tidak boleh membuka perbualan dalam giliran lain. require_routed_requesters memaksa semua perbualan melalui platform."],
      ["Masa nyata", "Pelayan menentukan langganan. Penerbitan hanya membawa {type: sync}, jadi teks mesej tidak melalui broker. WebSocket memerlukan asal yang sama."],
      ["Pengasingan penyewa", "Setiap pertanyaan diskop oleh tenant_id. Ejen melihat penyewa dan giliran mereka; peminta hanya melihat perbualan sendiri."],
      ["Pemberitahuan", "Pemberitahuan membawa kunci mesej baharu, ID perbualan dan jujukan, tidak pernah teks."],
      ["Pengangkutan", "HTTPS di pintu masuk; TLS 1.2+ dengan semakan sijil ke RDS; TLS pilihan ke Redis."],
    ],
    performance: "Prestasi", performanceHead: ["Laluan", "Kos dan nasihat"],
    performanceRows: [
      ["Pertukaran sesi", "Satu semakan tandatangan (kunci dicache), satu upsert dan satu sisipan. Cache token dalam platform hingga beberapa minit sebelum tamat."],
      ["Menghantar mesej", "Satu transaksi untuk mesej, jujukan perbualan dan outbox; request_key menjadikan cubaan semula selamat."],
      ["Membaca perbualan", "Bacaan julat kunci utama yang tidak menjadi perlahan apabila jadual membesar."],
      ["Carian peti masuk", "Kini mengimbas teks mesej yang kelihatan; kesesakan yang diketahui pada skala besar, lihat docs/message-storage.md."],
      ["Panggilan platform", "RestClient berkolam, had masa sambung 2 s dan baca 5 s, cuba semula hanya 429 dan 5xx dengan backoff, paling banyak 3 kali."],
    ],
    capacity: "Angka kapasiti mesti datang daripada pengukuran: jalankan web/test/cluster.mjs dengan IM_TEST_CLUSTER_LOAD=1 pada persekitaran staging bersaiz pengeluaran sebelum pelancaran.",
    failures: "Kelakuan kegagalan", failureHead: ["Kegagalan", "Kesan", "Pemulihan"],
    failureRows: [
      ["Satu replika IM gagal", "Get laluan menggunakan yang lain; soket bersambung semula", "Automatik"],
      ["Redis gagal", "Tiada masa nyata atau kehadiran; API HTTP terus berfungsi", "Pulihkan Redis"],
      ["MySQL gagal", "/readyz gagal; API memulangkan 503", "Failover RDS"],
      ["Spring Boot gagal", "Tiada sesi baharu; token sedia ada berfungsi hingga tamat", "Pulihkan platform"],
      ["Kunci tandatangan atau jam salah", "platform/sessions memulangkan 401", "Terbitkan kunci tandatangan dalam JWKS, betulkan jam; beri amaran pada 401"],
      ["Alamat JWKS tidak dapat dicapai", "IM menggunakan kunci dicache hingga satu jam, kemudian memulangkan 503", "Pulihkan alamat JWKS"],
    ],
    more: "Teks penuh terdapat dalam repositori di ",
  },
};

export function architecture(locale: HelpLocale): Chapter {
  const l = labels[locale];
  const t = copy[locale];
  const doc = locale === "zh-CN" ? "docs/integration-architecture.zh-CN.md" : "docs/integration-architecture.md";
  return {
    id: "architecture",
    title: t.title,
    intro: [{ type: "p", text: t.intro }],
    sections: [
      {
        id: "architecture-zones", title: t.zones, blocks: [
          { type: "p", text: t.zonesText },
          { type: "diagram", source: zones(l), caption: t.zones },
          { type: "note", tone: "warning", text: [b(t.never)] },
        ],
      },
      {
        id: "architecture-exposure", title: t.exposure, blocks: [
          { type: "table", head: t.exposureHead, rows: t.exposureRows.map(([what, where, cred]) => [[c(what)], where, cred]) },
        ],
      },
      {
        id: "architecture-flows", title: t.flows, blocks: [
          { type: "diagram", source: webFlow(l), caption: t.webTitle },
          { type: "diagram", source: mobileFlow(l), caption: t.mobileTitle },
          { type: "p", text: t.flowsNote },
          { type: "note", tone: "note", text: [t.legacy[0], a(t.legacy[1], "#legacy-secrets"), t.legacy[2]] },
        ],
      },
      {
        id: "architecture-deployment", title: t.deploy, blocks: [
          { type: "diagram", source: deployment(l), caption: t.deployTitle },
          { type: "list", items: t.deployItems },
        ],
      },
      { id: "architecture-security", title: t.security, blocks: [{ type: "table", head: t.securityHead, rows: t.securityRows }] },
      {
        id: "architecture-performance", title: t.performance, blocks: [
          { type: "table", head: t.performanceHead, rows: t.performanceRows },
          { type: "note", tone: "note", text: t.capacity },
        ],
      },
      {
        id: "architecture-failures", title: t.failures, blocks: [
          { type: "table", head: t.failureHead, rows: t.failureRows },
          { type: "p", text: [t.more, c(doc), "."] },
        ],
      },
    ],
  };
}
