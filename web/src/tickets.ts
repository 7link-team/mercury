import { initTicketWork } from "./ticket-work";
import { initTabs, markTab } from "./workspace";
import { type Conversation, type SupportClient, type Ticket, type TicketStatus } from "./sdk";

const labels = {
  "zh-CN": { title: "工单", create: "创建或打开工单", refresh: "刷新", more: "加载更多", loading: "正在加载工单", empty: "当前没有工单", emptyFilter: "没有该状态的工单", failed: "工单操作失败，请重试", all: "全部", open: "处理中", pending: "待跟进", resolved: "已解决", select: "请选择工单", selectHint: "从左侧列表选择一个工单查看详情。", low: "低优先级", normal: "普通优先级", high: "高优先级", urgent: "紧急", unassigned: "待分派", mine: "分派给我", assigned: "已分派", sla: "解决时限", running: "计时中", overdue: "已超时", met: "按时解决", breached: "超时解决", filters: "按状态筛选" },
  "en-US": { title: "Tickets", create: "Create or open ticket", refresh: "Refresh", more: "Load more", loading: "Loading tickets", empty: "No tickets yet", emptyFilter: "No tickets with this status", failed: "Ticket operation failed. Try again", all: "All", open: "Open", pending: "Pending", resolved: "Resolved", select: "Select a ticket", selectHint: "Select a ticket from the list to see its details.", low: "Low priority", normal: "Normal priority", high: "High priority", urgent: "Urgent", unassigned: "Unassigned", mine: "Assigned to you", assigned: "Assigned", sla: "Resolution SLA", running: "Running", overdue: "Overdue", met: "Met", breached: "Breached", filters: "Filter by status" },
  "ms-MY": { title: "Tiket", create: "Cipta atau buka tiket", refresh: "Muat semula", more: "Muat lagi", loading: "Sedang memuatkan tiket", empty: "Tiada tiket buat masa ini", emptyFilter: "Tiada tiket dengan status ini", failed: "Operasi tiket gagal. Cuba lagi", all: "Semua", open: "Terbuka", pending: "Menunggu", resolved: "Selesai", select: "Pilih tiket", selectHint: "Pilih tiket daripada senarai untuk melihat butirannya.", low: "Keutamaan rendah", normal: "Keutamaan biasa", high: "Keutamaan tinggi", urgent: "Segera", unassigned: "Belum diagih", mine: "Diagihkan kepada anda", assigned: "Diagihkan", sla: "SLA penyelesaian", running: "Sedang berjalan", overdue: "Lewat", met: "Dicapai", breached: "Melebihi sasaran", filters: "Tapis mengikut status" },
};

type GetElement = <T extends HTMLElement>(id: string) => T;
type Context = { client?: SupportClient; current?: Conversation; agent: boolean; actorID: string };
/** What the address holds for this view: the status filter and the open ticket. */
export interface TicketPlace { id?: string; status?: TicketStatus }
interface Navigation { link(place: TicketPlace): string; go(place: TicketPlace): void }

/**
 * The ticket view: a filtered list on the left and the selected ticket on the
 * right. The address decides both (route); rows are links to their tickets.
 */
export function initTickets(element: GetElement, context: () => Context, locale: () => string, onError: (error: unknown) => void, nav: Navigation) {
  const create = element<HTMLButtonElement>("ticket-create");
  const refresh = element<HTMLButtonElement>("tickets-refresh");
  const more = element<HTMLButtonElement>("tickets-more");
  const list = element("tickets-list");
  const status = element("tickets-status");
  const filters = element("ticket-filters");
  const heading = element("ticket-heading");
  const summary = element("ticket-summary");
  const work = initTicketWork(element("ticket-work"), context, locale, (changed) => {
    items = items.map(ticket => ticket.id === changed.id ? changed : ticket);
    if (opened?.id === changed.id) opened = changed;
    draw();
  });
  /** The open ticket as last loaded, for a ticket the list does not show (another filter or page). */
  let opened: Ticket | undefined;
  const pageSize = 30;
  let revision = 0;
  let cursor = "";
  let items: Ticket[] = [];
  let filter: TicketStatus | "" = "";
  let selected = "";
  let loaded = false;
  let loading = false;
  let renderedLocale = "";

  const copy = () => labels[locale() as keyof typeof labels] ?? labels["zh-CN"];

  function assignee(ticket: Ticket) {
    const text = copy();
    return !ticket.assignee_id ? text.unassigned : ticket.assignee_id === context().actorID ? text.mine : text.assigned;
  }

  function slaLine(ticket: Ticket) {
    if (!ticket.sla) return undefined;
    const text = copy();
    const line = document.createElement("small");
    line.className = "sla sla-" + ticket.sla.state;
    const due = document.createElement("time");
    due.dateTime = ticket.sla.due_at;
    due.textContent = new Date(ticket.sla.due_at).toLocaleString(locale(), { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
    line.append(text.sla + " · " + text[ticket.sla.state] + " · ", due);
    return line;
  }

  function draw() {
    const text = copy();
    list.replaceChildren(...items.map((ticket) => {
      const entry = document.createElement("li");
      const row = document.createElement("a");
      row.className = "item";
      row.href = nav.link({ id: ticket.id, status: filter || undefined });
      if (ticket.id === selected) row.setAttribute("aria-current", "page");
      const top = document.createElement("span");
      top.className = "item-top";
      const subject = document.createElement("strong");
      subject.textContent = ticket.subject;
      const state = document.createElement("small");
      state.className = "tag ticket-" + ticket.status;
      state.textContent = text[ticket.status];
      top.append(subject, state);
      const meta = document.createElement("small");
      meta.className = "item-meta";
      const priority = document.createElement("span");
      priority.className = "priority priority-" + ticket.priority;
      priority.textContent = text[ticket.priority];
      meta.append(priority, " · " + assignee(ticket));
      row.append(top, meta);
      const sla = slaLine(ticket);
      if (sla) row.append(sla);
      entry.append(row);
      return entry;
    }));
    more.hidden = !cursor;
    drawDetail();
  }

  function drawDetail() {
    const text = copy();
    const ticket = items.find(({ id }) => id === selected) ?? (opened?.id === selected ? opened : undefined);
    heading.textContent = ticket?.subject ?? text.select;
    summary.textContent = ticket ? [text[ticket.status], text[ticket.priority], assignee(ticket)].join(" · ") : text.selectHint;
  }

  /** Opens the ticket the address names, or none. */
  function select(id: string) {
    if (id === selected) return;
    selected = id;
    if (opened?.id !== id) opened = undefined;
    draw();
    if (id) void work.open(id);
    else work.reset();
  }

  function busy(value: boolean) {
    create.disabled = refresh.disabled = more.disabled = value;
  }

  async function load(append = false, chosen?: Ticket) {
    const { client } = context();
    if (!client) return false;
    const request = ++revision;
    busy(true);
    loading = true;
    status.textContent = copy().loading;
    try {
      const page = await client.tickets(append ? cursor : "", filter || undefined);
      if (request !== revision || client !== context().client) return false;
      loaded = true;
      cursor = page.length === pageSize ? page.at(-1)!.id : "";
      items = append ? [...items, ...page.filter(({ id }) => !items.some(item => item.id === id))] : page;
      if (chosen && !items.some(({ id }) => id === chosen.id)) items.unshift(chosen);
      draw();
      status.textContent = items.length ? "" : filter ? copy().emptyFilter : copy().empty;
      return true;
    } catch {
      if (request === revision) status.textContent = copy().failed;
      return false;
    } finally {
      if (request === revision) { busy(false); loading = false; }
    }
  }

  // A filter is part of the address; the open ticket stays open.
  initTabs(filters, tab => nav.go({ id: selected || undefined, status: (tab.dataset.status || undefined) as TicketStatus | undefined }));
  function setFilter(next: TicketStatus | "") {
    filter = next;
    markTab(filters, filters.querySelector<HTMLElement>(`[data-status="${next}"]`)!);
  }
  refresh.onclick = () => { work.reload(); void load(); };
  more.onclick = () => void load(true);
  create.onclick = async () => {
    const { client, current } = context();
    if (!client || !current) return;
    create.disabled = true;
    const request = ++revision;
    try {
      const ticket = await client.createTicket(current.id);
      if (request !== revision || client !== context().client || current.id !== context().current?.id) return;
      opened = ticket;
      setFilter("");
      if (await load(false, ticket)) nav.go({ id: ticket.id });
    } catch (error) {
      if (request === revision) onError(error);
    } finally {
      if (request === revision) create.disabled = false;
    }
  };

  return {
    /** Loads the list when the view opens. */
    show() { if (!loaded && !loading) void load(); },
    /** Shows what the address holds: the filter (reloading the list when it changes) and the open ticket. */
    route(place: TicketPlace) {
      const next = place.status ?? "";
      if (next !== filter) {
        setFilter(next);
        cursor = "";
        void load();
      }
      select(place.id ?? "");
    },
    /** The open ticket's subject, once known. */
    title: () => selected ? (items.find(({ id }) => id === selected) ?? opened)?.subject : undefined,
    render() {
      const { client, current, agent, actorID } = context();
      const text = copy();
      element("tickets-title").textContent = text.title;
      create.textContent = text.create;
      refresh.querySelector(".sr-only")!.textContent = refresh.title = text.refresh;
      more.textContent = text.more;
      filters.setAttribute("aria-label", text.filters);
      filters.querySelectorAll<HTMLElement>("[data-status]").forEach(tab => {
        tab.textContent = text[(tab.dataset.status || "all") as "all" | TicketStatus];
      });
      create.hidden = !client || !agent || current?.agent_id !== actorID;
      if (renderedLocale !== locale() && !refresh.disabled) draw();
      work.localize();
      renderedLocale = locale();
    },
    reset() {
      revision++;
      work.reset();
      items = [];
      cursor = "";
      selected = "";
      opened = undefined;
      loaded = loading = false;
      setFilter("");
      list.replaceChildren();
      status.textContent = "";
      busy(false);
      drawDetail();
    },
  };
}
