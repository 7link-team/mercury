import { initTicketWork } from "./ticket-work";
import { APIError, type Conversation, type SupportClient, type Ticket, type TicketStatus } from "./sdk";

const labels = {
  "zh-CN": { title: "工单", create: "创建或打开工单", close: "关闭", refresh: "刷新", more: "加载更多", loading: "正在加载工单", empty: "当前没有工单", stale: "工单状态已变化，列表已刷新", failed: "工单操作失败，请重试", open: "处理中", pending: "待跟进", resolved: "已解决", resume: "恢复处理", reopen: "重新打开", wait: "设为待跟进", resolve: "标记为已解决" },
  "en-US": { title: "Tickets", create: "Create or open ticket", close: "Close", refresh: "Refresh", more: "Load more", loading: "Loading tickets", empty: "No tickets yet", stale: "The ticket changed. The list has been refreshed", failed: "Ticket operation failed. Try again", open: "Open", pending: "Pending", resolved: "Resolved", resume: "Resume work", reopen: "Reopen", wait: "Mark pending", resolve: "Resolve" },
  "ms-MY": { title: "Tiket", create: "Cipta atau buka tiket", close: "Tutup", refresh: "Muat semula", more: "Muat lagi", loading: "Sedang memuatkan tiket", empty: "Tiada tiket buat masa ini", stale: "Tiket telah berubah. Senarai telah dikemas kini", failed: "Operasi tiket gagal. Cuba lagi", open: "Terbuka", pending: "Menunggu", resolved: "Selesai", resume: "Sambung kerja", reopen: "Buka semula", wait: "Tandakan menunggu", resolve: "Tandakan selesai" },
};

type GetElement = <T extends HTMLElement>(id: string) => T;
type Context = { client?: SupportClient; current?: Conversation; agent: boolean; actorID: string };

export function initTickets(element: GetElement, context: () => Context, locale: () => string, onError: (error: unknown) => void) {
  const trigger = element<HTMLButtonElement>("tickets-open");
  const create = element<HTMLButtonElement>("ticket-create");
  const close = element<HTMLButtonElement>("tickets-close");
  const refresh = element<HTMLButtonElement>("tickets-refresh");
  const more = element<HTMLButtonElement>("tickets-more");
  const dialog = element<HTMLDialogElement>("tickets-dialog");
  const list = element("tickets-list");
  const status = element("tickets-status");
  const work = initTicketWork(element("ticket-work"), context, locale, (changed) => {
    items = items.map(ticket => ticket.id === changed.id ? changed : ticket);
    draw();
  });
  const pageSize = 30;
  let revision = 0;
  let cursor = "";
  let items: Ticket[] = [];
  let renderedLocale = "";

  const copy = () => labels[locale() as keyof typeof labels] ?? labels["zh-CN"];

  function draw() {
    const text = copy();
    list.replaceChildren(...items.map((ticket) => {
      const entry = document.createElement("li");
      const subject = document.createElement("strong");
      subject.textContent = ticket.subject;
      const state = document.createElement("p");
      state.textContent = text[ticket.status];
      const actions = document.createElement("div");
      actions.className = "call-actions";
      const action = (target: TicketStatus, label: string) => {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "outline";
        button.textContent = label;
        button.onclick = () => void change(ticket, target);
        actions.append(button);
      };
      if (ticket.status === "open") action("pending", text.wait);
      if (ticket.status === "pending") action("open", text.resume);
      if (ticket.status === "resolved") action("open", text.reopen);
      if (ticket.status !== "resolved") action("resolved", text.resolve);
      const details = document.createElement("button");
      details.type = "button";
      details.className = "outline";
      details.textContent = work.label();
      details.onclick = () => void work.open(ticket.id);
      actions.append(details);
      entry.append(subject, state, actions);
      return entry;
    }));
    more.hidden = !cursor;
  }

  function busy(value: boolean) {
    create.disabled = refresh.disabled = more.disabled = value;
    list.querySelectorAll("button").forEach(button => { button.disabled = value; });
  }

  async function load(append = false, selected?: Ticket) {
    const { client } = context();
    if (!client) return false;
    const request = ++revision;
    busy(true);
    status.textContent = copy().loading;
    try {
      const page = await client.tickets(append ? cursor : "");
      if (request !== revision || client !== context().client) return false;
      cursor = page.length === pageSize ? page.at(-1)!.id : "";
      items = append ? [...items, ...page.filter(({ id }) => !items.some(item => item.id === id))] : page;
      if (selected && !items.some(({ id }) => id === selected.id)) items.unshift(selected);
      draw();
      status.textContent = items.length ? "" : copy().empty;
      return true;
    } catch {
      if (request === revision) status.textContent = copy().failed;
      return false;
    } finally {
      if (request === revision) busy(false);
    }
  }

  async function change(ticket: Ticket, target: TicketStatus) {
    const { client } = context();
    if (!client) return;
    const request = ++revision;
    busy(true);
    status.textContent = "";
    try {
      const changed = await client.changeTicketStatus(ticket.id, ticket.revision, target);
      if (request !== revision || client !== context().client) return;
      items = items.map(item => item.id === changed.id ? changed : item);
      draw();
      work.refresh(changed.id);
    } catch (error) {
      if (request !== revision || client !== context().client) return;
      if (error instanceof APIError && (error.status === 409 || error.status === 404)) {
        if (await load()) status.textContent = copy().stale;
      } else status.textContent = copy().failed;
    } finally {
      if (request === revision) busy(false);
    }
  }

  trigger.onclick = () => {
    if (!dialog.open) dialog.showModal();
    void load();
  };
  close.onclick = () => dialog.close();
  dialog.addEventListener("close", () => { if (!dialog.open) work.reset(); });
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
      if (!dialog.open) dialog.showModal();
      await load(false, ticket);
    } catch (error) {
      if (request === revision) onError(error);
    } finally {
      if (request === revision) create.disabled = false;
    }
  };

  return {
    render() {
      const { client, current, agent, actorID } = context();
      const text = copy();
      element("tickets-title").textContent = trigger.textContent = text.title;
      create.textContent = text.create;
      close.textContent = text.close;
      refresh.textContent = text.refresh;
      more.textContent = text.more;
      trigger.hidden = !client || !agent;
      create.hidden = !client || !agent || current?.agent_id !== actorID;
      if (dialog.open && renderedLocale !== locale() && !refresh.disabled) draw();
      work.localize();
      renderedLocale = locale();
    },
    reset() {
      revision++;
      if (dialog.open) dialog.close();
      work.reset();
      items = [];
      cursor = "";
      list.replaceChildren();
      status.textContent = "";
      busy(false);
    },
  };
}
