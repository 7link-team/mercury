import type { ConsoleLive, SupportClient } from "../sdk";
import { barChart, sparkline } from "./chart";
import {
  Freshness, type View, badge, breakdown, clock, duration, figure, h, meter, notice, num, percent, section, shortDateTime, skeleton, status, t, table,
} from "./ui";

type Agent = ConsoleLive["agents"]["list"][number];
type Queue = ConsoleLive["conversations"]["queues"][number];

/** The live dashboard. Operators pick a tenant or "*"; tenant admins always see their own tenant. */
export function liveView(client: SupportClient, operator: boolean, own: { slug: string; name: string }, deny: (cause: unknown) => boolean): View {
  const element = h("div", { class: "view" });
  const freshness = new Freshness();
  let data: ConsoleLive | undefined;
  let tenant = "";
  let request = 0;

  function picker() {
    const input = h("input", { id: "live-tenant", name: "tenant", list: "live-tenants", maxlength: 63, autocomplete: "off", value: tenant, placeholder: own.slug }) as HTMLInputElement;
    const list = h("datalist", { id: "live-tenants" }, h("option", { value: "*" }, t("allTenants")), h("option", { value: own.slug }, t("ownTenant") + " · " + own.name));
    const form = h("form", { class: "toolbar", role: "search" },
      h("label", { for: "live-tenant" }, t("pickTenant")), input, list,
      h("button", { type: "submit" }, t("show")),
      h("button", { type: "button", class: "outline", "data-all": "" }, t("allTenants")));
    form.addEventListener("submit", event => { event.preventDefault(); choose(input.value.trim()); });
    form.querySelector("[data-all]")!.addEventListener("click", () => choose("*"));
    return form;
  }

  function choose(next: string) {
    if (next === tenant) return;
    tenant = next === own.slug ? "" : next;
    data = undefined;
    freshness.updated = undefined;
    freshness.failed = false;
    update();
    void load();
  }

  const body = h("div", { class: "view-body" });

  /** Rebuilds the heading and picker; used on start and after a language change. */
  function render() {
    element.replaceChildren(h("div", { class: "page-head" }, h("h1", {}, t("navLive")), operator ? picker() : ""), body);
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
    if (!u || !m) nodes.push(notice(t("realtimeUnavailable"), "warn"));
    if (u?.partial) nodes.push(notice(t("partial"), "warn"));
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
    if (empty) nodes.push(notice(t("noConversations")));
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
        ], queues) : notice(t("noQueues"))),
        h("div", { class: "block" }, h("h3", {}, t("agents")), agents.length ? table<Agent>(t("agents"), [
          { label: t("agent"), value: x => x.login || x.id, primary: true },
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
    if (m) {
      nodes.push(section(t("messages"),
        h("div", { class: "charts" },
          barChart(t("last60m"), m.per_minute, at => clock(at, false)),
          barChart(t("last24hSeries"), m.per_hour, shortDateTime))));
    }
    return nodes;
  }

  async function load() {
    const generation = ++request;
    const wanted = tenant;
    try {
      const result = await client.consoleLive(wanted);
      if (generation !== request) return;
      data = result;
      freshness.ok();
    } catch (cause) {
      if (generation !== request || deny(cause)) return;
      freshness.fail(cause);
    }
    update();
  }

  render();
  return { element, load, render, poll: true };
}
