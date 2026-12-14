import type { ConsoleRoute } from "../routes";
import { APIError } from "../sdk";

export type Locale = "zh-CN" | "en-US" | "ms-MY";
export const locales: [Locale, string][] = [["zh-CN", "简体中文"], ["en-US", "English"], ["ms-MY", "Bahasa Melayu"]];

const en = {
  trendsTitle: "Trends", rangeLabel: "Time range", range1h: "1 hour", range6h: "6 hours", range24h: "24 hours",
  chartConversations: "Conversations", chartConversationsNow: "{waiting} waiting · {active} active", connectedAgents: "Connected agents",
  chartMessages: "Messages", lineSummary: "Now {current}, peak {peak}", notSampled: "not sampled",
  trendsUnavailable: "Trends are unavailable: they need Redis. Live figures above still update.",
  trendsGaps: "Gaps mark minutes that no replica sampled, such as before the first sample or while the service was down.",
  alarmsTitle: "Alarms", alarmsNone: "No alarms. Queues, agents and realtime look healthy.",
  levelCritical: "Critical", levelWarning: "Warning", levelInfo: "Info",
  alarmNoAgents: "{count} waiting, but no agent is accepting conversations", alarmOldestWait: "The oldest wait is {time}, over 5 minutes",
  alarmBreaches: "{count} first-response breaches in the last 24 hours", alarmBreachesOne: "{count} first-response breach in the last 24 hours", alarmLoad: "Agent load is {rate}; new conversations may wait",
  alarmAbandon: "{rate} of closed conversations in 24 hours were abandoned in the queue", alarmDependency: "{name} is down",
  alarmOutbox: "Realtime outbox has {count} pending, the oldest {time} old", alarmGeoip: "GeoIP feed {feed} is not loaded", alarmUnattended: "{count} organizations have customers waiting and no agent connected: {tenants}", alarmUnattendedOne: "{count} organization has customers waiting and no agent connected: {tenants}",
  title: "Operations console", skip: "Skip to content", timeZone: "Time zone", language: "Language", menu: "Menu", closeMenu: "Close menu",
  signInTitle: "Staff sign-in", signInHelp: "Sign in with an administrator account of your organization.",
  setupTitle: "Set up 7link", setupHelp: "No administrator exists yet. Create your organization and its first administrator. It can be used only once.",
  orgName: "Organization name", orgSlug: "Organization ID", orgSlugHint: "Lowercase letters, digits and hyphens; used to sign in.", passwordHint: "At least 12 characters.", setupSubmit: "Create administrator",
  setupCodeWrong: "The setup code does not match. Copy it again from the server log.", setupCode: "Setup code", setupCodeHint: "Printed in the server log at start-up, after \"setup_code\".",
  tenant: "Organization", login: "Account", password: "Password", signIn: "Sign in", signOut: "Sign out", help: "Help center",
  signInFailed: "Sign-in failed. Check the organization, account and password.", sessionExpired: "Your session has ended. Sign in again.",
  operator: "Platform operator", tenantAdmin: "Organization administrator",
  navLive: "Live dashboard", navOverview: "Platform overview", navSettings: "Runtime settings", navHistory: "Change history",
  notFound: "Page not found", notFoundBody: "The address may be wrong, or the page no longer exists.", notFoundHome: "Go to the live dashboard",
  noAccess: "No access", noAccessBody: "The operations console is available to administrators only. Ask an administrator of your organization for access.",
  loading: "Loading…", loadFailed: "Loading failed.", retry: "Try again", updatedAt: "Updated {time}",
  staleSince: "Showing data from {time}. Updates have failed since then; retrying every 5 seconds.",
  realtimeUnavailable: "Realtime unavailable: online users and message rates need Redis.",
  partial: "Partial: some replicas did not answer, so user counts may be low.",
  pickTenant: "Organization shown", defaultQueue: "Organization default",
  historyLead: "Every change to a runtime setting, with who made it and why.", historyCount: "{count} changes loaded", historyCountOne: "{count} change loaded", allSettings: "All settings", filterSetting: "Setting", searchHistory: "Search operator or reason", noMatches: "No changes match the filter.", today: "Today", yesterday: "Yesterday", actionSet: "set", actionChange: "changed", actionReset: "reset", kindSet: "Set", kindChange: "Changed", kindReset: "Reset", resetTarget: "Environment value or default", secretUpdated: "Updated, hidden", garbled: "Contains unreadable characters", before: "Before", after: "After",
  "setting:realtime.max_user_connections": "Connections per user", "setting:realtime.command_rate": "Commands per second per connection", "setting:realtime.command_burst": "Command burst per connection", "setting:realtime.handshakes_per_minute": "Handshakes per minute per address", "setting:visitor.ip_capture": "Record visitor IP and location", "setting:geoip.sources": "GeoIP download sources", "setting:geoip.update_interval": "GeoIP update interval", "setting:geoip.maxmind_account_id": "MaxMind account ID", "setting:geoip.maxmind_license_key": "MaxMind license key", "setting:geoip.ip2location_token": "IP2Location download token", "setting:geoip.url.geolite2": "GeoLite2 mirror URL", "setting:geoip.url.ip2location": "IP2Location mirror URL", "setting:geoip.url.dbip": "DB-IP mirror URL", "setting:geoip.url.ip2region_v4": "ip2region IPv4 mirror URL", "setting:geoip.url.ip2region_v6": "ip2region IPv6 mirror URL", "setting:metrics.tenant_labels": "Per-organization connection metrics", allTenants: "All organizations", ownTenant: "Own organization",
  conversations: "Conversations", waiting: "Waiting", active: "Active", oldestWait: "Oldest wait", averageWait: "Average wait",
  averageActive: "Average active age", last24h: "Last 24 hours", opened: "Opened", closed: "Closed",
  averageDuration: "Average duration", averageFirstResponse: "Average first response", breaches: "First-response breaches",
  agents: "Agents", enabled: "Enabled", connected: "Connected", accepting: "Accepting", load: "Load",
  loadDetail: "{active} of {capacity} slots", queues: "Queues", queue: "Queue", noQueues: "No queues have open conversations.",
  agent: "Agent", capacity: "Capacity", yes: "Yes", no: "No", noAgents: "No enabled agents.",
  noConversations: "No conversations yet.", allTenantsLists: "Queue and agent lists are shown for a single organization.",
  users: "Users", connections: "Connections", online: "Online users", roleAgents: "Agents", roleCustomers: "Customers",
  roleMerchants: "Merchant members", roleGuests: "Guests",
  navQueues: "Queue settings", guestAccess: "Anonymous visitors", guestOpen: "Let visitors chat without signing in", guestOpenHint: "Customers signed in through the platform can always chat. Turn this on only for pre-sales or public enquiries; anonymous chats are limited per visitor and per network.", queuesLead: "When the bot offers to take a message, when a wait is closed because the customer left, and what the bot says. The organization default covers every queue; a queue changes only what it fills in. Empty fields use the system default.", abandonMinutes: "Close when the customer has been offline for", messageMinutes: "Offer to leave a message after waiting", botSetting: "Bot replies", welcomeText: "Welcome", offlineText: "When no agent is available", repliesText: "Automatic replies", repliesOwn: "Own wording: {languages}", repliesInherited: "Inherited", repliesHint: "Each visitor gets the reply in the language their conversation started in; other languages use English. An empty language uses the grey text.", inherit: "Default: {value}", minutesValue: "{n} min", zeroOff: "Minutes, 0 to 1440. 0 turns it off.", defaultChoice: "Default", queueColumn: "Queue", abandoned: "Abandoned", abandonRate: "{rate} of closed conversations", leftMessages: "{count} left a message", group_queue: "Queue and bot", "setting:queue.abandon_minutes": "Close waits after the customer is offline (minutes)", "setting:queue.message_minutes": "Offer leave-message after waiting (minutes)", "setting:queue.bot": "Bot replies while waiting", "setting:queue.welcome.zh-CN": "Welcome in Chinese (empty uses the built-in text)", "setting:queue.welcome.en-US": "Welcome in English (empty uses the built-in text)", "setting:queue.welcome.ms-MY": "Welcome in Malay (empty uses the built-in text)", "setting:queue.offline.zh-CN": "No agent available, in Chinese (empty uses the built-in text)", "setting:queue.offline.en-US": "No agent available, in English (empty uses the built-in text)", "setting:queue.offline.ms-MY": "No agent available, in Malay (empty uses the built-in text)", group_archive: "Message storage", "setting:archive.hot_days": "Move closed conversations to the archive after (days, 7 to 3650)", "setting:archive.retention_months": "Delete closed conversations after (months, 0 keeps them forever)", "setting:archive.client_ip_days": "Clear visitor IP addresses after (days, 0 keeps them)", group_notify: "Notification records", "setting:notify.record_days": "Keep platform notification records for (days, 0 keeps them forever)", "setting:notify.im_record_days": "Keep message and call push records for (days, 0 keeps them forever)", "setting:notify.audit_days": "Keep the notification audit trail for (days, 0 keeps it forever)", "setting:notify.inbox_days": "Keep in-app inbox items for (days, 0 keeps them forever)", "setting:notify.usage_days": "Keep daily notification usage for (days, 0 keeps it forever)", "setting:notify.address_hourly": "Messages per phone number or email address per hour, across organizations (1 to 1000)",
  searchQueues: "Search queue names", queueFilter: "Show", filterAll: "All", filterCustomized: "Customized", usesDefault: "Uses the organization default", defaultLead: "Applies to conversations without a queue and to every setting a queue leaves empty.", noQueuesYet: "No queues yet. Queues appear here when the platform or an administrator creates them.", noQueueMatches: "No queue names contain “{q}”.", noCustomized: "No queue overrides the organization default.", noCustomizedMatches: "No customized queue names contain “{q}”.", queuesShown: "{count} queues shown", queuesShownOne: "{count} queue shown", editQueue: "Edit {name}", close: "Close", sumMessage: "Leave-message offer: {value}", sumAbandon: "Close when offline: {value}", sumBot: "Bot: {value}", sumReplies: "Replies: {languages}", liveQueuesTruncated: "Showing the 50 busiest queues.",
  tenantSearch: "Search slugs or names", tenantNone: "No matching organizations", tenantMore: "Load more", tenantSlug: "Show “{slug}”",
  messages: "Messages", liveNow: "Live", agentsOnline: "Agents accepting", connectedCount: "{count} connected", rolesTitle: "Online users by role", conversationTimes: "Waiting and handling", perSecond: "Messages per second", perSecondDetail: "Average of the last 10 seconds",
  last60m: "Per minute, last 60 minutes", last24hSeries: "Per hour, last 24 hours",
  chartSummary: "{total} messages in total; peak {peak} at {time}.", chartSummaryOne: "{total} message in total; peak {peak} at {time}.", chartEmpty: "No messages in this period.",
  showData: "Show data table", time: "Time", count: "Messages",
  totals: "Totals", tenants: "Organizations", messagesLastHour: "Messages last hour", agentsConnected: "Agents connected",
  filterSlug: "Filter by slug prefix", filter: "Filter", clearFilter: "Clear", noTenants: "No organizations match.",
  replicas: "Replicas", replica: "Replica", noReplicas: "No replicas answered.",
  dependencies: "Dependencies", up: "Up", down: "Down", outbox: "Outbox", pending: "Pending", oldest: "Oldest",
  geoip: "GeoIP feeds", feed: "Feed", kind: "Kind", loaded: "Loaded", notLoaded: "Not loaded", updated: "Updated",
  checked: "Checked", never: "Never", noFeeds: "No GeoIP feeds are configured.",
  settingsHelp: "Changes apply to every replica within 5 seconds. Console values override environment values.",
  source_console: "Console", source_environment: "Environment", source_default: "Default",
  group_realtime: "Realtime", group_visitor: "Visitors", group_geoip: "GeoIP", group_metrics: "Metrics",
  limits: "Limits", configured: "Configured", notConfigured: "Not configured", empty: "(empty)", on: "On", off: "Off",
  edit: "Edit", cancel: "Cancel", save: "Save", reset: "Reset", value: "New value", reason: "Reason",
  reasonHelp: "1–200 characters. Recorded in the change history.", reasonInvalid: "Enter a reason of 1–200 characters without control characters.",
  secretHelp: "Write-only. The current value is never shown.", secretRequired: "Enter the new secret value.",
  durationHelp: "Go duration such as 24h or 90m.", urlHelp: "An http or https address, or empty.",
  length: "Length {range}",
  confirmSave: "Apply this value on every replica?", confirmReset: "Remove the console value? The environment value or default applies again.",
  confirm: "Confirm", back: "Back", saving: "Saving…", saved: "Saved.", resetDone: "Console value removed.",
  conflict: "Someone changed this setting meanwhile. The current value was reloaded and your input kept; review it and save again.",
  secretLocked: "Secrets cannot be edited until IM_SETTINGS_KEY is set on the server.",
  notEditable: "This setting cannot be edited here.", noReset: "No console value to reset.",
  noSettings: "No runtime settings are available.",
  setting: "Setting", oldValue: "Old value", newValue: "New value", changedBy: "Changed by", changedAt: "Time",
  unset: "(unset)", more: "Load more", noChanges: "No changes have been recorded.",
  navNotifications: "Notifications", notificationsLead: "Business notifications sent through the platform, every delivery and its provider attempts, the audit trail of devices, categories and preferences, daily usage by channel and provider, and the sending policy. Records are kept for the days set in the runtime settings.",
  recordTabs: "Record type", tabBusiness: "Business notifications", tabDeliveries: "Deliveries", tabAudit: "Audit", tabUsage: "Usage",
  filterFrom: "From", filterTo: "To", daysHint: "Days in {zone}, both included.", filterCategory: "Category", categoryPlaceholder: "Category key, such as order.shipped",
  filterState: "State", filterChannel: "Channel", filterSource: "Source", filterEntity: "Entity", anyValue: "All", applyFilters: "Apply", clearFilters: "Clear filters",
  rangeInvalid: "The start date must be on or before the end date.", recordsShown: "{count} records loaded", recordsShownOne: "{count} record loaded",
  noNotifications: "No business notifications have been sent yet.", noDeliveries: "No deliveries have been recorded yet.", noAudit: "No audit events have been recorded yet.", noRecordMatches: "No records match these filters.",
  colTime: "Time", colOrganization: "Organization", colCategory: "Category", colClientRef: "Client reference", colApp: "App", colPriority: "Priority", colTargets: "Targets", colDeliveries: "Deliveries",
  colSource: "Source", colChannel: "Channel", colEndpoint: "Endpoint", colState: "State", colReason: "Reason", colAttempts: "Attempts", colFinished: "Finished",
  colEntity: "Entity", colKey: "Key", colAction: "Action", colBy: "By", colClientIP: "Client IP", colChanges: "Changes", showChanges: "Show",
  openNotification: "Open notification {id}", openDelivery: "Open delivery {id}", notificationTitle: "Notification {id}", deliveryTitle: "Delivery {id}",
  fieldID: "ID", fieldKind: "Kind", fieldCreated: "Created", fieldExpires: "Expires", fieldCanceled: "Canceled", fieldNotification: "Notification", fieldConversation: "Conversation", fieldSequence: "Message sequence", fieldCall: "Call", fieldPerson: "Person", fieldInstallation: "Installation",
  countsTitle: "Deliveries by state", noCounts: "No deliveries yet.", targetsTitle: "Targets", noTargets: "No targets.", targetUnknown: "Unknown to IM; nothing was sent", targetStaff: "Staff", targetOrg: "Shop {org}", noTargetDeliveries: "No deliveries",
  attemptsTitle: "Provider attempts", noAttempts: "No provider attempts yet.", colAttempt: "Attempt", colStarted: "Started", colDuration: "Duration", colOutcome: "Outcome", colHTTP: "HTTP status", durationMs: "{ms} ms",
  bySystem: "System", platformAssertion: "Platform assertion", recordMissing: "This record does not exist in the organization shown, or it is no longer kept.",
  state_queued: "Queued", state_accepted: "Accepted", state_delivered: "Delivered", state_rejected: "Rejected", state_invalid_endpoint: "Invalid endpoint", state_expired: "Expired", state_skipped: "Skipped", state_canceled: "Canceled", state_retry: "Will retry",
  channel_apns: "APNs", channel_pushkit: "PushKit (VoIP)", channel_fcm: "FCM", channel_sms: "SMS", channel_email: "Email", channel_whatsapp: "WhatsApp", channel_inbox: "In-app inbox",
  dsource_im_message: "IM message", dsource_im_call: "IM call", dsource_business: "Business notification",
  asource_platform: "Platform", asource_user: "User", asource_console: "Console", asource_worker: "Delivery worker", asource_migration: "Migration",
  entity_device: "Device", entity_category: "Category", entity_preference: "Preference", entity_notification: "Notification", entity_contact: "Contact", entity_template: "Template", entity_suppression: "Suppression", entity_policy: "Policy", entity_topic: "Topic",
  usageDaysHint: "UTC days, both included. Without dates: the last 30 days. At most 400 days.", rangeTooLong: "The range can cover at most 400 days.",
  noUsage: "Nothing was sent in these days.", usageTotalsTitle: "Totals by channel and provider", usageDailyTitle: "By day",
  usageTruncated: "Only the newest {count} rows are shown. Narrow the dates or choose a channel.",
  colDay: "Day (UTC)", colProvider: "Provider", colRegion: "Dialing prefix", colAccepted: "Accepted", colDelivered: "Delivered", colFailed: "Failed", colSegments: "SMS parts",
  colRoute: "Routing", targetShort: "Target {n}", segmentsCount: "{count} SMS parts", segmentsCountOne: "{count} SMS part", fieldTarget: "Target", targetPosition: "No. {n} in the notification", fieldStep: "Step", stepPrimary: "Notification channels", stepFallback: "Fallback {n}",
  notificationDeliveries: "All deliveries of this notification", targetDeliveries: "Deliveries to this person",
  filterNotification: "Notification {id}", filterPerson: "Person {id}", removeFilter: "Remove filter {name}",
  kind_transactional: "Transactional", kind_marketing: "Marketing", priority_normal: "Normal", priority_high: "High",
  tabPolicy: "Policy", policyTitle: "Sending policy", colSetting: "Setting", colEffective: "Effective value", colPolicySource: "Source",
  policyOwnSource: "This organization", policyDefaultSource: "Platform default",
  policyNote: "Your business server sets the policy with notify.policy assertions; the console only shows it. A value the organization leaves empty comes from the platform default, and an empty default means no limit.",
  policyHelp: "How to set a policy", policyChooseOrg: "Choose an organization to see its sending policy.",
  policyNoOwn: "This organization has no policy of its own. Every value comes from the platform default.",
  policyMissing: "This organization does not exist, or you cannot see it.",
  policyQuiet: "Quiet hours", policyQuietHint: "Marketing notifications wait until quiet hours end in the person's time zone. Transactional ones ignore them.",
  policyZone: "Time zone", policyZoneHint: "For people whose device gave no time zone.",
  policyMarketing: "Marketing per person per UTC day: {channel}", channel_push: "Push",
  policySMS: "SMS per organization per UTC day", policyRate: "Platform sends per minute",
  noLimit: "No limit", policyNoQuiet: "None", policyNoZone: "Not set (UTC)", nextDay: "(next day)",
};
export type Key = keyof typeof en;

const zh: Record<Key, string> = {
  trendsTitle: "监控趋势", rangeLabel: "时间范围", range1h: "1 小时", range6h: "6 小时", range24h: "24 小时",
  chartConversations: "会话", chartConversationsNow: "排队 {waiting} · 处理中 {active}", connectedAgents: "在线坐席",
  chartMessages: "消息量", lineSummary: "当前 {current}，峰值 {peak}", notSampled: "未采样",
  trendsUnavailable: "趋势数据不可用：需要 Redis。上方实时数据仍会更新。",
  trendsGaps: "空白表示该时段没有副本采样，例如首次采样之前或服务停机期间。",
  alarmsTitle: "告警", alarmsNone: "暂无告警，排队、坐席和实时服务运行正常。",
  levelCritical: "严重", levelWarning: "警告", levelInfo: "提示",
  alarmNoAgents: "{count} 位客户在排队，但没有坐席在接待", alarmOldestWait: "最长等待已达 {time}，超过 5 分钟",
  alarmBreaches: "最近 24 小时有 {count} 次首次响应超时", alarmBreachesOne: "最近 24 小时有 {count} 次首次响应超时", alarmLoad: "坐席负载 {rate}，新会话可能需要等待",
  alarmAbandon: "最近 24 小时已关闭会话中有 {rate} 是客户放弃排队", alarmDependency: "{name} 不可用",
  alarmOutbox: "实时发件箱积压 {count} 条，最早的已等待 {time}", alarmGeoip: "GeoIP 数据源 {feed} 未加载", alarmUnattended: "{count} 个组织有客户排队但没有坐席在线：{tenants}", alarmUnattendedOne: "{count} 个组织有客户排队但没有坐席在线：{tenants}",
  title: "运营控制台", skip: "跳到主要内容", timeZone: "时区", language: "语言", menu: "菜单", closeMenu: "关闭菜单",
  signInTitle: "员工登录", signInHelp: "请使用所在组织的管理员账号登录。",
  setupTitle: "初始化 7link", setupHelp: "系统还没有管理员。请创建您的组织和第一位管理员。此表单只能使用一次。",
  orgName: "组织名称", orgSlug: "组织标识", orgSlugHint: "小写字母、数字和连字符，登录时使用。", passwordHint: "至少 12 个字符。", setupSubmit: "创建管理员",
  setupCodeWrong: "初始化码不正确，请从服务器日志重新复制。", setupCode: "初始化码", setupCodeHint: "服务启动时打印在日志中，位于 \"setup_code\" 之后。",
  tenant: "组织标识", login: "账号", password: "密码", signIn: "登录", signOut: "退出登录", help: "帮助中心",
  signInFailed: "登录失败，请检查组织、账号和密码。", sessionExpired: "会话已结束，请重新登录。",
  operator: "平台运营", tenantAdmin: "组织管理员",
  navLive: "实时看板", navOverview: "平台总览", navSettings: "运行时设置", navHistory: "变更记录",
  notFound: "找不到这个页面", notFoundBody: "地址可能有误，或这个页面已经不存在。", notFoundHome: "前往实时看板",
  noAccess: "无权访问", noAccessBody: "运营控制台仅向管理员开放。请联系所在组织的管理员。",
  loading: "加载中…", loadFailed: "加载失败。", retry: "重试", updatedAt: "更新于 {time}",
  staleSince: "当前显示 {time} 的数据，此后更新失败，每 5 秒重试。",
  realtimeUnavailable: "实时数据不可用：在线用户和消息速率需要 Redis。",
  partial: "部分数据：有副本未响应，用户数可能偏低。",
  pickTenant: "显示的组织", defaultQueue: "本组织默认",
  historyLead: "运行时设置的每一次修改，以及修改人和原因。", historyCount: "已加载 {count} 条", historyCountOne: "已加载 {count} 条", allSettings: "全部设置", filterSetting: "设置项", searchHistory: "搜索修改人或原因", noMatches: "没有符合筛选条件的记录。", today: "今天", yesterday: "昨天", actionSet: "首次设置了", actionChange: "修改了", actionReset: "恢复了", kindSet: "新设置", kindChange: "修改", kindReset: "恢复默认", resetTarget: "环境变量或默认值", secretUpdated: "已更新（已隐藏）", garbled: "含无法识别的字符", before: "原值", after: "新值",
  "setting:realtime.max_user_connections": "每个用户的最大连接数", "setting:realtime.command_rate": "每个连接每秒命令数", "setting:realtime.command_burst": "每个连接的命令突发上限", "setting:realtime.handshakes_per_minute": "每个地址每分钟握手次数", "setting:visitor.ip_capture": "记录访客 IP 和位置", "setting:geoip.sources": "GeoIP 下载数据源", "setting:geoip.update_interval": "GeoIP 更新间隔", "setting:geoip.maxmind_account_id": "MaxMind 账号 ID", "setting:geoip.maxmind_license_key": "MaxMind 许可证密钥", "setting:geoip.ip2location_token": "IP2Location 下载令牌", "setting:geoip.url.geolite2": "GeoLite2 镜像地址", "setting:geoip.url.ip2location": "IP2Location 镜像地址", "setting:geoip.url.dbip": "DB-IP 镜像地址", "setting:geoip.url.ip2region_v4": "ip2region IPv4 镜像地址", "setting:geoip.url.ip2region_v6": "ip2region IPv6 镜像地址", "setting:metrics.tenant_labels": "按组织统计连接指标", allTenants: "全部组织", ownTenant: "本组织",
  conversations: "会话", waiting: "排队中", active: "处理中", oldestWait: "最长等待", averageWait: "平均等待",
  averageActive: "处理中平均时长", last24h: "最近 24 小时", opened: "新建", closed: "已关闭",
  averageDuration: "平均时长", averageFirstResponse: "平均首次响应", breaches: "首次响应超时",
  agents: "坐席", enabled: "已启用", connected: "已连接", accepting: "接待中", load: "负载",
  loadDetail: "{capacity} 个容量中占用 {active} 个", queues: "队列", queue: "队列", noQueues: "没有队列有未结束的会话。",
  agent: "坐席", capacity: "容量", yes: "是", no: "否", noAgents: "没有已启用的坐席。",
  noConversations: "暂无会话。", allTenantsLists: "队列和坐席列表仅在选择单个组织时显示。",
  users: "用户", connections: "连接数", online: "在线用户", roleAgents: "坐席", roleCustomers: "客户",
  roleMerchants: "商家成员", roleGuests: "访客",
  navQueues: "排队设置", guestAccess: "匿名访客", guestOpen: "允许未登录的访客发起咨询", guestOpenHint: "通过平台登录的用户始终可以咨询。只在售前或公开咨询时打开；匿名会话按访客和网络限量。", queuesLead: "客户排队多久后机器人提示留言、客户离线多久后自动结束排队，以及机器人说什么。“本组织默认”对所有队列生效，队列只覆盖它自己填写的项；留空的项使用系统默认。", abandonMinutes: "客户离线多久后结束排队", messageMinutes: "排队多久后提示留言", botSetting: "机器人接待", welcomeText: "欢迎语", offlineText: "无人工客服在线时", repliesText: "自动回复", repliesOwn: "自定义：{languages}", repliesInherited: "沿用上级", repliesHint: "客户收到的是会话发起时语言对应的回复，其他语言按英文。某种语言留空时使用灰色显示的文字。", inherit: "默认：{value}", minutesValue: "{n} 分钟", zeroOff: "分钟，0 到 1440。填 0 表示关闭。", defaultChoice: "默认", queueColumn: "队列", abandoned: "客户放弃", abandonRate: "占已关闭会话 {rate}", leftMessages: "其中 {count} 条已留言", group_queue: "排队与机器人", "setting:queue.abandon_minutes": "客户离线多久后结束排队（分钟）", "setting:queue.message_minutes": "排队多久后提示留言（分钟）", "setting:queue.bot": "排队期间机器人接待", "setting:queue.welcome.zh-CN": "中文欢迎语（留空使用内置文案）", "setting:queue.welcome.en-US": "英文欢迎语（留空使用内置文案）", "setting:queue.welcome.ms-MY": "马来文欢迎语（留空使用内置文案）", "setting:queue.offline.zh-CN": "无人工客服在线时的中文提示（留空使用内置文案）", "setting:queue.offline.en-US": "无人工客服在线时的英文提示（留空使用内置文案）", "setting:queue.offline.ms-MY": "无人工客服在线时的马来文提示（留空使用内置文案）", group_archive: "消息存储", "setting:archive.hot_days": "会话关闭多少天后移入归档（7 到 3650 天）", "setting:archive.retention_months": "会话关闭多少个月后彻底删除（0 表示永久保留）", "setting:archive.client_ip_days": "访客 IP 地址保留多少天后清除（0 表示保留）", group_notify: "通知记录", "setting:notify.record_days": "平台通知记录保留天数（0 表示永久保留）", "setting:notify.im_record_days": "消息与来电推送记录保留天数（0 表示永久保留）", "setting:notify.audit_days": "通知审计日志保留天数（0 表示永久保留）", "setting:notify.inbox_days": "站内信保留天数（0 表示永久保留）", "setting:notify.usage_days": "通知每日用量保留天数（0 表示永久保留）", "setting:notify.address_hourly": "每个手机号或邮箱每小时最多发送条数，跨组织合计（1 到 1000）",
  searchQueues: "搜索队列名称", queueFilter: "显示", filterAll: "全部", filterCustomized: "已自定义", usesDefault: "沿用默认设置", defaultLead: "适用于没有队列的会话，以及各队列未填写的每一项。", noQueuesYet: "还没有队列。平台或管理员创建队列后会显示在这里。", noQueueMatches: "没有名称包含“{q}”的队列。", noCustomized: "没有队列自定义设置，都沿用本组织默认。", noCustomizedMatches: "没有名称包含“{q}”的已自定义队列。", queuesShown: "已显示 {count} 个队列", queuesShownOne: "已显示 {count} 个队列", editQueue: "编辑{name}", close: "关闭", sumMessage: "提示留言：{value}", sumAbandon: "离线结束：{value}", sumBot: "机器人：{value}", sumReplies: "自动回复：{languages}", liveQueuesTruncated: "仅显示最繁忙的 50 个队列。",
  tenantSearch: "搜索组织标识或名称", tenantNone: "没有匹配的组织", tenantMore: "加载更多", tenantSlug: "显示“{slug}”",
  messages: "消息", liveNow: "实时", agentsOnline: "接待中坐席", connectedCount: "已连接 {count}", rolesTitle: "在线用户角色分布", conversationTimes: "等待与处理", perSecond: "每秒消息数", perSecondDetail: "最近 10 秒的平均值",
  last60m: "每分钟，最近 60 分钟", last24hSeries: "每小时，最近 24 小时",
  chartSummary: "共 {total} 条消息；峰值 {peak} 条，出现在 {time}。", chartSummaryOne: "共 {total} 条消息；峰值 {peak} 条，出现在 {time}。", chartEmpty: "此期间没有消息。",
  showData: "显示数据表", time: "时间", count: "消息数",
  totals: "合计", tenants: "组织", messagesLastHour: "最近一小时消息", agentsConnected: "已连接坐席",
  filterSlug: "按标识前缀筛选", filter: "筛选", clearFilter: "清除", noTenants: "没有匹配的组织。",
  replicas: "副本", replica: "副本", noReplicas: "没有副本响应。",
  dependencies: "依赖服务", up: "正常", down: "故障", outbox: "发件箱", pending: "待处理", oldest: "最久",
  geoip: "GeoIP 数据源", feed: "数据源", kind: "类型", loaded: "已加载", notLoaded: "未加载", updated: "更新",
  checked: "检查", never: "从未", noFeeds: "未配置 GeoIP 数据源。",
  settingsHelp: "修改将在 5 秒内应用到所有副本。控制台的值优先于环境变量。",
  source_console: "控制台", source_environment: "环境变量", source_default: "默认值",
  group_realtime: "实时连接", group_visitor: "访客", group_geoip: "GeoIP", group_metrics: "监控指标",
  limits: "限制", configured: "已配置", notConfigured: "未配置", empty: "（空）", on: "开启", off: "关闭",
  edit: "编辑", cancel: "取消", save: "保存", reset: "重置", value: "新值", reason: "原因",
  reasonHelp: "1–200 个字符，会记录在变更记录中。", reasonInvalid: "请输入 1–200 个字符的原因，不能包含控制字符。",
  secretHelp: "只写字段，当前值不会显示。", secretRequired: "请输入新的密钥值。",
  durationHelp: "Go 时长格式，例如 24h 或 90m。", urlHelp: "http 或 https 地址，也可以留空。",
  length: "长度 {range}",
  confirmSave: "要在所有副本上应用此值吗？", confirmReset: "要移除控制台的值吗？将恢复使用环境变量或默认值。",
  confirm: "确认", back: "返回", saving: "保存中…", saved: "已保存。", resetDone: "已移除控制台的值。",
  conflict: "此设置已被他人修改。已重新加载当前值并保留了你的输入，请核对后再次保存。",
  secretLocked: "服务器未设置 IM_SETTINGS_KEY，暂时无法编辑密钥。",
  notEditable: "此设置不能在这里编辑。", noReset: "没有可重置的控制台值。",
  noSettings: "没有可用的运行时设置。",
  setting: "设置", oldValue: "原值", newValue: "新值", changedBy: "修改人", changedAt: "时间",
  unset: "（未设置）", more: "加载更多", noChanges: "暂无变更记录。",
  navNotifications: "通知记录", notificationsLead: "经平台发送的业务通知、每一次投递及其服务商尝试、设备、分类和偏好的审计记录，按渠道和服务商统计的每日用量，以及发送策略。记录的保留天数由运行时设置决定。",
  recordTabs: "记录类型", tabBusiness: "业务通知", tabDeliveries: "投递记录", tabAudit: "审计", tabUsage: "用量",
  filterFrom: "开始日期", filterTo: "结束日期", daysHint: "按 {zone} 的日期计算，包含首尾两天。", filterCategory: "分类", categoryPlaceholder: "分类键，例如 order.shipped",
  filterState: "状态", filterChannel: "渠道", filterSource: "来源", filterEntity: "对象", anyValue: "全部", applyFilters: "应用", clearFilters: "清除筛选",
  rangeInvalid: "开始日期不能晚于结束日期。", recordsShown: "已加载 {count} 条记录", recordsShownOne: "已加载 {count} 条记录",
  noNotifications: "尚未发送过业务通知。", noDeliveries: "尚无投递记录。", noAudit: "尚无审计记录。", noRecordMatches: "没有符合筛选条件的记录。",
  colTime: "时间", colOrganization: "组织", colCategory: "分类", colClientRef: "客户端引用", colApp: "应用", colPriority: "优先级", colTargets: "目标人数", colDeliveries: "投递",
  colSource: "来源", colChannel: "渠道", colEndpoint: "终端", colState: "状态", colReason: "原因", colAttempts: "尝试次数", colFinished: "完成时间",
  colEntity: "对象", colKey: "键", colAction: "操作", colBy: "操作人", colClientIP: "客户端 IP", colChanges: "变更", showChanges: "查看",
  openNotification: "打开通知 {id}", openDelivery: "打开投递 {id}", notificationTitle: "通知 {id}", deliveryTitle: "投递 {id}",
  fieldID: "ID", fieldKind: "类型", fieldCreated: "创建时间", fieldExpires: "过期时间", fieldCanceled: "取消时间", fieldNotification: "通知", fieldConversation: "会话", fieldSequence: "消息序号", fieldCall: "通话", fieldPerson: "人员", fieldInstallation: "安装实例",
  countsTitle: "各状态投递数", noCounts: "尚无投递。", targetsTitle: "目标", noTargets: "没有目标。", targetUnknown: "IM 中不存在此人，未发送", targetStaff: "员工", targetOrg: "店铺 {org}", noTargetDeliveries: "无投递",
  attemptsTitle: "服务商尝试", noAttempts: "尚无服务商尝试。", colAttempt: "次序", colStarted: "开始时间", colDuration: "耗时", colOutcome: "结果", colHTTP: "HTTP 状态码", durationMs: "{ms} 毫秒",
  bySystem: "系统", platformAssertion: "平台断言", recordMissing: "当前组织中不存在此记录，或该记录已过保留期。",
  state_queued: "排队中", state_accepted: "已接收", state_delivered: "已送达", state_rejected: "被拒绝", state_invalid_endpoint: "终端无效", state_expired: "已过期", state_skipped: "已跳过", state_canceled: "已取消", state_retry: "将重试",
  channel_apns: "APNs", channel_pushkit: "PushKit（VoIP）", channel_fcm: "FCM", channel_sms: "短信", channel_email: "电子邮件", channel_whatsapp: "WhatsApp", channel_inbox: "站内信",
  dsource_im_message: "IM 消息", dsource_im_call: "IM 通话", dsource_business: "业务通知",
  asource_platform: "平台", asource_user: "用户", asource_console: "控制台", asource_worker: "投递进程", asource_migration: "迁移",
  entity_device: "设备", entity_category: "分类", entity_preference: "偏好", entity_notification: "通知", entity_contact: "联系方式", entity_template: "模板", entity_suppression: "屏蔽地址", entity_policy: "策略", entity_topic: "主题",
  usageDaysHint: "按 UTC 日期，含起止两天。不填日期时为最近 30 天，最多 400 天。", rangeTooLong: "日期范围最多 400 天。",
  noUsage: "这些日期内没有发送记录。", usageTotalsTitle: "按渠道和服务商合计", usageDailyTitle: "按日明细",
  usageTruncated: "只显示最新的 {count} 行。请缩小日期范围或选择渠道。",
  colDay: "日期（UTC）", colProvider: "服务商", colRegion: "国际区号", colAccepted: "已受理", colDelivered: "已送达", colFailed: "失败", colSegments: "短信条数",
  colRoute: "路由", targetShort: "接收人 {n}", segmentsCount: "{count} 条短信", segmentsCountOne: "{count} 条短信", fieldTarget: "接收人", targetPosition: "通知中的第 {n} 位", fieldStep: "步骤", stepPrimary: "通知指定渠道", stepFallback: "第 {n} 级回退",
  notificationDeliveries: "此通知的全部投递", targetDeliveries: "此人的投递记录",
  filterNotification: "通知 {id}", filterPerson: "接收人 {id}", removeFilter: "移除筛选条件：{name}",
  kind_transactional: "交易类", kind_marketing: "营销类", priority_normal: "普通", priority_high: "高",
  tabPolicy: "策略", policyTitle: "发送策略", colSetting: "设置项", colEffective: "生效值", colPolicySource: "来源",
  policyOwnSource: "本组织", policyDefaultSource: "平台默认",
  policyNote: "策略由你的业务服务器通过 notify.policy 断言设置，控制台只做展示。组织未填写的值取平台默认值；默认值也为空时表示不限。",
  policyHelp: "如何设置策略", policyChooseOrg: "请选择一个组织以查看其发送策略。",
  policyNoOwn: "该组织没有自己的策略，所有值都来自平台默认。",
  policyMissing: "该组织不存在，或你无权查看。",
  policyQuiet: "免打扰时段", policyQuietHint: "营销类通知会等到接收人所在时区的免打扰时段结束后再发送；交易类通知不受影响。",
  policyZone: "时区", policyZoneHint: "用于设备未提供时区的人。",
  policyMarketing: "每人每个 UTC 日的营销通知：{channel}", channel_push: "推送",
  policySMS: "每个组织每个 UTC 日的短信", policyRate: "每分钟平台发送次数",
  noLimit: "不限", policyNoQuiet: "无", policyNoZone: "未设置（UTC）", nextDay: "（次日）",
};

const ms: Record<Key, string> = {
  trendsTitle: "Trend", rangeLabel: "Julat masa", range1h: "1 jam", range6h: "6 jam", range24h: "24 jam",
  chartConversations: "Perbualan", chartConversationsNow: "{waiting} menunggu · {active} aktif", connectedAgents: "Ejen bersambung",
  chartMessages: "Mesej", lineSummary: "Kini {current}, puncak {peak}", notSampled: "tiada sampel",
  trendsUnavailable: "Trend tidak tersedia: memerlukan Redis. Angka langsung di atas masih dikemas kini.",
  trendsGaps: "Ruang kosong menandakan minit tanpa sampel, seperti sebelum sampel pertama atau semasa perkhidmatan terhenti.",
  alarmsTitle: "Amaran", alarmsNone: "Tiada amaran. Baris gilir, ejen dan masa nyata berfungsi dengan baik.",
  levelCritical: "Kritikal", levelWarning: "Amaran", levelInfo: "Info",
  alarmNoAgents: "{count} sedang menunggu, tetapi tiada ejen menerima perbualan", alarmOldestWait: "Penantian terlama {time}, melebihi 5 minit",
  alarmBreaches: "{count} pelanggaran respons pertama dalam 24 jam lalu", alarmBreachesOne: "{count} pelanggaran respons pertama dalam 24 jam lalu", alarmLoad: "Beban ejen {rate}; perbualan baharu mungkin menunggu",
  alarmAbandon: "{rate} perbualan ditutup dalam 24 jam ditinggalkan dalam baris gilir", alarmDependency: "{name} tidak berfungsi",
  alarmOutbox: "Peti keluar masa nyata ada {count} tertunda, yang tertua {time}", alarmGeoip: "Suapan GeoIP {feed} belum dimuatkan", alarmUnattended: "{count} organisasi ada pelanggan menunggu tanpa ejen bersambung: {tenants}", alarmUnattendedOne: "{count} organisasi ada pelanggan menunggu tanpa ejen bersambung: {tenants}",
  title: "Konsol operasi", skip: "Langkau ke kandungan", timeZone: "Zon waktu", language: "Bahasa", menu: "Menu", closeMenu: "Tutup menu",
  signInTitle: "Log masuk staf", signInHelp: "Log masuk dengan akaun pentadbir organisasi anda.",
  setupTitle: "Sediakan 7link", setupHelp: "Belum ada pentadbir. Cipta organisasi anda dan pentadbir pertamanya. Borang ini hanya boleh digunakan sekali.",
  orgName: "Nama organisasi", orgSlug: "ID organisasi", orgSlugHint: "Huruf kecil, digit dan sempang; digunakan untuk log masuk.", passwordHint: "Sekurang-kurangnya 12 aksara.", setupSubmit: "Cipta pentadbir",
  setupCodeWrong: "Kod persediaan tidak sepadan. Salin semula daripada log pelayan.", setupCode: "Kod persediaan", setupCodeHint: "Dicetak dalam log pelayan semasa permulaan, selepas \"setup_code\".",
  tenant: "Organisasi", login: "Akaun", password: "Kata laluan", signIn: "Log masuk", signOut: "Log keluar", help: "Pusat bantuan",
  signInFailed: "Log masuk gagal. Semak organisasi, akaun dan kata laluan.", sessionExpired: "Sesi anda telah tamat. Sila log masuk semula.",
  operator: "Pengendali platform", tenantAdmin: "Pentadbir organisasi",
  navLive: "Papan pemuka langsung", navOverview: "Gambaran keseluruhan platform", navSettings: "Tetapan masa jalan", navHistory: "Sejarah perubahan",
  notFound: "Halaman tidak ditemui", notFoundBody: "Alamat mungkin salah, atau halaman ini tidak lagi wujud.", notFoundHome: "Pergi ke papan pemuka langsung",
  noAccess: "Tiada akses", noAccessBody: "Konsol operasi hanya tersedia untuk pentadbir. Minta akses daripada pentadbir organisasi anda.",
  loading: "Memuatkan…", loadFailed: "Gagal dimuatkan.", retry: "Cuba lagi", updatedAt: "Dikemas kini {time}",
  staleSince: "Memaparkan data daripada {time}. Kemas kini gagal sejak itu; mencuba semula setiap 5 saat.",
  realtimeUnavailable: "Masa nyata tidak tersedia: pengguna dalam talian dan kadar mesej memerlukan Redis.",
  partial: "Separa: sesetengah replika tidak menjawab, jadi bilangan pengguna mungkin rendah.",
  pickTenant: "Organisasi dipaparkan", defaultQueue: "Lalai organisasi",
  historyLead: "Setiap perubahan tetapan masa jalan, siapa yang membuatnya dan sebabnya.", historyCount: "{count} perubahan dimuatkan", historyCountOne: "{count} perubahan dimuatkan", allSettings: "Semua tetapan", filterSetting: "Tetapan", searchHistory: "Cari pengendali atau sebab", noMatches: "Tiada perubahan sepadan dengan penapis.", today: "Hari ini", yesterday: "Semalam", actionSet: "menetapkan", actionChange: "mengubah", actionReset: "menetapkan semula", kindSet: "Baharu", kindChange: "Diubah", kindReset: "Tetap semula", resetTarget: "Nilai persekitaran atau lalai", secretUpdated: "Dikemas kini, tersembunyi", garbled: "Mengandungi aksara tidak terbaca", before: "Sebelum", after: "Selepas",
  "setting:realtime.max_user_connections": "Sambungan setiap pengguna", "setting:realtime.command_rate": "Arahan sesaat setiap sambungan", "setting:realtime.command_burst": "Letusan arahan setiap sambungan", "setting:realtime.handshakes_per_minute": "Jabat tangan seminit setiap alamat", "setting:visitor.ip_capture": "Rekod IP dan lokasi pelawat", "setting:geoip.sources": "Sumber muat turun GeoIP", "setting:geoip.update_interval": "Selang kemas kini GeoIP", "setting:geoip.maxmind_account_id": "ID akaun MaxMind", "setting:geoip.maxmind_license_key": "Kunci lesen MaxMind", "setting:geoip.ip2location_token": "Token muat turun IP2Location", "setting:geoip.url.geolite2": "URL cermin GeoLite2", "setting:geoip.url.ip2location": "URL cermin IP2Location", "setting:geoip.url.dbip": "URL cermin DB-IP", "setting:geoip.url.ip2region_v4": "URL cermin ip2region IPv4", "setting:geoip.url.ip2region_v6": "URL cermin ip2region IPv6", "setting:metrics.tenant_labels": "Metrik sambungan setiap organisasi", allTenants: "Semua organisasi", ownTenant: "Organisasi sendiri",
  conversations: "Perbualan", waiting: "Menunggu", active: "Aktif", oldestWait: "Menunggu paling lama", averageWait: "Purata menunggu",
  averageActive: "Purata tempoh aktif", last24h: "24 jam lepas", opened: "Dibuka", closed: "Ditutup",
  averageDuration: "Purata tempoh", averageFirstResponse: "Purata respons pertama", breaches: "Pelanggaran respons pertama",
  agents: "Ejen", enabled: "Didayakan", connected: "Bersambung", accepting: "Menerima", load: "Beban",
  loadDetail: "{active} daripada {capacity} slot", queues: "Giliran", queue: "Giliran", noQueues: "Tiada giliran dengan perbualan terbuka.",
  agent: "Ejen", capacity: "Kapasiti", yes: "Ya", no: "Tidak", noAgents: "Tiada ejen yang didayakan.",
  noConversations: "Belum ada perbualan.", allTenantsLists: "Senarai giliran dan ejen dipaparkan untuk satu organisasi sahaja.",
  users: "Pengguna", connections: "Sambungan", online: "Pengguna dalam talian", roleAgents: "Ejen", roleCustomers: "Pelanggan",
  roleMerchants: "Ahli peniaga", roleGuests: "Tetamu",
  navQueues: "Tetapan giliran", guestAccess: "Pelawat tanpa nama", guestOpen: "Benarkan pelawat berbual tanpa log masuk", guestOpenHint: "Pelanggan yang log masuk melalui platform sentiasa boleh berbual. Hidupkan hanya untuk pra-jualan atau pertanyaan awam; perbualan tanpa nama dihadkan bagi setiap pelawat dan rangkaian.", queuesLead: "Bila bot menawarkan untuk mengambil mesej, bila penantian ditutup kerana pelanggan pergi, dan apa yang dikatakan bot. Lalai organisasi meliputi setiap giliran; giliran hanya mengubah apa yang diisinya. Medan kosong menggunakan lalai sistem.", abandonMinutes: "Tutup apabila pelanggan di luar talian selama", messageMinutes: "Tawarkan mesej selepas menunggu", botSetting: "Balasan bot", welcomeText: "Alu-aluan", offlineText: "Apabila tiada ejen tersedia", repliesText: "Balasan automatik", repliesOwn: "Teks sendiri: {languages}", repliesInherited: "Diwarisi", repliesHint: "Setiap pelanggan menerima balasan dalam bahasa perbualan mereka bermula; bahasa lain menggunakan bahasa Inggeris. Bahasa yang kosong menggunakan teks kelabu.", inherit: "Lalai: {value}", minutesValue: "{n} minit", zeroOff: "Minit, 0 hingga 1440. 0 mematikannya.", defaultChoice: "Lalai", queueColumn: "Giliran", abandoned: "Ditinggalkan", abandonRate: "{rate} daripada perbualan ditutup", leftMessages: "{count} meninggalkan mesej", group_queue: "Giliran dan bot", "setting:queue.abandon_minutes": "Tutup penantian selepas pelanggan di luar talian (minit)", "setting:queue.message_minutes": "Tawarkan mesej selepas menunggu (minit)", "setting:queue.bot": "Balasan bot semasa menunggu", "setting:queue.welcome.zh-CN": "Alu-aluan dalam bahasa Cina (kosong menggunakan teks terbina dalam)", "setting:queue.welcome.en-US": "Alu-aluan dalam bahasa Inggeris (kosong menggunakan teks terbina dalam)", "setting:queue.welcome.ms-MY": "Alu-aluan dalam bahasa Melayu (kosong menggunakan teks terbina dalam)", "setting:queue.offline.zh-CN": "Tiada ejen tersedia, dalam bahasa Cina (kosong menggunakan teks terbina dalam)", "setting:queue.offline.en-US": "Tiada ejen tersedia, dalam bahasa Inggeris (kosong menggunakan teks terbina dalam)", "setting:queue.offline.ms-MY": "Tiada ejen tersedia, dalam bahasa Melayu (kosong menggunakan teks terbina dalam)", group_archive: "Storan mesej", "setting:archive.hot_days": "Pindahkan perbualan ditutup ke arkib selepas (hari, 7 hingga 3650)", "setting:archive.retention_months": "Padam perbualan ditutup selepas (bulan, 0 menyimpannya selama-lamanya)", "setting:archive.client_ip_days": "Kosongkan alamat IP pelawat selepas (hari, 0 menyimpannya)", group_notify: "Rekod pemberitahuan", "setting:notify.record_days": "Simpan rekod pemberitahuan platform selama (hari, 0 menyimpannya selama-lamanya)", "setting:notify.im_record_days": "Simpan rekod tolakan mesej dan panggilan selama (hari, 0 menyimpannya selama-lamanya)", "setting:notify.audit_days": "Simpan jejak audit pemberitahuan selama (hari, 0 menyimpannya selama-lamanya)", "setting:notify.inbox_days": "Simpan item peti masuk aplikasi selama (hari, 0 menyimpannya selama-lamanya)", "setting:notify.usage_days": "Simpan penggunaan harian pemberitahuan selama (hari, 0 menyimpannya selama-lamanya)", "setting:notify.address_hourly": "Mesej bagi setiap nombor telefon atau alamat e-mel sejam, merentas organisasi (1 hingga 1000)",
  searchQueues: "Cari nama giliran", queueFilter: "Tunjuk", filterAll: "Semua", filterCustomized: "Disesuaikan", usesDefault: "Menggunakan lalai organisasi", defaultLead: "Digunakan untuk perbualan tanpa giliran dan setiap tetapan yang dibiarkan kosong oleh giliran.", noQueuesYet: "Belum ada giliran. Giliran dipaparkan di sini apabila platform atau pentadbir menciptanya.", noQueueMatches: "Tiada nama giliran mengandungi “{q}”.", noCustomized: "Tiada giliran mengubah lalai organisasi.", noCustomizedMatches: "Tiada nama giliran disesuaikan mengandungi “{q}”.", queuesShown: "{count} giliran dipaparkan", queuesShownOne: "{count} giliran dipaparkan", editQueue: "Sunting {name}", close: "Tutup", sumMessage: "Tawaran mesej: {value}", sumAbandon: "Tutup apabila luar talian: {value}", sumBot: "Bot: {value}", sumReplies: "Balasan: {languages}", liveQueuesTruncated: "Memaparkan 50 giliran paling sibuk.",
  tenantSearch: "Cari slug atau nama organisasi", tenantNone: "Tiada organisasi sepadan", tenantMore: "Muat lagi", tenantSlug: "Papar “{slug}”",
  messages: "Mesej", liveNow: "Langsung", agentsOnline: "Ejen menerima", connectedCount: "{count} bersambung", rolesTitle: "Pengguna dalam talian mengikut peranan", conversationTimes: "Menunggu dan pengendalian", perSecond: "Mesej sesaat", perSecondDetail: "Purata 10 saat terakhir",
  last60m: "Seminit, 60 minit terakhir", last24hSeries: "Sejam, 24 jam terakhir",
  chartSummary: "Jumlah {total} mesej; puncak {peak} pada {time}.", chartSummaryOne: "Jumlah {total} mesej; puncak {peak} pada {time}.", chartEmpty: "Tiada mesej dalam tempoh ini.",
  showData: "Papar jadual data", time: "Masa", count: "Mesej",
  totals: "Jumlah", tenants: "Organisasi", messagesLastHour: "Mesej sejam lepas", agentsConnected: "Ejen bersambung",
  filterSlug: "Tapis mengikut awalan slug", filter: "Tapis", clearFilter: "Kosongkan", noTenants: "Tiada organisasi yang sepadan.",
  replicas: "Replika", replica: "Replika", noReplicas: "Tiada replika yang menjawab.",
  dependencies: "Kebergantungan", up: "Berfungsi", down: "Gagal", outbox: "Peti keluar", pending: "Belum selesai", oldest: "Paling lama",
  geoip: "Suapan GeoIP", feed: "Suapan", kind: "Jenis", loaded: "Dimuatkan", notLoaded: "Tidak dimuatkan", updated: "Dikemas kini",
  checked: "Disemak", never: "Tidak pernah", noFeeds: "Tiada suapan GeoIP dikonfigurasikan.",
  settingsHelp: "Perubahan digunakan pada setiap replika dalam 5 saat. Nilai konsol mengatasi nilai persekitaran.",
  source_console: "Konsol", source_environment: "Persekitaran", source_default: "Lalai",
  group_realtime: "Masa nyata", group_visitor: "Pelawat", group_geoip: "GeoIP", group_metrics: "Metrik",
  limits: "Had", configured: "Dikonfigurasikan", notConfigured: "Tidak dikonfigurasikan", empty: "(kosong)", on: "Hidup", off: "Mati",
  edit: "Sunting", cancel: "Batal", save: "Simpan", reset: "Set semula", value: "Nilai baharu", reason: "Sebab",
  reasonHelp: "1–200 aksara. Direkodkan dalam sejarah perubahan.", reasonInvalid: "Masukkan sebab sepanjang 1–200 aksara tanpa aksara kawalan.",
  secretHelp: "Tulis sahaja. Nilai semasa tidak pernah dipaparkan.", secretRequired: "Masukkan nilai rahsia baharu.",
  durationHelp: "Tempoh format Go seperti 24h atau 90m.", urlHelp: "Alamat http atau https, atau kosong.",
  length: "Panjang {range}",
  confirmSave: "Gunakan nilai ini pada setiap replika?", confirmReset: "Buang nilai konsol? Nilai persekitaran atau nilai lalai akan digunakan semula.",
  confirm: "Sahkan", back: "Kembali", saving: "Menyimpan…", saved: "Disimpan.", resetDone: "Nilai konsol telah dibuang.",
  conflict: "Seseorang telah menukar tetapan ini. Nilai semasa telah dimuat semula dan input anda dikekalkan; semak dan simpan semula.",
  secretLocked: "Rahsia tidak boleh disunting sehingga IM_SETTINGS_KEY ditetapkan pada pelayan.",
  notEditable: "Tetapan ini tidak boleh disunting di sini.", noReset: "Tiada nilai konsol untuk diset semula.",
  noSettings: "Tiada tetapan masa jalan tersedia.",
  setting: "Tetapan", oldValue: "Nilai lama", newValue: "Nilai baharu", changedBy: "Diubah oleh", changedAt: "Masa",
  unset: "(tidak ditetapkan)", more: "Muat lagi", noChanges: "Tiada perubahan direkodkan.",
  navNotifications: "Pemberitahuan", notificationsLead: "Pemberitahuan perniagaan yang dihantar melalui platform, setiap penghantaran dan cubaan penyedianya, jejak audit peranti, kategori dan keutamaan, penggunaan harian mengikut saluran dan penyedia, serta polisi penghantaran. Rekod disimpan mengikut bilangan hari dalam tetapan masa jalan.",
  recordTabs: "Jenis rekod", tabBusiness: "Pemberitahuan perniagaan", tabDeliveries: "Penghantaran", tabAudit: "Audit", tabUsage: "Penggunaan",
  filterFrom: "Dari", filterTo: "Hingga", daysHint: "Hari dalam {zone}, termasuk kedua-duanya.", filterCategory: "Kategori", categoryPlaceholder: "Kunci kategori, contohnya order.shipped",
  filterState: "Keadaan", filterChannel: "Saluran", filterSource: "Sumber", filterEntity: "Entiti", anyValue: "Semua", applyFilters: "Guna", clearFilters: "Kosongkan penapis",
  rangeInvalid: "Tarikh mula mesti sama atau sebelum tarikh akhir.", recordsShown: "{count} rekod dimuatkan", recordsShownOne: "{count} rekod dimuatkan",
  noNotifications: "Belum ada pemberitahuan perniagaan dihantar.", noDeliveries: "Belum ada penghantaran direkodkan.", noAudit: "Belum ada peristiwa audit direkodkan.", noRecordMatches: "Tiada rekod sepadan dengan penapis ini.",
  colTime: "Masa", colOrganization: "Organisasi", colCategory: "Kategori", colClientRef: "Rujukan klien", colApp: "Aplikasi", colPriority: "Keutamaan", colTargets: "Sasaran", colDeliveries: "Penghantaran",
  colSource: "Sumber", colChannel: "Saluran", colEndpoint: "Titik akhir", colState: "Keadaan", colReason: "Sebab", colAttempts: "Cubaan", colFinished: "Selesai",
  colEntity: "Entiti", colKey: "Kunci", colAction: "Tindakan", colBy: "Oleh", colClientIP: "IP klien", colChanges: "Perubahan", showChanges: "Tunjuk",
  openNotification: "Buka pemberitahuan {id}", openDelivery: "Buka penghantaran {id}", notificationTitle: "Pemberitahuan {id}", deliveryTitle: "Penghantaran {id}",
  fieldID: "ID", fieldKind: "Jenis", fieldCreated: "Dicipta", fieldExpires: "Tamat tempoh", fieldCanceled: "Dibatalkan", fieldNotification: "Pemberitahuan", fieldConversation: "Perbualan", fieldSequence: "Jujukan mesej", fieldCall: "Panggilan", fieldPerson: "Orang", fieldInstallation: "Pemasangan",
  countsTitle: "Penghantaran mengikut keadaan", noCounts: "Belum ada penghantaran.", targetsTitle: "Sasaran", noTargets: "Tiada sasaran.", targetUnknown: "Tidak dikenali oleh IM; tiada apa-apa dihantar", targetStaff: "Kakitangan", targetOrg: "Kedai {org}", noTargetDeliveries: "Tiada penghantaran",
  attemptsTitle: "Cubaan penyedia", noAttempts: "Belum ada cubaan penyedia.", colAttempt: "Cubaan", colStarted: "Bermula", colDuration: "Tempoh", colOutcome: "Hasil", colHTTP: "Status HTTP", durationMs: "{ms} ms",
  bySystem: "Sistem", platformAssertion: "Penegasan platform", recordMissing: "Rekod ini tiada dalam organisasi yang ditunjukkan, atau tidak lagi disimpan.",
  state_queued: "Dalam baris gilir", state_accepted: "Diterima", state_delivered: "Dihantar", state_rejected: "Ditolak", state_invalid_endpoint: "Titik akhir tidak sah", state_expired: "Tamat tempoh", state_skipped: "Dilangkau", state_canceled: "Dibatalkan", state_retry: "Akan dicuba semula",
  channel_apns: "APNs", channel_pushkit: "PushKit (VoIP)", channel_fcm: "FCM", channel_sms: "SMS", channel_email: "E-mel", channel_whatsapp: "WhatsApp", channel_inbox: "Peti masuk aplikasi",
  dsource_im_message: "Mesej IM", dsource_im_call: "Panggilan IM", dsource_business: "Pemberitahuan perniagaan",
  asource_platform: "Platform", asource_user: "Pengguna", asource_console: "Konsol", asource_worker: "Pekerja penghantaran", asource_migration: "Migrasi",
  entity_device: "Peranti", entity_category: "Kategori", entity_preference: "Keutamaan", entity_notification: "Pemberitahuan", entity_contact: "Kenalan", entity_template: "Templat", entity_suppression: "Sekatan alamat", entity_policy: "Polisi", entity_topic: "Topik",
  usageDaysHint: "Hari UTC, kedua-duanya termasuk. Tanpa tarikh: 30 hari terakhir. Paling banyak 400 hari.", rangeTooLong: "Julat tarikh paling banyak 400 hari.",
  noUsage: "Tiada apa-apa dihantar pada hari-hari ini.", usageTotalsTitle: "Jumlah mengikut saluran dan penyedia", usageDailyTitle: "Mengikut hari",
  usageTruncated: "Hanya {count} baris terbaharu dipaparkan. Kecilkan julat tarikh atau pilih saluran.",
  colDay: "Hari (UTC)", colProvider: "Penyedia", colRegion: "Kod dail", colAccepted: "Diterima", colDelivered: "Dihantar", colFailed: "Gagal", colSegments: "Bahagian SMS",
  colRoute: "Penghalaan", targetShort: "Sasaran {n}", segmentsCount: "{count} bahagian SMS", segmentsCountOne: "{count} bahagian SMS", fieldTarget: "Sasaran", targetPosition: "Ke-{n} dalam pemberitahuan", fieldStep: "Langkah", stepPrimary: "Saluran pemberitahuan", stepFallback: "Sandaran ke-{n}",
  notificationDeliveries: "Semua penghantaran pemberitahuan ini", targetDeliveries: "Penghantaran kepada orang ini",
  filterNotification: "Pemberitahuan {id}", filterPerson: "Orang {id}", removeFilter: "Buang penapis {name}",
  kind_transactional: "Transaksi", kind_marketing: "Pemasaran", priority_normal: "Biasa", priority_high: "Tinggi",
  tabPolicy: "Polisi", policyTitle: "Polisi penghantaran", colSetting: "Tetapan", colEffective: "Nilai berkuat kuasa", colPolicySource: "Sumber",
  policyOwnSource: "Organisasi ini", policyDefaultSource: "Lalai platform",
  policyNote: "Pelayan perniagaan anda menetapkan polisi melalui penegasan notify.policy; konsol hanya memaparkannya. Nilai yang dibiarkan kosong oleh organisasi diambil daripada lalai platform, dan lalai yang kosong bermaksud tiada had.",
  policyHelp: "Cara menetapkan polisi", policyChooseOrg: "Pilih satu organisasi untuk melihat polisi penghantarannya.",
  policyNoOwn: "Organisasi ini tiada polisi sendiri. Setiap nilai diambil daripada lalai platform.",
  policyMissing: "Organisasi ini tidak wujud, atau anda tidak boleh melihatnya.",
  policyQuiet: "Waktu senyap", policyQuietHint: "Pemberitahuan pemasaran menunggu sehingga waktu senyap tamat dalam zon waktu penerima. Pemberitahuan transaksi tidak terjejas.",
  policyZone: "Zon waktu", policyZoneHint: "Untuk penerima yang perantinya tidak memberikan zon waktu.",
  policyMarketing: "Pemasaran setiap orang setiap hari UTC: {channel}", channel_push: "Pemberitahuan tolak",
  policySMS: "SMS setiap organisasi setiap hari UTC", policyRate: "Penghantaran platform seminit",
  noLimit: "Tiada had", policyNoQuiet: "Tiada", policyNoZone: "Tidak ditetapkan (UTC)", nextDay: "(hari berikutnya)",
};

const strings: Record<Locale, Record<Key, string>> = { "en-US": en, "zh-CN": zh, "ms-MY": ms };

let current: Locale = "en-US";
const listeners: (() => void)[] = [];

export const locale = () => current;
export function setLocale(next: Locale) {
  current = next;
  document.documentElement.lang = next;
  for (const listener of listeners) listener();
}
export const onLocale = (listener: () => void) => listeners.push(listener);

/** Chooses the remembered language, then the closest browser language. */
export function initialLocale(): Locale {
  try {
    const saved = localStorage.getItem("console.language");
    if (saved && saved in strings) return saved as Locale;
  } catch { /* storage unavailable */ }
  for (const tag of navigator.languages ?? [navigator.language]) {
    const lower = tag.toLowerCase();
    if (lower.startsWith("zh")) return "zh-CN";
    if (lower.startsWith("ms")) return "ms-MY";
    if (lower.startsWith("en")) return "en-US";
  }
  return "en-US";
}

export function t(key: Key, values: Record<string, string | number> = {}) {
  return strings[current][key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name] ?? ""));
}
/**
 * Translates a counted phrase, using the "One" variant of the key where the
 * language has a singular form for `count` (English "1 organization"; Chinese and Malay never do).
 */
export function tCount(key: Key, count: number, values: Record<string, string | number> = {}) {
  const one = (key + "One") as Key;
  return t(one in en && new Intl.PluralRules(current).select(count) === "one" ? one : key, { count: num(count), ...values });
}
/** Translates a server-provided key such as a settings group, falling back to the raw text. */
export function tOr(key: string, fallback: string) {
  return key in en ? t(key as Key) : fallback;
}

export const timeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
export const num = (value: number, digits = 0) => new Intl.NumberFormat(current, { maximumFractionDigits: digits }).format(value);
export const percent = (value: number) => new Intl.NumberFormat(current, { style: "percent", maximumFractionDigits: 0 }).format(value);

/** Formats whole seconds with up to two units, e.g. "13 min 50 sec". */
export function duration(seconds: number) {
  const total = Math.max(0, Math.round(seconds));
  const unit = (value: number, name: string) => new Intl.NumberFormat(current, { style: "unit", unit: name, unitDisplay: "short" }).format(value);
  const parts: [number, string][] = [[Math.floor(total / 86400), "day"], [Math.floor(total / 3600) % 24, "hour"], [Math.floor(total / 60) % 60, "minute"], [total % 60, "second"]];
  const first = parts.findIndex(([value]) => value > 0);
  if (first < 0) return unit(0, "second");
  return parts.slice(first, first + 2).filter(([value]) => value > 0).map(([value, name]) => unit(value, name)).join(" ");
}

export const dateTime = (iso: string) => new Intl.DateTimeFormat(current, { dateStyle: "medium", timeStyle: "medium" }).format(new Date(iso));
export const clock = (iso: string | Date, seconds = true) =>
  new Intl.DateTimeFormat(current, { hour: "2-digit", minute: "2-digit", second: seconds ? "2-digit" : undefined }).format(new Date(iso));
export const shortDateTime = (iso: string) => new Intl.DateTimeFormat(current, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(iso));

export function relative(iso: string | undefined) {
  if (!iso) return t("never");
  const seconds = (new Date(iso).getTime() - Date.now()) / 1000;
  const format = new Intl.RelativeTimeFormat(current, { numeric: "auto" });
  const steps: [number, Intl.RelativeTimeFormatUnit][] = [[60, "second"], [3600, "minute"], [86400, "hour"], [Infinity, "day"]];
  const divisors: Record<string, number> = { second: 1, minute: 60, hour: 3600, day: 86400 };
  const [, unit] = steps.find(([limit]) => Math.abs(seconds) < limit)!;
  return format.format(Math.round(seconds / divisors[unit]), unit);
}

type Child = Node | string | null | undefined | false;
/** Creates an element; attributes starting with "on" are ignored to keep handlers explicit. */
export function h<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Record<string, string | number | boolean | undefined> = {}, ...children: Child[]) {
  const element = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    if (value === undefined || value === false) continue;
    if (name === "class") element.className = String(value);
    else element.setAttribute(name, value === true ? "" : String(value));
  }
  element.append(...children.filter((child): child is Node | string => !!child));
  return element;
}

export function section(title: string, ...children: Child[]) {
  const id = "s-" + Math.random().toString(36).slice(2, 9);
  return h("section", { class: "panel", "aria-labelledby": id }, h("h2", { id }, title), ...children);
}

/**
 * Splits "15 hr 8 min" or "45%" into digit runs and unit text so units can be set smaller.
 * The spaces of the formatted text are kept, so the figure reads and copies exactly as
 * `duration()` wrote it ("3 min 28 sec"), the same as in detail lines.
 */
export function amount(value: string) {
  // Each number keeps its unit on the same line ("1 min" never splits); wrapping happens between pairs.
  const pairs = value.match(/[^\d]*\d[\d,.]*[^\d]*|[^\d]+/g) ?? [value];
  return h("strong", {}, ...pairs.flatMap((pair, index) => {
    const parts = pair.trimEnd().split(/(\d[\d,.]*)/).filter(Boolean)
      .map(part => h("span", { class: /\d/.test(part) ? "n" : "u" }, /\d/.test(part) ? part : part.replace(/^\s+/, " ")));
    const gap = index && /\s$/.test(pairs[index - 1]) ? h("span", { class: "u gap" }, " ") : null;
    return [gap, h("span", { class: "pair" }, ...parts)].filter((node): node is HTMLElement => !!node);
  }));
}

export function figure(label: string, value: string, detail?: string, tone?: "warn" | "bad", ...extra: Child[]) {
  return h("div", { class: "figure" + (tone ? " " + tone : "") }, h("span", { class: "figure-label" }, label), amount(value), detail && h("small", {}, detail), ...extra);
}

/** A horizontal fill bar for a 0–1 ratio. */
export function meter(ratio: number, label: string) {
  const clamped = Math.max(0, Math.min(1, ratio));
  const tone = clamped >= 1 ? " bad" : clamped >= .8 ? " warn" : "";
  const fill = h("span", { class: "meter-fill" + tone });
  fill.style.width = (clamped * 100).toFixed(1) + "%";
  return h("span", { class: "meter", role: "meter", "aria-label": label, "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": Math.round(clamped * 100) }, fill);
}

/** A single stacked bar with a legend, for parts of a whole such as users by role. */
export function breakdown(label: string, parts: { label: string; value: number }[]) {
  const total = parts.reduce((sum, part) => sum + part.value, 0);
  const bar = h("div", { class: "breakdown-bar", "aria-hidden": "true" }, ...parts.map((part, index) => {
    const piece = h("span", { class: "seg seg-" + index });
    piece.style.flexGrow = String(part.value);
    return part.value > 0 ? piece : null;
  }));
  if (!total) bar.classList.add("empty");
  return h("div", { class: "breakdown", role: "group", "aria-label": label }, bar,
    h("ul", { class: "legend" }, ...parts.map((part, index) => h("li", {},
      h("span", { class: "swatch seg-" + index, "aria-hidden": "true" }), h("span", {}, part.label),
      h("strong", {}, num(part.value)), h("small", {}, total ? percent(part.value / total) : "—")))));
}

export interface Column<T> { label: string; value: (row: T) => Node | string; numeric?: boolean; primary?: boolean }
/**
 * Renders a table inside a labelled scroll container. On phones the CSS turns
 * each row into a card and uses data-label for the field names.
 */
export function table<T>(label: string, columns: Column<T>[], rows: T[]) {
  const head = h("tr", {}, ...columns.map(column => h("th", { scope: "col", class: column.numeric ? "num" : undefined }, column.label)));
  const body = rows.map(row => h("tr", {}, ...columns.map(column => {
    const cell = h(column.primary ? "th" : "td", { "data-label": column.label, class: [column.numeric && "num", column.primary && "primary"].filter(Boolean).join(" ") || undefined }, column.value(row));
    if (column.primary) cell.setAttribute("scope", "row");
    return cell;
  })));
  return h("div", { class: "table-scroll", role: "region", "aria-label": label, tabindex: 0 },
    h("table", { class: "cards" }, h("caption", { class: "sr-only" }, label), h("thead", {}, head), h("tbody", {}, ...body)));
}

export const notice = (text: string, tone: "info" | "warn" | "bad" = "info") => h("p", { class: "notice " + tone, role: tone === "bad" ? "alert" : "status" }, text);
export const badge = (text: string, tone = "") => h("span", { class: "badge " + tone }, text);
export const status = (ok: boolean, yes: string, no: string) => h("span", { class: "state " + (ok ? "ok" : "bad") }, ok ? yes : no);

export function errorText(cause: unknown) {
  return cause instanceof APIError ? cause.message : cause instanceof Error ? cause.message : t("loadFailed");
}

/** A console view: `load` fetches and renders, `render` redraws cached data after a language change. */
export interface View {
  element: HTMLElement; load(): Promise<void>; render(): void; poll: boolean;
  /**
   * Shows what the address holds for this view: filters and the open item.
   * `shown` is true while the view is on screen, so a change reloads what it
   * affects; otherwise the next load uses it.
   */
  route?(route: ConsoleRoute, shown: boolean): void;
  /** The open item, for the tab title. */
  title?(): string | undefined;
}

/** How a view changes the address: a new entry or the current one replaced, or back up to a parent. */
export interface ConsoleAddress {
  go(route: ConsoleRoute, replace?: boolean): void;
  up(route: ConsoleRoute): void;
}

/** Tracks the last successful load so a failed poll keeps old data with a "stale since" note. */
export class Freshness {
  updated?: Date;
  failed = false;
  error = "";
  ok() { this.updated = new Date(); this.failed = false; this.error = ""; }
  fail(cause: unknown) { this.failed = true; this.error = errorText(cause); }
  line(hasData: boolean) {
    if (this.failed && hasData && this.updated) return notice(t("staleSince", { time: clock(this.updated) }), "warn");
    if (this.failed) return h("div", { class: "notice bad", role: "alert" }, t("loadFailed") + " " + this.error);
    if (this.updated) return h("p", { class: "updated", role: "status" }, t("updatedAt", { time: clock(this.updated) }));
    return h("p", { class: "updated", role: "status", "aria-busy": "true" }, t("loading"));
  }
}

export const skeleton = (count = 4) => h("div", { class: "grid", "aria-hidden": "true" }, ...Array.from({ length: count }, () => h("div", { class: "figure skeleton" })));
