import { APIError, type SupportClient, type Ticket, type TicketPriority, type TicketWorkAction, staffName } from "./sdk";

const priorities: TicketPriority[] = ["low", "normal", "high", "urgent"];
const messages = {
  "zh-CN": { details: "工单详情", sla: "解决时限", sla_escalation: "SLA 自动升级", system: "系统", running: "计时中", overdue: "已超时", met: "按时解决", breached: "超时解决", assignment: "分派", priority: "优先级", note: "内部备注", status: "状态", history: "操作历史", save: "保存", add: "添加备注", unassigned: "待分派", more: "加载更多", loading: "加载中", failed: "无法完成工单操作", stale: "工单已变化，请核对后重试", low: "低", normal: "普通", high: "高", urgent: "紧急", open: "处理中", pending: "待跟进", resolved: "已解决" },
  "en-US": { details: "Ticket details", sla: "Resolution SLA", sla_escalation: "SLA escalation", system: "System", running: "Running", overdue: "Overdue", met: "Met", breached: "Breached", assignment: "Assignee", priority: "Priority", note: "Internal note", status: "Status", history: "Activity", save: "Save", add: "Add note", unassigned: "Unassigned", more: "Load more", loading: "Loading", failed: "Could not complete the ticket operation", stale: "The ticket changed. Review it and try again", low: "Low", normal: "Normal", high: "High", urgent: "Urgent", open: "Open", pending: "Pending", resolved: "Resolved" },
  "ms-MY": { details: "Butiran tiket", sla: "SLA penyelesaian", sla_escalation: "Peningkatan SLA", system: "Sistem", running: "Sedang berjalan", overdue: "Lewat", met: "Dicapai", breached: "Melebihi sasaran", assignment: "Penerima tugas", priority: "Keutamaan", note: "Nota dalaman", status: "Status", history: "Aktiviti", save: "Simpan", add: "Tambah nota", unassigned: "Belum diagih", more: "Muat lagi", loading: "Sedang memuatkan", failed: "Operasi tiket gagal", stale: "Tiket berubah. Semak dan cuba lagi", low: "Rendah", normal: "Biasa", high: "Tinggi", urgent: "Segera", open: "Terbuka", pending: "Menunggu", resolved: "Selesai" },
};

export function initTicketWork(
  panel: HTMLElement, context: () => { client?: SupportClient }, locale: () => string, onChange: (ticket: Ticket) => void,
) {
  let selected = "";
  let generation = 0;
  let language = "";
  const copy = () => messages[locale() as keyof typeof messages] ?? messages["zh-CN"];

  function reset() {
    selected = "";
    generation++;
    panel.hidden = true;
    panel.replaceChildren();
  }

  async function open(id: string, draft = "") {
    const source = context().client;
    if (!source) return;
    const client: SupportClient = source;
    selected = id;
    language = locale();
    const request = ++generation;
    const current = () => request === generation && client === context().client;
    const text = copy();
    panel.hidden = false;
    const feedback = document.createElement("p");
    feedback.setAttribute("role", "status");
    feedback.textContent = text.loading;
    panel.replaceChildren(feedback);
    try {
      const [ticket, targets] = await Promise.all([client.ticket(id), client.ticketAssignees(id)]);
      if (!current()) return;
      const title = document.createElement("h3");
      title.textContent = ticket.subject;
      const sla = document.createElement("p");
      sla.hidden = !ticket.sla;
      if (ticket.sla) {
        const due = new Date(ticket.sla.due_at);
        sla.textContent = text.sla + " · " + text[ticket.sla.state] + " · ";
        const time = document.createElement("time");
        time.dateTime = ticket.sla.due_at;
        time.textContent = due.toLocaleString(language);
        sla.append(time);
      }
      const assignee = document.createElement("select");
      const addTargets = (items: typeof targets) => {
        for (const target of items) {
          const existing = Array.from(assignee.options).find(option => option.value === target.id);
          if (existing) existing.textContent = staffName(target);
          else assignee.add(new Option(staffName(target), target.id));
        }
      };
      assignee.add(new Option(text.unassigned, ""));
      if (ticket.assignee_id) assignee.add(new Option(ticket.assignee_id, ticket.assignee_id));
      addTargets(targets);
      assignee.value = ticket.assignee_id ?? "";
      const moreAgents = document.createElement("button");
      moreAgents.type = "button";
      moreAgents.textContent = text.more + " · " + text.assignment;
      moreAgents.hidden = targets.length < 100;
      let agentCursor = targets.at(-1)?.login;
      moreAgents.onclick = async () => {
        moreAgents.disabled = true;
        try {
          const page = await client.ticketAssignees(id, agentCursor);
          if (!current()) return;
          addTargets(page);
          agentCursor = page.at(-1)?.login;
          moreAgents.hidden = page.length < 100;
        } catch {
          if (current()) feedback.textContent = text.failed;
        } finally {
          moreAgents.disabled = false;
        }
      };
      const priority = document.createElement("select");
      priorities.forEach(value => priority.add(new Option(text[value], value)));
      priority.value = ticket.priority;
      const note = document.createElement("textarea");
      note.rows = 2;
      note.maxLength = 2000;
      note.required = true;
      note.value = draft;

      function editor(labelText: string, control: HTMLSelectElement | HTMLTextAreaElement, action: TicketWorkAction) {
        const form = document.createElement("form");
        const label = document.createElement("label");
        control.id = "ticket-work-" + action;
        label.htmlFor = control.id;
        label.textContent = labelText;
        const submit = document.createElement("button");
        submit.textContent = action === "note" ? text.add : text.save + " · " + labelText;
        form.append(label, control, submit);
        form.onsubmit = async event => {
          event.preventDefault();
          if (!current() || submit.disabled) return;
          const controls = panel.querySelectorAll("button, select, textarea");
          controls.forEach(element => element.setAttribute("disabled", ""));
          feedback.textContent = text.loading;
          try {
            const changed = await client.updateTicketWork(id, ticket.revision, action, control.value);
            if (!current()) return;
            onChange(changed);
            await open(id, action === "note" ? "" : note.value);
          } catch (error) {
            if (!current()) return;
            if (error instanceof APIError && error.status === 409) {
              await open(id, note.value);
              if (id === selected && client === context().client) {
                const status = panel.querySelector('[role="status"]');
                if (status) status.textContent = text.stale;
              }
            } else if (error instanceof APIError && error.status === 404) {
              reset();
            } else {
              feedback.textContent = text.failed;
            }
          } finally {
            if (current()) controls.forEach(element => element.removeAttribute("disabled"));
          }
        };
        return form;
      }

      const history = document.createElement("h4");
      history.textContent = text.history;
      const events = document.createElement("ol");
      const moreEvents = document.createElement("button");
      moreEvents.type = "button";
      moreEvents.textContent = text.more + " · " + text.history;
      let after = 0;
      async function loadEvents() {
        moreEvents.disabled = true;
        try {
          const page = await client.ticketEvents(id, after);
          if (!current()) return;
          for (const event of page) {
            const entry = document.createElement("li");
            const occurred = new Date(event.occurred_at).toLocaleString(language);
            const value = event.kind === "status" ? text[event.status] :
              (event.kind === "priority" || event.kind === "sla_escalation") ? text[event.priority] :
              event.kind === "assignment" ? event.assignee_id || text.unassigned : event.note;
            const content = document.createElement("p");
            content.textContent = value ?? "";
            entry.append(occurred + " · " + text[event.kind] + " · " + (event.actor_id || text.system), content);
            events.append(entry);
            after = event.revision;
          }
          moreEvents.hidden = page.length < 30;
        } catch {
          if (current()) feedback.textContent = text.failed;
        } finally {
          moreEvents.disabled = false;
        }
      }
      moreEvents.onclick = () => void loadEvents();
      moreEvents.hidden = true;
      panel.replaceChildren(title, sla, feedback,
        editor(text.assignment, assignee, "assignment"), moreAgents,
        editor(text.priority, priority, "priority"),
        editor(text.note, note, "note"), history, events, moreEvents);
      feedback.textContent = "";
      await loadEvents();
    } catch {
      if (current()) feedback.textContent = text.failed;
    }
  }

  const draft = () => panel.querySelector<HTMLTextAreaElement>("#ticket-work-note")?.value;
  return {
    open,
    reset,
    reload() { if (selected) void open(selected, draft()); },
    label: () => copy().details,
    refresh(id: string) { if (id === selected) void open(id, draft()); },
    localize() { if (selected && language !== locale()) void open(selected, draft()); },
  };
}
