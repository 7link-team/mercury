import { initBusinessHours } from "./business-hours";
import { APIError, type Queue, type SupportClient, staffName } from "./sdk";

const copy = {
  "zh-CN": { manage:"管理队列", slaQueue:"SLA 适用队列", firstResponse:"首次响应时限（分钟）", slaMinutes:"解决时限（分钟）", slaHelp:"输入 0 可停用。首次响应时限用于新会话，解决时限用于新工单。", slaSave:"保存 SLA", slaEscalate:"自动升级超时会话和工单", name:"队列名称", create:"新增队列", queue:"客服队列", agent:"坐席成员", add:"加入队列", remove:"移出队列", default:"默认队列", saved:"已保存", busy:"请先处理该坐席在本队列的进行中会话。", failure:"操作失败，请重试。" },
  "en-US": { manage:"Manage queues", slaQueue:"SLA queue", firstResponse:"First response target (minutes)", slaMinutes:"Resolution target (minutes)", slaHelp:"Enter 0 to disable. Targets apply to new conversations or tickets.", slaSave:"Save SLA", slaEscalate:"Automatically escalate overdue conversations and tickets", name:"Queue name", create:"Create queue", queue:"Support queue", agent:"Agent", add:"Add to queue", remove:"Remove from queue", default:"Default queue", saved:"Saved", busy:"Resolve or transfer this agent’s active conversations in the queue first.", failure:"The action failed. Try again." },
  "ms-MY": { manage:"Urus giliran", slaQueue:"Giliran SLA", firstResponse:"Sasaran respons pertama (minit)", slaMinutes:"Sasaran penyelesaian (minit)", slaHelp:"Masukkan 0 untuk nyahdayakan. Sasaran digunakan pada perbualan atau tiket baharu.", slaSave:"Simpan SLA", slaEscalate:"Naik taraf perbualan dan tiket lewat secara automatik", name:"Nama giliran", create:"Cipta giliran", queue:"Giliran sokongan", agent:"Staf", add:"Tambah ke giliran", remove:"Alih keluar dari giliran", default:"Giliran lalai", saved:"Disimpan", busy:"Selesaikan atau pindahkan perbualan aktif staf dalam giliran ini dahulu.", failure:"Tindakan gagal. Cuba lagi." },
};

async function pages<T>(fetchPage: (after: string) => Promise<T[]>, key: (item: T) => string) {
  const all: T[] = [];
  let after = "";
  while (true) {
    const page = await fetchPage(after);
    all.push(...page);
    if (page.length < 100) return all;
    after = key(page[page.length - 1]);
  }
}

export function initQueues() {
  const get = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const language = get<HTMLSelectElement>("staff-language");
  const manager = get<HTMLDetailsElement>("queue-management");
  const queueSelect = get<HTMLSelectElement>("queue-admin-select");
  const guestSelect = get<HTMLSelectElement>("create-queue");
  const agentSelect = get<HTMLSelectElement>("queue-agent");
  const status = get("queue-status");
  const list = get("queue-members");
  const guestOption = get("queue-option");
  const assignment = get<HTMLFormElement>("queue-assignment");
  let client: SupportClient | undefined;
  let queues: Queue[] = [];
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

  function options(select: HTMLSelectElement, items: Queue[], includeDefault: boolean) {
    const previous = select.value;
    const entries = items.map((item) => new Option(item.name, item.id));
    if (includeDefault) entries.unshift(new Option(t().default, ""));
    select.replaceChildren(...entries);
    if (entries.some((entry) => entry.value === previous)) select.value = previous;
  }

  async function loadQueues(active: SupportClient) {
    const rows = await pages((after) => active.queues(after), (queue) => queue.id);
    if (client !== active) return;
    queues = rows;
    options(guestSelect, bound ? rows.filter((row) => row.id === bound) : rows, !bound);
    options(queueSelect, rows, false);
    options(slaQueue, rows, true);
  }

  async function loadMembers(active: SupportClient) {
    const id = queueSelect.value;
    list.replaceChildren();
    if (!id) return;
    const members = await pages((after) => active.queueMembers(id, after), (member) => member.login);
    if (client !== active || queueSelect.value !== id) return;
    list.replaceChildren(...members.map((member) => {
      const row = document.createElement("li");
      row.textContent = staffName(member);
      return row;
    }));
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
    await loadQueues(active);
    if (client !== active) return;
    void loadPolicy(active);
    const agents = await pages((after) => active.staffMembers(after), (member) => member.login);
    if (client !== active) return;
    agentSelect.replaceChildren(...agents.filter((member) => member.enabled).map((member) => new Option(staffName(member), member.id)));
    await loadMembers(active);
  }

  function chooseLabels() {
    const translations = t();
    document.querySelectorAll<HTMLElement>("[data-queue-text]").forEach((element) => {
      element.textContent = translations[element.dataset.queueText as keyof typeof translations];
    });
    options(guestSelect, queues, true);
    options(slaQueue, queues, true);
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
    await loadQueues(active);
    if (active === client) queueSelect.value = queue.id;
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
    slaQueue.disabled = slaMinutes.disabled = firstResponseMinutes.disabled = escalation.disabled = slaSave.disabled = true;
    calendar.disable(true);
    status.textContent = "";
    try {
      await active.setTicketSLAPolicy(queue, minutes, firstResponseMinutes.valueAsNumber, hours, escalation.checked);
      if (request === policyRequest && client === active) status.textContent = t().saved;
    } catch {
      if (request === policyRequest && client === active) status.textContent = t().failure;
    } finally {
      if (request === policyRequest && client === active) {
        slaQueue.disabled = slaMinutes.disabled = firstResponseMinutes.disabled = escalation.disabled = slaSave.disabled = false;
        calendar.disable(false);
      }
    }
  };
  manager.ontoggle = () => {
    if (manager.open && client) {
      const active = client;
      void manage(active).catch(() => { if (active === client) status.textContent = t().failure; });
    }
  };
  queueSelect.onchange = () => {
    if (client) {
      const active = client;
      void loadMembers(active).catch(() => { if (active === client) status.textContent = t().failure; });
    }
  };
  language.addEventListener("change", chooseLabels);

  return {
    setClient(next?: SupportClient, isAgent = false, admin = false, boundQueue = "") {
      bound = boundQueue;
      client = next;
      policyRequest++;
      escalation.checked = false;
      calendar.set();
      calendar.disable(true);
      slaQueue.disabled = false;
      slaMinutes.disabled = firstResponseMinutes.disabled = escalation.disabled = slaSave.disabled = true;
      slaMinutes.value = firstResponseMinutes.value = "";
      canAdmin = admin;
      queues = [];
      status.textContent = "";
      manager.open = false;
      manager.hidden = !admin;
      guestOption.hidden = true;
      list.replaceChildren();
      chooseLabels();
      if (next && !isAgent) {
        void loadQueues(next).then(() => {
          if (next === client) guestOption.hidden = queues.length === 0;
        }).catch(() => { if (next === client) get("error").textContent = t().failure; });
      }
    },
  };
}
