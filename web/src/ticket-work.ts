import { APIError, type SupportClient, type Ticket, type TicketEvent, type TicketPriority, type TicketStatus, staffName } from "./sdk";
import { type SearchSelect, pickerText, searchSelect, staffPages } from "./search-select";

const priorities: TicketPriority[] = ["low", "normal", "high", "urgent"];
const statuses: TicketStatus[] = ["open", "pending", "resolved"];
const messages = {
  "zh-CN": { details: "工单详情", properties: "工单属性", sla: "解决时限", sla_escalation: "SLA 自动升级", system: "系统", agent: "坐席", running: "计时中", overdue: "已超时", met: "按时解决", breached: "超时解决", noSla: "未设置时限", due: "截止", resolvedAt: "解决于", escalated: "已升级", assignment: "分派", priority: "优先级", note: "内部备注", notePlaceholder: "添加内部备注（仅坐席可见）", status: "状态", history: "动态", add: "添加备注", unassigned: "待分派", loading: "加载中", failed: "无法完成工单操作", missing: "找不到该工单，或你已无法访问。", saveFailed: "保存失败，已恢复原值", stale: "工单已变化，已刷新为最新内容", low: "低", normal: "普通", high: "高", urgent: "紧急", open: "处理中", pending: "待跟进", resolved: "已解决" },
  "en-US": { details: "Ticket details", properties: "Ticket properties", sla: "Resolution SLA", sla_escalation: "SLA escalation", system: "System", agent: "Agent", running: "Running", overdue: "Overdue", met: "Met", breached: "Breached", noSla: "No target set", due: "Due", resolvedAt: "Resolved", escalated: "Escalated", assignment: "Assignee", priority: "Priority", note: "Internal note", notePlaceholder: "Add an internal note (agents only)", status: "Status", history: "Activity", add: "Add note", unassigned: "Unassigned", loading: "Loading", failed: "Could not complete the ticket operation", missing: "This ticket is missing or no longer accessible.", saveFailed: "Not saved. The previous value is back", stale: "The ticket changed and has been refreshed", low: "Low", normal: "Normal", high: "High", urgent: "Urgent", open: "Open", pending: "Pending", resolved: "Resolved" },
  "ms-MY": { details: "Butiran tiket", properties: "Sifat tiket", sla: "SLA penyelesaian", sla_escalation: "Peningkatan SLA", system: "Sistem", agent: "Ejen", running: "Sedang berjalan", overdue: "Lewat", met: "Dicapai", breached: "Melebihi sasaran", noSla: "Tiada sasaran", due: "Tarikh akhir", resolvedAt: "Diselesaikan", escalated: "Dinaik taraf", assignment: "Penerima tugas", priority: "Keutamaan", note: "Nota dalaman", notePlaceholder: "Tambah nota dalaman (ejen sahaja)", status: "Status", history: "Aktiviti", add: "Tambah nota", unassigned: "Belum diagih", loading: "Sedang memuatkan", failed: "Operasi tiket gagal", missing: "Tiket ini tiada atau tidak lagi boleh diakses.", saveFailed: "Tidak disimpan. Nilai asal dipulihkan", stale: "Tiket berubah dan telah dimuat semula", low: "Rendah", normal: "Biasa", high: "Tinggi", urgent: "Segera", open: "Terbuka", pending: "Menunggu", resolved: "Selesai" },
};
const sendIcon = '<svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M13 6l6 6-6 6"/></svg>';

/**
 * The open ticket: the activity timeline with a note composer at its foot, and
 * a properties column whose fields save as soon as they change.
 */
export function initTicketWork(
  panel: HTMLElement, context: () => { client?: SupportClient; actorID?: string }, locale: () => string, onChange: (ticket: Ticket) => void,
  onMissing?: (id: string) => void,
) {
  let selected = "";
  let generation = 0;
  let language = "";
  /** Staff names by ID, from the assignee lists already loaded. */
  const names = new Map<string, string>();
  const copy = () => messages[locale() as keyof typeof messages] ?? messages["zh-CN"];
  const fine = window.matchMedia("(pointer: fine)");

  function reset() {
    selected = "";
    generation++;
    panel.hidden = true;
    panel.replaceChildren();
  }

  /** A person in the timeline: their name when known, else "Agent …1234"; nobody is the system. */
  function who(id: string | undefined) {
    const text = copy();
    if (!id || id === "0") return text.system;
    return names.get(id) ?? text.agent + " …" + id.slice(-4);
  }

  async function open(id: string, draft = "", notice = "") {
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
    feedback.className = "ticket-feedback";
    feedback.setAttribute("role", "status");
    feedback.textContent = text.loading;
    panel.replaceChildren(feedback);
    try {
      const [loaded, targets] = await Promise.all([client.ticket(id), client.ticketAssignees(id)]);
      if (!current()) return;
      onChange(loaded);
      let ticket = loaded;
      let fields = 0;
      for (const target of targets) names.set(target.id, staffName(target));

      // Timeline: status changes and notes, oldest first, newest beside the composer.
      const timeline = document.createElement("ol");
      timeline.className = "timeline";
      timeline.setAttribute("aria-label", text.history);
      async function loadEvents() {
        const all: TicketEvent[] = [];
        let after = 0;
        for (let page = 0; page < 20; page++) {
          const batch = await client.ticketEvents(id, after);
          if (!current()) return;
          all.push(...batch);
          if (batch.length < 30) break;
          after = batch[batch.length - 1].revision;
        }
        timeline.replaceChildren(...all.map(event => {
          const entry = document.createElement("li");
          const when = new Date(event.occurred_at).toLocaleString(language, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
          if (event.kind === "note") {
            entry.className = "event event-note";
            const head = document.createElement("small");
            head.textContent = who(event.actor_id) + " · " + text.note + " · " + when;
            const body = document.createElement("p");
            body.textContent = event.note ?? "";
            entry.append(head, body);
          } else {
            entry.className = "event";
            const value = event.kind === "status" ? text[event.status] :
              (event.kind === "priority" || event.kind === "sla_escalation") ? text[event.priority] :
              event.assignee_id ? who(event.assignee_id) : text.unassigned;
            const line = document.createElement("small");
            const strong = document.createElement("strong");
            strong.textContent = who(event.actor_id);
            line.append(strong, " · " + text[event.kind] + " → " + value + " · " + when);
            entry.append(line);
          }
          return entry;
        }));
        timeline.scrollTop = timeline.scrollHeight;
      }

      // A change the server refused because the ticket moved on reloads it and says so.
      async function failed(error: unknown, revert: () => void, field?: HTMLElement) {
        if (!current()) return;
        revert();
        if (error instanceof APIError && error.status === 409) await open(id, note.value, text.stale);
        else if (error instanceof APIError && error.status === 404) reset();
        else if (field) field.textContent = text.saveFailed;
        else feedback.textContent = text.failed;
      }

      /** A field that saves on change; a searchable picker replaces the select once the field is built. */
      function property(label: string, control: HTMLSelectElement, save: (value: string) => Promise<Ticket>, picker?: () => SearchSelect) {
        const wrap = document.createElement("div");
        wrap.className = "property";
        const caption = document.createElement("label");
        control.id = "ticket-property-" + (++fields);
        caption.htmlFor = control.id;
        caption.textContent = label;
        const error = document.createElement("small");
        error.className = "property-error";
        error.setAttribute("role", "alert");
        let committed = control.value;
        let committedLabel = control.selectedOptions[0]?.text ?? "";
        const disable = (disabled: boolean) => {
          control.disabled = disabled;
          const input = picker?.().input;
          if (input) input.disabled = disabled;
        };
        control.onchange = async () => {
          const value = control.value;
          error.textContent = "";
          disable(true);
          try {
            const changed = await save(value);
            if (!current()) return;
            ticket = changed;
            committed = value;
            committedLabel = control.selectedOptions[0]?.text ?? "";
            onChange(changed);
            void loadEvents().catch(() => undefined);
          } catch (cause) {
            await failed(cause, () => {
              if (picker) picker().set({ value: committed, label: committedLabel });
              else control.value = committed;
            }, error);
          } finally {
            if (current()) disable(false);
          }
        };
        wrap.append(caption, control, error);
        return wrap;
      }

      const status = document.createElement("select");
      statuses.forEach(value => status.add(new Option(text[value], value)));
      status.value = ticket.status;
      // The assignee is searched among the queue's agents a page at a time.
      const assignee = document.createElement("select");
      assignee.add(new Option(ticket.assignee_id ? who(ticket.assignee_id) : text.unassigned, ticket.assignee_id ?? "", true, true));
      const priority = document.createElement("select");
      priorities.forEach(value => priority.add(new Option(text[value], value)));
      priority.value = ticket.priority;

      const sla = document.createElement("div");
      sla.className = "property";
      const slaTitle = document.createElement("span");
      slaTitle.className = "property-label";
      slaTitle.textContent = text.sla;
      const slaValue = document.createElement("p");
      if (ticket.sla) {
        const state = document.createElement("span");
        state.className = "tag sla-" + ticket.sla.state;
        state.textContent = text[ticket.sla.state];
        const time = document.createElement("time");
        const at = ticket.sla.resolved_at ?? ticket.sla.due_at;
        time.dateTime = at;
        time.textContent = (ticket.sla.resolved_at ? text.resolvedAt : text.due) + " " + new Date(at).toLocaleString(language);
        slaValue.append(state, " ", time);
        if (ticket.sla.escalated_at) slaValue.append(" · " + text.escalated);
      } else slaValue.textContent = text.noSla;
      sla.append(slaTitle, slaValue);

      const properties = document.createElement("aside");
      properties.className = "ticket-props";
      properties.setAttribute("aria-label", text.properties);
      properties.append(
        property(text.status, status, value => client.changeTicketStatus(id, ticket.revision, value as TicketStatus)),
        property(text.assignment, assignee, value => client.updateTicketWork(id, ticket.revision, "assignment", value), () => assigneePicker),
        property(text.priority, priority, value => client.updateTicketWork(id, ticket.revision, "priority", value)),
        sla,
      );
      const assigneePicker = searchSelect(assignee, {
        load: staffPages((q, after) => client.ticketAssignees(id, after, q).then(rows => {
          for (const row of rows) names.set(row.id, staffName(row));
          return rows;
        })),
        fixed: () => [{ value: "", label: text.unassigned }],
        text: () => pickerText(language, "staff"),
      });

      // The note composer: one row, Enter sends with a keyboard, as in the message composer.
      const composer = document.createElement("form");
      composer.className = "note-composer";
      const noteLabel = document.createElement("label");
      noteLabel.className = "sr-only";
      const note = document.createElement("textarea");
      note.id = "ticket-work-note";
      noteLabel.htmlFor = note.id;
      noteLabel.textContent = text.note;
      note.rows = 1;
      note.maxLength = 2000;
      note.required = true;
      note.placeholder = text.notePlaceholder;
      note.value = draft;
      const send = document.createElement("button");
      send.className = "icon-button";
      send.title = text.add;
      send.innerHTML = sendIcon;
      send.append(Object.assign(document.createElement("span"), { className: "sr-only", textContent: text.add }));
      note.addEventListener("keydown", event => {
        if (event.key !== "Enter" || event.shiftKey || event.altKey || event.isComposing || event.keyCode === 229 || !fine.matches) return;
        event.preventDefault();
        composer.requestSubmit();
      });
      composer.onsubmit = async event => {
        event.preventDefault();
        const body = note.value.trim();
        if (!current() || send.disabled || !body) return;
        send.disabled = note.disabled = true;
        feedback.textContent = "";
        try {
          const changed = await client.updateTicketWork(id, ticket.revision, "note", body);
          if (!current()) return;
          ticket = changed;
          note.value = "";
          onChange(changed);
          await loadEvents();
        } catch (error) {
          await failed(error, () => undefined);
        } finally {
          if (current()) { send.disabled = note.disabled = false; note.focus(); }
        }
      };
      composer.append(noteLabel, note, send);

      const main = document.createElement("div");
      main.className = "ticket-main";
      main.append(timeline, composer);
      feedback.textContent = notice;
      panel.replaceChildren(properties, main, feedback);
      await loadEvents();
    } catch (error) {
      if (!current()) return;
      const missing = error instanceof APIError && (error.status === 404 || error.status === 403);
      feedback.textContent = missing ? text.missing : text.failed;
      if (missing) onMissing?.(id);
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
