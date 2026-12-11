import type { OperationsReport, SupportClient } from "./sdk";
import { pickerText, queueChoices, searchSelect } from "./search-select";

const translations = {
  "zh-CN": ["运营报表","起始日期（含）","结束日期（含）","客服队列","查询","全部队列","默认队列","加载中","查询失败，请检查日期范围","关闭","更多坐席","坐席","分配会话","处理中","进线会话","已关闭","排队中","平均排队（秒）","平均首次响应（秒）","工单","已解决工单","平均解决（秒）","首次响应达标率","解决达标率","样本","该范围内没有会话","运营控制台"],
  "en-US": ["Operations report","Start date (inclusive)","End date (inclusive)","Queue","Run report","All queues","Default queue","Loading","Report failed. Check the date range","Close","More agents","Agent","Assigned chats","Active","Conversations","Closed","Waiting","Average queue (s)","Average first response (s)","Tickets","Resolved tickets","Average resolution (s)","First response SLA met","Resolution SLA met","samples","No conversations in this range","Operations console"],
  "ms-MY": ["Laporan operasi","Tarikh mula (termasuk)","Tarikh akhir (termasuk)","Giliran","Jana laporan","Semua giliran","Giliran lalai","Memuatkan","Laporan gagal. Semak julat tarikh","Tutup","Lagi staf","Staf","Perbualan diagih","Aktif","Perbualan","Ditutup","Menunggu","Purata menunggu (s)","Purata respons pertama (s)","Tiket","Tiket selesai","Purata penyelesaian (s)","SLA respons pertama dicapai","SLA penyelesaian dicapai","sampel","Tiada perbualan dalam julat ini","Konsol operasi"],
};

/** What the address holds for the report: UTC dates (inclusive) and the queue ("" all, "default" the default queue). */
export interface ReportPlace { from?: string; to?: string; queue?: string }

export function initOperations(get: <T extends HTMLElement>(id: string) => T, language: HTMLSelectElement, go: (place: ReportPlace) => void) {
  const consoleLink = get<HTMLAnchorElement>("console-link");
  const form = get<HTMLFormElement>("operations-filters");
  const from = get<HTMLInputElement>("operations-from");
  const to = get<HTMLInputElement>("operations-to");
  const queue = get<HTMLSelectElement>("operations-queue");
  const run = get<HTMLButtonElement>("operations-run");
  const more = get<HTMLButtonElement>("operations-more");
  const status = get("operations-status");
  const totals = get("operations-totals");
  const table = get<HTMLTableElement>("operations-agents");
  const body = table.tBodies[0];
  let client: SupportClient | undefined;
  let report: OperationsReport | undefined;
  let cursor = "";
  let request = 0;
  let filter: [string, string, string] | undefined;
  const labels = () => translations[language.value as keyof typeof translations] ?? translations["zh-CN"];
  /** "All queues" and "Default queue" come first; the organization's queues are searched page by page. */
  const fixedQueues = () => [{ value: "", label: labels()[5] }, { value: "default", label: labels()[6] }];
  const picker = searchSelect(queue, { load: queueChoices(() => client), fixed: fixedQueues, text: () => pickerText(language.value, "queue") });

  function render() {
    const copy = labels();
    get("operations-title").textContent = copy[0];
    get("operations-agents-caption").textContent = copy[11];
    for (const [id, text] of [[from.id, copy[1]], [to.id, copy[2]], [queue.id, copy[3]]]) {
      form.querySelector("label[for='" + id + "']")!.textContent = text + " · UTC".repeat(Number(id !== queue.id));
    }
    run.textContent = copy[4];
    consoleLink.textContent = copy[26];
    more.textContent = copy[10];
    picker.relabel();
    totals.replaceChildren();
    body.replaceChildren();
    table.hidden = !report?.agents.length;
    more.hidden = !cursor;
    if (!report) return;
    const number = new Intl.NumberFormat(language.value, { maximumFractionDigits: 1 });
    const average = (value: number, samples: number) => samples ? number.format(value) + " (" + samples + " " + copy[24] + ")" : "—";
    const rate = ({ met, breached }: OperationsReport["first_response_sla"]) =>
      met + breached ? number.format(100 * met / (met + breached)) + "% (" + met + "/" + (met + breached) + ")" : "—";
    const entries = [
      [copy[14], report.conversations], [copy[15], report.closed], [copy[16], report.waiting], [copy[13], report.active],
      [copy[17], average(report.average_queue_seconds, report.queue_samples)],
      [copy[18], average(report.average_response_seconds, report.response_samples)],
      [copy[19], report.tickets], [copy[20], report.tickets_resolved],
      [copy[21], average(report.average_resolution_seconds, report.resolution_samples)],
      [copy[22], rate(report.first_response_sla)], [copy[23], rate(report.resolution_sla)],
    ] as const;
    for (const [name, value] of entries) {
      const title = document.createElement("dt");
      const metric = document.createElement("dd");
      title.textContent = name;
      metric.textContent = typeof value === "number" ? number.format(value) : value;
      const tile = document.createElement("div");
      tile.append(title, metric);
      totals.append(tile);
    }
    const header = table.tHead!.rows[0];
    header.replaceChildren();
    for (const name of [copy[11], copy[12], copy[13]]) {
      const cell = document.createElement("th");
      cell.scope = "col";
      cell.textContent = name;
      header.append(cell);
    }
    for (const agent of report.agents) {
      const row = body.insertRow();
      for (const value of [agent.login || agent.id, number.format(agent.conversations), number.format(agent.active)]) {
        row.insertCell().textContent = value;
      }
    }
  }

  async function load(next: [string, string, string], append = false) {
    const active = client;
    if (!active) return;
    const generation = ++request;
    run.disabled = more.disabled = true;
    status.textContent = labels()[7];
    try {
      const result = await active.operationsReport(...next, append ? cursor : "");
      if (generation !== request) return;
      cursor = result.agents.length === 100 ? result.agents.at(-1)!.id : "";
      report = append && report ? { ...report, agents: [...report.agents, ...result.agents] } : result;
      filter = next;
      render();
      status.textContent = report.conversations === 0 ? labels()[25] : "";
    } catch {
      if (generation === request) status.textContent = labels()[8];
    } finally {
      if (generation === request) run.disabled = more.disabled = false;
    }
  }

  /** Without dates in the address the report covers the last seven days, today included. */
  function lastWeek() {
    const end = new Date();
    const last = end.toISOString().slice(0, 10);
    end.setUTCDate(end.getUTCDate() - 6);
    return { from: end.toISOString().slice(0, 10), to: last };
  }
  // Running the report puts its filters in the address, which runs it (route).
  form.onsubmit = event => {
    event.preventDefault();
    if (!form.reportValidity()) return;
    go({ from: from.value, to: to.value, queue: queue.value || undefined });
  };
  /** Shows the queue the address names in the picker, by name once known. */
  function showQueue(value: string) {
    if (queue.value === value) return;
    const fixed = fixedQueues().find(choice => choice.value === value);
    picker.set(fixed ?? { value, label: value });
    const active = client;
    if (fixed || !active) return;
    void active.queuePolicy(value).then(policy => {
      if (client === active && queue.value === value) picker.set({ value, label: policy.name || value });
    }, () => undefined);
  }
  more.onclick = () => { if (filter && cursor) void load(filter, true); };
  language.addEventListener("change", render);
  render();

  return {
    /** Runs the report the address names, unless it is the one shown. */
    route(place: ReportPlace) {
      if (!client) return;
      const week = lastWeek();
      from.value = place.from ?? week.from;
      to.value = place.to ?? week.to;
      showQueue(place.queue ?? "");
      const end = new Date(to.value + "T00:00:00Z");
      end.setUTCDate(end.getUTCDate() + 1);
      const next: [string, string, string] = [from.value + "T00:00:00Z", end.toISOString(), queue.value];
      if (filter?.join("|") !== next.join("|")) void load(next);
    },
    setClient(next?: SupportClient) {
      client = next;
      request++;
      report = filter = undefined;
      cursor = "";
      status.textContent = "";
      consoleLink.hidden = !client;
      picker.reset();
      picker.set(fixedQueues()[0]);
      run.disabled = more.disabled = false;
      ({ from: from.value, to: to.value } = lastWeek());
      render();
    },
  };
}
