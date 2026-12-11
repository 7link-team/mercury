import { initBusinessHours } from "./business-hours";
import { APIError, type SupportClient, staffName } from "./sdk";
import { pickerText, queueChoices, searchSelect, staffChoices } from "./search-select";

const copy = {
  "zh-CN": { manage:"管理队列", slaQueue:"SLA 适用队列", firstResponse:"首次响应时限（分钟）", slaMinutes:"解决时限（分钟）", slaHelp:"输入 0 可停用。首次响应时限用于新会话，解决时限用于新工单。", slaSave:"保存 SLA", slaEscalate:"自动升级超时会话和工单", name:"队列名称", create:"新增队列", queue:"客服队列", agent:"坐席成员", add:"加入队列", remove:"移出队列", default:"默认队列", saved:"已保存", busy:"请先处理该坐席在本队列的进行中会话。", failure:"操作失败，请重试。", more:"显示更多成员" },
  "en-US": { manage:"Manage queues", slaQueue:"SLA queue", firstResponse:"First response target (minutes)", slaMinutes:"Resolution target (minutes)", slaHelp:"Enter 0 to disable. Targets apply to new conversations or tickets.", slaSave:"Save SLA", slaEscalate:"Automatically escalate overdue conversations and tickets", name:"Queue name", create:"Create queue", queue:"Support queue", agent:"Agent", add:"Add to queue", remove:"Remove from queue", default:"Default queue", saved:"Saved", busy:"Resolve or transfer this agent’s active conversations in the queue first.", failure:"The action failed. Try again.", more:"Show more members" },
  "ms-MY": { manage:"Urus giliran", slaQueue:"Giliran SLA", firstResponse:"Sasaran respons pertama (minit)", slaMinutes:"Sasaran penyelesaian (minit)", slaHelp:"Masukkan 0 untuk nyahdayakan. Sasaran digunakan pada perbualan atau tiket baharu.", slaSave:"Simpan SLA", slaEscalate:"Naik taraf perbualan dan tiket lewat secara automatik", name:"Nama giliran", create:"Cipta giliran", queue:"Giliran sokongan", agent:"Staf", add:"Tambah ke giliran", remove:"Alih keluar dari giliran", default:"Giliran lalai", saved:"Disimpan", busy:"Selesaikan atau pindahkan perbualan aktif staf dalam giliran ini dahulu.", failure:"Tindakan gagal. Cuba lagi.", more:"Tunjuk lebih banyak ahli" },
};

/** `choose` puts the queue picked for membership in the address (/admin/queues/{id}), which comes back through `route`. */
export function initQueues(choose: (queue: string) => void) {
  const get = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const language = get<HTMLSelectElement>("staff-language");
  const queueSelect = get<HTMLSelectElement>("queue-admin-select");
  const guestSelect = get<HTMLSelectElement>("create-queue");
  const agentSelect = get<HTMLSelectElement>("queue-agent");
  const status = get("queue-status");
  const list = get("queue-members");
  const guestOption = get("queue-option");
  const assignment = get<HTMLFormElement>("queue-assignment");
  let client: SupportClient | undefined;
  const slaForm = get<HTMLFormElement>("ticket-sla-policy");
  const slaQueue = get<HTMLSelectElement>("ticket-sla-queue");
  const slaMinutes = get<HTMLInputElement>("ticket-sla-minutes");
  const firstResponseMinutes = get<HTMLInputElement>("first-response-minutes");
  const escalation = get<HTMLInputElement>("sla-escalate-overdue");
  const slaSave = get<HTMLButtonElement>("ticket-sla-save");
  const calendar = initBusinessHours(get<HTMLFieldSetElement>("sla-business-calendar"), language);
  let policyRequest = 0;
  let canAdmin = false;
  let bound = "";

  function t() { return copy[language.value as keyof typeof copy] ?? copy["zh-CN"]; }

  // Organizations may have tens of thousands of queues and staff: every picker
  // searches the server one page at a time instead of loading the whole list.
  const queueText = () => pickerText(language.value, "queue");
  const defaultChoice = () => [{ value: "", label: t().default }];
  const queues = queueChoices(() => client);
  const adminPicker = searchSelect(queueSelect, { load: queues, text: queueText });
  const slaPicker = searchSelect(slaQueue, { load: queues, fixed: defaultChoice, text: queueText });
  const guestPicker = searchSelect(guestSelect, { load: queues, fixed: () => bound ? [] : defaultChoice(), text: queueText });
  const agentPicker = searchSelect(agentSelect, { load: staffChoices(() => client), text: () => pickerText(language.value, "staff") });
  const pickers = [adminPicker, slaPicker, guestPicker, agentPicker];

  /** Lists a queue's members one page at a time, with a button for the next page. */
  async function loadMembers(active: SupportClient, after = "") {
    const id = queueSelect.value;
    if (!after) list.replaceChildren();
    if (!id) return;
    const members = await active.queueMembers(id, after);
    if (client !== active || queueSelect.value !== id) return;
    list.querySelector(".queue-members-more")?.remove();
    list.append(...members.map((member) => {
      const row = document.createElement("li");
      row.textContent = staffName(member);
      return row;
    }));
    if (members.length === 100) {
      const more = document.createElement("button");
      more.type = "button";
      more.className = "outline";
      more.dataset.queueText = "more";
      more.textContent = t().more;
      more.onclick = () => {
        more.disabled = true;
        void loadMembers(active, members[members.length - 1].login).catch(() => {
          more.disabled = false;
          if (active === client) status.textContent = t().failure;
        });
      };
      const row = document.createElement("li");
      row.className = "queue-members-more";
      row.append(more);
      list.append(row);
    }
  }

  async function loadPolicy(active: SupportClient) {
    const request = ++policyRequest;
    const queue = slaQueue.value;
    slaMinutes.value = firstResponseMinutes.value = "";
    calendar.set();
    calendar.disable(true);
    slaMinutes.disabled = firstResponseMinutes.disabled = escalation.disabled = slaSave.disabled = true;
    try {
      const policy = await active.ticketSLAPolicy(queue);
      if (request !== policyRequest || client !== active) return;
      slaMinutes.value = String(policy.resolution_minutes);
      firstResponseMinutes.value = String(policy.first_response_minutes);
      calendar.set(policy.business_hours);
      escalation.checked = policy.escalate_overdue;
      calendar.disable(false);
      slaMinutes.disabled = firstResponseMinutes.disabled = escalation.disabled = slaSave.disabled = false;
    } catch {
      if (request === policyRequest && client === active) status.textContent = t().failure;
    }
  }

  async function manage(active: SupportClient) {
    void loadPolicy(active);
    await loadMembers(active);
  }

  function chooseLabels() {
    const translations = t();
    document.querySelectorAll<HTMLElement>("[data-queue-text]").forEach((element) => {
      element.textContent = translations[element.dataset.queueText as keyof typeof translations];
    });
    pickers.forEach((picker) => picker.relabel());
  }

  function submit(form: HTMLFormElement, action: (active: SupportClient, event: SubmitEvent) => Promise<void>) {
    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      const active = client;
      if (!active || !canAdmin) return;
      const buttons = Array.from(form.querySelectorAll("button"));
      if (buttons.some((button) => button.disabled)) return;
      buttons.forEach((button) => { button.disabled = true; });
      status.textContent = "";
      try { await action(active, event); if (client === active) status.textContent = t().saved; }
      catch (error) { if (client === active) status.textContent = error instanceof APIError && error.status === 409 && form === assignment ? t().busy : t().failure; }
      finally { buttons.forEach((button) => { button.disabled = false; }); }
    });
  }

  const create = get<HTMLFormElement>("queue-create");
  submit(create, async (active) => {
    const name = String(new FormData(create).get("name")).trim();
    const queue = await active.createQueue(name);
    if (active !== client) return;
    create.reset();
    pickers.forEach((picker) => picker.reset());
    adminPicker.set({ value: queue.id, label: queue.name });
    choose(queue.id);
    await loadMembers(active);
  });
  submit(assignment, async (active, event) => {
    const button = event.submitter as HTMLButtonElement | null;
    if (!queueSelect.value || !agentSelect.value || !button) return;
    await active.setQueueMember(queueSelect.value, agentSelect.value, button.value === "add");
    if (active === client) await loadMembers(active);
  });
  slaQueue.onchange = () => { if (client && canAdmin) void loadPolicy(client); };
  slaForm.onsubmit = async (event) => {
    event.preventDefault();
    const active = client;
    if (!active || !canAdmin || slaSave.disabled) return;
    const queue = slaQueue.value;
    const minutes = slaMinutes.valueAsNumber;
    const hours = calendar.value();
    if (!hours) return;
    const request = ++policyRequest;
    slaPicker.input.disabled = slaMinutes.disabled = firstResponseMinutes.disabled = escalation.disabled = slaSave.disabled = true;
    calendar.disable(true);
    status.textContent = "";
    try {
      await active.setTicketSLAPolicy(queue, minutes, firstResponseMinutes.valueAsNumber, hours, escalation.checked);
      if (request === policyRequest && client === active) status.textContent = t().saved;
    } catch {
      if (request === policyRequest && client === active) status.textContent = t().failure;
    } finally {
      if (request === policyRequest && client === active) {
        slaPicker.input.disabled = slaMinutes.disabled = firstResponseMinutes.disabled = escalation.disabled = slaSave.disabled = false;
        calendar.disable(false);
      }
    }
  };
  /** Loads queues, members and the SLA policy each time the panel opens. */
  function show() {
    if (client && canAdmin) {
      const active = client;
      void manage(active).catch(() => { if (active === client) status.textContent = t().failure; });
    }
  }
  queueSelect.onchange = () => choose(queueSelect.value);
  function members() {
    if (!client) return;
    const active = client;
    void loadMembers(active).catch(() => { if (active === client) status.textContent = t().failure; });
  }
  language.addEventListener("change", chooseLabels);

  return {
    show,
    /** Selects the queue the address names and lists its members; its name comes from the queue settings. */
    route(queue = "") {
      if (!client || !canAdmin || queueSelect.value === queue) return;
      adminPicker.set(queue ? { value: queue, label: queue } : undefined);
      members();
      const active = client;
      if (queue) void active.queuePolicy(queue).then(policy => {
        if (client === active && queueSelect.value === queue) adminPicker.set({ value: queue, label: policy.name || queue });
      }, () => { if (client === active && queueSelect.value === queue) status.textContent = t().failure; });
    },
    setClient(next?: SupportClient, isAgent = false, admin = false, boundQueue = "") {
      bound = boundQueue;
      client = next;
      policyRequest++;
      escalation.checked = false;
      calendar.set();
      calendar.disable(true);
      slaPicker.input.disabled = false;
      slaMinutes.disabled = firstResponseMinutes.disabled = escalation.disabled = slaSave.disabled = true;
      slaMinutes.value = firstResponseMinutes.value = "";
      canAdmin = admin;
      status.textContent = "";
      guestOption.hidden = true;
      list.replaceChildren();
      pickers.forEach((picker) => { picker.reset(); picker.set(); });
      slaPicker.set(defaultChoice()[0]);
      chooseLabels();
      if (next && !isAgent) {
        // Requesters choose a queue only when the organization has any; one
        // bound to a queue sees just that queue, chosen for them.
        void next.queues({ limit: 1 }).then((page) => {
          if (next !== client) return;
          guestOption.hidden = page.items.length === 0;
          if (bound && page.items[0]) guestPicker.set({ value: page.items[0].id, label: page.items[0].name });
          else guestPicker.set(defaultChoice()[0]);
        }).catch(() => { if (next === client) get("error").textContent = t().failure; });
      }
    },
  };
}
