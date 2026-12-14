/**
 * Addresses of the Web pages (docs/routing.md). Every view, open item, editor
 * and drawer has its own path, and filters live in the query, so reload,
 * back and forward and a shared link show the same thing. The parse and format
 * functions are pure and tested by test/routes.mjs; startHistory is the small
 * History API runtime the three pages share.
 */

export type TicketFilter = "open" | "pending" | "resolved";
export type AdminPanel = "staff" | "queues" | "schedule" | "capacity";
export type QuickReplyOwner = "personal" | "shared";

export type WorkbenchRoute =
  | { page: "entry" }
  | { page: "inbox"; id?: string; q?: string }
  | { page: "conversations"; id?: string; create?: boolean; q?: string }
  | { page: "tickets"; id?: string; status?: TicketFilter }
  | { page: "articles"; id?: string; create?: boolean; q?: string }
  | { page: "quick-replies"; id?: string; create?: boolean; q?: string; owner?: QuickReplyOwner }
  | { page: "operations"; from?: string; to?: string; queue?: string }
  | { page: "admin"; panel: AdminPanel; id?: string }
  | { page: "not-found" };

export type ConsolePage = "live" | "queues" | "notifications" | "overview" | "settings" | "history" | "integrations";
/** The tabs of the Integrations page: one per provider kind, and the change history. */
export type IntegrationTab = "push" | "sms" | "routes" | "email" | "whatsapp" | "changes";
/** The provider kind each tab edits. */
export const integrationKinds = { push: "push_app", sms: "sms", routes: "sms_routes", email: "email", whatsapp: "whatsapp" } as const;
export const integrationTabs = ["push", "sms", "routes", "email", "whatsapp", "changes"] as const;
/** Tabs with one item, named "default". */
export const singleIntegrations: readonly string[] = ["routes", "email", "whatsapp"];
/** An item name as the server accepts it (notify appPattern). */
export const integrationName = /^[a-z][a-z0-9_-]{0,63}$/;
export type TrendRange = "1h" | "6h" | "24h";
/** The tabs of the notification records page: business notifications, deliveries, the audit trail, daily usage and the sending policy. */
export type NotificationTab = "business" | "deliveries" | "audit" | "usage" | "policy";
export const notificationStates = ["queued", "accepted", "delivered", "rejected", "invalid_endpoint", "expired", "skipped", "canceled"] as const;
export const notificationChannels = ["apns", "pushkit", "fcm", "sms", "email", "whatsapp", "inbox"] as const;
export const deliverySources = ["im_message", "im_call", "business"] as const;
export const auditSources = ["platform", "user", "console", "worker", "migration"] as const;
export const auditEntities = ["device", "category", "preference", "notification", "contact", "template", "suppression", "policy", "topic"] as const;
/**
 * Filters of the notification records page. `from` and `to` are days, both
 * included: in the viewer's time zone, except on the usage tab, where they are
 * UTC days. Each tab reads only the filters it has: business: category;
 * deliveries: state, channel, source, notification and actor (IDs); audit:
 * source and entity; usage: channel; policy: none (and no days).
 */
export interface NotificationFilters {
  tenant?: string; from?: string; to?: string; category?: string; state?: string; channel?: string; source?: string; entity?: string;
  notification?: string; actor?: string;
}
export type ConsoleRoute =
  | { page: "entry" }
  | { page: "live"; tenant?: string; range?: TrendRange }
  | { page: "queues"; queue?: string; q?: string; customized?: boolean }
  /** `edit` opens the operator's editor of the platform default policy (policy tab only). */
  | ({ page: "notifications"; tab?: NotificationTab; id?: string; edit?: boolean } & NotificationFilters)
  | { page: "overview"; q?: string }
  | { page: "settings"; setting?: string }
  | { page: "history"; setting?: string; q?: string }
  /**
   * `item` opens an item's editor ("new" creates one on the push and SMS
   * tabs; single kinds have only "default"); `test` opens its test dialog over
   * the editor. The changes tab filters by `kind`.
   */
  | { page: "integrations"; tab?: IntegrationTab; item?: string; test?: boolean; kind?: string }
  | { page: "not-found" };

export const helpLocales = ["zh-CN", "en-US", "ms-MY"] as const;
export type HelpLocaleCode = typeof helpLocales[number];
export type HelpRoute =
  | { page: "entry"; lang?: string }
  | { page: "article"; locale: HelpLocaleCode; article?: string }
  | { page: "not-found" };

const ticketFilters: readonly string[] = ["open", "pending", "resolved"];
const adminPanels: readonly string[] = ["staff", "queues", "schedule", "capacity"];
const ranges: readonly string[] = ["1h", "6h", "24h"];

/** Path segments, decoded; undefined when one is not valid percent-encoding or is unusable as an ID. */
function segments(pathname: string): string[] | undefined {
  try {
    const parts = pathname.split("/").filter(Boolean).map(decodeURIComponent);
    return parts.every(part => part.length <= 100 && !part.includes("/") && part.trim() === part && part !== "." && part !== "..") ? parts : undefined;
  } catch {
    return undefined;
  }
}

/** A query value: trimmed, at most `max` characters, absent when empty. */
function text(query: URLSearchParams, name: string, max = 100) {
  const value = (query.get(name) ?? "").trim().slice(0, max);
  return value || undefined;
}
function oneOf<T extends string>(query: URLSearchParams, name: string, allowed: readonly string[]) {
  const value = query.get(name) ?? "";
  return allowed.includes(value) ? value as T : undefined;
}
/** A record ID: a positive decimal of up to 19 digits. */
const idPattern = /^[1-9]\d{0,18}$/;
const recordID = (query: URLSearchParams, name: string) => {
  const value = query.get(name) ?? "";
  return idPattern.test(value) ? value : undefined;
};
const day = (query: URLSearchParams, name: string) => {
  const value = query.get(name) ?? "";
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && !Number.isNaN(Date.parse(value + "T00:00:00Z")) ? value : undefined;
};

/** Path plus a query in the given key order; empty values are left out. */
function address(parts: (string | undefined)[], query: [string, string | undefined][] = []) {
  const path = "/" + parts.filter((part): part is string => !!part).map(encodeURIComponent).join("/");
  const search = new URLSearchParams();
  for (const [name, value] of query) if (value) search.set(name, value);
  const tail = search.toString();
  return path + (tail ? "?" + tail : "");
}

/** Reads a support page or workbench address. */
export function parseWorkbench(pathname: string, search = ""): WorkbenchRoute {
  const parts = segments(pathname);
  const query = new URLSearchParams(search);
  if (!parts) return { page: "not-found" };
  const [first, second, third, ...rest] = parts;
  const q = text(query, "q");
  if (!first || (first === "index.html" && !second)) return { page: "entry" };
  if (rest.length) return { page: "not-found" };
  switch (first) {
    case "inbox":
      if (!second) return { page: "inbox", q };
      return second === "conversations" && third ? { page: "inbox", id: third, q } : { page: "not-found" };
    case "conversations":
      if (third) return { page: "not-found" };
      if (second === "new") return { page: "conversations", create: true, q };
      return { page: "conversations", id: second, q };
    case "tickets":
      return third ? { page: "not-found" } : { page: "tickets", id: second, status: oneOf<TicketFilter>(query, "status", ticketFilters) };
    case "knowledge": {
      if (!second) return { page: "articles" };
      const item = third === "new" ? { create: true } : third ? { id: third } : {};
      if (second === "articles") return { page: "articles", ...item, q };
      if (second === "quick-replies") return { page: "quick-replies", ...item, q, owner: oneOf<QuickReplyOwner>(query, "owner", ["personal", "shared"]) };
      return { page: "not-found" };
    }
    case "reports":
      if (third || (second && second !== "operations")) return { page: "not-found" };
      return { page: "operations", from: day(query, "from"), to: day(query, "to"), queue: text(query, "queue", 64) };
    case "admin":
      if (!second) return { page: "admin", panel: "staff" };
      if (!adminPanels.includes(second) || (third && second !== "queues")) return { page: "not-found" };
      return { page: "admin", panel: second as AdminPanel, id: third };
  }
  return { page: "not-found" };
}

/** The canonical address of a support page or workbench route. */
export function formatWorkbench(route: WorkbenchRoute): string {
  switch (route.page) {
    case "entry": return "/";
    case "not-found": return "/";
    case "inbox": return address(["inbox", route.id && "conversations", route.id], [["q", route.q]]);
    case "conversations": return address(["conversations", route.create ? "new" : route.id], [["q", route.q]]);
    case "tickets": return address(["tickets", route.id], [["status", route.status]]);
    case "articles": return address(["knowledge", "articles", route.create ? "new" : route.id], [["q", route.q]]);
    case "quick-replies": return address(["knowledge", "quick-replies", route.create ? "new" : route.id], [["q", route.q], ["owner", route.owner]]);
    case "operations": return address(["reports", "operations"], [["from", route.from], ["to", route.to], ["queue", route.queue]]);
    case "admin": return address(["admin", route.panel, route.panel === "queues" ? route.id : undefined]);
  }
}

/** Whether a path belongs to the support page rather than the console, help center or server. */
export function workbenchOwns(pathname: string) {
  return !/^\/(console|help|docs|v1|connection|assets|openapi\.(json|yaml)|readyz|livez)(\/|$|\.)/.test(pathname);
}

/** Reads an operations console address. */
export function parseConsole(pathname: string, search = ""): ConsoleRoute {
  const parts = segments(pathname);
  const query = new URLSearchParams(search);
  if (!parts || (parts[0] !== "console" && parts[0] !== "console.html")) return { page: "not-found" };
  const [first, page, item, sub, ...rest] = parts;
  if (!page) return { page: "entry" };
  if (first === "console" && page === "integrations") return parseIntegrations(parts.slice(2), query);
  if (first !== "console" || rest.length || (sub && page !== "notifications")) return { page: "not-found" };
  switch (page) {
    case "live":
      return item ? { page: "not-found" } : { page: "live", tenant: text(query, "tenant", 100)?.toLowerCase(), range: oneOf<TrendRange>(query, "range", ranges) };
    case "queues":
      return { page: "queues", queue: item, q: text(query, "q"), customized: query.get("customized") === "1" || undefined };
    case "notifications": {
      // /console/notifications[/{id}], /console/notifications/deliveries[/{id}], /console/notifications/audit, /console/notifications/usage,
      // /console/notifications/policy[/edit]
      const tab: NotificationTab = item === "deliveries" || item === "audit" || item === "usage" || item === "policy" ? item : "business";
      const edit = tab === "policy" && sub === "edit";
      const id = tab === "business" ? item : edit ? undefined : sub;
      if ((tab === "business" && sub) || ((tab === "audit" || tab === "usage" || (tab === "policy" && !edit)) && sub) || (tab === "deliveries" && sub && !idPattern.test(sub))) {
        return { page: "not-found" };
      }
      const filters: NotificationFilters = { tenant: text(query, "tenant", 63)?.toLowerCase() };
      if (tab !== "policy") { filters.from = day(query, "from"); filters.to = day(query, "to"); }
      if (tab === "business") filters.category = text(query, "category", 64);
      if (tab === "deliveries") {
        filters.state = oneOf(query, "state", notificationStates);
        filters.channel = oneOf(query, "channel", notificationChannels);
        filters.source = oneOf(query, "source", deliverySources);
        filters.notification = recordID(query, "notification");
        filters.actor = recordID(query, "actor");
      }
      if (tab === "audit") {
        filters.source = oneOf(query, "source", auditSources);
        filters.entity = oneOf(query, "entity", auditEntities);
      }
      if (tab === "usage") filters.channel = oneOf(query, "channel", notificationChannels);
      return { page: "notifications", tab, id, ...(edit ? { edit } : {}), ...filters };
    }
    case "overview":
      return item ? { page: "not-found" } : { page: "overview", q: text(query, "q", 64)?.toLowerCase() };
    case "settings":
      return { page: "settings", setting: item };
    case "history":
      return item ? { page: "not-found" } : { page: "history", setting: text(query, "setting"), q: text(query, "q") };
  }
  return { page: "not-found" };
}

export function formatConsole(route: ConsoleRoute): string {
  switch (route.page) {
    case "entry":
    case "not-found": return "/console";
    case "live": return address(["console", "live"], [["tenant", route.tenant], ["range", route.range]]);
    case "queues": return address(["console", "queues", route.queue], [["q", route.q], ["customized", route.customized ? "1" : undefined]]);
    case "notifications":
      return address(["console", "notifications", route.tab === "business" ? undefined : route.tab,
        route.tab === "audit" || route.tab === "usage" ? undefined : route.tab === "policy" ? (route.edit ? "edit" : undefined) : route.id],
      [["tenant", route.tenant], ["from", route.from], ["to", route.to], ["category", route.category], ["state", route.state],
        ["channel", route.channel], ["source", route.source], ["entity", route.entity], ["notification", route.notification], ["actor", route.actor]]);
    case "overview": return address(["console", "overview"], [["q", route.q]]);
    case "settings": return address(["console", "settings", route.setting]);
    case "history": return address(["console", "history"], [["setting", route.setting], ["q", route.q]]);
    case "integrations": {
      const tab = route.tab ?? "push";
      if (tab === "changes") return address(["console", "integrations", "changes"], [["kind", route.kind]]);
      if (!route.item) return address(["console", "integrations", tab === "push" ? undefined : tab]);
      return address(["console", "integrations", tab, route.item, route.test ? "test" : undefined]);
    }
  }
}

/** /console/integrations[/{tab}[/{item}[/test]]] and /console/integrations/changes?kind=… */
function parseIntegrations(parts: string[], query: URLSearchParams): ConsoleRoute {
  const [tab = "push", item, test, ...rest] = parts;
  if (rest.length || !(integrationTabs as readonly string[]).includes(tab)) return { page: "not-found" };
  if (tab === "changes") {
    return item ? { page: "not-found" } : { page: "integrations", tab, kind: oneOf(query, "kind", Object.values(integrationKinds)) };
  }
  if (test !== undefined && test !== "test") return { page: "not-found" };
  if (item !== undefined) {
    const single = singleIntegrations.includes(tab);
    if (single ? item !== "default" : item !== "new" && !integrationName.test(item)) return { page: "not-found" };
  }
  return { page: "integrations", tab: tab as IntegrationTab, item, test: test ? true : undefined };
}

/** Reads a help center address; whether the article exists is the help center's call. */
export function parseHelp(pathname: string, search = ""): HelpRoute {
  const parts = segments(pathname);
  if (!parts || (parts[0] !== "help" && parts[0] !== "help.html")) return { page: "not-found" };
  const [first, locale, article, ...rest] = parts;
  if (!locale) return { page: "entry", lang: text(new URLSearchParams(search), "lang", 20) };
  if (first !== "help" || rest.length || !(helpLocales as readonly string[]).includes(locale)) return { page: "not-found" };
  return { page: "article", locale: locale as HelpLocaleCode, article };
}

export function formatHelp(locale: HelpLocaleCode, article?: string, section?: string) {
  return address(["help", locale, article]) + (section ? "#" + encodeURIComponent(section) : "");
}

// ------------------------------------------------------------------ Runtime

/** A scroll container whose position each history entry keeps; `bottom` measures from the end (a message log). */
export interface Scroller { selector: string; bottom?: boolean }

export interface Navigator<R> {
  /** The route of the current address. */
  route(): R;
  /** Shows an address of this page: a new history entry, or the current one replaced. */
  go(url: string, options?: { replace?: boolean }): void;
  /**
   * Returns to `parent` (a list from its item, a view from a drawer): back in
   * history when the previous entry is that address, otherwise to it directly.
   */
  up(parent: string): void;
}

interface EntryState { back?: string; scroll?: Record<string, number> }

const here = () => location.pathname + location.search;
const readState = (): EntryState => (history.state && typeof history.state === "object" ? history.state : {}) as EntryState;

/**
 * Starts the History API routing of one page: links to its own addresses are
 * followed in place (a modified click or middle click still opens a new tab),
 * back and forward re-apply the address, and each entry keeps the scroll
 * position of the page's lists and panes. `apply` runs once now and after
 * every change of address; it must be idempotent.
 */
export function startHistory<R>(options: {
  parse(pathname: string, search: string): R;
  owns(pathname: string): boolean;
  apply(route: R): void;
  scrollers: Scroller[];
}): Navigator<R> {
  history.scrollRestoration = "manual";
  let pending: Record<string, number> | undefined;
  let deadline = 0;
  let frame = 0;
  let saveTimer = 0;

  const elements = () => options.scrollers.flatMap(({ selector, bottom }) =>
    Array.from(document.querySelectorAll<HTMLElement>(selector)).map((element, index) => ({ key: selector + "@" + index, element, bottom })));
  const visible = (element: HTMLElement) => element === document.scrollingElement || element.getClientRects().length > 0;

  function snapshot() {
    const scroll: Record<string, number> = {};
    for (const { key, element, bottom } of elements()) {
      if (!visible(element)) continue;
      const value = bottom ? element.scrollHeight - element.clientHeight - element.scrollTop : element.scrollTop;
      if (value > 1) scroll[key] = Math.round(value);
    }
    return scroll;
  }
  function save() {
    window.clearTimeout(saveTimer);
    if (pending) return;
    try { history.replaceState({ ...readState(), scroll: snapshot() }, "", location.href); } catch { /* too many calls: the next one saves */ }
  }

  /** Applies saved positions as the content arrives: lists and logs load after the address changes. */
  function restore(scroll: Record<string, number> | undefined) {
    cancelAnimationFrame(frame);
    pending = scroll && Object.keys(scroll).length ? { ...scroll } : undefined;
    deadline = performance.now() + 3000;
    const step = () => {
      if (!pending) return;
      for (const { key, element, bottom } of elements()) {
        if (!(key in pending) || !visible(element)) continue;
        const room = element.scrollHeight - element.clientHeight;
        const top = bottom ? room - pending[key] : pending[key];
        if (top < 0 || room < top) continue;
        element.scrollTop = top;
        delete pending[key];
      }
      if (!Object.keys(pending).length || performance.now() > deadline) { pending = undefined; return; }
      frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
  }
  // A person who scrolls takes over from a restore still waiting for content.
  for (const type of ["wheel", "touchstart", "keydown"]) addEventListener(type, () => { pending = undefined; }, { passive: true, capture: true });
  document.addEventListener("scroll", () => {
    window.clearTimeout(saveTimer);
    saveTimer = window.setTimeout(save, 250);
  }, { capture: true, passive: true });
  addEventListener("pagehide", save);

  const run = () => options.apply(options.parse(location.pathname, location.search));
  const navigator: Navigator<R> = {
    route: () => options.parse(location.pathname, location.search),
    go(url, { replace = false } = {}) {
      const target = new URL(url, location.href);
      const next = target.pathname + target.search + target.hash;
      if (!replace && next === here() + location.hash) return;
      save();
      pending = undefined;
      if (replace) history.replaceState({ back: readState().back }, "", next);
      else history.pushState({ back: here() }, "", next);
      run();
    },
    up(parent) {
      if (readState().back === parent) history.back();
      else navigator.go(parent);
    },
  };

  document.addEventListener("click", event => {
    const link = (event.target as Element | null)?.closest?.<HTMLAnchorElement>("a[href]");
    if (!link || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    if ((link.target && link.target !== "_self") || link.hasAttribute("download")) return;
    const url = new URL(link.href);
    if (url.origin !== location.origin || !options.owns(url.pathname)) return;
    // A fragment on the same address is an anchor the browser scrolls to.
    if (url.pathname + url.search === here() && url.hash) return;
    event.preventDefault();
    navigator.go(url.pathname + url.search + url.hash);
  });
  addEventListener("popstate", () => {
    run();
    restore(readState().scroll);
  });
  run();
  restore(readState().scroll);
  return navigator;
}

/** The last address of a signed-in person, per organization and person, for a bare entry. */
export const lastLocation = {
  read(scope: string): string | undefined {
    try { return localStorage.getItem("im.last-location:" + scope) ?? undefined; } catch { return undefined; }
  },
  write(scope: string, url: string) {
    try { localStorage.setItem("im.last-location:" + scope, url); } catch { /* not remembered */ }
  },
};
