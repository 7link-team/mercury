import { type Conversation, type SupportClient } from "./sdk";
import { pickerText, searchSelect, staffPages } from "./search-select";

type Screen = { client?: SupportClient; current?: Conversation; agent: boolean; actorID: string };
const labels = {
  "zh-CN": ["转接", "结束会话", "转接会话", "接收坐席", "确认转接", "取消", "已结束", "确认结束此会话？", "暂无可转接的坐席", "操作失败，请重试。"],
  "en-US": ["Transfer", "Close conversation", "Transfer conversation", "Receiving agent", "Confirm transfer", "Cancel", "Closed", "Close this conversation?", "No agents available", "The action failed. Try again."],
  "ms-MY": ["Pindah", "Tamatkan perbualan", "Pindahkan perbualan", "Staf penerima", "Sahkan pemindahan", "Batal", "Ditutup", "Tamatkan perbualan ini?", "Tiada staf yang tersedia", "Tindakan gagal. Cuba lagi."],
};

export function initLifecycle(screen: () => Screen, refresh: () => void, update: (room: Conversation) => void) {
  const get = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const dialog = get<HTMLDialogElement>("room-transfer-dialog");
  const form = get<HTMLFormElement>("room-transfer-form");
  const target = get<HTMLSelectElement>("room-target");
  const status = get("room-transfer-status");
  const submit = get<HTMLButtonElement>("room-transfer-submit");
  const transfer = get<HTMLButtonElement>("room-transfer");
  const close = get<HTMLButtonElement>("room-close");
  const language = get<HTMLSelectElement>("staff-language");
  const t = () => labels[language.value as keyof typeof labels] ?? labels["zh-CN"];
  let pending: { client: SupportClient; roomID: string } | undefined;
  let sending = false;
  // Agents who can take the conversation, searched and loaded a page at a time.
  const picker = searchSelect(target, {
    load: staffPages((q, after) => pending?.client.transferTargets(after, pending.roomID, q)),
    text: () => ({ ...pickerText(language.value, "staff"), empty: t()[8] }),
  });

  function render() {
    const { current, agent, actorID } = screen();
    const assigned = !!current && current.agent_id === actorID;
    transfer.hidden = !agent || !assigned || !!current?.closed_at;
    close.hidden = !current || !!current.closed_at || (agent && !assigned);
    const elements = [transfer, close, get("room-transfer-title"), get("room-target-label"), submit, get("room-transfer-cancel")];
    elements.forEach((element, index) => { element.textContent = t()[index]; });
    picker.relabel();
  }

  transfer.onclick = () => {
    const { client, current } = screen();
    if (!client || !current) return;
    pending = { client, roomID: current.id };
    picker.reset();
    picker.set();
    status.textContent = "";
    sending = false;
    submit.disabled = true;
    dialog.showModal();
  };
  target.addEventListener("change", () => { submit.disabled = sending || !target.value; });
  get("room-transfer-cancel").onclick = () => dialog.close();
  dialog.onclose = () => {
    pending = undefined;
    picker.reset();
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
      if (request === pending) { status.textContent = t()[9]; submit.disabled = false; }
    } finally { if (request === pending) sending = false; }
  };
  close.onclick = async () => {
    const { client, current } = screen();
    if (!client || !current || !window.confirm(t()[7])) return;
    const error = get("error");
    error.textContent = "";
    close.disabled = true;
    try {
      const room = await client.close(current.id);
      if (client === screen().client) { update(room); refresh(); }
    } catch { if (client === screen().client) error.textContent = t()[9]; }
    finally { close.disabled = false; }
  };
  language.addEventListener("change", () => { render(); refresh(); });

  return { render, closed: () => t()[6], reset() { if (dialog.open) dialog.close(); } };
}
