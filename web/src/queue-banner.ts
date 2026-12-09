import type { BotContent, Conversation, LeftContact, QueueStatus, SupportClient } from "./sdk";

type Locale = "zh-CN" | "en-US" | "ms-MY";
const copy = {
  "zh-CN": {
    queued: "人工客服排队中", position: (n: number) => `您排在第 ${n} 位`, waiting: (n: number) => `共 ${n} 人在等待`,
    estimate: (m: number) => `预计约 ${m} 分钟`, long: "预计超过 2 小时", none: "暂无人工客服在线，您可以继续等待或留言",
    leave: "改为留言", left: "已留言，客服会通过您留下的联系方式联系您", closedAbandoned: "您已离开，本次会话已自动结束",
    formTitle: "留言给客服", formHint: "请至少填写邮箱或电话，客服会尽快联系您。", name: "称呼", email: "邮箱", phone: "电话", note: "问题说明",
    submit: "提交留言", cancel: "取消", needContact: "请填写邮箱或电话。", failed: "提交失败，请检查后重试。",
    bot: "机器人", read: "查看", close: "收起", messageTag: "留言", abandonedTag: "访客离开",
  },
  "en-US": {
    queued: "Waiting for an agent", position: (n: number) => `You are number ${n}`, waiting: (n: number) => `${n} waiting`,
    estimate: (m: number) => `about ${m} min`, long: "more than 2 hours", none: "No agent is available right now. You can wait or leave a message.",
    leave: "Leave a message instead", left: "Message left. An agent will contact you using the details you gave.", closedAbandoned: "You left, so this conversation ended.",
    formTitle: "Leave a message", formHint: "Give an email or a phone number, and an agent will contact you.", name: "Name", email: "Email", phone: "Phone", note: "Your question",
    submit: "Leave message", cancel: "Cancel", needContact: "Enter an email or a phone number.", failed: "The message was not sent. Check the details and try again.",
    bot: "Bot", read: "Read", close: "Hide", messageTag: "Message", abandonedTag: "Requester left",
  },
  "ms-MY": {
    queued: "Menunggu ejen", position: (n: number) => `Anda nombor ${n}`, waiting: (n: number) => `${n} sedang menunggu`,
    estimate: (m: number) => `kira-kira ${m} minit`, long: "lebih daripada 2 jam", none: "Tiada ejen tersedia sekarang. Anda boleh menunggu atau tinggalkan mesej.",
    leave: "Tinggalkan mesej", left: "Mesej telah ditinggalkan. Ejen akan menghubungi anda menggunakan butiran yang diberikan.", closedAbandoned: "Anda telah pergi, jadi perbualan ini tamat.",
    formTitle: "Tinggalkan mesej", formHint: "Berikan e-mel atau nombor telefon, dan ejen akan menghubungi anda.", name: "Nama", email: "E-mel", phone: "Telefon", note: "Soalan anda",
    submit: "Hantar mesej", cancel: "Batal", needContact: "Masukkan e-mel atau nombor telefon.", failed: "Mesej tidak dihantar. Semak butiran dan cuba lagi.",
    bot: "Bot", read: "Baca", close: "Sembunyi", messageTag: "Mesej", abandonedTag: "Pelanggan pergi",
  },
};

export const queueCopy = (language: string) => copy[(language in copy ? language : "zh-CN") as Locale];

function el<K extends keyof HTMLElementTagNameMap>(tag: K, className = "", text = "") {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text) node.textContent = text;
  return node;
}

/**
 * The requester's queue banner: position, queue length and estimate while
 * waiting, and a leave-message form. Agents never see it.
 */
export function createQueueBanner(root: HTMLElement, language: () => string) {
  let client: SupportClient | undefined;
  let room: Conversation | undefined;
  let status: QueueStatus | undefined;
  let formOpen = false;
  let error = "";
  let loadedFor = "";
  let lastLoad = 0;
  let timer = 0;

  async function load() {
    if (!client || !room) return;
    const id = room.id;
    try {
      const next = await client.queueStatus(id);
      if (room?.id === id) { status = next; lastLoad = Date.now(); draw(); }
    } catch { /* keep the last status; the room view shows connection errors */ }
  }

  function field(name: keyof LeftContact, label: string, type: string, max: number) {
    const id = "leave-" + name;
    const wrap = el("label", "leave-field");
    wrap.htmlFor = id;
    const input = name === "note" ? el("textarea") : el("input");
    input.id = id;
    input.name = name;
    if (input instanceof HTMLInputElement) {
      input.type = type;
      input.autocomplete = name === "name" ? "name" : name === "email" ? "email" : "tel";
    } else input.rows = 3;
    input.maxLength = max;
    wrap.append(el("span", "", label), input);
    return wrap;
  }

  function form() {
    const text = queueCopy(language());
    const node = el("form", "leave-form");
    node.noValidate = true;
    node.append(el("strong", "", text.formTitle), el("p", "hint", text.formHint),
      field("name", text.name, "text", 80), field("email", text.email, "email", 254), field("phone", text.phone, "tel", 32), field("note", text.note, "", 500));
    if (error) {
      const alert = el("p", "leave-error", error);
      alert.setAttribute("role", "alert");
      node.append(alert);
    }
    const actions = el("div", "leave-actions");
    const submit = el("button", "", text.submit);
    const cancel = el("button", "outline", text.cancel);
    cancel.type = "button";
    cancel.addEventListener("click", () => { formOpen = false; error = ""; draw(); });
    actions.append(submit, cancel);
    node.append(actions);
    node.addEventListener("submit", async (event) => {
      event.preventDefault();
      const data = new FormData(node);
      const contact: LeftContact = {};
      for (const key of ["name", "email", "phone", "note"] as const) {
        const value = String(data.get(key) ?? "").trim();
        if (value) contact[key] = value;
      }
      if (!contact.email && !contact.phone) { error = text.needContact; draw(); return; }
      if (!client || !room) return;
      submit.disabled = true;
      try {
        status = await client.leaveMessage(room.id, contact);
        formOpen = false;
        error = "";
      } catch {
        error = text.failed;
      }
      draw();
    });
    return node;
  }

  function draw() {
    const text = queueCopy(language());
    const waiting = !!room && !room.agent_id && !room.closed_at;
    const abandoned = room?.closed_at && (status?.close_reason === "abandoned" || room.close_reason === "abandoned");
    root.hidden = !room || (!waiting && !abandoned);
    if (root.hidden) { root.replaceChildren(); return; }
    if (abandoned) { root.className = "queue-banner is-closed"; root.replaceChildren(el("p", "", text.closedAbandoned)); return; }
    if (status?.left_message || room?.left_message_at) {
      root.className = "queue-banner is-message";
      root.replaceChildren(el("p", "", text.left));
      return;
    }
    root.className = "queue-banner";
    const line = el("p", "queue-line");
    line.append(el("strong", "", text.queued));
    if (status) {
      const parts = [text.position(status.position), text.waiting(status.waiting),
        !status.agents_available ? text.none
          : status.estimated_wait_seconds === undefined ? ""
          : status.estimated_wait_seconds > 7200 ? text.long : text.estimate(Math.max(1, Math.round(status.estimated_wait_seconds / 60)))];
      for (const part of parts.filter(Boolean)) line.append(el("span", "", part));
    }
    const nodes: Node[] = [line];
    if (formOpen) nodes.push(form());
    else {
      const leave = el("button", "link", text.leave);
      leave.type = "button";
      leave.addEventListener("click", () => openForm());
      nodes.push(leave);
    }
    root.replaceChildren(...nodes);
  }

  function openForm() {
    formOpen = true;
    draw();
    root.querySelector<HTMLInputElement>("#leave-name")?.focus();
  }

  return {
    openForm,
    /** Redraws for the current room; refreshes the status when the room changes or every 15 seconds. */
    render(nextClient: SupportClient | undefined, nextRoom: Conversation | undefined, agent: boolean) {
      client = nextClient;
      room = agent ? undefined : nextRoom;
      if (room?.id !== loadedFor) { status = undefined; formOpen = false; error = ""; loadedFor = room?.id ?? ""; lastLoad = 0; }
      if (formOpen && root.contains(document.activeElement)) return;
      draw();
      const waiting = !!room && !room.agent_id && !room.closed_at;
      if (room && (waiting || room.closed_at) && Date.now() - lastLoad > 15000) { lastLoad = Date.now(); void load(); }
      clearInterval(timer);
      if (waiting) timer = window.setInterval(() => { if (document.visibilityState === "visible") void load(); }, 15000);
    },
  };
}

/** Article buttons and actions under a bot message. */
export function botExtras(content: BotContent, language: string, open: (article: { id: string; title: string }, target: HTMLElement) => void, leave: () => void) {
  const text = queueCopy(language);
  const nodes: HTMLElement[] = [];
  if (content.articles?.length) {
    const list = el("ul", "bot-articles");
    for (const article of content.articles) {
      const item = el("li");
      const button = el("button", "link", article.title);
      button.type = "button";
      const body = el("div", "bot-article");
      body.hidden = true;
      button.setAttribute("aria-expanded", "false");
      button.addEventListener("click", () => {
        const opening = body.hidden;
        body.hidden = !opening;
        button.setAttribute("aria-expanded", String(opening));
        if (opening && !body.textContent) open(article, body);
      });
      item.append(button, body);
      list.append(item);
    }
    nodes.push(list);
  }
  if (content.actions?.includes("leave_message")) {
    const button = el("button", "outline small", text.leave);
    button.type = "button";
    button.addEventListener("click", leave);
    nodes.push(button);
  }
  return nodes;
}
