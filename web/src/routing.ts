import { initSchedule } from "./schedule";
import type { Routing, SupportClient } from "./sdk";

const labels = {
  "zh-CN": { start:"开始接待", stop:"暂停接待", on:"接待中", off:"暂停接待", offShift:"班次外", failed:"状态更新失败", loading:"正在获取接待状态", schedule:"坐席排班", enforce:"按班次自动派单", addShift:"添加班次", saveSchedule:"保存排班", shiftStart:"开始（UTC）", shiftEnd:"结束（UTC）", removeShift:"移除班次", scheduleSaved:"排班已保存", scheduleConflict:"排班已更新，请重新选择坐席后编辑。", agent:"坐席账号", capacity:"并发容量", save:"保存容量", saved:"容量已保存", error:"操作失败，请重试。" },
  "en-US": { start:"Start accepting chats", stop:"Pause new chats", on:"Accepting chats", off:"Paused", offShift:"Off shift", failed:"Status update failed", loading:"Checking availability", schedule:"Staff schedule", enforce:"Use shifts for automatic assignment", addShift:"Add shift", saveSchedule:"Save schedule", shiftStart:"Start (UTC)", shiftEnd:"End (UTC)", removeShift:"Remove shift", scheduleSaved:"Schedule saved", scheduleConflict:"The schedule changed. Select the agent again before editing.", agent:"Staff account", capacity:"Chat capacity", save:"Save capacity", saved:"Capacity saved", error:"The action failed. Try again." },
  "ms-MY": { start:"Terima perbualan", stop:"Jeda perbualan baharu", on:"Sedia menerima", off:"Dijeda", offShift:"Di luar syif", failed:"Status gagal dikemas kini", loading:"Menyemak ketersediaan", schedule:"Jadual staf", enforce:"Gunakan syif untuk pengagihan automatik", addShift:"Tambah syif", saveSchedule:"Simpan jadual", shiftStart:"Mula (UTC)", shiftEnd:"Tamat (UTC)", removeShift:"Buang syif", scheduleSaved:"Jadual disimpan", scheduleConflict:"Jadual berubah. Pilih semula staf sebelum mengedit.", agent:"Akaun staf", capacity:"Kapasiti perbualan", save:"Simpan kapasiti", saved:"Kapasiti disimpan", error:"Tindakan gagal. Cuba lagi." },
};

export function initRouting() {
  const get = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const status = get("routing-status");
  const toggle = get<HTMLButtonElement>("routing-toggle");
  const toggleLabel = get("routing-label");
  const form = get<HTMLFormElement>("routing-capacity");
  const agents = get<HTMLSelectElement>("capacity-staff");
  const input = get<HTMLInputElement>("staff-capacity");
  const language = get<HTMLSelectElement>("staff-language");
  let client: SupportClient | undefined;
  let routing: Routing | undefined;
  let accepting = false;
  let busy = false;
  let interval: number | undefined;
  let failure = false;
  let saved = false;

  function t() { return labels[language.value as keyof typeof labels] ?? labels["zh-CN"]; }

  const schedule = initSchedule(get, t);

  function render() {
    const copy = t();
    // The header pill shows the state and count; pressing it switches between accepting and paused.
    toggle.setAttribute("aria-pressed", String(accepting));
    toggle.disabled = busy;
    const availability = routing ? (routing.available ? copy.on : copy.off) + " · " + routing.active + "/" + routing.capacity + (routing.on_shift ? "" : " · " + copy.offShift) : "";
    toggleLabel.textContent = failure ? copy.failed : availability || copy.loading;
    toggle.title = failure ? copy.error : accepting ? copy.stop : copy.start;
    toggle.dataset.state = failure ? "failed" : !routing ? "" : !routing.on_shift ? "off-shift" : routing.available ? "on" : "off";
    status.textContent = failure ? copy.error : saved ? copy.saved + " · " + availability : "";
    document.querySelectorAll<HTMLElement>("[data-routing-text]").forEach((element) => {
      element.textContent = copy[element.dataset.routingText as keyof typeof copy];
    });
    schedule.translate();
  }

  async function refresh(active: SupportClient, next?: boolean) {
    if (client !== active || busy) return;
    busy = true;
    render();
    try {
      const state = next === undefined ? await active.routing() : await active.availability(next);
      if (client === active) {
        routing = state;
        if (next !== undefined) accepting = next;
        failure = false;
      }
    } catch {
      if (client === active) failure = true;
    } finally {
      if (client === active) { busy = false; render(); }
    }
  }

  async function loadStaff(active: SupportClient) {
    let after = "";
    const options: HTMLOptionElement[] = [];
    while (true) {
      const page = await active.staffMembers(after);
      options.push(...page.filter(({ enabled }) => enabled).map(({ login, id }) => new Option(login, id)));
      if (page.length < 100) break;
      after = page[page.length - 1].login;
    }
    if (active === client) {
      agents.replaceChildren(...options);
      schedule.setAgents(options);
    }
  }

  toggle.onclick = () => { if (client) void refresh(client, !accepting); };
  form.onsubmit = async (event) => {
    event.preventDefault();
    const active = client;
    const submit = form.querySelector("button")!;
    if (!active || submit.disabled || !form.reportValidity()) return;
    submit.disabled = true;
    failure = saved = false;
    try {
      await active.setCapacity(agents.value, input.valueAsNumber);
      if (active === client) {
        saved = true;
        await refresh(active);
      }
    } catch { if (active === client) failure = true; }
    finally { submit.disabled = false; if (active === client) render(); }
  };
  language.addEventListener("change", render);

  return {
    showSchedule: schedule.show,
    setClient(next?: SupportClient, admin = false) {
      window.clearInterval(interval);
      client = next;
      routing = undefined;
      accepting = busy = failure = saved = false;
      toggle.hidden = !next;
      schedule.setClient(admin ? next : undefined);
      agents.replaceChildren();
      input.value = "";
      render();
      if (!next) return;
      void refresh(next);
      interval = window.setInterval(() => { if (client === next) void refresh(next, accepting ? true : undefined); }, 15000);
      if (admin) void loadStaff(next).catch(() => { if (client === next) { failure = true; render(); } });
    },
  };
}
