import { Centrifuge } from "centrifuge";

export interface Session {
  token: string; actor_id: string; expires_at: string;
  /** Platform sessions only: a one-time code that opens the page as this person, valid for a minute. */
  handoff?: Handoff;
}
/** Anonymous chat for an organization; `applies` is false without a platform, where anyone may chat. */
export interface GuestAccess { open: boolean; applies: boolean }
/** A one-time code for opening a page as a session's owner: `#handoff=<code>`. */
export interface Handoff { code: string; expires_at: string }
export interface StaffMember { id: string; login: string; name?: string; position?: string; admin: boolean; enabled: boolean }

/** A staff member as shown to people: display name, then position. */
export interface StaffRef { id: string; login: string; name?: string; position?: string }
export function staffName(member: StaffRef) {
  return (member.name || member.login || member.id) + (member.position ? " · " + member.position : "");
}
export interface Invitation { token: string; expires_at: string }
export interface Article { id: string; title: string; body?: string; revision: number; published: boolean }
export interface OperationsReport {
  conversations: number; closed: number; waiting: number; active: number;
  queue_samples: number; average_queue_seconds: number;
  response_samples: number; average_response_seconds: number;
  tickets: number; tickets_resolved: number; resolution_samples: number; average_resolution_seconds: number;
  first_response_sla: { met: number; breached: number };
  resolution_sla: { met: number; breached: number };
  agents: { id: string; login?: string; conversations: number; active: number }[];
}
export interface Routing { available: boolean; capacity: number; active: number; on_shift: boolean }
export interface AgentShift { starts_at: string; ends_at: string }
export interface AgentSchedule { enabled: boolean; revision: number; shifts: AgentShift[] }
export interface Queue { id: string; name: string }
export type TicketSLAState = "running" | "overdue" | "met" | "breached";
export interface TicketSLA { resolution_minutes: number; due_at: string; resolved_at?: string; escalated_at?: string; state: TicketSLAState }
export interface BusinessDay { weekday: number; start_minute: number; end_minute: number }
export interface BusinessDate { date: string; closed: boolean; start_minute?: number; end_minute?: number }
export interface BusinessHours {
  mode: "always" | "business"; time_zone?: string; days?: BusinessDay[]; exceptions?: BusinessDate[];
}
export interface TicketSLAPolicy { resolution_minutes: number; first_response_minutes: number; business_hours?: BusinessHours; escalate_overdue: boolean }
export interface FirstResponseSLA { due_at: string; responded_at?: string; escalated_at?: string; message_sequence?: number; state: TicketSLAState | "canceled" }
export type TicketPriority = "low" | "normal" | "high" | "urgent";
export type TicketWorkAction = "assignment" | "priority" | "note";
export type TicketStatus = "open" | "pending" | "resolved";
export interface Ticket {
  id: string; conversation_id: string; queue_id?: string; subject: string; status: TicketStatus; revision: number; priority: TicketPriority; assignee_id?: string; sla?: TicketSLA;
}
export interface TicketEvent {
  revision: number; actor_id?: string; status: TicketStatus; occurred_at: string;
  kind: "status" | "sla_escalation" | TicketWorkAction; priority: TicketPriority; assignee_id?: string; note?: string; sla_due_at?: string; sla_resolved_at?: string;
}
export interface Conversation {
  id: string; subject: string; requester_id: string; agent_id: string;
  last_sequence: number; created_at: string; closed_at?: string; closed_by?: string; queue_id?: string;
  /** "abandoned" when the requester left the queue. */
  close_reason?: "closed" | "abandoned";
  /** Set when the requester left a message instead of waiting. */
  left_message_at?: string;
}
/** `label` is the platform's own requester type, such as "resident", shown as given. */
export interface RequesterProfile { kind: "guest" | "customer" | "merchant"; shop?: string; name?: string; label?: string }
export interface InboxItem extends Conversation { channel: "chat" | "email"; email_reply_enabled?: boolean; unread: number; read_sequence: number; peer_read_sequence: number; first_response_sla?: FirstResponseSLA; requester?: RequesterProfile }
/** partial is true when a body search ran out of time and only subjects were matched. */
export interface InboxPage { items: InboxItem[]; next_cursor?: string; partial?: boolean }
export interface Attachment { name: string; kind: "file" | "voice"; media_type: string; size: number }
/** What a bot message says; `body` always carries the same as readable text. */
export interface BotContent {
  type: "welcome" | "suggestions" | "joined" | "offer" | "message_left" | "abandoned";
  articles?: { id: string; title: string }[];
  actions?: "leave_message"[];
  queue?: { position: number; agents_available: boolean; estimated_wait_seconds?: number };
}
export interface Message {
  id?: string; sequence: number; author_id: string; body: string; created_at: string; attachment?: Attachment; email_delivery?: "queued" | "accepted" | "failed";
  /** "bot" for messages written by the tenant's bot; older servers omit it. */
  kind?: "chat" | "bot" | "card"; bot?: BotContent;
  /** The structured content of a card message; `body` holds its plain-text form. */
  card?: Card;
}
/** One short labelled detail of a card, such as a colour or size. */
export interface CardField { label: string; value: string }
/**
 * A product card: title up to 120 characters, price text up to 32, HTTPS image
 * and link, up to 4 fields, and the variant (SKU) up to 128. A card the sender
 * supplies is unverified; `source` "catalog" marks one the server built from the
 * platform catalog (see `sendCatalogCard`), where `available` false means out of stock.
 * The server sets `source` and `available`; values a client sends are ignored.
 */
export interface Card {
  template: "product"; id?: string; variant_id?: string; title: string; price?: string; image?: string; url?: string; fields?: CardField[];
  available?: boolean; source?: "catalog";
}
/** One way a catalog product varies, such as colour, with its values in display order. */
export interface CatalogOption { name: string; values: string[] }
/** One purchasable combination of option values; `options` names a value of every product option. */
export interface CatalogVariant {
  id: string; title?: string; options: Record<string, string>; price?: string; image?: string; url?: string; available: boolean;
}
/** A product of the integrating platform's catalog, validated by the server. */
export interface CatalogProduct {
  id: string; title: string; image?: string; url?: string; price?: string; options: CatalogOption[]; variants: CatalogVariant[];
}
export interface CatalogPage { items: CatalogProduct[]; next_cursor?: string }
export interface CatalogQuery { q?: string; cursor?: string; limit?: number }
/** Optional features available to the session. Older servers omit `catalog`. */
export interface Capabilities { voice: boolean; attachments: boolean; platform_support?: boolean; platform_name?: string; catalog?: boolean }
/** Where a waiting requester stands. `estimated_wait_seconds` is absent when no agent is available. */
export interface QueueStatus {
  state: "waiting" | "message" | "assigned" | "closed"; position: number; waiting: number; agents_available: boolean;
  estimated_wait_seconds?: number; left_message: boolean; leave_message_offered: boolean; close_reason?: "closed" | "abandoned";
}
/** Contact details left instead of waiting; an email or a phone is required. */
export interface LeftContact { name?: string; email?: string; phone?: string; note?: string }
export interface SuggestedArticle { id: string; title: string; body: string }
/** Languages automatic replies are written in. */
export const replyLocales = ["zh-CN", "en-US", "ms-MY"] as const;
export type ReplyLocale = typeof replyLocales[number];
/** One automatic reply per language; an empty language uses the next level. */
export type ReplyText = Partial<Record<ReplyLocale, string>>;
/** Welcome for a new waiting conversation, and the text added when no agent is available. */
export interface Replies { welcome: ReplyText; offline: ReplyText }
export interface QueuePolicyValues { abandon_minutes: number; message_minutes: number; bot: boolean; replies: Replies }
/**
 * The values a queue sets itself; null or empty inherits. Queue "default" is the organization default:
 * it covers conversations without a queue and every field a queue leaves empty.
 */
export interface QueueOverrides {
  queue: string; name: string; abandon_minutes: number | null; message_minutes: number | null; bot: boolean | null; replies: Replies;
}
/** One queue's own values with the values in force; `inherited` applies to the fields it leaves empty. */
export interface QueuePolicy extends QueueOverrides { effective: QueuePolicyValues; inherited: QueuePolicyValues }
export type QueuePolicyChange = Partial<Pick<QueuePolicy, "abandon_minutes" | "message_minutes" | "bot" | "replies">>;
/** A page of a list in name order; `next_cursor` is absent on the last page. */
export interface Page<T> { items: T[]; next_cursor?: string }
/** Searches and pages a queue list: `q` matches names containing it; `limit` is 1–100, 50 by default. */
export interface QueueQuery { q?: string; cursor?: string; limit?: number }
/** `customized` keeps only queues that set at least one value themselves. */
export interface QueuePolicyQuery extends QueueQuery { customized?: boolean }
/** `q` matches logins and display names; `enabled` leaves out disabled accounts. */
export interface StaffQuery { after?: string; q?: string; enabled?: boolean }
export const maxAttachmentBytes = 10 * 1024 * 1024;
/** Where a quick reply applies, from the most specific. */
export type QuickReplyScope = "variant" | "product" | "queue" | "organization";
/** A quick reply's text per language; at least one is set, each up to 2,000 characters. */
export type QuickReplyTexts = Partial<Record<ReplyLocale, string>>;
/** A quick reply the session can see: shared by the organization, or its own (`shared` false). */
export interface QuickReply {
  id: string; shared: boolean; title: string; shortcut?: string; texts: QuickReplyTexts; scope: QuickReplyScope;
  queue_id?: string; queue_name?: string; item_id?: string; variant_id?: string;
  /** Set on replies the platform keeps through the sync API. */
  external_key?: string;
  use_count: number; last_used_at?: string; revision: number; created_at: string; updated_at?: string;
  /** Whether this session may change or delete it: its own replies, and shared ones for administrators. */
  editable: boolean;
}
export interface QuickReplyPage { items: QuickReply[]; next_cursor?: string }
/**
 * A new quick reply. `shared` needs an administrator. Give at most one of `queue_id` and `item_id`;
 * `variant_id` needs `item_id`. Without any, the reply applies to the whole organization.
 */
export interface QuickReplyInput {
  shared?: boolean; title: string; shortcut?: string; texts: QuickReplyTexts; queue_id?: string; item_id?: string; variant_id?: string;
}
/** Changed fields of a quick reply. An empty `shortcut`, `queue_id`, `item_id` or `variant_id` clears it. */
export type QuickReplyChange = Partial<Omit<QuickReplyInput, "shared">>;
/** `conversation_id` ranks replies for that conversation; `owner` narrows the list for management. */
export interface QuickReplyQuery { conversation_id?: string; q?: string; owner?: "personal" | "shared"; cursor?: string; limit?: number }
/** A shared reply the platform keeps under its own key. `queue` is a queue name, created if missing. */
export interface QuickReplySyncItem {
  external_key: string; title: string; shortcut?: string; texts: QuickReplyTexts;
  queue_id?: string; queue?: string; item_id?: string; variant_id?: string;
}
export interface QuickReplySyncResult { external_key: string; id: string; outcome: "created" | "updated" | "unchanged" }
/** Placeholders a quick reply may hold; the client replaces them when the agent inserts the text. */
export const quickReplyPlaceholders = ["customer_name", "agent_name", "product_title", "organization_name"] as const;
export type QuickReplyValues = Partial<Record<typeof quickReplyPlaceholders[number], string>>;

/**
 * The text of a quick reply for a conversation language: that language, then English, then the
 * first language that is set.
 */
export function quickReplyText(reply: Pick<QuickReply, "texts">, locale = "en-US") {
  const language: ReplyLocale = locale.startsWith("zh") ? "zh-CN" : locale.startsWith("ms") ? "ms-MY" : "en-US";
  return reply.texts[language] || reply.texts["en-US"] || replyLocales.map((code) => reply.texts[code]).find(Boolean) || "";
}

/**
 * Replaces the placeholders of a quick reply with the known values. A placeholder without a
 * value stays in the text, so the agent sees it before sending.
 */
export function fillQuickReply(text: string, values: QuickReplyValues) {
  return text.replace(/\{(customer_name|agent_name|product_title|organization_name)\}/g,
    (placeholder, name: keyof QuickReplyValues) => values[name]?.trim() || placeholder);
}
export type ContextChannel = "web" | "h5" | "app" | "desktop" | "mini_program";
/** The item a requester asks about. `variant_id` is the product variant (SKU); `variant` describes it, such as "Colour: Red / Size: L". */
export interface ContextItem {
  type?: "product" | "order" | "service" | "other"; id?: string; title?: string; url?: string; price?: string;
  variant_id?: string; variant?: string;
}
/** Client-reported context for a new conversation. Agents see it as unverified. */
export interface ClientContext {
  channel?: ContextChannel; page_url?: string; page_title?: string; referrer?: string; locale?: string; time_zone?: string;
  app_name?: string; app_version?: string; app_platform?: string; item?: ContextItem;
}
/** Location chosen from the GeoIP databases; `sources` agree on the country out of `checked` that answered. */
export interface VisitorLocation { country_code?: string; region?: string; city?: string; sources?: string[]; checked?: number }
export interface OnlineUser { id: string; role: string; name?: string; requester?: RequesterProfile; connections: number }
export interface SessionInfo {
  actor_id: string; role: string; admin: boolean; queue_id?: string; tenant: { slug: string; name: string };
  /** Present and true for administrators of the deployment's operator tenant. */
  operator?: boolean;
  /** An agent's display name (or login name); absent for requesters and on older servers. */
  name?: string;
}
export interface ConsoleCount { at: string; count: number }
export interface ConsoleLive {
  tenant: { slug: string; name: string };
  generated_at: string;
  conversations: {
    waiting: number; active: number; oldest_wait_seconds: number; average_wait_seconds: number; average_active_seconds: number;
    /** Waiting conversations whose requester left a message; included in `waiting`. */
    left_messages?: number;
    last_24h: {
      opened: number; closed: number; average_duration_seconds: number; average_first_response_seconds: number; first_response_breaches: number;
      /** Closed because the requester left the queue. */
      abandoned?: number;
    };
    /** Queues with open conversations, busiest first, at most 50; `queues_truncated` is set when more have some. */
    queues: { id: string; name: string; waiting: number; active: number }[];
    queues_truncated?: boolean;
  };
  agents: {
    enabled: number; connected: number; accepting: number; active_conversations: number; capacity: number;
    list: { id: string; login: string; name?: string; position?: string; connected: boolean; accepting: boolean; active: number; capacity: number }[];
  };
  /** Absent without Redis. `partial` is set when a replica did not answer the survey. */
  users?: { connections: number; online: number; agents: number; customers: number; merchants: number; guests: number; partial?: boolean };
  /** Absent without Redis. Series run oldest first. */
  messages?: { per_second: number; per_minute: ConsoleCount[]; per_hour: ConsoleCount[] };
}
export type ConsoleTrendRange = "1h" | "6h" | "24h";
/** One chart bucket. Gauges average the sampled minutes; `sampled` is false for a gap. */
export interface ConsoleTrendPoint { at: string; sampled: boolean; waiting: number; active: number; online: number; agents: number; messages: number }
export interface ConsoleTrends { range: ConsoleTrendRange; step_seconds: number; points: ConsoleTrendPoint[] }
/** An organization directly under the caller's tenant. */
export interface ConsoleChild { slug: string; name: string; kind?: string }
/** Searches and pages child organizations: `q` matches slugs that start with it and names that contain it. */
export interface ConsoleChildQuery { q?: string; cursor?: string; limit?: number }

/** One page of notification records, newest first; pass `next` back as `cursor`. */
export interface NotificationPage<T> { items: T[]; next?: string }
export type NotificationState = "queued" | "accepted" | "delivered" | "rejected" | "invalid_endpoint" | "expired" | "skipped" | "canceled";
/**
 * Filters a notification record list. Times are RFC 3339; `to` is exclusive.
 * `tenant` is a slug or `*` (operators only); `limit` is 1–100, 50 by default.
 */
export interface NotificationRecordQuery {
  tenant?: string; from?: string; to?: string; category?: string; state?: NotificationState; channel?: string;
  source?: string; entity?: string; cursor?: string; limit?: number;
  /** Deliveries of one business notification, or to one person (actor ID). */
  notification?: string; actor?: string;
}
/** A business notification with its deliveries per state. */
export interface NotificationRecord {
  id: string; tenant: string; client_ref: string; app: string; category: string; kind: "transactional" | "marketing"; priority: "normal" | "high";
  target_count: number; created_at: string; expires_at: string; canceled_at?: string; counts: Record<string, number>;
}
/**
 * One delivery to one device or address, or a recipient that was skipped. `endpoint_hint` is the last four
 * characters of the token or phone number, or the email domain. `target_index` is the target's position in the
 * notification; `step` is 0 for the notification's channels and n for its nth fallback channel; `provider`,
 * `region` (the dialing prefix the SMS route matched) and `segments` (SMS parts) are set for SMS.
 */
export interface NotificationDelivery {
  id: number; tenant: string; source: "im_message" | "im_call" | "business"; notification_id?: string; conversation_id?: string; sequence?: number;
  call_id?: string; actor_id?: string; channel?: string; app?: string; installation_id?: string; endpoint_hint?: string;
  target_index?: number; step?: number; provider?: string; region?: string; segments?: number;
  state: NotificationState; reason?: string; attempts: number; created_at: string; expires_at: string; finished_at?: string;
}
export interface NotificationAttempt {
  attempt: number; started_at: string; duration_ms: number; outcome: string; http_status?: number; reason?: string; replica?: string;
}
export interface NotificationDeliveryDetail extends NotificationDelivery { history: NotificationAttempt[] }
/** How one person of a notification fared; `known` is false for someone IM has never seen. */
export interface NotificationTarget { sub: string; org?: string; staff?: boolean; actor?: string; known: boolean; deliveries: NotificationDelivery[] | null }
export interface NotificationDetail extends NotificationRecord { content?: Record<string, unknown>; targets: NotificationTarget[] }
/** Usage query: UTC days (YYYY-MM-DD), both included, at most 400 days apart; the last 30 days by default. */
export interface NotificationUsageQuery { tenant?: string; from?: string; to?: string; channel?: string }
/** Sends of one UTC day for one organization, channel, provider and dialing region. */
export interface NotificationUsage {
  day: string; tenant: string; channel: string; provider?: string; region?: string; accepted: number; delivered: number; failed: number; segments: number;
}
/**
 * A sending policy (docs/notifications.md, Policies). Quiet hours are minutes after local midnight; `quiet_end` before
 * `quiet_start` spans midnight. `marketing_daily` caps marketing notifications per person per UTC day by channel (`push`,
 * `sms`, `email`, `whatsapp`); `sms_daily` caps SMS per organization per UTC day; `sends_per_minute` caps platform sends
 * per organization. An absent field means no limit (or, in `own`, that the platform default applies).
 */
export interface NotificationPolicy {
  quiet_start?: number; quiet_end?: number; time_zone?: string; marketing_daily?: Record<string, number>; sms_daily?: number; sends_per_minute?: number;
}
/** An organization's own policy, absent when it has none, and the effective one: its fields over the platform default's. */
export interface NotificationPolicyView { own?: NotificationPolicy; effective: NotificationPolicy; default?: NotificationPolicy }
export interface NotificationAuditRecord {
  id: number; tenant: string; occurred_at: string; occurred_by?: string; source: string; entity: string; key: string; action: string;
  before?: unknown; after?: unknown; client_ip?: string; platform_assertion?: boolean;
}

export interface ConsoleOverview {
  generated_at: string;
  totals: { tenants: number; waiting: number; active: number; connections: number; online: number; messages_per_second: number };
  tenants: { slug: string; name: string; waiting: number; active: number; agents_connected: number; online: number; messages_last_hour: number }[];
  replicas: { name: string; connections: number; users: number }[];
  /** False when the cross-replica survey failed. */
  realtime: boolean;
  dependencies: { name: string; up: boolean }[];
  outbox: { pending: number; oldest_seconds: number };
  geoip: { feed: string; kind: string; loaded: boolean; updated_at?: string; checked_at?: string }[];
}
export type ConsoleSettingType = "integer" | "number" | "boolean" | "list" | "duration" | "text" | "secret" | "url";
export type ConsoleSettingValue = number | boolean | string | string[];
export interface ConsoleSetting {
  name: string; type: ConsoleSettingType; group: string; secret: boolean;
  /** The value in effect; null for secrets. */
  value: ConsoleSettingValue | null;
  source: "console" | "environment" | "default";
  revision: string;
  limits?: { min?: number | string; max?: number | string; values?: string[]; min_length?: number; max_length?: number };
  editable: boolean;
  /** Secrets only. */
  configured?: boolean;
}
export interface ConsoleSettingChange {
  id: string; name: string; old_value: unknown; new_value: unknown; reason: string;
  changed_at: string; changed_by: string; changed_by_login: string;
}
/** Provider configuration kinds the console edits (docs/provider-config.md, phase C1). */
export type IntegrationKind = "push_app" | "sms" | "sms_routes" | "email" | "whatsapp";
/** How a secret field reads back: whether a value is stored. Send it back unchanged to keep the value, "" to clear it, or a string to replace it. */
export interface IntegrationSecret { set: boolean }
export type IntegrationDocument = Record<string, unknown>;
export interface Integration {
  kind: IntegrationKind; name: string;
  /** `console` when a console value is stored, else `environment` (IM_PUSH_CONFIG). */
  source: "console" | "environment";
  /** Whether the environment has this item, so a reset returns to it. */
  environment: boolean;
  disabled: boolean;
  /** The item's fields; secret fields read as {"set": boolean}. */
  document: IntegrationDocument;
  /** The latest change other than a test; "0" when none. */
  revision: string;
  updated_at?: string; updated_by?: string;
  /** `unreadable`: the stored secrets do not decrypt and the environment value stays; `locked`: IM_CONSOLE_LOCK names the kind. */
  problem?: "unreadable" | "locked";
  /** SMS providers and the email gateway: the delivery report URL path with its key, to prefix with the public origin and give the provider. */
  report_path?: string;
}
export interface IntegrationKindInfo { kind: IntegrationKind; locked: boolean; single: boolean; secrets: string[] }
export interface Integrations {
  /** False without IM_SETTINGS_KEY: nothing can be saved. */
  editable: boolean; kinds: IntegrationKindInfo[]; items: Integration[];
}
/**
 * A save. Secret fields left out or sent as {"set": true} keep their value, "" clears one. The callback_key of an
 * SMS provider or the email gateway is generated when absent; `{"callback_key": {"rotate": true}}` replaces it.
 */
export interface IntegrationSave { document: IntegrationDocument; revision: string; reason: string; disabled?: boolean }
/** The target of a test: a device token (with `channel`), an E.164 number or an email address. */
export interface IntegrationProbe {
  to: string; channel?: "apns" | "pushkit" | "fcm"; subject?: string; text?: string; template?: string; locale?: string; params?: Record<string, string>;
}
export interface IntegrationTest { document?: IntegrationDocument; probe: IntegrationProbe; reason?: string }
export interface IntegrationResult { outcome: "accepted" | "retry" | "rejected" | "invalid_endpoint"; status: number; reason?: string; message_id?: string }
export interface IntegrationChange {
  id: string; kind: IntegrationKind; name: string; action: "save" | "disable" | "reset" | "test";
  /** Documents with secrets as "***"; null when absent. */
  old_document: IntegrationDocument | null; new_document: IntegrationDocument | null;
  /** A test's outcome and the end of the address. */
  result: { to?: string; channel?: string; outcome?: string; status?: number; reason?: string } | null;
  reason: string; changed_at: string; changed_by: string; changed_by_login: string;
}
export interface RealtimeUsers { connections: number; nodes: { node: string; connections: number; users: number }[]; users: OnlineUser[]; truncated?: boolean }
export interface ConversationContext extends ClientContext {
  client_ip?: string; location?: VisitorLocation; user_agent?: string; created_at?: string;
  requester: RequesterProfile & { attributes?: Record<string, string> };
  /** Absent when nothing is known; `online` is absent without realtime delivery. */
  presence?: { online?: boolean; last_seen_at?: string };
  /** Contact details the requester left instead of waiting. */
  contact?: LeftContact & { created_at: string };
  /** The name of the conversation's queue; absent without one. */
  queue_name?: string;
}

const webAddress = (value: string | undefined) => {
  if (!value || value.length > 2048) return undefined;
  try {
    const address = new URL(value);
    if (!/^https?:$/.test(address.protocol)) return undefined;
    // The fragment and credentials can hold tokens; the agent needs neither.
    address.hash = ""; address.username = ""; address.password = "";
    return address.href;
  } catch { return undefined; }
};
const clipText = (value: string | undefined, max: number) => {
  const text = (value ?? "").replace(/[\u0000-\u001f\u007f-\u009f]/g, " ").replace(/[\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/g, "").trim();
  return text ? Array.from(text).slice(0, max).join("") : undefined;
};

/** A query string of the set values, with its "?", or "" when none is set. */
function search(query: object) {
  const params = new URLSearchParams();
  for (const [name, value] of Object.entries(query)) if (value !== undefined && value !== "" && value !== false) params.set(name, String(value));
  const text = params.toString();
  return text ? "?" + text : "";
}

const contextLocalePattern = /^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$/;
const deviceLocalePattern = /^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8}){0,4}$/;
/** The browser language as a BCP 47 tag, if it matches `pattern`. */
function localeTag(pattern: RegExp) {
  const locale = globalThis.navigator?.language;
  return locale && locale.length <= 35 && pattern.test(locale) ? locale : undefined;
}
/** The IANA time zone of this device. */
function timeZoneName() {
  try {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return zone && zone.length <= 64 ? zone : undefined;
  } catch { return undefined; }
}

/**
 * Collects the page context that a browser can report when it creates a
 * conversation. Pass `extra` to describe the item or the app. Values that
 * the server would reject are left out.
 */
export function pageContext(extra: ClientContext = {}): ClientContext {
  const agent = globalThis.navigator?.userAgent ?? "";
  const channel: ContextChannel = /Electron\//.test(agent) ? "desktop" : /MiniProgram|miniProgram/.test(agent) ? "mini_program"
    : /Mobi|Android|iPhone|iPad|HarmonyOS/.test(agent) ? "h5" : "web";
  const context: ClientContext = {
    channel,
    page_url: webAddress(globalThis.location?.href),
    page_title: clipText(globalThis.document?.title, 200),
    referrer: webAddress(globalThis.document?.referrer),
    locale: localeTag(contextLocalePattern),
    time_zone: timeZoneName(),
    ...extra,
  };
  if (context.item) {
    const item: ContextItem = { ...context.item, title: clipText(context.item.title, 200), id: clipText(context.item.id, 128),
      price: clipText(context.item.price, 32), url: webAddress(context.item.url),
      variant_id: clipText(context.item.variant_id, 128), variant: clipText(context.item.variant, 120) };
    context.item = Object.values(item).some((value) => value !== undefined) ? item : undefined;
  }
  return Object.fromEntries(Object.entries(context).filter(([, value]) => value !== undefined)) as ClientContext;
}

/** Summarizes a User-Agent string for agents. */
export function describeUserAgent(agent = "") {
  const version = (pattern: RegExp) => pattern.exec(agent)?.[1]?.replace(/_/g, ".");
  const os = /HarmonyOS/.test(agent) ? "HarmonyOS" : /iPhone|iPad|iPod/.test(agent) ? "iOS " + (version(/OS (\d+[_.]\d+)/) ?? "")
    : /Android/.test(agent) ? "Android " + (version(/Android (\d+(?:\.\d+)?)/) ?? "") : /Windows NT/.test(agent) ? "Windows"
    : /Mac OS X/.test(agent) ? "macOS" : /CrOS/.test(agent) ? "ChromeOS" : /Linux/.test(agent) ? "Linux" : "";
  const app = /MicroMessenger/.test(agent) ? "WeChat" : /AlipayClient/.test(agent) ? "Alipay" : /DingTalk/.test(agent) ? "DingTalk"
    : /Electron\//.test(agent) ? "Desktop app" : "";
  const browser = /Edg\//.test(agent) ? "Edge" : /OPR\//.test(agent) ? "Opera" : /SamsungBrowser/.test(agent) ? "Samsung Internet"
    : /Firefox\//.test(agent) ? "Firefox" : /CriOS|Chrome\//.test(agent) ? "Chrome" : /Safari\//.test(agent) ? "Safari" : "";
  return { os: os.trim(), browser, app, mobile: /Mobi|Android|iPhone|iPad/.test(agent) };
}
export type AttachmentPreview = "image" | "audio" | "video" | "pdf";
const previewTypes: Record<string, [AttachmentPreview, string]> = {
  jpg: ["image", "image/jpeg"], jpeg: ["image", "image/jpeg"], png: ["image", "image/png"],
  gif: ["image", "image/gif"], webp: ["image", "image/webp"], bmp: ["image", "image/bmp"], avif: ["image", "image/avif"],
  mp3: ["audio", "audio/mpeg"], wav: ["audio", "audio/wav"], m4a: ["audio", "audio/mp4"], aac: ["audio", "audio/aac"],
  ogg: ["audio", "audio/ogg"], oga: ["audio", "audio/ogg"], opus: ["audio", "audio/ogg"], flac: ["audio", "audio/flac"],
  mp4: ["video", "video/mp4"], m4v: ["video", "video/mp4"], webm: ["video", "video/webm"], mov: ["video", "video/quicktime"],
  pdf: ["pdf", "application/pdf"],
};

/**
 * Chooses how a client can present an attachment. Voice messages use the
 * media type verified by the server. Other files are stored as opaque bytes,
 * so the preview follows the file extension and falls back to a download.
 */
export function attachmentPreview(attachment: Pick<Attachment, "name" | "kind" | "media_type">): { kind: AttachmentPreview; type: string } | undefined {
  if (attachment.kind === "voice") return { kind: "audio", type: attachment.media_type };
  const extension = /\.([a-z0-9]{1,5})$/i.exec(attachment.name)?.[1].toLowerCase();
  const match = extension ? previewTypes[extension] : undefined;
  return match && { kind: match[0], type: match[1] };
}

export interface Call {
  id: string;
  conversation_id: string;
  caller_id: string;
  callee_id: string;
  state: "ringing" | "accepted" | "declined" | "ended" | "expired";
  deadline: string;
  provider: { provider: string; version: string };
}

export interface CallCredentials {
  provider: string;
  room: string;
  participant: string;
  expires_at: string;
  token: string;
  app_id?: string;
}

export interface SupportClientOptions {
  /** Push app ID from the server's push configuration. Unset, the server uses `default`. */
  appID?: string;
}

export type NotificationKind = "transactional" | "marketing";
/** A channel a person can switch separately for each category. */
export type NotificationChannel = "push" | "sms" | "email" | "whatsapp";

/** One notification category and the signed-in person's choice for it. */
export interface NotificationCategory {
  key: string;
  kind: NotificationKind;
  /** Localized name. */
  name: string;
  description?: string;
  enabled: boolean;
  /** Locked categories cannot be switched; changing one fails with 409. */
  locked: boolean;
  default_enabled: boolean;
  /** Whether each channel is on; a channel without its own choice follows the category. Newer servers may add channels. */
  channels: Record<NotificationChannel, boolean> & Record<string, boolean>;
}

export interface NotificationPreferences {
  app: string;
  /** Whether marketing notifications are on as a whole. */
  marketing: boolean;
  categories: NotificationCategory[];
}

/** One notification in the signed-in person's in-app inbox, rendered for the requested locale. */
export interface InboxNotification {
  id: string;
  category: string;
  title?: string;
  body?: string;
  /** Client-side localization key and arguments, when the notification carries them. */
  loc_key?: string;
  loc_args?: string[];
  link?: string;
  image?: string;
  data?: Record<string, string>;
  created_at: string;
  /** Absent while unread. */
  read_at?: string;
}

/** A page of the inbox, newest first; pass `next` back as `cursor`. `unread` counts every unread item of the app. */
export interface NotificationInbox { items: InboxNotification[]; next?: string; unread: number }
/**
 * Pages the inbox of `app` (default: the configured app ID) with text in
 * `locale`; `limit` is 1–100, 30 by default; `unread` lists unread items only.
 */
export interface NotificationInboxQuery { app?: string; locale?: string; cursor?: string; limit?: number; unread?: boolean }

/** One topic the signed-in person is in; the business server adds members and the person may leave. */
export interface NotificationTopic { topic: string; subscribed_at: string }

export class APIError extends Error {
  constructor(readonly status: number, message: string) { super(message); }
}

export class SupportClient {
  private readonly baseURL: URL;

  constructor(private readonly token?: string, baseURL = window.location.origin, private readonly options: SupportClientOptions = {}) {
    this.baseURL = new URL(baseURL);
  }

  openGuest(tenant: string) {
    return this.request<Session>("POST", "/v1/tenants/" + encodeURIComponent(tenant) + "/guest-sessions");
  }

  identity() { return this.request<SessionInfo>("GET", "/v1/session"); }
  /** A one-time code that opens a page as this session's owner, valid for a minute. */
  createHandoff() { return this.request<Handoff>("POST", "/v1/session/handoffs"); }
  /** Exchanges a one-time hand-off code for a new session of the same person. */
  redeemHandoff(code: string) { return this.request<Session>("POST", "/v1/session/handoffs/redeem", { code }); }
  /** Opens a platform support session for an agent of a linked merchant tenant. */
  openPlatformSupport() { return this.request<Session>("POST", "/v1/platform-support/sessions"); }

  /** Whether this request may use the one-time setup form. */
  setupState() { return this.request<{ available: boolean; code_required?: boolean }>("GET", "/v1/setup"); }
  /** Creates the first organization and administrator and signs in. `code` is the setup code from the server log; every request needs it, including one made on the server itself. */
  setupFirstAdmin(form: { name: string; slug: string; login: string; password: string; code: string }) {
    return this.request<Session>("POST", "/v1/setup", form);
  }

  staffLogin(tenant: string, login: string, password: string) {
    return this.request<Session>("POST", "/v1/staff/login", { tenant, login, password });
  }

  acceptInvitation(token: string, password: string) {
    return this.request<{ completed: boolean }>("POST", "/v1/staff/invitations/accept", { token, password });
  }

  inviteStaff(login: string) { return this.request<Invitation>("POST", "/v1/staff/invitations", { login }); }

  /** Up to 100 staff accounts after a login, in login order. */
  staffMembers(query: StaffQuery = {}) {
    return this.request<StaffMember[]>("GET", "/v1/staff" + search(query));
  }

  disableStaff(id: string) {
    return this.request<{ completed: boolean }>("POST", "/v1/staff/" + encodeURIComponent(id) + "/disable");
  }

  logout() { return this.request<{ completed: boolean }>("POST", "/v1/session/logout"); }

  createTicket(conversationID: string) { return this.request<Ticket>("POST", this.room(conversationID) + "/ticket"); }

  tickets(after = "", status?: TicketStatus, limit = 30) {
    const query = new URLSearchParams({ after, limit: String(limit) });
    if (status) query.set("status", status);
    return this.request<Ticket[]>("GET", "/v1/tickets?" + query);
  }

  ticketSLAPolicy(queueID = "") {
    return this.request<TicketSLAPolicy>("GET", "/v1/tickets/sla-policy?" + new URLSearchParams({ queue_id: queueID }));
  }

  setTicketSLAPolicy(queueID: string, resolutionMinutes: number, firstResponseMinutes?: number, businessHours?: BusinessHours, escalateOverdue?: boolean) {
    return this.request<TicketSLAPolicy>("PUT", "/v1/tickets/sla-policy?" + new URLSearchParams({ queue_id: queueID }),
      { resolution_minutes: resolutionMinutes, first_response_minutes: firstResponseMinutes, business_hours: businessHours, escalate_overdue: escalateOverdue });
  }

  ticket(id: string) { return this.request<Ticket>("GET", "/v1/tickets/" + encodeURIComponent(id)); }

  ticketEvents(id: string, after = 0, limit = 30) {
    return this.request<TicketEvent[]>("GET", "/v1/tickets/" + encodeURIComponent(id) + "/events?" +
      new URLSearchParams({ after: String(after), limit: String(limit) }));
  }

  /** Up to 100 agents who can take the ticket, after a login; `q` matches logins and names. */
  ticketAssignees(id: string, after = "", q = "") {
    return this.request<StaffRef[]>("GET", "/v1/tickets/" + encodeURIComponent(id) +
      "/assignees" + search({ after, q }));
  }

  updateTicketWork(id: string, revision: number, action: TicketWorkAction, value: string) {
    return this.request<Ticket>("PATCH", "/v1/tickets/" + encodeURIComponent(id), { revision, action, value });
  }

  changeTicketStatus(id: string, revision: number, status: TicketStatus) {
    return this.request<Ticket>("PUT", "/v1/tickets/" + encodeURIComponent(id) + "/status", { revision, status });
  }

  conversations() { return this.request<Conversation[]>("GET", "/v1/conversations"); }

  inbox(query = "", cursor = "", limit = 30) {
    const params = new URLSearchParams({ q: query, cursor, limit: String(limit) });
    return this.request<InboxPage>("GET", "/v1/conversations/page?" + params);
  }

  /** One conversation as the inbox lists it; 404 when it is not in the caller's inbox. */
  conversation(id: string) { return this.request<InboxItem>("GET", this.room(id)); }

  markRead(id: string, sequence: number) {
    return this.request<{ completed: boolean }>("PUT", this.room(id) + "/read", { sequence });
  }

  routing() { return this.request<Routing>("GET", "/v1/routing"); }

  availability(available: boolean) {
    return this.request<Routing>("PUT", "/v1/routing/availability", { available });
  }

  knowledge(query: string, after = "", drafts = false) {
    return this.request<Article[]>("GET", "/v1/knowledge/articles?" + new URLSearchParams({ q: query, after, drafts: String(drafts) }));
  }

  article(id: string, draft = false) {
    return this.request<Article>("GET", "/v1/knowledge/articles/" + encodeURIComponent(id) + "?draft=" + draft);
  }

  saveArticle(title: string, body: string, article?: Article) {
    const base = "/v1/knowledge/articles";
    if (!article) return this.request<Article>("POST", base, { title, body });
    return this.request<Article>("PUT", base + "/" + encodeURIComponent(article.id), { title, body, revision: article.revision });
  }

  publishArticle(article: Article, published: boolean) {
    return this.request<Article>("PUT", "/v1/knowledge/articles/" + encodeURIComponent(article.id) + "/publication",
      { published, revision: article.revision });
  }

  /** Quick replies this session can see, ranked; pass `conversation_id` for the replies that fit a conversation. */
  quickReplies(query: QuickReplyQuery = {}) {
    return this.request<QuickReplyPage>("GET", "/v1/quick-replies" + search(query));
  }

  quickReply(id: string) { return this.request<QuickReply>("GET", this.quickReplyPath(id)); }

  /** Creates a quick reply, for example from the text of a sent message. */
  createQuickReply(input: QuickReplyInput) { return this.request<QuickReply>("POST", "/v1/quick-replies", input); }

  /** Changes a quick reply; a stale `revision` answers 409. */
  updateQuickReply(reply: Pick<QuickReply, "id" | "revision">, change: QuickReplyChange) {
    return this.request<QuickReply>("PATCH", this.quickReplyPath(reply.id), { ...change, revision: reply.revision });
  }

  deleteQuickReply(id: string) { return this.request<{ completed: boolean }>("DELETE", this.quickReplyPath(id)); }

  /** Counts an insertion of the reply; the count ranks replies. */
  useQuickReply(id: string) { return this.request<QuickReply>("POST", this.quickReplyPath(id) + "/use"); }

  /** Creates or updates shared replies by external key (administrators; up to 100, all or none). */
  syncQuickReplies(items: QuickReplySyncItem[]) {
    return this.request<QuickReplySyncResult[]>("PUT", "/v1/quick-replies/external", { items });
  }

  /** Deletes shared replies by external key (administrators; up to 100); unknown keys are ignored. */
  deleteSyncedQuickReplies(externalKeys: string[]) {
    return this.request<{ deleted: number }>("POST", "/v1/quick-replies/external/deletions", { external_keys: externalKeys });
  }

  operationsReport(from: string, to: string, queue: string, afterAgent = "") {
    return this.request<OperationsReport>("GET", "/v1/reports/operations?" +
      new URLSearchParams({ from, to, queue, after_agent: afterAgent }));
  }

  /**
   * Registers a push token with the configured app ID and this device's
   * locale and time zone; values the server would reject are left out.
   */
  registerPushDevice(installationID: string, platform: "apns" | "pushkit" | "fcm", token: string) {
    return this.request<{ completed: boolean }>("PUT", "/v1/devices/" + encodeURIComponent(installationID) + "/" + platform,
      { token, app_id: this.options.appID, locale: localeTag(deviceLocalePattern), time_zone: timeZoneName() });
  }

  unregisterPushDevice(installationID: string, platform: "apns" | "pushkit" | "fcm") {
    return this.request<{ completed: boolean }>("DELETE", "/v1/devices/" + encodeURIComponent(installationID) + "/" + platform);
  }

  /** Lists notification categories with the signed-in person's choices. Defaults to the configured app ID. */
  async notificationPreferences(app = this.options.appID, locale?: string) {
    const preferences = await this.request<NotificationPreferences>("GET", "/v1/notification-preferences" + search({ app, locale }));
    return { ...preferences, categories: preferences.categories ?? [] };
  }

  /**
   * Switches one category, or every marketing category with `"*"`, for one
   * channel or every channel (`"*"`, the server default).
   */
  setNotificationPreference(app: string, category: string, enabled: boolean, channel?: NotificationChannel | "*") {
    return this.request<{ completed: boolean }>("PUT", "/v1/notification-preferences/" + encodeURIComponent(app) + "/" +
      encodeURIComponent(category), { enabled, channel });
  }

  /** One page of the signed-in person's in-app inbox with the unread count. */
  async notificationInbox({ app = this.options.appID, locale, cursor, limit, unread }: NotificationInboxQuery = {}) {
    const inbox = await this.request<NotificationInbox>("GET", "/v1/notification-inbox" +
      search({ app, locale, cursor, limit, unread }));
    return { ...inbox, items: inbox.items ?? [] };
  }

  /** Marks inbox items read (up to 100). Returns how many were unread. */
  markNotificationsRead(ids: string[], app = this.options.appID) {
    return this.request<{ updated: number }>("POST", "/v1/notification-inbox/read", { app, ids });
  }

  /** Marks every inbox item of the app read. Returns how many were unread. */
  markAllNotificationsRead(app = this.options.appID) {
    return this.request<{ updated: number }>("POST", "/v1/notification-inbox/read", { app, all: true });
  }

  /** Removes one item from the inbox; an unknown item fails with 404. */
  deleteInboxNotification(id: string) {
    return this.request<{ completed: boolean }>("DELETE", "/v1/notification-inbox/" + encodeURIComponent(id));
  }

  /** The topics the signed-in person is in for `app` (default: the configured app ID), in key order. */
  async notificationTopics(app = this.options.appID) {
    const list = await this.request<{ topics: NotificationTopic[] | null }>("GET", "/v1/notification-topics" + search({ app }));
    return list.topics ?? [];
  }

  /** Leaves one topic of `app` (default: the configured app ID, else `default`); a topic the person is not in fails with 404. */
  leaveNotificationTopic(topic: string, app = this.options.appID ?? "default") {
    return this.request<{ completed: boolean }>("DELETE", "/v1/notification-topics/" + encodeURIComponent(app) + "/" +
      encodeURIComponent(topic));
  }

  staffSchedule(actorID: string) {
    return this.request<AgentSchedule>("GET", "/v1/staff/" + encodeURIComponent(actorID) + "/schedule");
  }

  setStaffSchedule(actorID: string, schedule: AgentSchedule) {
    return this.request<AgentSchedule>("PUT", "/v1/staff/" + encodeURIComponent(actorID) + "/schedule", schedule);
  }

  setCapacity(actorID: string, capacity: number) {
    return this.request<{ completed: boolean }>("PUT", "/v1/staff/" + encodeURIComponent(actorID) + "/capacity", { capacity });
  }

  /** One page of the session's queues in name order. */
  queues(query: QueueQuery = {}) { return this.request<Page<Queue>>("GET", "/v1/queues" + search(query)); }

  createQueue(name: string) { return this.request<Queue>("POST", "/v1/queues", { name }); }

  setQueueMember(queue: string, agent: string, member: boolean) {
    return this.request<{ completed: boolean }>("PUT", "/v1/queues/" + encodeURIComponent(queue) + "/members/" + encodeURIComponent(agent), { member });
  }

  queueMembers(queue: string, after = "") {
    return this.request<StaffRef[]>("GET", "/v1/queues/" + encodeURIComponent(queue) + "/members?after=" + encodeURIComponent(after));
  }

  create(subject: string, key: string, queueID = "", context?: ClientContext) {
    return this.request<Conversation>("POST", "/v1/conversations", { request_key: key, subject, queue_id: queueID || undefined, context });
  }

  /** Returns what agents may see about the requester of a chat conversation. */
  conversationContext(id: string) { return this.request<ConversationContext>("GET", this.room(id) + "/context"); }
  /** Points the requester's own open conversation at another item, such as a product they came back from. */
  changeConversationItem(id: string, item: ContextItem) {
    return this.request<ContextItem>("PUT", this.room(id) + "/context/item", item);
  }
  /** The requester's place in the queue. */
  queueStatus(id: string) { return this.request<QueueStatus>("GET", this.room(id) + "/queue"); }
  /** Leaves contact details instead of waiting; the conversation stays in its queue. */
  leaveMessage(id: string, contact: LeftContact) { return this.request<QueueStatus>("POST", this.room(id) + "/leave-message", contact); }
  /** Reads an article that the bot suggested in this conversation. */
  suggestedArticle(id: string, article: string) {
    return this.request<SuggestedArticle>("GET", this.room(id) + "/articles/" + encodeURIComponent(article));
  }
  /** Connected users of the tenant across replicas. Admins only. */
  realtimeUsers() { return this.request<RealtimeUsers>("GET", "/v1/realtime/users"); }

  /** Live dashboard of one tenant; operators may pass any slug or `*`. */
  consoleLive(tenant = "") {
    return this.request<ConsoleLive>("GET", "/v1/console/live" + (tenant ? "?tenant=" + encodeURIComponent(tenant) : ""));
  }

  /** Monitoring history of one tenant, oldest first; operators may pass any slug or `*`. */
  consoleTrends(tenant = "", range: ConsoleTrendRange = "1h") {
    const query = new URLSearchParams({ range });
    if (tenant) query.set("tenant", tenant);
    return this.request<ConsoleTrends>("GET", "/v1/console/trends?" + query);
  }

  /** A page of the organizations directly under the caller's tenant, in slug order. Tenant admins only. */
  consoleChildren(query: ConsoleChildQuery = {}) {
    return this.request<Page<ConsoleChild>>("GET", "/v1/console/children" + search(query));
  }

  /** Platform overview for operators; `q` filters tenants by slug prefix. */
  consoleOverview(q = "") {
    return this.request<ConsoleOverview>("GET", "/v1/console/overview" + (q ? "?q=" + encodeURIComponent(q) : ""));
  }

  consoleSettings() { return this.request<ConsoleSetting[]>("GET", "/v1/console/settings"); }

  /** Whether anonymous visitors may chat with the administrator's organization. */
  guestAccess() { return this.request<GuestAccess>("GET", "/v1/console/guest-access"); }
  setGuestAccess(open: boolean) { return this.request<GuestAccess>("PUT", "/v1/console/guest-access", { open }); }
  /** One page of the organization's queues with the values each sets itself, in name order. Tenant admins only. */
  queuePolicies(query: QueuePolicyQuery = {}) { return this.request<Page<QueueOverrides>>("GET", "/v1/console/queue-policies" + search(query)); }
  /** One queue's policy with the values in force; "default" is the organization default. Tenant admins only. */
  queuePolicy(queue: string) { return this.request<QueuePolicy>("GET", "/v1/console/queue-policies/" + encodeURIComponent(queue)); }
  /** Replaces a queue's overrides; omitted or null fields inherit the platform default. */
  updateQueuePolicy(queue: string, change: QueuePolicyChange) {
    return this.request<{ completed: boolean }>("PUT", "/v1/console/queue-policies/" + encodeURIComponent(queue), change);
  }

  updateConsoleSetting(name: string, value: ConsoleSettingValue, revision: string, reason: string) {
    return this.request<ConsoleSetting>("PUT", this.setting(name), { value, revision, reason });
  }

  resetConsoleSetting(name: string, revision: string, reason: string) {
    return this.request<ConsoleSetting>("DELETE", this.setting(name) + "?" + new URLSearchParams({ revision, reason }));
  }

  /** Setting changes, newest first, 50 per page. */
  consoleSettingChanges(after = "") {
    return this.request<ConsoleSettingChange[]>("GET", "/v1/console/settings/changes" + (after ? "?after=" + encodeURIComponent(after) : ""));
  }

  /** Every notification provider item with its source and revision; secrets read as {"set": boolean}. Operators only. */
  consoleIntegrations() { return this.request<Integrations>("GET", "/v1/console/integrations"); }

  private integration(kind: IntegrationKind, name: string) {
    return "/v1/console/integrations/" + encodeURIComponent(kind) + "/" + encodeURIComponent(name);
  }

  /** Creates or replaces a console value; `disabled` keeps the document but leaves the item out. */
  saveIntegration(kind: IntegrationKind, name: string, save: IntegrationSave) {
    return this.request<{ completed: boolean }>("PUT", this.integration(kind, name), save);
  }

  /** Removes the console value: the environment's applies again, or the item goes. */
  resetIntegration(kind: IntegrationKind, name: string, revision: string, reason: string) {
    return this.request<{ completed: boolean }>("DELETE", this.integration(kind, name) + "?" + new URLSearchParams({ revision, reason }));
  }

  /** Sends one test message with the submitted (unsaved) document, or with the item in effect; nothing is saved. */
  testIntegration(kind: IntegrationKind, name: string, test: IntegrationTest) {
    return this.request<IntegrationResult>("POST", this.integration(kind, name) + "/test", test);
  }

  /** Saves, disables, resets and tests, newest first, 50 per page. */
  consoleIntegrationChanges(query: { kind?: IntegrationKind; after?: string } = {}) {
    return this.request<IntegrationChange[]>("GET", "/v1/console/integrations/changes" + search(query));
  }

  /** Replaces the platform default sending policy; organizations' own policies stay theirs. Operators only. */
  updateNotificationPolicy(policy: NotificationPolicy, reason: string) {
    return this.request<{ completed: boolean }>("PUT", "/v1/console/notification-policy", { policy, reason });
  }

  /** Business notifications with their delivery counts. Administrators read their own organization; operators any, or `*`. */
  consoleNotifications(query: NotificationRecordQuery = {}) {
    return this.request<NotificationPage<NotificationRecord>>("GET", "/v1/console/notifications" + search(query));
  }

  /** One business notification with each target's deliveries. */
  consoleNotification(id: string, tenant = "") {
    return this.request<NotificationDetail>("GET", "/v1/console/notifications/" + encodeURIComponent(id) + search({ tenant }));
  }

  /** Deliveries of every source: IM messages, IM calls and business notifications. */
  consoleNotificationDeliveries(query: NotificationRecordQuery = {}) {
    return this.request<NotificationPage<NotificationDelivery>>("GET", "/v1/console/notification-deliveries" + search(query));
  }

  /** One delivery with each provider attempt. */
  consoleNotificationDelivery(id: number | string, tenant = "") {
    return this.request<NotificationDeliveryDetail>("GET", "/v1/console/notification-deliveries/" + encodeURIComponent(String(id)) + search({ tenant }));
  }

  /** Daily sends by channel, provider and dialing region, newest day first (up to 2000 rows). */
  consoleNotificationUsage(query: NotificationUsageQuery = {}) {
    return this.request<{ items: NotificationUsage[] | null }>("GET", "/v1/console/notification-usage" + search(query));
  }

  /** The organization's own and effective sending policy; operators name another organization (not `*`). */
  consoleNotificationPolicy(tenant = "") {
    return this.request<NotificationPolicyView>("GET", "/v1/console/notification-policy" + search({ tenant }));
  }

  /** Audit events of devices, categories, preferences and notifications. */
  consoleNotificationAudit(query: NotificationRecordQuery = {}) {
    return this.request<NotificationPage<NotificationAuditRecord>>("GET", "/v1/console/notification-audit" + search(query));
  }

  claim(id: string) { return this.request<Conversation>("POST", this.room(id) + "/claim"); }

  /** Up to 100 agents who can take over the conversation, after a login; `q` matches logins and names. */
  transferTargets(after = "", roomID = "", q = "") {
    return this.request<StaffRef[]>("GET", "/v1/conversations/transfer-targets" + search({ after, conversation_id: roomID, q }));
  }

  transfer(id: string, agentID: string) {
    return this.request<Conversation>("POST", this.room(id) + "/transfer", { agent_id: agentID });
  }

  close(id: string) { return this.request<Conversation>("POST", this.room(id) + "/close"); }

  send(id: string, body: string, key: string) {
    return this.request<Message>("POST", this.room(id) + "/messages", { request_key: key, body });
  }

  /** Sends a card such as the product the requester was viewing. Retries must reuse the key. */
  sendCard(id: string, card: Card, key: string) {
    return this.request<Message>("POST", this.room(id) + "/cards", { request_key: key, card });
  }

  history(id: string, after = 0) {
    return this.request<Message[]>("GET", this.room(id) + "/messages?limit=100&after=" + after);
  }

  /**
   * The latest messages before a sequence, oldest first: `last_sequence + 1`
   * opens a conversation at its newest page, the oldest loaded sequence pages back.
   */
  earlierHistory(id: string, before: number, limit = 50) {
    return this.request<Message[]>("GET", this.room(id) + "/messages?limit=" + limit + "&before=" + before);
  }

  capabilities() { return this.request<Capabilities>("GET", "/v1/capabilities"); }

  /**
   * Searches the platform's product catalog live; agents only. Fails with 404 when
   * the catalog is not configured (`capabilities().catalog`) and with 503 and the
   * message "catalog_unavailable" when the platform cannot be reached.
   */
  catalogProducts(query: CatalogQuery = {}) {
    const params = new URLSearchParams();
    for (const [name, value] of Object.entries(query)) if (value !== undefined && value !== "") params.set(name, String(value));
    const search = params.toString();
    return this.request<CatalogPage>("GET", "/v1/catalog/products" + (search ? "?" + search : ""));
  }

  /**
   * One catalog product with its variants. Agents may look up any product; a requester
   * only the product of their conversation's context, and must pass the conversation.
   */
  catalogProduct(id: string, conversationID = "") {
    const search = conversationID ? "?" + new URLSearchParams({ conversation_id: conversationID }) : "";
    return this.request<CatalogProduct>("GET", "/v1/catalog/products/" + encodeURIComponent(id) + search);
  }

  /**
   * Sends a product card the server builds from the catalog; the assigned agent only.
   * A product with variants needs `variantID` (400 "variant_required"); an unknown one
   * answers 400 "unknown_variant". Retries must reuse the key.
   */
  sendCatalogCard(id: string, productID: string, variantID: string | undefined, key: string) {
    return this.request<Message>("POST", this.room(id) + "/catalog-cards", { request_key: key, product_id: productID, variant_id: variantID || undefined });
  }

  async sendAttachment(id: string, content: Blob, name: string, kind: Attachment["kind"], key: string, signal?: AbortSignal) {
    const params = new URLSearchParams({ name, kind });
    const response = await this.fetch("POST", this.room(id) + "/attachments?" + params, {
      body: content, signal, headers: { "Content-Type": "application/octet-stream", "Idempotency-Key": key },
    });
    return response.json() as Promise<Message>;
  }

  async downloadAttachment(id: string, sequence: number, signal?: AbortSignal) {
    const response = await this.fetch("GET", this.room(id) + "/attachments/" + sequence, { signal });
    return response.blob();
  }

  activeCalls() { return this.request<Call[]>("GET", "/v1/calls"); }

  latestCall(id: string) { return this.request<Call>("GET", this.room(id) + "/calls/latest"); }

  startCall(id: string, key: string) {
    return this.request<Call>("POST", this.room(id) + "/calls", { request_key: key });
  }

  changeCallState(id: string, callID: string, action: "accept" | "decline" | "end") {
    return this.request<Call>("POST", this.call(id, callID) + "/state", { action });
  }

  callCredentials(id: string, callID: string) {
    return this.request<CallCredentials>("POST", this.call(id, callID) + "/credentials");
  }

  watch(onSync: () => void, onState: (state: string) => void) {
    if (!this.token) throw new Error("需要会话令牌");
    const endpoint = new URL("/connection/websocket", this.baseURL);
    endpoint.protocol = this.baseURL.protocol === "https:" ? "wss:" : "ws:";
    const socket = new Centrifuge(endpoint.toString(), { token: this.token });
    socket.on("connected", () => { onState("实时在线"); onSync(); });
    socket.on("connecting", () => onState("实时连接中"));
    socket.on("disconnected", () => onState("实时断开 · 使用历史同步"));
    socket.on("publication", ({ data }) => { if (data?.type === "sync") onSync(); });
    socket.connect();
    const interval = window.setInterval(onSync, 15000);
    return () => { window.clearInterval(interval); socket.disconnect(); };
  }

  private call(id: string, callID: string) { return this.room(id) + "/calls/" + encodeURIComponent(callID); }

  private setting(name: string) { return "/v1/console/settings/" + encodeURIComponent(name); }

  private room(id: string) { return "/v1/conversations/" + encodeURIComponent(id); }

  private quickReplyPath(id: string) { return "/v1/quick-replies/" + encodeURIComponent(id); }

  private async request<T>(method: string, path: string, body?: object): Promise<T> {
    const headers = new Headers({ Accept: "application/json" });
    if (body) headers.set("Content-Type", "application/json");
    const response = await this.fetch(method, path, { headers, body: body && JSON.stringify(body) });
    return response.json() as Promise<T>;
  }

  private async fetch(method: string, path: string, init: RequestInit) {
    const headers = new Headers(init.headers);
    if (this.token) headers.set("Authorization", "Bearer " + this.token);
    const response = await globalThis.fetch(new URL(path, this.baseURL), { ...init, method, headers });
    if (!response.ok) {
      const failure = await response.json().catch(() => null);
      throw new APIError(response.status, failure?.detail || "请求失败（" + response.status + "）");
    }
    return response;
  }
}
