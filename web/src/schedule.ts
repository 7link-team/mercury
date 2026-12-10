import { APIError, type AgentSchedule, type AgentShift, type SupportClient } from "./sdk";
import { pickerText, searchSelect, staffChoices } from "./search-select";

interface ScheduleLabels {
  shiftStart: string; shiftEnd: string; removeShift: string; scheduleSaved: string; scheduleConflict: string; error: string;
}

export function initSchedule(get: <T extends HTMLElement>(id: string) => T, labels: () => ScheduleLabels) {
  const form = get<HTMLFormElement>("routing-schedule-form");
  const select = get<HTMLSelectElement>("schedule-staff");
  const editor = get<HTMLFieldSetElement>("schedule-editor");
  const enabled = get<HTMLInputElement>("schedule-enabled");
  const list = get("schedule-shifts");
  const language = get<HTMLSelectElement>("staff-language");
  const add = get<HTMLButtonElement>("schedule-add");
  const status = get("schedule-status");
  let client: SupportClient | undefined;
  /** Staff are searched one page at a time; an organization may have thousands. */
  const picker = searchSelect(select, { load: staffChoices(() => client), text: () => pickerText(language.value, "staff") });
  let version = 0;
  let revision = 0;

  function translate() {
    picker.relabel();
    list.querySelectorAll<HTMLInputElement>("[data-shift-start]").forEach(input => input.setAttribute("aria-label", labels().shiftStart));
    list.querySelectorAll<HTMLInputElement>("[data-shift-end]").forEach(input => input.setAttribute("aria-label", labels().shiftEnd));
    list.querySelectorAll<HTMLButtonElement>("[data-remove-shift]").forEach(button => button.textContent = labels().removeShift);
  }

  function row(shift?: AgentShift) {
    const container = document.createElement("div");
    container.className = "schedule-shift";
    const start = document.createElement("input");
    const end = document.createElement("input");
    start.dataset.shiftStart = "";
    end.dataset.shiftEnd = "";
    for (const input of [start, end]) {
      input.type = "datetime-local";
      input.required = true;
      input.step = "any";
    }
    if (shift) {
      start.value = new Date(shift.starts_at).toISOString().slice(0, -1);
      end.value = new Date(shift.ends_at).toISOString().slice(0, -1);
      start.addEventListener("input", () => delete start.dataset.original);
      end.addEventListener("input", () => delete end.dataset.original);
      start.dataset.original = shift.starts_at;
      end.dataset.original = shift.ends_at;
    }
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "outline";
    remove.dataset.removeShift = "";
    remove.onclick = () => { container.remove(); add.disabled = false; add.focus(); };
    container.append(start, end, remove);
    list.append(container);
    add.disabled = list.children.length >= 120;
    translate();
    return start;
  }

  function show(schedule: AgentSchedule) {
    revision = schedule.revision;
    enabled.checked = schedule.enabled;
    list.replaceChildren();
    add.disabled = false;
    schedule.shifts.forEach(row);
    editor.disabled = false;
  }

  async function load() {
    const active = client;
    const id = select.value;
    const request = ++version;
    list.replaceChildren();
    status.textContent = "";
    editor.disabled = true;
    if (!active || !id) return;
    try {
      const schedule = await active.staffSchedule(id);
      if (request === version) show(schedule);
    } catch {
      if (request === version) status.textContent = labels().error;
    }
  }

  select.onchange = () => void load();
  add.onclick = () => { if (list.children.length < 120) row().focus(); };
  form.onsubmit = async event => {
    event.preventDefault();
    const active = client;
    if (!active || editor.disabled || !form.reportValidity()) return;
    const id = select.value;
    const request = ++version;
    const shifts = Array.from(list.children).map(container => {
      const start = container.querySelector<HTMLInputElement>("[data-shift-start]")!;
      const end = container.querySelector<HTMLInputElement>("[data-shift-end]")!;
      return { starts_at: start.dataset.original ?? new Date(start.value + "Z").toISOString(),
        ends_at: end.dataset.original ?? new Date(end.value + "Z").toISOString() };
    });
    editor.disabled = true;
    status.textContent = "";
    try {
      const schedule = await active.setStaffSchedule(id, { enabled: enabled.checked, revision, shifts });
      if (request === version) {
        show(schedule);
        status.textContent = labels().scheduleSaved;
      }
    } catch (cause) {
      if (request === version) {
        if (cause instanceof APIError && cause.status === 409) {
          status.textContent = labels().scheduleConflict;
          const notice = status.textContent;
          await load();
          if (client === active && select.value === id && !editor.disabled) status.textContent = notice;
        } else {
          editor.disabled = false;
          status.textContent = labels().error;
        }
      }
    }
  };

  let shown = false;
  return {
    translate,
    /** Loads the selected agent's shifts when the panel opens. */
    show() { shown = true; void load(); },
    setClient(next?: SupportClient) {
      version++;
      client = next;
      shown = false;
      editor.disabled = true;
      picker.reset();
      picker.set();
      list.replaceChildren();
      status.textContent = "";
    },
  };
}
