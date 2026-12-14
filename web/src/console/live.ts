import { type ConsoleLive, type ConsoleTrendRange, type ConsoleTrends, type SupportClient, staffName } from "../sdk";
import { type Choice, searchSelect } from "../search-select";
import { alarmPanel, liveAlarms } from "./alarms";
import { barChart, lineChart, sparkline } from "./chart";
import {
  type ConsoleAddress, Freshness, type View, badge, breakdown, clock, duration, figure, h, meter, notice, num, percent, section, shortDateTime, skeleton, status, t, table,
} from "./ui";
import type { ConsoleRoute } from "../routes";

type Agent = ConsoleLive["agents"]["list"][number];
type Queue = ConsoleLive["conversations"]["queues"][number];

/** The agent's display name or login; an account with neither shows "Agent" and the last digits of its ID. */
const agentName = (agent: Agent) => agent.name || agent.login ? staffName(agent) : t("agent") + " …" + agent.id.slice(-4);

/** Slugs an operator may type to show any organization. */
const slugPattern = /^[a-z0-9][a-z0-9-]{0,62}$/;

/**
 * The organization picker of a console page. Operators pick any slug or "*";
 * with `hasChildren`, the direct children are searched and loaded a page at a
 * time. `shown` is the organization on screen, the caller's own when absent.
 */
export function tenantPicker(options: { id: string; client: SupportClient; operator: boolean; own: { slug: string; name: string }; hasChildren: boolean; shown?: Choice },
  pick: (value: string, label: string) => void) {
  const { id, client, operator, own, hasChildren } = options;
  const select = h("select", { id, name: "tenant" }) as HTMLSelectElement;
  const ownChoice = (): Choice => ({ value: own.slug, label: t("ownTenant") + " · " + own.name });
  const shown = options.shown ?? ownChoice();
  select.add(new Option(shown.label, shown.value, true, true));
  const all = operator ? h("button", { type: "button", class: "outline" }, t("allTenants")) : null;
  const form = h("form", { class: "toolbar", role: "search" }, h("label", { for: id }, t("pickTenant")), select, all);
  const tenants = searchSelect(select, {
    async load(q, cursor) {
      if (!hasChildren) return { items: [] };
      const page = await client.consoleChildren({ q, cursor, limit: 30 });
      return { items: page.items.map(child => ({ value: child.slug, label: child.name + " · " + child.slug })), next: page.next_cursor };
    },
    // Operators may show any organization by its slug, not only children.
    fixed() {
      const typed = operator ? tenants?.input.value.trim().toLowerCase() ?? "" : "";
      return [...(operator ? [{ value: "*", label: t("allTenants") }] : []), ownChoice(),
        ...(slugPattern.test(typed) && typed !== own.slug ? [{ value: typed, label: t("tenantSlug", { slug: typed }) }] : [])];
    },
    text: () => ({ search: t("tenantSearch"), loading: t("loading"), empty: t("tenantNone"), failed: t("loadFailed"), more: t("tenantMore") }),
  });
  tenants.input.maxLength = 100;
  select.addEventListener("change", () => pick(select.value, select.selectedOptions[0]?.text ?? ""));
  form.addEventListener("submit", event => event.preventDefault());
  all?.addEventListener("click", () => pick("*", t("allTenants")));
  return form;
}

/**
 * The live dashboard. Operators pick any tenant or "*"; administrators of a
 * parent organization pick their own tenant or a direct child. Children are
 * searched and loaded a page at a time, as a mall may hold tens of thousands.
 */
export function liveView(client: SupportClient, operator: boolean, own: { slug: string; name: string }, deny: (cause: unknown) => boolean,
  hasChildren: boolean, address: ConsoleAddress): View {
  const element = h("div", { class: "view" });
  const freshness = new Freshness();
  let data: ConsoleLive | undefined;
  let tenant = "";
  /** The picker label of the tenant shown, kept across re-renders. */
  let tenantLabel = "";
  let request = 0;
  let range: ConsoleTrendRange = "1h";
  let trends: ConsoleTrends | undefined;
  let trendsKey = "";
  let trendsAt = 0;
  let trendsFailed = false;
  /** Picker labels of organizations chosen in this page, for the address's slug. */
  const labels = new Map<string, string>();
  /** The address of a tenant and range; the own organization and 1h are the defaults. */
  const go = (next: string, nextRange: ConsoleTrendRange) =>
    address.go({ page: "live", tenant: next && next !== own.slug ? next : undefined, range: nextRange === "1h" ? undefined : nextRange });

  function picker() {
    const shown = !tenant ? undefined : tenant === "*" ? { value: "*", label: t("allTenants") } : { value: tenant, label: tenantLabel || tenant };
    return tenantPicker({ id: "live-tenant", client, operator, own, hasChildren, shown }, (value, label) => {
      labels.set(value, label);
      go(value, range);
    });
  }

  function choose(next: string, label = "") {
    if (next === tenant) return;
    tenantLabel = label;
    tenant = next === own.slug ? "" : next;
    data = undefined;
    trends = undefined;
    freshness.updated = undefined;
    freshness.failed = false;
    update();
    void load();
  }

  const body = h("div", { class: "view-body" });

  /** Rebuilds the heading and picker; used on start and after a language change. */
  function render() {
    element.replaceChildren(h("div", { class: "page-head" }, h("h1", {}, t("navLive")), operator || hasChildren ? picker() : ""), body);
    update();
  }

  /** Redraws the data area only, so typing in the picker survives polling. */
  function update() {
    const open = Array.from(body.querySelectorAll("details"), details => details.open);
    const nodes: Node[] = [freshness.line(!!data)];
    if (!data) {
      if (!freshness.failed) nodes.push(skeleton(8));
      else {
        const retry = h("button", { type: "button", class: "outline" }, t("retry"));
        retry.addEventListener("click", () => void load());
        nodes.push(retry);
      }
    } else {
      const [subject, ...rest] = dashboard(data);
      nodes[0] = h("div", { class: "meta-row" }, subject, nodes[0]);
      nodes.push(...rest);
    }
    body.replaceChildren(...nodes);
    body.querySelectorAll("details").forEach((details, index) => { details.open = !!open[index]; });
  }

  function dashboard(live: ConsoleLive) {
    const all = live.tenant.slug === "*";
    const { conversations: c, agents: a, users: u, messages: m } = live;
    const nodes: Node[] = [h("p", { class: "subject" }, all ? t("allTenants") : live.tenant.name + " ", all ? null : badge(live.tenant.slug))];
    const empty = c.waiting + c.active + c.last_24h.opened + c.last_24h.closed === 0;
    nodes.push(h("section", { class: "pulse", "aria-label": t("liveNow") },
      h("div", { class: "pulse-figures" },
        figure(t("waiting"), num(c.waiting), [c.waiting ? t("oldestWait") + " " + duration(c.oldest_wait_seconds) : "",
          c.left_messages ? t("leftMessages", { count: num(c.left_messages) }) : ""].filter(Boolean).join(" · ") || undefined,
          c.waiting > 0 && c.oldest_wait_seconds > 300 ? "warn" : undefined),
        figure(t("active"), num(c.active)),
        figure(t("agentsOnline"), num(a.accepting), t("connectedCount", { count: num(a.connected) })),
        figure(t("online"), u ? num(u.online) : "—", u ? t("connectedCount", { count: num(u.connections) }) : undefined),
        figure(t("perSecond"), m ? num(m.per_second, 1) : "—", t("perSecondDetail"))),
      m ? h("div", { class: "pulse-spark" }, h("span", {}, t("last60m")), sparkline(m.per_minute)) : null));
    nodes.push(alarmPanel(liveAlarms(live)));
    if (empty) nodes.push(notice(t("noConversations")));
    nodes.push(trendSection(live));
    const day = c.last_24h;
    nodes.push(h("div", { class: "split three-five" },
      section(t("conversationTimes"), h("div", { class: "grid" },
        figure(t("oldestWait"), duration(c.oldest_wait_seconds)),
        figure(t("averageWait"), duration(c.average_wait_seconds)),
        figure(t("averageActive"), duration(c.average_active_seconds)))),
      section(t("last24h"), h("div", { class: "grid" },
        figure(t("opened"), num(day.opened)), figure(t("closed"), num(day.closed)),
        figure(t("averageDuration"), duration(day.average_duration_seconds)),
        figure(t("averageFirstResponse"), duration(day.average_first_response_seconds)),
        figure(t("breaches"), num(day.first_response_breaches), undefined, day.first_response_breaches > 0 ? "bad" : undefined),
        figure(t("abandoned"), num(day.abandoned ?? 0), day.closed ? t("abandonRate", { rate: percent((day.abandoned ?? 0) / day.closed) }) : undefined,
          (day.abandoned ?? 0) > 0 && day.closed && (day.abandoned ?? 0) / day.closed >= 0.2 ? "warn" : undefined)))));
    const queues = [...c.queues].sort((x, y) => y.waiting + y.active - x.waiting - x.active);
    const agents = [...a.list].sort((x, y) => y.active - x.active || y.active / Math.max(1, y.capacity) - x.active / Math.max(1, x.capacity));
    const ratio = a.capacity ? a.active_conversations / a.capacity : 0;
    nodes.push(section(t("agents"),
      h("div", { class: "grid" },
        figure(t("enabled"), num(a.enabled)), figure(t("connected"), num(a.connected)), figure(t("accepting"), num(a.accepting)),
        figure(t("load"), a.capacity ? percent(ratio) : "—",
          t("loadDetail", { active: num(a.active_conversations), capacity: num(a.capacity) }),
          a.capacity && a.active_conversations >= a.capacity ? "bad" : undefined,
          a.capacity ? meter(ratio, t("load")) : null)),
      all ? notice(t("allTenantsLists")) : null,
      all ? null : h("div", { class: "split two" },
        h("div", { class: "block" }, h("h3", {}, t("queues")), queues.length ? table<Queue>(t("queues"), [
          { label: t("queue"), value: q => q.id ? q.name : t("defaultQueue"), primary: true },
          { label: t("waiting"), value: q => num(q.waiting), numeric: true },
          { label: t("active"), value: q => num(q.active), numeric: true },
        ], queues) : notice(t("noQueues")), c.queues_truncated ? h("p", { class: "lead" }, t("liveQueuesTruncated")) : null),
        h("div", { class: "block" }, h("h3", {}, t("agents")), agents.length ? table<Agent>(t("agents"), [
          { label: t("agent"), value: agentName, primary: true },
          { label: t("connected"), value: x => status(x.connected, t("yes"), t("no")) },
          { label: t("accepting"), value: x => status(x.accepting, t("yes"), t("no")) },
          { label: t("active"), value: x => h("span", { class: "cell-meter" }, num(x.active) + " / " + num(x.capacity), meter(x.capacity ? x.active / x.capacity : 0, t("load"))), numeric: true },
        ], agents) : notice(t("noAgents"))))));
    if (u) {
      nodes.push(section(t("rolesTitle"),
        breakdown(t("rolesTitle"), [
          { label: t("roleCustomers"), value: u.customers }, { label: t("roleAgents"), value: u.agents },
          { label: t("roleMerchants"), value: u.merchants }, { label: t("roleGuests"), value: u.guests },
        ])));
    }
    return nodes;
  }

  /** The monitoring charts, with the latest live reading as the newest point. */
  function trendSection(live: ConsoleLive) {
    const switcher = h("div", { class: "segmented", role: "group", "aria-label": t("rangeLabel") },
      ...(["1h", "6h", "24h"] as const).map(option => {
        const button = h("button", { type: "button", "aria-pressed": String(option === range) }, t(("range" + option) as "range1h"));
        button.addEventListener("click", () => { if (option !== range) go(tenant, option); });
        return button;
      }));
    const head = h("div", { class: "section-head" }, h("h2", { id: "trends-title" }, t("trendsTitle")), switcher);
    const wrap = h("section", { class: "panel trends", "aria-labelledby": "trends-title" }, head);
    if (!trends || trends.range !== range) {
      wrap.append(trendsFailed ? notice(t("trendsUnavailable"), "warn") : h("div", { class: "charts-grid" }, ...Array.from({ length: 4 }, () => h("div", { class: "chart skeleton" }))));
      return wrap;
    }
    const points = trends.points.map(point => ({ ...point }));
    const last = points.at(-1);
    if (last) {
      Object.assign(last, { sampled: true, waiting: live.conversations.waiting, active: live.conversations.active, agents: live.agents.connected });
      if (live.users) last.online = live.users.online;
    }
    const times = points.map(point => point.at);
    const gauge = (key: "waiting" | "active" | "online" | "agents") => points.map(point => point.sampled ? point[key] : null);
    const label = range === "1h" ? (at: string) => clock(at, false) : shortDateTime;
    const c = live.conversations;
    wrap.append(
      h("div", { class: "charts-grid" },
        lineChart(t("chartConversations"), t("chartConversationsNow", { waiting: num(c.waiting), active: num(c.active) }), [
          { label: t("waiting"), tone: "b", values: gauge("waiting") },
          { label: t("active"), tone: "a", values: gauge("active") },
        ], times, label),
        lineChart(t("online"), live.users ? num(live.users.online) : "—", [{ label: t("online"), tone: "a", values: gauge("online") }], times, label),
        lineChart(t("connectedAgents"), num(live.agents.connected), [{ label: t("connectedAgents"), tone: "a", values: gauge("agents") }], times, label),
        barChart(t("chartMessages"), points.map(point => ({ at: point.at, count: point.messages })), label)),
      points.some(point => !point.sampled) ? h("p", { class: "hint" }, t("trendsGaps")) : "");
    return wrap;
  }

  async function loadTrends(force = false) {
    const key = tenant + "|" + range;
    if (!force && key === trendsKey && Date.now() - trendsAt < 30_000) return;
    const wanted = { tenant, range };
    try {
      const result = await client.consoleTrends(wanted.tenant, wanted.range);
      if (wanted.tenant !== tenant || wanted.range !== range) return;
      trends = result;
      trendsKey = key;
      trendsAt = Date.now();
      trendsFailed = false;
    } catch (cause) {
      if (deny(cause)) return;
      trendsFailed = !trends || trends.range !== range;
    }
    update();
  }

  async function load() {
    const generation = ++request;
    const wanted = tenant;
    try {
      const result = await client.consoleLive(wanted);
      if (generation !== request) return;
      data = result;
      freshness.ok();
      void loadTrends();
    } catch (cause) {
      if (generation !== request || deny(cause)) return;
      freshness.fail(cause);
    }
    update();
  }

  /** The tenant and range the address names; a shown dashboard reloads what changed. */
  function route(next: ConsoleRoute, shown: boolean) {
    if (next.page !== "live") return;
    const wanted = next.tenant && next.tenant !== own.slug ? next.tenant : "";
    const nextRange = next.range ?? "1h";
    if (nextRange !== range) {
      range = nextRange;
      if (shown) { update(); void loadTrends(true); }
    }
    if (wanted === tenant) return;
    const label = wanted === "*" ? t("allTenants") : labels.get(wanted) ?? "";
    if (shown) { choose(wanted || own.slug, label); render(); return; }
    tenant = wanted;
    tenantLabel = label;
  }

  render();
  return { element, load, render, poll: true, route };
}
