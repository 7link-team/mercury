import { b, c, type Chapter, type HelpLocale } from "./types";

/**
 * Integration architecture chapter: network zones, end-to-end sequences,
 * deployment, security and performance. The Mermaid sources mirror
 * docs/integration-architecture.md and are generated from one label table per locale,
 * so the three languages always draw the same diagram.
 */

interface Labels {
  internet: string; platformNet: string; imNet: string; providers: string;
  web: string; apps: string; staff: string;
  springBoot: string; secrets: string; gateway: string; replica: string;
  bucket: string; mail: string; voice: string;
  askSession: string; serverToServer: string; sessionToken: string; scrape: string; outbound: string; replies: string;
  customer: string; app: string; signIn: string; decide: string; upsert: string; open: string;
  joinPresence: string; createTx: string; publish: string; noContent: string;
  getSession: string; background: string; notify: string; renew: string; fetchAfter: string;
  region: string; hosts: string; migrate: string; rds: string; redis: string; oss: string; monitoring: string;
  integratorVpc: string; springCluster: string; clients: string; httpsOrPeering: string;
}

const labels: Record<HelpLocale, Labels> = {
  "zh-CN": {
    internet: "公网", platformNet: "集成方内网", imNet: "7link-IM 内网", providers: "外部服务商",
    web: "Web / H5 / 小程序", apps: "Android / iOS / 桌面应用", staff: "坐席和管理员",
    springBoot: "Spring Boot 后端", secrets: "密钥管理<br/>租户密钥",
    gateway: "Nginx 网关 x2", replica: "IM 副本", bucket: "私有存储桶", mail: "邮件网关", voice: "声网",
    askSession: "HTTPS：登录、申请客服会话", serverToServer: "服务端到服务端<br/>Bearer 租户密钥",
    sessionToken: "HTTPS /v1 + WSS<br/>Bearer 会话令牌", scrape: "抓取", outbound: "出站", replies: "出站回复",
    customer: "顾客（浏览器）", app: "应用（SDK）", signIn: "登录平台", decide: "认证用户，选择租户和队列",
    upsert: "写入访客身份，签发 1 小时会话", open: "打开 supportUrl#requester=令牌",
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
    springBoot: "Spring Boot backend", secrets: "Secret manager<br/>tenant secrets",
    gateway: "Nginx gateway x2", replica: "IM replica", bucket: "Private bucket", mail: "Mail gateway", voice: "Agora",
    askSession: "HTTPS: sign-in, ask for a support session", serverToServer: "Server to server<br/>Bearer tenant secret",
    sessionToken: "HTTPS /v1 + WSS<br/>Bearer session token", scrape: "scrape", outbound: "outbound", replies: "outbound replies",
    customer: "Customer (browser)", app: "App (SDK)", signIn: "Sign in to the platform", decide: "Authenticate, choose tenant and queue",
    upsert: "Upsert requester, issue a 1-hour session", open: "Open supportUrl#requester=token",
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
    springBoot: "Backend Spring Boot", secrets: "Pengurus rahsia<br/>rahsia penyewa",
    gateway: "Get laluan Nginx x2", replica: "Replika IM", bucket: "Baldi peribadi", mail: "Get laluan e-mel", voice: "Agora",
    askSession: "HTTPS: log masuk, minta sesi sokongan", serverToServer: "Pelayan ke pelayan<br/>Bearer rahsia penyewa",
    sessionToken: "HTTPS /v1 + WSS<br/>Bearer token sesi", scrape: "kikis", outbound: "keluar", replies: "balasan keluar",
    customer: "Pelanggan (pelayar)", app: "Aplikasi (SDK)", signIn: "Log masuk ke platform", decide: "Sahkan, pilih penyewa dan giliran",
    upsert: "Simpan peminta, keluarkan sesi 1 jam", open: "Buka supportUrl#requester=token",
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
  SB -- ${q(l.serverToServer)} --> GW
  W -- ${q(l.sessionToken)} --> GW
  M --> GW
  S --> GW
  GW --> IM --> DATA
  PR -. ${q(l.scrape)} .-> IM
  IM -- ${q(l.outbound)} --> P`;
}

/** Sequence diagram text cannot contain ";" or "#" safely, so labels avoid them. */
const s = (text: string) => text.replace(/[;#]/g, " ");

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
  SB->>IM: POST requester-sessions<br/>Bearer tenant secret
  IM->>DB: ${s(l.upsert)}
  IM-->>SB: token, expires_at
  SB-->>U: token, supportUrl
  U->>IM: ${s(l.open)}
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
  SB->>IM: POST requester-sessions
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
  flows: string; webTitle: string; mobileTitle: string; flowsNote: string;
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
    zones: "网络分区", zonesText: "所有调用都由平台和客户端发往 IM。IM 从不回调集成方，所以平台无需为 IM 开放入站规则。",
    exposure: "哪些公开、哪些在内网", exposureHead: ["地址或服务", "暴露范围", "凭证"],
    exposureRows: [
      ["/、/console.html、/help.html", "公网", "无"],
      ["/v1/*", "公网", "会话令牌"],
      ["/v1/tenants/{slug}/requester-sessions、/revoke", "公网路由，仅服务端调用", "租户密钥"],
      ["/v1/tenants/{slug}/guest-sessions", "公网，每来源每分钟 30 次", "无"],
      ["/connection/websocket", "公网，须同源", "会话令牌"],
      ["/docs、/openapi.json、/openapi.yaml", "公网，IM_API_DOCS=off 可关闭", "无"],
      ["/metrics（IM_METRICS_ADDR）", "仅内网，网关不代理", "网络策略"],
      ["Go 8080 端口、MySQL、Redis、存储桶", "仅内网", "账号密码，RDS 走 TLS"],
    ],
    never: "租户密钥只在 Spring Boot 服务端使用，绝不下发到浏览器、应用或日志。",
    flows: "端到端链路", webTitle: "顾客从 Web 或 H5 咨询", mobileTitle: "带推送的移动应用",
    flowsNote: "商家成员咨询平台时流程相同，只是租户为平台、kind 为 merchant，并由平台先校验成员代表店铺的权限。",
    deploy: "部署架构", deployTitle: "生产部署",
    deployItems: [
      "副本无状态：实时扇出经 Redis，跨副本事件经 MySQL outbox，可以随意增减副本。",
      "每次发布前先运行迁移任务；存在未执行的迁移时副本不会启动。",
      "在入口终止 HTTPS，为 WebSocket 保留 Host 和 Origin，并把 IM_TRUSTED_PROXY_CIDRS 设为网关网段。",
      "Spring Boot 通过公网 HTTPS 域名或 VPC 对等连接访问同一个网关，都在 TLS 上携带租户密钥。",
    ],
    security: "安全", securityHead: ["方面", "措施"],
    securityRows: [
      ["租户密钥", "每个租户至少 32 个随机字符，存放在平台密钥管理中。密钥在启动时读取：轮换时先更新所有副本并滚动重启，再更新平台，两步之间会返回 401。"],
      ["访客身份", "IM 信任平台给出的租户、kind、subject 和 shop，因此平台必须先认证用户并校验店铺成员关系。"],
      ["会话令牌", "有效期 1 小时；退出或停用时撤销，同时断开所有副本上的连接。"],
      ["队列绑定", "绑定 queue_id 的令牌不能在其他队列创建会话；require_routed_requesters 强制所有会话经过平台。"],
      ["实时通道", "订阅由服务端决定；发布只有 {type: sync}，正文不经过消息代理；WebSocket 要求同源。"],
      ["租户隔离", "每条查询按 tenant_id 限定；坐席只看本租户本队列，访客只看自己的会话。"],
      ["推送", "通知只带新消息键、会话 ID 和序号，不含正文。"],
      ["传输", "入口 HTTPS；RDS 使用 TLS 1.2+ 并校验证书；Redis 可选 TLS。"],
    ],
    performance: "性能", performanceHead: ["链路", "开销与建议"],
    performanceRows: [
      ["会话交换", "一次 upsert 加一次插入。在平台缓存令牌到过期前几分钟，不要每次打开页面都换。"],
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
      ["租户密钥错误", "会话交换返回 401", "修正配置并对 401 告警"],
    ],
    more: "完整说明见仓库中的 ",
  },
  "en-US": {
    title: "Integration architecture",
    intro: "How every client reaches 7link-IM through your backend, what is public and what is private, and deployment, security and performance.",
    zones: "Network zones", zonesText: "All calls go from the platform and the clients to IM. IM never calls the integrator, so the platform needs no inbound rule for IM.",
    exposure: "What is public and what is private", exposureHead: ["Endpoint or service", "Exposure", "Credential"],
    exposureRows: [
      ["/, /console.html, /help.html", "Public", "None"],
      ["/v1/*", "Public", "Session token"],
      ["/v1/tenants/{slug}/requester-sessions, /revoke", "Public route, server-to-server only", "Tenant secret"],
      ["/v1/tenants/{slug}/guest-sessions", "Public, 30 per minute per source", "None"],
      ["/connection/websocket", "Public, same origin", "Session token"],
      ["/docs, /openapi.json, /openapi.yaml", "Public; IM_API_DOCS=off turns off", "None"],
      ["/metrics (IM_METRICS_ADDR)", "Private only, not proxied", "Network policy"],
      ["Go port 8080, MySQL, Redis, bucket", "Private only", "Credentials, TLS for RDS"],
    ],
    never: "The tenant secret stays in the Spring Boot backend. Never send it to a browser, an app or a log.",
    flows: "End-to-end flows", webTitle: "Customer asks from Web or H5", mobileTitle: "Mobile app with push",
    flowsNote: "A merchant member asking the platform follows the same flow with the platform tenant and kind merchant, after the platform checks that the member may represent the shop.",
    deploy: "Deployment architecture", deployTitle: "Production deployment",
    deployItems: [
      "Replicas are stateless: realtime fan-out goes through Redis and cross-replica events through the MySQL outbox, so replicas can be added or removed freely.",
      "Run the migrate job before each release; a pending migration stops replicas from starting.",
      "Terminate HTTPS at the ingress, preserve Host and Origin for WebSockets, and set IM_TRUSTED_PROXY_CIDRS to the gateway range.",
      "Spring Boot reaches the same gateway over the public HTTPS name or VPC peering; either way the tenant secret travels over TLS.",
    ],
    security: "Security", securityHead: ["Area", "Measure"],
    securityRows: [
      ["Tenant secret", "At least 32 random characters per tenant, kept in the platform's secret manager. It is read at start-up: rotate with a rolling restart of every replica, then update the platform; expect 401s in between."],
      ["Requester identity", "IM trusts the tenant, kind, subject and shop the platform sends, so the platform authenticates the user and checks shop membership first."],
      ["Session tokens", "Valid for one hour. Revoke on sign-out or suspension, which also disconnects sockets on every replica."],
      ["Queue binding", "A token bound to queue_id cannot create conversations in another queue. require_routed_requesters forces every conversation through the platform."],
      ["Realtime", "The server decides subscriptions. Publications carry only {type: sync}, so message text never crosses the broker. The WebSocket requires the same origin."],
      ["Tenant isolation", "Every query is scoped by tenant_id. Agents see their tenant and queues; requesters see only their own conversations."],
      ["Push", "Notifications carry the new-message key, conversation ID and sequence, never text."],
      ["Transport", "HTTPS at the ingress; TLS 1.2+ with certificate checks to RDS; optional TLS to Redis."],
    ],
    performance: "Performance", performanceHead: ["Path", "Cost and advice"],
    performanceRows: [
      ["Session exchange", "One upsert and one insert. Cache the token in the platform until a few minutes before it expires."],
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
      ["Wrong tenant secret", "Session exchange returns 401", "Fix configuration; alert on 401"],
    ],
    more: "The full text is in the repository at ",
  },
  "ms-MY": {
    title: "Seni bina integrasi",
    intro: "Cara setiap klien sampai ke 7link-IM melalui backend anda, apa yang awam dan apa yang peribadi, serta penempatan, keselamatan dan prestasi.",
    zones: "Zon rangkaian", zonesText: "Semua panggilan pergi daripada platform dan klien ke IM. IM tidak pernah memanggil pengintegrasi, jadi platform tidak memerlukan peraturan masuk untuk IM.",
    exposure: "Apa yang awam dan apa yang peribadi", exposureHead: ["Titik akhir atau perkhidmatan", "Pendedahan", "Kelayakan"],
    exposureRows: [
      ["/, /console.html, /help.html", "Awam", "Tiada"],
      ["/v1/*", "Awam", "Token sesi"],
      ["/v1/tenants/{slug}/requester-sessions, /revoke", "Laluan awam, pelayan ke pelayan sahaja", "Rahsia penyewa"],
      ["/v1/tenants/{slug}/guest-sessions", "Awam, 30 seminit bagi setiap sumber", "Tiada"],
      ["/connection/websocket", "Awam, asal yang sama", "Token sesi"],
      ["/docs, /openapi.json, /openapi.yaml", "Awam; IM_API_DOCS=off mematikannya", "Tiada"],
      ["/metrics (IM_METRICS_ADDR)", "Peribadi sahaja, tidak diproksi", "Dasar rangkaian"],
      ["Port Go 8080, MySQL, Redis, baldi", "Peribadi sahaja", "Kelayakan, TLS untuk RDS"],
    ],
    never: "Rahsia penyewa kekal dalam backend Spring Boot. Jangan sekali-kali hantar kepada pelayar, aplikasi atau log.",
    flows: "Aliran hujung ke hujung", webTitle: "Pelanggan bertanya dari Web atau H5", mobileTitle: "Aplikasi mudah alih dengan pemberitahuan",
    flowsNote: "Ahli peniaga yang bertanya kepada platform mengikut aliran yang sama dengan penyewa platform dan kind merchant, selepas platform menyemak bahawa ahli itu boleh mewakili kedai.",
    deploy: "Seni bina penempatan", deployTitle: "Penempatan pengeluaran",
    deployItems: [
      "Replika tanpa keadaan: penyebaran masa nyata melalui Redis dan peristiwa antara replika melalui outbox MySQL, jadi replika boleh ditambah atau dibuang dengan bebas.",
      "Jalankan tugas migrasi sebelum setiap keluaran; migrasi tertunggak menghalang replika daripada bermula.",
      "Tamatkan HTTPS di pintu masuk, kekalkan Host dan Origin untuk WebSocket, dan tetapkan IM_TRUSTED_PROXY_CIDRS kepada julat get laluan.",
      "Spring Boot mencapai get laluan yang sama melalui nama HTTPS awam atau VPC peering; rahsia penyewa sentiasa melalui TLS.",
    ],
    security: "Keselamatan", securityHead: ["Bidang", "Langkah"],
    securityRows: [
      ["Rahsia penyewa", "Sekurang-kurangnya 32 aksara rawak bagi setiap penyewa, disimpan dalam pengurus rahsia platform. Ia dibaca semasa permulaan: putar dengan mula semula berperingkat setiap replika, kemudian kemas kini platform; jangkakan 401 di antaranya."],
      ["Identiti peminta", "IM mempercayai penyewa, kind, subject dan shop yang dihantar platform, jadi platform mesti mengesahkan pengguna dan keahlian kedai dahulu."],
      ["Token sesi", "Sah selama satu jam. Batalkan semasa log keluar atau penggantungan, yang turut memutuskan soket pada setiap replika."],
      ["Pengikatan giliran", "Token yang terikat pada queue_id tidak boleh membuka perbualan dalam giliran lain. require_routed_requesters memaksa semua perbualan melalui platform."],
      ["Masa nyata", "Pelayan menentukan langganan. Penerbitan hanya membawa {type: sync}, jadi teks mesej tidak melalui broker. WebSocket memerlukan asal yang sama."],
      ["Pengasingan penyewa", "Setiap pertanyaan diskop oleh tenant_id. Ejen melihat penyewa dan giliran mereka; peminta hanya melihat perbualan sendiri."],
      ["Pemberitahuan", "Pemberitahuan membawa kunci mesej baharu, ID perbualan dan jujukan, tidak pernah teks."],
      ["Pengangkutan", "HTTPS di pintu masuk; TLS 1.2+ dengan semakan sijil ke RDS; TLS pilihan ke Redis."],
    ],
    performance: "Prestasi", performanceHead: ["Laluan", "Kos dan nasihat"],
    performanceRows: [
      ["Pertukaran sesi", "Satu upsert dan satu sisipan. Cache token dalam platform hingga beberapa minit sebelum tamat."],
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
      ["Rahsia penyewa salah", "Pertukaran sesi memulangkan 401", "Betulkan konfigurasi; beri amaran pada 401"],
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
