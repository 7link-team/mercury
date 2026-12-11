import type { ConsoleOverview, SupportClient } from "../sdk";
import { alarmPanel, overviewAlarms } from "./alarms";
import { Freshness, type ConsoleAddress, type View, badge, dateTime, duration, figure, h, notice, num, relative, section, skeleton, status, t, table } from "./ui";

type Tenant = ConsoleOverview["tenants"][number];
type Replica = ConsoleOverview["replicas"][number];
type Feed = ConsoleOverview["geoip"][number];

/** Platform overview for operators: totals, tenants, replicas, dependencies, outbox and GeoIP feeds. */
export function overviewView(client: SupportClient, deny: (cause: unknown) => boolean, address: ConsoleAddress): View {
  const element = h("div", { class: "view" });
  const body = h("div", { class: "view-body" });
  const freshness = new Freshness();
  let data: ConsoleOverview | undefined;
  let query = "";
  let request = 0;

  function filter() {
    const input = h("input", { id: "overview-q", type: "search", maxlength: 64, autocomplete: "off", value: query, spellcheck: "false" }) as HTMLInputElement;
    const clear = h("button", { type: "button", class: "outline" }, t("clearFilter"));
    const form = h("form", { class: "toolbar", role: "search" }, h("label", { for: "overview-q" }, t("filterSlug")), input,
      h("button", { type: "submit" }, t("filter")), clear);
    // The filter is part of the address, which comes back through route.
    const apply = (next: string) => address.go({ page: "overview", q: next || undefined });
    form.addEventListener("submit", event => { event.preventDefault(); apply(input.value.trim().toLowerCase()); });
    clear.addEventListener("click", () => { input.value = ""; apply(""); });
    return form;
  }

  function render() {
    element.replaceChildren(h("h1", {}, t("navOverview")), body);
    update();
  }

  function update() {
    const nodes: Node[] = [freshness.line(!!data)];
    if (!data) nodes.push(freshness.failed ? retry() : skeleton(6));
    else {
      const o = data;
      nodes.push(h("section", { class: "pulse solo", "aria-label": t("totals") }, h("div", { class: "pulse-figures six" },
        figure(t("tenants"), num(o.totals.tenants)), figure(t("waiting"), num(o.totals.waiting)), figure(t("active"), num(o.totals.active)),
        figure(t("connections"), num(o.totals.connections)), figure(t("online"), num(o.totals.online)),
        figure(t("perSecond"), num(o.totals.messages_per_second, 1)))));
      nodes.push(alarmPanel(overviewAlarms(o)));
      const tenants = section(t("tenants"), o.tenants.length ? table<Tenant>(t("tenants"), [
        { label: t("tenant"), value: x => h("span", { class: "stack" }, x.name, badge(x.slug)), primary: true },
        { label: t("waiting"), value: x => num(x.waiting), numeric: true },
        { label: t("active"), value: x => num(x.active), numeric: true },
        { label: t("agentsConnected"), value: x => num(x.agents_connected), numeric: true },
        { label: t("online"), value: x => num(x.online), numeric: true },
        { label: t("messagesLastHour"), value: x => num(x.messages_last_hour), numeric: true },
      ], o.tenants) : notice(t("noTenants")));
      tenants.querySelector("h2")!.after(filterForm);
      nodes.push(tenants);
      nodes.push(h("div", { class: "split" },
        section(t("replicas"), o.replicas.length ? table<Replica>(t("replicas"), [
          { label: t("replica"), value: x => x.name, primary: true },
          { label: t("connections"), value: x => num(x.connections), numeric: true },
          { label: t("users"), value: x => num(x.users), numeric: true },
        ], o.replicas) : notice(t("noReplicas"), "warn")),
        section(t("dependencies"), h("ul", { class: "checks" }, ...o.dependencies.map(d => h("li", {}, h("span", {}, d.name), status(d.up, t("up"), t("down")))))),
        section(t("outbox"), h("div", { class: "grid two" },
          figure(t("pending"), num(o.outbox.pending), undefined, o.outbox.pending > 0 && o.outbox.oldest_seconds > 60 ? "warn" : undefined),
          figure(t("oldest"), duration(o.outbox.oldest_seconds))))));
      nodes.push(section(t("geoip"), o.geoip.length ? table<Feed>(t("geoip"), [
        { label: t("feed"), value: x => x.feed, primary: true },
        { label: t("kind"), value: x => x.kind },
        { label: t("loaded"), value: x => status(x.loaded, t("loaded"), t("notLoaded")) },
        { label: t("updated"), value: x => when(x.updated_at) },
        { label: t("checked"), value: x => when(x.checked_at) },
      ], o.geoip) : notice(t("noFeeds"))));
    }
    const active = document.activeElement === filterForm.querySelector("input");
    body.replaceChildren(...nodes);
    if (!data) body.prepend(filterForm);
    if (active) filterForm.querySelector("input")!.focus();
  }

  const when = (iso?: string) => iso ? h("time", { datetime: iso, title: dateTime(iso) }, relative(iso)) : t("never");
  const retry = () => {
    const button = h("button", { type: "button", class: "outline" }, t("retry"));
    button.addEventListener("click", () => void load());
    return button;
  };

  let filterForm = filter();
  async function load() {
    const generation = ++request;
    try {
      const result = await client.consoleOverview(query);
      if (generation !== request) return;
      data = result;
      freshness.ok();
    } catch (cause) {
      if (generation !== request || deny(cause)) return;
      freshness.fail(cause);
    }
    update();
  }

  return {
    element, load, poll: true,
    render() { filterForm = filter(); render(); },
    route(next, shown) {
      if (next.page !== "overview" || (next.q ?? "") === query) return;
      query = next.q ?? "";
      data = undefined;
      freshness.failed = false;
      filterForm = filter();
      if (shown) { update(); void load(); }
    },
  };
}
