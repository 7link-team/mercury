import { type Conversation, type SupportClient, staffName } from "./sdk";

type Screen = { client?: SupportClient; current?: Conversation; agent: boolean; actorID: string };
const labels = {
  "zh-CN": ["转接", "结束会话", "转接会话", "接收坐席", "确认转接", "取消", "更多坐席", "已结束", "确认结束此会话？", "暂无可转接的坐席", "操作失败，请重试。"],
  "en-US": ["Transfer", "Close conversation", "Transfer conversation", "Receiving agent", "Confirm transfer", "Cancel", "More staff", "Closed", "Close this conversation?", "No agents available", "The action failed. Try again."],
  "ms-MY": ["Pindah", "Tamatkan perbualan", "Pindahkan perbualan", "Staf penerima", "Sahkan pemindahan", "Batal", "Lagi staf", "Ditutup", "Tamatkan perbualan ini?", "Tiada staf yang tersedia", "Tindakan gagal. Cuba lagi."],
};

export function initLifecycle(screen: () => Screen, refresh: () => void, update: (room: Conversation) => void) {
  const get = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const dialog = get<HTMLDialogElement>("room-transfer-dialog");
  const form = get<HTMLFormElement>("room-transfer-form");
  const target = get<HTMLSelectElement>("room-target");
  const more = get<HTMLButtonElement>("room-target-more");
  const status = get("room-transfer-status");
  const submit = get<HTMLButtonElement>("room-transfer-submit");
  const transfer = get<HTMLButtonElement>("room-transfer");
  const close = get<HTMLButtonElement>("room-close");
  const language = get<HTMLSelectElement>("staff-language");
  const t = () => labels[language.value as keyof typeof labels] ?? labels["zh-CN"];
  let pending: { client: SupportClient; roomID: string } | undefined;
  let cursor = "";
  let loading = false;
  let sending = false;

  function render() {
    const { current, agent, actorID } = screen();
    const assigned = !!current && current.agent_id === actorID;
    transfer.hidden = !agent || !assigned || !!current?.closed_at;
    close.hidden = !current || !!current.closed_at || (agent && !assigned);
    const elements = [transfer, close, get("room-transfer-title"), get("room-target-label"), submit, get("room-transfer-cancel"), more];
    elements.forEach((element, index) => { element.textContent = t()[index]; });
  }

  async function load() {
    const request = pending;
    if (!request || loading) return;
    loading = more.disabled = submit.disabled = true;
    try {
      const rows = await request.client.transferTargets(cursor, request.roomID);
      if (request !== pending) return;
      for (const row of rows) target.add(new Option(staffName(row), row.id));
      cursor = rows.at(-1)?.login ?? cursor;
      more.hidden = rows.length < 100;
      status.textContent = target.options.length ? "" : t()[9];
    } catch { if (request === pending) status.textContent = t()[10]; }
    finally {
      if (request === pending) { loading = more.disabled = false; submit.disabled = !target.options.length; }
    }
  }

  transfer.onclick = () => {
    const { client, current } = screen();
    if (!client || !current) return;
    pending = { client, roomID: current.id };
    target.replaceChildren();
    cursor = "";
    status.textContent = "";
    more.hidden = true;
    loading = sending = false;
    dialog.showModal();
    void load();
  };
  more.onclick = () => void load();
  get("room-transfer-cancel").onclick = () => dialog.close();
  dialog.onclose = () => {
    pending = undefined;
    // Transfer sits in a closed menu, so focus goes back to the menu button.
    if (!transfer.hidden) (transfer.offsetParent ? transfer : get("chat-more")).focus();
  };
  form.onsubmit = async (event) => {
    event.preventDefault();
    const request = pending;
    if (!request || !target.value || sending) return;
    status.textContent = "";
    sending = submit.disabled = true;
    try {
      await request.client.transfer(request.roomID, target.value);
      if (request === pending) dialog.close();
      if (request.client === screen().client) refresh();
    } catch {
      if (request === pending) { status.textContent = t()[10]; submit.disabled = false; }
    } finally { if (request === pending) sending = false; }
  };
  close.onclick = async () => {
    const { client, current } = screen();
    if (!client || !current || !window.confirm(t()[8])) return;
    const error = get("error");
    error.textContent = "";
    close.disabled = true;
    try {
      const room = await client.close(current.id);
      if (client === screen().client) { update(room); refresh(); }
    } catch { if (client === screen().client) error.textContent = t()[10]; }
    finally { close.disabled = false; }
  };
  language.addEventListener("change", () => { render(); refresh(); });

  return { render, closed: () => t()[7], reset() { if (dialog.open) dialog.close(); } };
}
