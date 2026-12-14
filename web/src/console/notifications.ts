import {
  APIError, type NotificationAuditRecord, type NotificationDelivery, type NotificationDeliveryDetail, type NotificationDetail, type NotificationPage,
  type NotificationPolicy, type NotificationPolicyView, type NotificationRecord, type NotificationRecordQuery, type NotificationState, type NotificationUsage, type NotificationUsageQuery,
  type SupportClient,
} from "../sdk";
import {
  type ConsoleRoute, type NotificationFilters, type NotificationTab, auditEntities, auditSources, deliverySources, formatConsole, formatHelp, notificationChannels,
  notificationStates,
} from "../routes";
import { tenantPicker } from "./live";
import {
  type Column, type ConsoleAddress, type Key, type View, badge, dateTime, errorText, h, locale, notice, num, skeleton, t, table, tCount, timeZone, tOr,
} from "./ui";

/**
 * Notification records (docs/notifications.md): business notifications with
 * their delivery counts, every delivery with its provider attempts, and the
 * audit trail, and daily usage per channel and provider. Read only.
 * Administrators see their own organization; operators pick any organization or
 * all of them. Records are loaded a page at a time; a notification or a
 * delivery opens in a drawer (a full-screen sheet on phones). Usage is one
 * request of up to 2000 rows for at most 400 UTC days. The policy tab shows the
 * organization's effective sending policy and which values it inherits; the
 * business server sets organizations' policies. An operator viewing the
 * platform's own organization edits the platform default
 * (/console/notifications/policy/edit) while that organization has no policy
 * of its own, since only then is the effective policy the default.
 */

type Route = Extract<ConsoleRoute, { page: "notifications" }>;
type Row = NotificationRecord | NotificationDelivery | NotificationAuditRecord;

const pageSize = 50;
const tabs: [NotificationTab, Key][] = [["business", "tabBusiness"], ["deliveries", "tabDeliveries"], ["audit", "tabAudit"], ["usage", "tabUsage"], ["policy", "tabPolicy"]];
/** The filters each tab sends; the address keeps only these. */
const tabFilters: Record<NotificationTab, (keyof NotificationFilters)[]> = {
  business: ["category"], deliveries: ["state", "channel", "source", "notification", "actor"], audit: ["source", "entity"], usage: ["channel"], policy: [],
};
const emptyKey: Record<NotificationTab, Key> = { business: "noNotifications", deliveries: "noDeliveries", audit: "noAudit", usage: "noUsage", policy: "policyNoOwn" };
/** The channels a marketing cap can name, in display order. */
const marketingChannels = ["push", "sms", "email", "whatsapp"];
/** The server's bounds of policy values (notify.Policy.validate). */
const marketingMax = 1000;
const policyMax = 10_000_000;

/** The platform default policy as the editor holds it: times as HH:MM and limits as text, empty for no limit. */
interface PolicyDraft {
  quiet: boolean; start: string; end: string; zone: string; daily: Record<string, string>; sms: string; rate: string; reason: string;
  confirm?: boolean; busy?: boolean; message?: { text: string; tone: "bad" | "warn" };
}
const fromClock = (text: string) => { const [hours, minutes] = text.split(":").map(Number); return hours * 60 + minutes; };
/** The server's limits for usage: days between the first and last day, rows per answer, and the default span. */
const usageMaxDays = 400;
const usageMaxRows = 2000;
const usageDefaultDays = 30;

/** Badge tones by state: done, failed, waiting or not sent. */
const stateTone: Record<string, string> = {
  delivered: "ok", accepted: "ok", queued: "", retry: "warn", rejected: "bad", invalid_endpoint: "bad", expired: "warn", skipped: "muted", canceled: "muted",
};
const stateBadge = (state: string) => badge(tOr("state_" + state, state), "state-" + (stateTone[state] ?? ""));
const channelLabel = (channel?: string) => channel ? tOr("channel_" + channel, channel) : "—";
/** The stored hint is all the console ever shows of an endpoint: an email domain, or the last four characters of a token or phone number. */
const endpoint = (hint?: string) => !hint ? "—" : h("code", {}, hint.includes(".") ? "@" + hint : "…" + hint.slice(-4));
const reason = (code?: string) => code ? h("code", { class: "reason" }, code) : "—";
const time = (iso?: string) => iso ? h("time", { datetime: iso }, dateTime(iso)) : "—";
/** A dialing prefix as it is dialled. */
const region = (prefix?: string) => prefix ? "+" + prefix : "—";
const segments = (count?: number) => count ? tCount("segmentsCount", count) : null;
/** How a delivery was routed: target position, fallback step, SMS provider, dialing prefix and parts; null when nothing is known. */
function routing(d: NotificationDelivery) {
  const parts = [
    d.target_index !== undefined ? h("span", { class: "hint" }, t("targetShort", { n: num(d.target_index + 1) })) : null,
    d.step ? badge(t("stepFallback", { n: num(d.step) }), "state-warn") : null,
    d.provider ? h("code", {}, d.provider) : null,
    d.region ? h("span", {}, region(d.region)) : null,
    d.segments ? h("span", { class: "hint" }, segments(d.segments)!) : null,
  ].filter((part): part is HTMLElement => !!part);
  return parts.length ? h("span", { class: "stack" }, ...parts) : null;
}

/** A UTC day (YYYY-MM-DD) as a localized date. */
const utcDay = (day: string) => new Intl.DateTimeFormat(locale(), { dateStyle: "medium", timeZone: "UTC" }).format(new Date(day + "T00:00:00Z"));
/** A UTC day `days` away from `day`, as YYYY-MM-DD. */
function shiftDay(day: string, days: number) {
  const date = new Date(day + "T00:00:00Z");
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}
const todayUTC = () => new Date().toISOString().slice(0, 10);
/**
 * The UTC days a usage request covers. The server takes the last 30 days without
 * dates and today without an end; a lone end gets the 30 days before it, and a lone
 * start an explicit end of today, so the range checked here is the one the server sees.
 */
function usageRange(from?: string, to?: string) {
  const last = to ?? todayUTC();
  return { from: from ?? shiftDay(last, -usageDefaultDays), to: last };
}
const daysBetween = (from: string, to: string) => Math.round((Date.parse(to + "T00:00:00Z") - Date.parse(from + "T00:00:00Z")) / 86400000);

interface UsageTotal { channel: string; provider?: string; accepted: number; delivered: number; failed: number; segments: number }
/** Sums usage per channel and provider, in the order of the channel list, then by provider. */
function usageTotals(items: NotificationUsage[]) {
  const totals = new Map<string, UsageTotal>();
  for (const item of items) {
    const key = item.channel + "\u0000" + (item.provider ?? "");
    const total = totals.get(key) ?? { channel: item.channel, provider: item.provider || undefined, accepted: 0, delivered: 0, failed: 0, segments: 0 };
    total.accepted += item.accepted; total.delivered += item.delivered; total.failed += item.failed; total.segments += item.segments;
    totals.set(key, total);
  }
  const order = (channel: string) => {
    const index = (notificationChannels as readonly string[]).indexOf(channel);
    return index < 0 ? notificationChannels.length : index;
  };
  return [...totals.values()].sort((a, b) => order(a.channel) - order(b.channel) || a.channel.localeCompare(b.channel) || (a.provider ?? "").localeCompare(b.provider ?? ""));
}

/** Minutes after local midnight as HH:MM. */
const clockTime = (minutes: number) => String(Math.floor(minutes / 60)).padStart(2, "0") + ":" + String(minutes % 60).padStart(2, "0");
/** Quiet hours as HH:MM–HH:MM, marked when they end on the next day. */
function quietHours(start?: number, end?: number) {
  if (start === undefined || end === undefined) return t("policyNoQuiet");
  return clockTime(start) + "\u2013" + clockTime(end) + (end < start ? " " + t("nextDay") : "");
}
const limit = (value?: number) => value === undefined ? h("span", { class: "inherited" }, t("noLimit")) : num(value);

/** A day (YYYY-MM-DD) at midnight in the viewer's time zone, as RFC 3339 UTC; `after` gives the next midnight. */
function dayBound(day: string | undefined, after = false) {
  if (!day) return undefined;
  const [year, month, date] = day.split("-").map(Number);
  return new Date(year, month - 1, date + (after ? 1 : 0)).toISOString().replace(/\.\d{3}Z$/, "Z");
}

/** Delivery counts per state, in the order of the lifecycle; states without deliveries are left out. */
function counts(values: Record<string, number> | undefined) {
  const known = notificationStates.filter(state => (values?.[state] ?? 0) > 0);
  const other = Object.keys(values ?? {}).filter(state => !(notificationStates as readonly string[]).includes(state) && values![state] > 0);
  const states = [...known, ...other];
  if (!states.length) return h("span", { class: "inherited" }, "—");
  return h("span", { class: "stack" }, ...states.map(state => h("span", { class: "count-chip state-" + (stateTone[state] ?? "") },
    tOr("state_" + state, state), " ", h("strong", {}, num(values![state])))));
}

function json(value: unknown) {
  if (value === undefined || value === null) return "—";
  return typeof value === "string" ? value : JSON.stringify(value, null, 1);
}

export function notificationsView(client: SupportClient, operator: boolean, own: { slug: string; name: string }, deny: (cause: unknown) => boolean,
  hasChildren: boolean, address: ConsoleAddress): View {
  const element = h("div", { class: "view" });
  const listSlot = h("div", { class: "view-body" });
  let tab: NotificationTab = "business";
  let filters: NotificationFilters = {};
  let rows: Row[] = [];
  let usage: NotificationUsage[] = [];
  let policy: NotificationPolicyView | undefined;
  /** The organization the policy was asked for does not exist or is not the caller's to read. */
  let policyMissing = false;
  /** The address asks for the platform default editor. */
  let editing = false;
  let policyDraft: PolicyDraft | undefined;
  let policyNote = "";
  let next = "";
  let phase: "loading" | "ready" | "failed" | "more" | "invalid" = "loading";
  let listError = "";
  /** Why the dates were refused. */
  let invalid: Key = "rangeInvalid";
  let listKey = "";
  let request = 0;
  /** Picker labels of organizations chosen in this page. */
  const labels = new Map<string, string>();

  /** Organizations other than the caller's own are the operator's to read. */
  const tenant = () => operator ? filters.tenant ?? "" : "";
  const route = (change: Partial<Route> = {}): Route => ({ page: "notifications", tab, ...filters, ...change });
  const all = () => tenant() === "*";

  // ------------------------------------------------------------------ Drawer
  const drawer = h("dialog", { class: "drawer", "aria-labelledby": "record-drawer-title" }) as HTMLDialogElement;
  /** The open record as "business:<id>" or "deliveries:<id>". */
  let opened = "";
  let pending: Route | undefined;
  let quiet = false;
  drawer.addEventListener("close", () => {
    opened = "";
    drawer.replaceChildren();
    if (!quiet) address.up(route({ id: undefined }));
  });
  drawer.addEventListener("click", event => { if (event.target === drawer) drawer.close(); });

  function drawerShell(title: string, ...body: (Node | null)[]) {
    const close = h("button", { type: "button", class: "outline icon-button", "aria-label": t("close") }, "×");
    close.addEventListener("click", () => drawer.close());
    drawer.replaceChildren(h("div", { class: "drawer-head" }, h("h2", { id: "record-drawer-title" }, title), close),
      h("div", { class: "drawer-body record-detail" }, ...body));
  }

  function facts(...pairs: [Key, Node | string | null | undefined][]) {
    return h("dl", { class: "queue-values record-facts" }, ...pairs.filter(([, value]) => value !== null && value !== undefined && value !== "")
      .flatMap(([key, value]) => [h("dt", {}, t(key)), h("dd", {}, value!)]));
  }

  async function openRecord(kind: "business" | "deliveries", id: string) {
    const key = kind + ":" + id;
    opened = key;
    const title = t(kind === "business" ? "notificationTitle" : "deliveryTitle", { id });
    drawerShell(title, skeleton(2));
    if (!drawer.open) drawer.showModal();
    try {
      const body = kind === "business" ? notificationDetail(await client.consoleNotification(id, tenant()))
        : deliveryDetail(await client.consoleNotificationDelivery(id, tenant()));
      if (opened !== key) return;
      drawerShell(title, body);
    } catch (cause) {
      if (deny(cause) || opened !== key) return;
      if (cause instanceof APIError && cause.status === 404) { drawerShell(title, notice(t("recordMissing"), "warn")); return; }
      const retry = h("button", { type: "button", class: "outline" }, t("retry"));
      retry.addEventListener("click", () => void openRecord(kind, id));
      drawerShell(title, notice(t("loadFailed") + " " + errorText(cause), "bad"), retry);
    }
  }

  function deliveryLink(delivery: NotificationDelivery, label: Node | string) {
    return h("a", { href: formatConsole({ page: "notifications", tab: "deliveries", id: String(delivery.id), tenant: filters.tenant }),
      "aria-label": t("openDelivery", { id: delivery.id }) }, label);
  }

  /** The deliveries tab filtered to one notification, and to one of its people when `actor` is given. */
  function deliveriesLink(notification: string, actor: string | undefined, label: string) {
    return h("a", { class: "record-filter-link", href: formatConsole({ page: "notifications", tab: "deliveries", tenant: filters.tenant, notification, actor }) }, label);
  }

  function notificationDetail(record: NotificationDetail) {
    const targets = record.targets ?? [];
    return h("div", { class: "view-body" },
      facts(["fieldID", h("code", {}, record.id)], ["colOrganization", all() ? record.tenant : null], ["colClientRef", record.client_ref ? h("code", {}, record.client_ref) : null],
        ["colApp", record.app], ["colCategory", h("code", {}, record.category)], ["fieldKind", tOr("kind_" + record.kind, record.kind)],
        ["colPriority", tOr("priority_" + record.priority, record.priority)], ["colTargets", num(record.target_count)],
        ["fieldCreated", time(record.created_at)], ["fieldExpires", time(record.expires_at)], ["fieldCanceled", record.canceled_at ? time(record.canceled_at) : null]),
      h("section", { class: "record-section", "aria-labelledby": "record-counts" }, h("h3", { id: "record-counts" }, t("countsTitle")),
        Object.values(record.counts ?? {}).some(value => value > 0)
          ? h("div", { class: "record-counts" }, counts(record.counts), deliveriesLink(record.id, undefined, t("notificationDeliveries")))
          : h("p", { class: "hint" }, t("noCounts"))),
      h("section", { class: "record-section", "aria-labelledby": "record-targets" }, h("h3", { id: "record-targets" }, t("targetsTitle")),
        targets.length ? h("ul", { class: "record-targets" }, ...targets.map(target => {
          const deliveries = target.deliveries ?? [];
          return h("li", { class: "record-target" },
            h("div", { class: "record-target-head" }, h("code", {}, target.sub),
              target.org ? h("span", { class: "hint" }, t("targetOrg", { org: target.org })) : null,
              target.staff ? badge(t("targetStaff")) : null,
              target.known ? null : badge(t("targetUnknown"), "state-warn"),
              target.actor && deliveries.length ? deliveriesLink(record.id, target.actor, t("targetDeliveries")) : null),
            target.known ? deliveries.length ? h("ul", { class: "record-deliveries" }, ...deliveries.map(delivery => h("li", {},
              deliveryLink(delivery, h("span", { class: "stack" }, h("span", {}, channelLabel(delivery.channel)), endpoint(delivery.endpoint_hint))),
              stateBadge(delivery.state), delivery.reason ? reason(delivery.reason) : null))) : h("p", { class: "hint" }, t("noTargetDeliveries")) : null);
        })) : h("p", { class: "hint" }, t("noTargets"))));
  }

  function deliveryDetail(record: NotificationDeliveryDetail) {
    const history = record.history ?? [];
    const notificationLink = record.notification_id
      ? h("a", { href: formatConsole({ page: "notifications", tab: "business", id: record.notification_id, tenant: filters.tenant }) }, h("code", {}, record.notification_id))
      : null;
    return h("div", { class: "view-body" },
      facts(["fieldID", h("code", {}, String(record.id))], ["colOrganization", all() ? record.tenant : null], ["colState", stateBadge(record.state)],
        ["colReason", record.reason ? reason(record.reason) : null], ["colSource", tOr("dsource_" + record.source, record.source)],
        ["colChannel", channelLabel(record.channel)], ["colApp", record.app], ["colEndpoint", endpoint(record.endpoint_hint)],
        ["fieldTarget", record.target_index !== undefined ? t("targetPosition", { n: num(record.target_index + 1) }) : null],
        ["fieldStep", record.source === "business" ? record.step ? badge(t("stepFallback", { n: num(record.step) }), "state-warn") : t("stepPrimary") : null],
        ["colProvider", record.provider ? h("code", {}, record.provider) : null], ["colRegion", record.region ? region(record.region) : null],
        ["colSegments", record.segments ? num(record.segments) : null],
        ["fieldInstallation", record.installation_id ? h("code", {}, record.installation_id) : null], ["fieldPerson", record.actor_id ? h("code", {}, record.actor_id) : null],
        ["fieldNotification", notificationLink], ["fieldConversation", record.conversation_id ? h("code", {}, record.conversation_id) : null],
        ["fieldSequence", record.sequence ? num(record.sequence) : null], ["fieldCall", record.call_id ? h("code", {}, record.call_id) : null],
        ["colAttempts", num(record.attempts)], ["fieldCreated", time(record.created_at)], ["fieldExpires", time(record.expires_at)],
        ["colFinished", record.finished_at ? time(record.finished_at) : null]),
      h("section", { class: "record-section", "aria-labelledby": "record-attempts" }, h("h3", { id: "record-attempts" }, t("attemptsTitle")),
        history.length ? table(t("attemptsTitle"), [
          { label: t("colAttempt"), value: attempt => num(attempt.attempt), numeric: true, primary: true },
          { label: t("colStarted"), value: attempt => time(attempt.started_at) },
          { label: t("colDuration"), value: attempt => t("durationMs", { ms: num(attempt.duration_ms) }), numeric: true },
          { label: t("colOutcome"), value: attempt => stateBadge(attempt.outcome) },
          { label: t("colHTTP"), value: attempt => attempt.http_status ? String(attempt.http_status) : "—", numeric: true },
          { label: t("colReason"), value: attempt => reason(attempt.reason) },
          { label: t("replica"), value: attempt => attempt.replica ? h("code", {}, attempt.replica) : "—" },
        ], history) : h("p", { class: "hint" }, t("noAttempts"))));
  }

  // ---------------------------------------------------------------- Filters
  function select(name: keyof NotificationFilters, label: Key, values: readonly string[], prefix: string) {
    const id = "records-" + name;
    const control = h("select", { id, name }, h("option", { value: "" }, t("anyValue")),
      ...values.map(value => h("option", { value, selected: filters[name] === value }, tOr(prefix + value, value)))) as HTMLSelectElement;
    control.addEventListener("change", () => address.go(route({ id: undefined, [name]: control.value || undefined })));
    return h("div", { class: "field" }, h("label", { for: id }, t(label)), control);
  }

  function filterBar() {
    const from = h("input", { id: "records-from", type: "date", value: filters.from ?? "", max: filters.to, "aria-describedby": "records-days" }) as HTMLInputElement;
    const to = h("input", { id: "records-to", type: "date", value: filters.to ?? "", min: filters.from, "aria-describedby": "records-days" }) as HTMLInputElement;
    for (const [input, name] of [[from, "from"], [to, "to"]] as const) {
      input.addEventListener("change", () => {
        if (input.value && !/^\d{4}-\d{2}-\d{2}$/.test(input.value)) return;
        address.go(route({ id: undefined, [name]: input.value || undefined }));
      });
    }
    const fields: Node[] = [
      h("div", { class: "field" }, h("label", { for: "records-from" }, t("filterFrom")), from),
      h("div", { class: "field" }, h("label", { for: "records-to" }, t("filterTo")), to),
    ];
    const form = h("form", { class: "records-filters", role: "search", "aria-label": t("filter") });
    if (tab === "business") {
      const category = h("input", { id: "records-category", name: "category", type: "search", value: filters.category ?? "", maxlength: 64,
        placeholder: t("categoryPlaceholder"), autocomplete: "off", spellcheck: "false" }) as HTMLInputElement;
      fields.push(h("div", { class: "field grow" }, h("label", { for: "records-category" }, t("filterCategory")), category));
      form.addEventListener("submit", event => {
        event.preventDefault();
        const value = category.value.trim();
        if (value !== (filters.category ?? "")) address.go(route({ id: undefined, category: value || undefined }));
      });
    } else form.addEventListener("submit", event => event.preventDefault());
    if (tab === "deliveries") {
      fields.push(select("state", "filterState", notificationStates, "state_"), select("channel", "filterChannel", notificationChannels, "channel_"),
        select("source", "filterSource", deliverySources, "dsource_"));
    }
    if (tab === "audit") fields.push(select("source", "filterSource", auditSources, "asource_"), select("entity", "filterEntity", auditEntities, "entity_"));
    if (tab === "usage") fields.push(select("channel", "filterChannel", notificationChannels, "channel_"));
    // Notification and person come from a notification's drawer; they show as removable chips.
    const chips = tab === "deliveries" ? ([["notification", "filterNotification"], ["actor", "filterPerson"]] as const)
      .filter(([name]) => filters[name]).map(([name, label]) => {
        const text = t(label, { id: filters[name]! });
        const remove = h("button", { type: "button", class: "outline icon-button", "aria-label": t("removeFilter", { name: text }) }, "×");
        remove.addEventListener("click", () => address.go(route({ id: undefined, [name]: undefined })));
        return h("span", { class: "filter-chip" }, h("span", {}, text), remove);
      }) : [];
    const actions = h("div", { class: "records-actions" });
    if (tab === "business") actions.append(h("button", { type: "submit" }, t("applyFilters")));
    const active = !!(filters.from || filters.to || tabFilters[tab].some(name => filters[name]));
    if (active) {
      const clear = h("button", { type: "button", class: "outline" }, t("clearFilters"));
      clear.addEventListener("click", () => address.go({ page: "notifications", tab, tenant: filters.tenant }));
      actions.append(clear);
    }
    form.append(...fields, actions);
    if (chips.length) form.append(h("div", { class: "records-chips" }, ...chips));
    form.append(h("p", { class: "hint records-days", id: "records-days" }, tab === "usage" ? t("usageDaysHint") : t("daysHint", { zone: timeZone() })));
    return form;
  }

  // ------------------------------------------------------------------- List
  function openLink(kind: "business" | "deliveries", id: string, label: Node | string) {
    return h("a", { class: "record-open", href: formatConsole(route({ tab: kind, id })), "aria-label": t(kind === "business" ? "openNotification" : "openDelivery", { id }) }, label);
  }

  function columns(): Column<Row>[] {
    const organization: Column<Row>[] = all() ? [{ label: t("colOrganization"), value: row => row.tenant || "—" }] : [];
    if (tab === "business") {
      return [
        { label: t("colTime"), value: row => openLink("business", (row as NotificationRecord).id, time((row as NotificationRecord).created_at)), primary: true },
        ...organization,
        { label: t("colCategory"), value: row => h("code", {}, (row as NotificationRecord).category) },
        { label: t("colClientRef"), value: row => (row as NotificationRecord).client_ref ? h("code", { class: "clip", title: (row as NotificationRecord).client_ref }, (row as NotificationRecord).client_ref) : "—" },
        { label: t("colApp"), value: row => (row as NotificationRecord).app },
        { label: t("colPriority"), value: row => tOr("priority_" + (row as NotificationRecord).priority, (row as NotificationRecord).priority) },
        { label: t("colTargets"), value: row => num((row as NotificationRecord).target_count), numeric: true },
        { label: t("colDeliveries"), value: row => counts((row as NotificationRecord).counts) },
      ];
    }
    if (tab === "deliveries") {
      const d = (row: Row) => row as NotificationDelivery;
      return [
        { label: t("colTime"), value: row => openLink("deliveries", String(d(row).id), time(d(row).created_at)), primary: true },
        ...organization,
        { label: t("colSource"), value: row => tOr("dsource_" + d(row).source, d(row).source) },
        { label: t("colChannel"), value: row => channelLabel(d(row).channel) },
        { label: t("colEndpoint"), value: row => endpoint(d(row).endpoint_hint) },
        { label: t("colRoute"), value: row => routing(d(row)) ?? "—" },
        { label: t("colState"), value: row => stateBadge(d(row).state) },
        { label: t("colReason"), value: row => reason(d(row).reason) },
        { label: t("colAttempts"), value: row => num(d(row).attempts), numeric: true },
        { label: t("colFinished"), value: row => time(d(row).finished_at) },
      ];
    }
    const a = (row: Row) => row as NotificationAuditRecord;
    return [
      { label: t("colTime"), value: row => time(a(row).occurred_at), primary: true },
      ...organization,
      { label: t("colSource"), value: row => tOr("asource_" + a(row).source, a(row).source) },
      { label: t("colEntity"), value: row => tOr("entity_" + a(row).entity, a(row).entity) },
      { label: t("colKey"), value: row => h("code", { class: "clip", title: a(row).key }, a(row).key) },
      { label: t("colAction"), value: row => h("code", {}, a(row).action) },
      { label: t("colBy"), value: row => a(row).occurred_by ? h("code", {}, a(row).occurred_by!) : a(row).platform_assertion ? t("platformAssertion") : t("bySystem") },
      { label: t("colClientIP"), value: row => a(row).client_ip ? h("code", {}, a(row).client_ip!) : "—" },
      { label: t("colChanges"), value: row => a(row).before === undefined && a(row).after === undefined ? "—"
        : h("details", { class: "record-change" }, h("summary", {}, t("showChanges")),
          h("dl", {}, h("dt", {}, t("before")), h("dd", {}, h("pre", {}, json(a(row).before))), h("dt", {}, t("after")), h("dd", {}, h("pre", {}, json(a(row).after))))) },
    ];
  }

  function usageView(): Node[] {
    const organization: Column<NotificationUsage>[] = all() ? [{ label: t("colOrganization"), value: row => row.tenant || "—" }] : [];
    const figures = <T extends UsageTotal>(): Column<T>[] => [
      { label: t("colAccepted"), value: row => num(row.accepted), numeric: true },
      { label: t("colDelivered"), value: row => num(row.delivered), numeric: true },
      { label: t("colFailed"), value: row => num(row.failed), numeric: true },
      { label: t("colSegments"), value: row => row.segments ? num(row.segments) : "—", numeric: true },
    ];
    const totals = table(t("usageTotalsTitle"), [
      { label: t("colChannel"), value: row => channelLabel(row.channel), primary: true },
      { label: t("colProvider"), value: row => row.provider ? h("code", {}, row.provider) : "—" },
      ...figures<UsageTotal>(),
    ], usageTotals(usage));
    const daily = table(t("usageDailyTitle"), [
      { label: t("colDay"), value: row => h("time", { datetime: row.day }, utcDay(row.day)), primary: true },
      ...organization,
      { label: t("colChannel"), value: row => channelLabel(row.channel) },
      { label: t("colProvider"), value: row => row.provider ? h("code", {}, row.provider) : "—" },
      { label: t("colRegion"), value: row => region(row.region) },
      ...figures<NotificationUsage>(),
    ], usage);
    for (const list of [totals, daily]) list.classList.add("records-table", "usage-table");
    return [
      h("p", { class: "history-count records-count", role: "status" }, tCount("recordsShown", usage.length)),
      usage.length >= usageMaxRows ? notice(t("usageTruncated", { count: num(usageMaxRows) }), "warn") : null,
      h("section", { class: "record-section", "aria-labelledby": "usage-totals" }, h("h2", { id: "usage-totals" }, t("usageTotalsTitle")), totals),
      h("section", { class: "record-section", "aria-labelledby": "usage-daily" }, h("h2", { id: "usage-daily" }, t("usageDailyTitle")), daily),
    ].filter((node): node is HTMLElement => !!node);
  }

  /** The operator looks at the platform's own organization, whose inherited values are the platform default. */
  const platformView = () => operator && (!tenant() || tenant() === own.slug);
  /** The default can be edited while the platform's organization has no policy of its own. */
  const defaultEditable = () => platformView() && !!policy;

  function startDraft(effective: NotificationPolicy): PolicyDraft {
    const daily = effective.marketing_daily ?? {};
    const text = (value?: number) => value === undefined ? "" : String(value);
    return {
      quiet: effective.quiet_start !== undefined && effective.quiet_end !== undefined,
      start: clockTime(effective.quiet_start ?? 22 * 60), end: clockTime(effective.quiet_end ?? 8 * 60), zone: effective.time_zone ?? "",
      daily: Object.fromEntries(marketingChannels.map(channel => [channel, text(daily[channel])])), sms: text(effective.sms_daily), rate: text(effective.sends_per_minute), reason: "",
    };
  }

  function policyBody(d: PolicyDraft): NotificationPolicy {
    const body: NotificationPolicy = {};
    if (d.quiet) { body.quiet_start = fromClock(d.start); body.quiet_end = fromClock(d.end); }
    if (d.zone) body.time_zone = d.zone;
    const daily = Object.fromEntries(marketingChannels.filter(channel => d.daily[channel].trim() !== "").map(channel => [channel, Number(d.daily[channel])]));
    if (Object.keys(daily).length) body.marketing_daily = daily;
    if (d.sms.trim() !== "") body.sms_daily = Number(d.sms);
    if (d.rate.trim() !== "") body.sends_per_minute = Number(d.rate);
    return body;
  }

  function policyEditor(d: PolicyDraft): Node[] {
    const disabled = !!d.confirm || !!d.busy;
    const number = (id: string, label: string, value: string, max: number, set: (value: string) => void) => {
      const input = h("input", { id, type: "number", min: 0, max, step: 1, inputmode: "numeric", value, placeholder: t("noLimit"), disabled,
        "aria-describedby": id + "-hint" }) as HTMLInputElement;
      input.addEventListener("input", () => set(input.value));
      return h("div", { class: "field" }, h("label", { for: id }, label), input, h("small", { id: id + "-hint" }, t("policyLimitHint", { max: num(max) })));
    };
    const quiet = h("input", { id: "policy-quiet", type: "checkbox", role: "switch", checked: d.quiet, disabled }) as HTMLInputElement;
    quiet.addEventListener("change", () => { d.quiet = quiet.checked; drawList(); document.getElementById("policy-quiet")?.focus(); });
    const clock = (id: string, label: Key, value: string, set: (value: string) => void) => {
      const input = h("input", { id, type: "time", step: 60, required: true, value, disabled }) as HTMLInputElement;
      input.addEventListener("input", () => { set(input.value); input.setCustomValidity(""); });
      return h("div", { class: "field" }, h("label", { for: id }, t(label)), input);
    };
    const detected = timeZone();
    const zones = [...new Set([...(Intl.supportedValuesOf?.("timeZone") ?? []), "UTC", detected, ...(d.zone ? [d.zone] : [])])].sort();
    const zone = h("select", { id: "policy-zone", disabled, "aria-describedby": "policy-zone-hint" }, h("option", { value: "" }, t("policyNoZone")),
      ...zones.map(name => h("option", { value: name, selected: name === d.zone }, name))) as HTMLSelectElement;
    zone.addEventListener("change", () => { d.zone = zone.value; drawList(); document.getElementById("policy-zone")?.focus(); });
    const useDetected = d.zone === detected ? null : h("button", { type: "button", class: "outline small", id: "policy-zone-detected", disabled }, t("policyZoneUse", { zone: detected }));
    useDetected?.addEventListener("click", () => { d.zone = detected; drawList(); document.getElementById("policy-zone")?.focus(); });
    const fields = h("fieldset", { class: "editor-fields", disabled },
      h("div", { class: "field policy-quiet" }, h("label", { class: "switch", for: "policy-quiet" }, quiet, h("span", {}, t("policyQuietOn"))),
        h("small", {}, t("policyQuietHint"))),
      d.quiet ? h("div", { class: "policy-clock" },
        clock("policy-start", "policyQuietStart", d.start, value => { d.start = value; }),
        clock("policy-end", "policyQuietEnd", d.end, value => { d.end = value; })) : null,
      h("div", { class: "field policy-zone" }, h("label", { for: "policy-zone" }, t("policyZone")), zone,
        h("small", { id: "policy-zone-hint" }, t("policyZoneHint"), " ", t("policyZoneDetected", { zone: detected })), useDetected),
      ...marketingChannels.map(channel => number("policy-daily-" + channel, t("policyMarketing", { channel: tOr("channel_" + channel, channel) }),
        d.daily[channel], marketingMax, value => { d.daily[channel] = value; })),
      number("policy-sms", t("policySMS"), d.sms, policyMax, value => { d.sms = value; }),
      number("policy-rate", t("policyRate"), d.rate, policyMax, value => { d.rate = value; }),
      reasonField());
    function reasonField() {
      const input = h("input", { id: "policy-reason", maxlength: 200, required: true, autocomplete: "off", value: d.reason, disabled,
        "aria-describedby": "policy-reason-help" }) as HTMLInputElement;
      input.addEventListener("input", () => { d.reason = input.value; });
      return h("div", { class: "field" }, h("label", { for: "policy-reason" }, t("reason")), input, h("small", { id: "policy-reason-help" }, t("reasonHelp")));
    }
    const actions = h("div", { class: "actions" });
    const button = (label: string, kind: string, id: string, onClick?: () => void) => {
      const element = h("button", { type: onClick ? "button" : "submit", class: kind, id, disabled: !!d.busy }, label);
      if (onClick) element.addEventListener("click", onClick);
      return element;
    };
    if (d.confirm) {
      actions.append(h("p", { class: "confirm" }, t("policyConfirm")),
        button(d.busy ? t("saving") : t("confirm"), "", "policy-confirm", () => void savePolicy(d)),
        button(t("back"), "outline", "policy-back", () => { d.confirm = false; drawList(); document.getElementById("policy-save")?.focus(); }));
    } else {
      actions.append(button(t("save"), "", "policy-save"),
        button(t("cancel"), "outline", "policy-cancel", () => address.up(route({ edit: undefined }))));
    }
    const form = h("form", { class: "editor policy-editor", "aria-labelledby": "policy-edit-title" },
      h("h2", { id: "policy-edit-title" }, t("policyEditTitle")), h("p", { class: "hint" }, t("policyEditLead")), fields,
      d.message ? h("p", { class: "notice " + d.message.tone, role: "alert", id: "policy-message", tabindex: -1 }, d.message.text) : "",
      actions);
    form.addEventListener("submit", event => {
      event.preventDefault();
      const end = document.getElementById("policy-end") as HTMLInputElement | null;
      end?.setCustomValidity(d.quiet && d.start === d.end ? t("policyQuietSame") : "");
      if (!form.reportValidity()) return;
      d.confirm = true;
      d.message = undefined;
      drawList();
      document.getElementById("policy-confirm")?.focus();
    });
    return [form];
  }

  async function savePolicy(d: PolicyDraft) {
    d.busy = true;
    drawList();
    try {
      await client.updateNotificationPolicy(policyBody(d), d.reason);
      policyDraft = undefined;
      policyNote = t("policySaved");
      address.up(route({ edit: undefined }));
      await loadPolicy();
      document.getElementById("policy-edit")?.focus();
      return;
    } catch (cause) {
      if (deny(cause)) return;
      d.busy = false;
      d.confirm = false;
      d.message = { text: errorText(cause), tone: "bad" };
    }
    drawList();
    document.getElementById("policy-message")?.focus();
  }

  interface PolicyRow { label: string; hint?: string; value: Node | string; inherited: boolean }
  function policyView(): Node[] {
    const note = h("p", { class: "notice info policy-note", role: "note" }, t("policyNote"), " ",
      h("a", { href: formatHelp(locale(), "notifications") }, t("policyHelp")));
    if (all()) return [notice(t("policyChooseOrg")), note];
    if (policyMissing || !policy) return [notice(t("policyMissing"), "warn"), note];
    if (editing && defaultEditable()) {
      policyDraft ??= startDraft(policy.default ?? {});
      return policyEditor(policyDraft);
    }
    const own = policy.own;
    const effective = policy.effective ?? {};
    const daily = effective.marketing_daily ?? {};
    const channels = [...marketingChannels, ...Object.keys(daily).filter(channel => !marketingChannels.includes(channel)).sort()];
    const items: PolicyRow[] = [
      { label: t("policyQuiet"), hint: t("policyQuietHint"), value: quietHours(effective.quiet_start, effective.quiet_end), inherited: own?.quiet_start === undefined },
      { label: t("policyZone"), hint: t("policyZoneHint"), value: effective.time_zone ? h("code", {}, effective.time_zone) : t("policyNoZone"), inherited: !own?.time_zone },
      ...channels.map(channel => ({ label: t("policyMarketing", { channel: tOr("channel_" + channel, channel) }), value: limit(daily[channel]),
        inherited: own?.marketing_daily?.[channel] === undefined })),
      { label: t("policySMS"), value: limit(effective.sms_daily), inherited: own?.sms_daily === undefined },
      { label: t("policyRate"), value: limit(effective.sends_per_minute), inherited: own?.sends_per_minute === undefined },
    ];
    const list = table(t("policyTitle"), [
      { label: t("colSetting"), value: row => h("span", { class: "policy-setting" }, h("span", {}, row.label), row.hint ? h("span", { class: "hint" }, row.hint) : null), primary: true },
      { label: t("colEffective"), value: row => row.value },
      { label: t("colPolicySource"), value: row => row.inherited ? badge(t("policyDefaultSource"), "state-muted") : badge(t("policyOwnSource"), "state-ok") },
    ], items);
    list.classList.add("records-table", "policy-table");
    const head = h("div", { class: "section-head policy-head" }, h("h2", { id: "policy-title" }, t("policyTitle")));
    if (defaultEditable()) head.append(h("a", { class: "button outline", id: "policy-edit", href: formatConsole(route({ edit: true })) }, t("policyEdit")));
    return [
      policyNote ? h("p", { class: "notice ok", role: "status" }, policyNote) : null,
      own ? null : notice(t("policyNoOwn")),
      platformView() ? h("p", { class: "notice info", role: "note" }, t("policyDefaultNote")) : null,
      h("section", { class: "record-section", "aria-labelledby": "policy-title" }, head, list),
      note,
    ].filter((node): node is HTMLElement => !!node);
  }

  function drawList() {
    const nodes: Node[] = [];
    const loaded = tab === "usage" ? usage.length : tab === "policy" ? Number(!!policy || policyMissing || all()) : rows.length;
    if (phase === "invalid") nodes.push(notice(t(invalid), "bad"));
    else if (phase === "loading") nodes.push(h("p", { class: "updated", role: "status", "aria-busy": "true" }, t("loading")), h("div", { class: "queue-rows", "aria-hidden": "true" }, ...Array.from({ length: 6 }, () => h("div", { class: "queue-row skeleton" }))));
    else if (phase === "failed" && !loaded) {
      const retry = h("button", { type: "button", class: "outline" }, t("retry"));
      retry.addEventListener("click", () => void loadList());
      nodes.push(notice(t("loadFailed") + " " + listError, "bad"), h("div", { class: "actions" }, retry));
    } else if (tab === "policy") {
      nodes.push(...policyView());
    } else if (!loaded) {
      const filtered = !!(filters.from || filters.to || tabFilters[tab].some(name => filters[name]));
      // Usage always covers some days, so only its channel makes it a filtered result.
      const narrowed = tab === "usage" ? !!filters.channel : filtered;
      nodes.push(notice(t(narrowed ? "noRecordMatches" : emptyKey[tab])));
    } else if (tab === "usage") {
      nodes.push(...usageView());
      if (phase === "failed") nodes.push(notice(t("loadFailed") + " " + listError, "bad"));
    } else {
      nodes.push(h("p", { class: "history-count records-count", role: "status" }, tCount("recordsShown", rows.length)));
      const label = t(tabs.find(([name]) => name === tab)![1]);
      const list = table(label, columns(), rows);
      list.classList.add("records-table");
      // A row opens its record; the link in the first cell does the same for keyboards and screen readers.
      if (tab !== "audit") {
        list.querySelectorAll<HTMLTableRowElement>("tbody tr").forEach(tr => {
          const link = tr.querySelector<HTMLAnchorElement>("a.record-open");
          if (!link) return;
          tr.classList.add("is-link");
          tr.addEventListener("click", event => {
            if ((event.target as Element).closest("a, button, summary, details")) return;
            link.click();
          });
        });
      }
      nodes.push(list);
      if (phase === "failed") nodes.push(notice(t("loadFailed") + " " + listError, "bad"));
      if (next) {
        const more = h("button", { type: "button", class: "outline queue-more", disabled: phase === "more" }, phase === "more" ? t("loading") : t("more"));
        more.addEventListener("click", () => void loadList(true));
        nodes.push(more);
      }
    }
    listSlot.replaceChildren(...nodes);
  }

  function query(cursor?: string): NotificationRecordQuery {
    const q: NotificationRecordQuery = { tenant: tenant() || undefined, from: dayBound(filters.from), to: dayBound(filters.to, true), cursor, limit: pageSize };
    if (tab === "business") q.category = filters.category;
    if (tab === "deliveries") { q.state = filters.state as NotificationState | undefined; q.channel = filters.channel; q.source = filters.source; }
    if (tab === "deliveries") { q.notification = filters.notification; q.actor = filters.actor; }
    if (tab === "audit") { q.source = filters.source; q.entity = filters.entity; }
    return q;
  }

  /** Usage takes whole UTC days; a key instead when the server would refuse the range. */
  function usageQuery(): NotificationUsageQuery | Key {
    if (!filters.from && !filters.to) return { tenant: tenant() || undefined, channel: filters.channel };
    const range = usageRange(filters.from, filters.to);
    const days = daysBetween(range.from, range.to);
    if (days < 0) return "rangeInvalid";
    if (days > usageMaxDays) return "rangeTooLong";
    return { tenant: tenant() || undefined, ...range, channel: filters.channel };
  }

  async function loadUsage() {
    const current = ++request;
    usage = [];
    const q = usageQuery();
    if (typeof q === "string") { phase = "invalid"; invalid = q; drawList(); return; }
    phase = "loading";
    drawList();
    try {
      const answer = await client.consoleNotificationUsage(q);
      if (current !== request) return;
      usage = answer.items ?? [];
      phase = "ready";
    } catch (cause) {
      if (deny(cause) || current !== request) return;
      listError = errorText(cause);
      phase = "failed";
    }
    drawList();
  }

  /** The operator's "all organizations" has no single policy, so nothing is asked for. */
  async function loadPolicy() {
    const current = ++request;
    policy = undefined;
    policyMissing = false;
    if (all()) { phase = "ready"; drawList(); return; }
    phase = "loading";
    drawList();
    try {
      const answer = await client.consoleNotificationPolicy(tenant());
      if (current !== request) return;
      policy = answer;
      phase = "ready";
    } catch (cause) {
      if (deny(cause) || current !== request) return;
      if (cause instanceof APIError && cause.status === 404) { policyMissing = true; phase = "ready"; }
      else { listError = errorText(cause); phase = "failed"; }
    }
    drawList();
  }

  async function loadList(more = false) {
    if (tab === "usage") return loadUsage();
    if (tab === "policy") return loadPolicy();
    const current = ++request;
    if (!more) { rows = []; next = ""; }
    if (filters.from && filters.to && filters.from > filters.to) { phase = "invalid"; invalid = "rangeInvalid"; drawList(); return; }
    phase = more ? "more" : "loading";
    drawList();
    try {
      const q = query(more ? next : undefined);
      const page: NotificationPage<Row> = tab === "business" ? await client.consoleNotifications(q)
        : tab === "deliveries" ? await client.consoleNotificationDeliveries(q) : await client.consoleNotificationAudit(q);
      if (current !== request) return;
      rows = more ? [...rows, ...page.items ?? []] : page.items ?? [];
      next = page.next ?? "";
      phase = "ready";
    } catch (cause) {
      if (deny(cause) || current !== request) return;
      listError = errorText(cause);
      phase = "failed";
    }
    drawList();
  }

  // ------------------------------------------------------------------- Page
  function tabBar() {
    return h("div", { class: "segmented record-tabs", role: "group", "aria-label": t("recordTabs") }, ...tabs.map(([name, label]) =>
      h("a", { href: formatConsole({ page: "notifications", tab: name, tenant: filters.tenant }), "aria-current": name === tab ? "page" : undefined }, t(label))));
  }

  function picker() {
    const slug = filters.tenant ?? "";
    const shown = !slug || slug === own.slug ? undefined : slug === "*" ? { value: "*", label: t("allTenants") } : { value: slug, label: labels.get(slug) || slug };
    return tenantPicker({ id: "records-tenant", client, operator, own, hasChildren, shown }, (value, label) => {
      labels.set(value, label);
      address.go({ ...route({ id: undefined }), tenant: value === own.slug ? undefined : value });
    });
  }

  const controls = h("div", { class: "view-body" });
  /** The heading, organization, tabs and filters, which follow the address. */
  function drawControls() {
    controls.replaceChildren(
      h("div", { class: "page-head" }, h("div", { class: "history-heading" }, h("h1", {}, t("navNotifications")), h("p", { class: "lead" }, t("notificationsLead"))),
        operator ? picker() : ""),
      tabBar(), tab === "policy" ? "" : filterBar());
  }

  /** Rebuilds everything; used on start and after a language change. */
  function render() {
    drawControls();
    element.replaceChildren(controls, listSlot, drawer);
    drawList();
    if (opened && drawer.open) {
      const [kind, id] = opened.split(":") as ["business" | "deliveries", string];
      void openRecord(kind, id);
    }
  }

  function key() {
    return JSON.stringify([tab, tenant(), filters.from, filters.to, ...tabFilters[tab].map(name => filters[name])]);
  }

  async function load() {
    listKey = key();
    if (pending) {
      const wanted = pending;
      pending = undefined;
      showRecord(wanted, true);
    }
    await loadList();
  }

  /** Opens or closes the drawer for the record the address names. */
  function showRecord(next: Route, shown: boolean) {
    const kind = next.tab ?? "business";
    const wanted = next.id && (kind === "business" || kind === "deliveries") ? kind + ":" + next.id : "";
    if (!wanted) {
      pending = undefined;
      if (drawer.open) { quiet = true; drawer.close(); quiet = false; }
      return;
    }
    if (wanted === opened && drawer.open) return;
    if (!shown) { pending = next; return; }
    void openRecord(kind as "business" | "deliveries", next.id!);
  }

  render();
  return {
    element, load, render, poll: false,
    route(next, shown) {
      if (next.page !== "notifications") return;
      const { page: _page, tab: nextTab, id: _id, edit: nextEdit, ...nextFilters } = next;
      const before = JSON.stringify([tab, filters]);
      tab = nextTab ?? "business";
      filters = nextFilters;
      const changed = before !== JSON.stringify([tab, filters]);
      if (editing !== !!nextEdit || changed) {
        editing = !!nextEdit;
        policyDraft = undefined;
        if (editing || changed) policyNote = "";
        if (shown && !changed && tab === "policy") {
          drawList();
          document.getElementById(editing ? "policy-quiet" : "policy-edit")?.focus();
        }
      }
      if (shown && changed) drawControls();
      if (shown && key() !== listKey) { listKey = key(); void loadList(); }
      showRecord(next, shown);
    },
    title: () => opened && drawer.open ? drawer.querySelector("h2")?.textContent || undefined : undefined,
  };
}
