import "./theme.css";
import "./style.css";
import { themeSwitch } from "./theme";
import { initStaffUI } from "./staff";
import { formError } from "./form-error";
import { initRouting } from "./routing";
import { initQueues } from "./queues";
import { initLifecycle } from "./lifecycle";
import { CallPanel } from "./call-panel";
import { AttachmentPanel } from "./attachments";
import { initKnowledge } from "./knowledge";
import { initQuickReplies } from "./quick-replies";
import { initOperations } from "./operations";
import { initTickets } from "./tickets";
import { APIError, SupportClient, pageContext, type Card, type CatalogProduct, type ContextItem, type Conversation, type InboxItem, type Message } from "./sdk";
import { cardCopy, cardOffer, cardView, launchCard } from "./cards";
import { chooseVariant, initProductPicker, initialSelection, variantCard } from "./catalog";
import { VisitorPanel } from "./visitor";
import { conversationErrorLabel, conversationLabel, type ConversationLabel } from "./conversation-copy";
import { botExtras, createQueueBanner, queueCopy } from "./queue-banner";
import { initLoginTabs, initMenu, initWorkspace } from "./workspace";

function element<T extends HTMLElement>(id: string) {
  const value = document.getElementById(id);
  if (!value) throw new Error("Missing element " + id);
  return value as T;
}

let client: SupportClient | undefined;
let stopWatching: (() => void) | undefined;
let current: (Conversation & Partial<InboxItem>) | undefined;
let query = "";
let pages = 1;
/** The loaded window of the open conversation: its newest page and the older pages read since. */
let messages: Message[] = [];
/** Whether messages before the loaded window exist, and loading them. */
let earlier: "none" | "more" | "loading" | "failed" = "none";
/** Messages per page when opening a conversation or loading earlier ones. */
const historyPage = 50;
let actorID = "";
let agent = false;
let syncClient: SupportClient | undefined;
let pending = false;
let createDraft: { subject: string; key: string; queue: string } | undefined;
let sendDraft: { id: string; body: string; key: string } | undefined;
/** The signed-in agent's display name, for quick replies. */
let agentName = "";
/** Whether the server has the platform's product catalog. */
let catalogEnabled = false;

const error = element("error");
const status = element("status");
const roomList = element("rooms");
const searchForm = element<HTMLFormElement>("inbox-search");
const inboxStatus = element("inbox-status");
const inboxMore = element<HTMLButtonElement>("inbox-more");
const language = element<HTMLSelectElement>("staff-language");
const pageLanguages = ["zh-CN", "en-US", "ms-MY"];
/**
 * The page language: a `lang` link parameter, then the visitor's earlier
 * choice, then the closest browser language, then English. Conversations
 * started here report it, so automatic replies use the same language.
 */
function initialLanguage(): string {
  const match = (tag: string | null | undefined) => {
    const lower = (tag ?? "").toLowerCase();
    return lower.startsWith("zh") ? "zh-CN" : lower.startsWith("ms") ? "ms-MY" : lower.startsWith("en") ? "en-US" : "";
  };
  const linked = match(new URLSearchParams(location.search).get("lang"));
  if (linked) return linked;
  try {
    const saved = localStorage.getItem("im.language");
    if (saved && pageLanguages.includes(saved)) return saved;
  } catch { /* storage unavailable */ }
  for (const tag of navigator.languages ?? [navigator.language]) {
    const found = match(tag);
    if (found) return found;
  }
  return "en-US";
}
language.value = initialLanguage();
const labelFor = (key: ConversationLabel) => conversationLabel(language.value, key);
const statusLabels: Record<string, ConversationLabel> = {
  "实时连接中": "connecting",
  "实时在线": "connected",
  "实时断开 · 使用历史同步": "disconnected",
};
let connectionLabel: ConversationLabel = "signedOut";
let errorLabel: ConversationLabel | undefined;

const appearance = themeSwitch(language.value);
// Language, then theme, then help: the same order as the console and help center.
language.after(appearance);

const workspaceLabel = (key: string) => labelFor(key as ConversationLabel);
const workspace = initWorkspace(workspaceLabel, {
  view(view) {
    if (view === "tickets") tickets.show();
    else if (view === "knowledge") knowledgeView.show();
    else if (view === "operations") operations.show();
  },
  panel(panel) {
    if (panel === "staff") staffUI.show();
    else if (panel === "queues") queueUI.show();
    else if (panel === "schedule") routingUI.showSchedule();
  },
});
const loginTabs = initLoginTabs(workspaceLabel);
/** Connection state for the header: words for wide screens and assistive technology, a dot on phones. */
function renderConnection() {
  status.textContent = labelFor(connectionLabel);
  status.dataset.state = connectionLabel;
}

/** "Organization: Name (slug)", with the colon each language uses. */
function organizationLine(name: string, slug: string) {
  return labelFor("tenant") + labelFor("colon") + name + " (" + slug + ")";
}

function renderConversationLabels() {
  appearance.relabel(language.value);
  const tenantLabel = document.getElementById("tenant-name");
  if (tenantLabel?.dataset.name) {
    tenantLabel.title = organizationLine(tenantLabel.dataset.name, tenantLabel.dataset.slug ?? "");
    const prefix = tenantLabel.querySelector(".sr-only");
    if (prefix) prefix.textContent = labelFor("tenant") + labelFor("colon");
  }
  document.documentElement.lang = language.value;
  document.title = "7link " + labelFor("brand");
  element<HTMLAnchorElement>("help-link").href = "help.html?lang=" + encodeURIComponent(language.value);
  const labels: Record<string, ConversationLabel> = {
    "#skip": "skip",
    ".brand-name span": "brand",
    "#help-link": "help",
    "#conversations-title": "conversations",
    "label[for=tenant]": "tenant",
    "#guest button": "guest",
    "#platform-contact": "platformContact",
    "#kb-toggle .sr-only": "knowledge",
    "#chat-more .sr-only": "moreActions",
    "#visitor-sheet-close .sr-only": "close",
    "label[for=requester-token]": "requesterToken",
    "#requester button": "requesterLogin",
    "label[for=token]": "agentToken",
    "#agent button": "agentLogin",
    "label[for=subject]": "subject",
    "#create-title": "create",
    "#create-submit": "startChat",
    "#create-cancel": "cancel",
    "#claim": "claim",
    "label[for=text]": "message",
    "#composer-send .sr-only": "send",
    "#composer-hint": "composerHint",
  };
  for (const [selector, key] of Object.entries(labels)) {
    document.querySelector(selector)!.textContent = labelFor(key);
  }
  const parentName = element("platform-contact").dataset.name;
  if (parentName) element("platform-contact").textContent = labelFor("contactParent").replace("{name}", parentName);
  roomList.setAttribute("aria-label", labelFor("conversations"));
  element("composer-send").title = labelFor("send");
  createOpen.setAttribute("aria-label", labelFor("create"));
  createOpen.title = labelFor("create");
  element("messages").setAttribute("aria-label", labelFor("log"));
  element<HTMLInputElement>("text").placeholder = labelFor("input");
  element("kb-toggle").title = labelFor("knowledge");
  element("chat-more").title = labelFor("moreActions");
  element("visitor-sheet-close").title = labelFor("close");
  workspace.relabel();
  loginTabs.relabel();
  renderConnection();
  if (errorLabel) error.textContent = labelFor(errorLabel);
}
const inboxCopy = () => ({
  "zh-CN": ["搜索会话","搜索","加载更多","没有符合条件的会话。","条未读","已读","搜索耗时过长，仅匹配了标题。请换一个更具体的词。"],
  "en-US": ["Find conversations","Search","Load more","No matching conversations.","unread","Read","The search took too long, so only subjects were matched. Try a more specific word."],
  "ms-MY": ["Cari perbualan","Cari","Muat lagi","Tiada perbualan sepadan.","belum dibaca","Dibaca","Carian mengambil masa terlalu lama, jadi hanya subjek dipadankan. Cuba perkataan yang lebih khusus."],
}[language.value] ?? ["搜索会话","搜索","加载更多","没有符合条件的会话。","条未读","已读","搜索耗时过长，仅匹配了标题。请换一个更具体的词。"]);

const firstResponseCopy = {
  "zh-CN": { title: "首次响应", escalated: "已升级", running: "计时中", overdue: "已超时", met: "按时响应", breached: "未达标", canceled: "已取消" },
  "en-US": { title: "First response", escalated: "Escalated", running: "Running", overdue: "Overdue", met: "Met", breached: "Breached", canceled: "Canceled" },
  "ms-MY": { title: "Respons pertama", escalated: "Dinaik taraf", running: "Sedang berjalan", overdue: "Lewat", met: "Dicapai", breached: "Melebihi sasaran", canceled: "Dibatalkan" },
};

function renderInboxLabels() {
  const [label, , more] = inboxCopy();
  searchForm.querySelector("label")!.textContent = label;
  searchQuery.placeholder = label;
  inboxMore.textContent = more;
}
const log = element("messages");
const earlierButton = document.createElement("button");
earlierButton.type = "button";
earlierButton.className = "outline log-earlier";
earlierButton.onclick = () => void loadEarlier();
const queueBanner = createQueueBanner(element("queue-banner"), () => language.value);
const composer = element<HTMLFormElement>("composer");
const claim = element<HTMLButtonElement>("claim");
const createForm = element<HTMLFormElement>("create");
const createDialog = element<HTMLDialogElement>("create-dialog");
const createOpen = element<HTMLButtonElement>("create-open");
const searchQuery = element<HTMLInputElement>("inbox-query");
/** The empty list: what is missing and, for a customer, how to start. */
function emptyInbox() {
  const item = document.createElement("li");
  item.className = "inbox-empty";
  const title = document.createElement("strong");
  title.textContent = labelFor("noConversations");
  item.append(title);
  if (!agent) {
    const hint = document.createElement("p");
    hint.textContent = labelFor("noConversationsHint");
    const start = document.createElement("button");
    start.type = "button";
    start.textContent = labelFor("startChat");
    start.onclick = openCreate;
    item.append(hint, start);
  }
  return item;
}
function openCreate() {
  createDialog.showModal();
  element<HTMLInputElement>("subject").focus();
}
createOpen.onclick = openCreate;
element("create-cancel").onclick = () => { createDialog.close(); createForm.reset(); createDraft = undefined; };
// Clearing the search box shows every conversation again.
searchQuery.addEventListener("input", () => { if (!searchQuery.value && query) searchForm.requestSubmit(); });
const attachments = new AttachmentPanel(element, () => language.value, () => void sync(), showError);
const callPanel = new CallPanel({
  panel: element("call-panel"), text: element("call-status"), error: element("call-error"),
  start: element("call-start"), accept: element("call-accept"), decline: element("call-decline"),
  end: element("call-end"), join: element("call-join"), mute: element("call-mute"),
  playback: element("call-play"),
}, () => current?.agent_id && !current.closed_at && current.channel !== "email" ? current.id : undefined,
() => actorID, () => language.value);
const tickets = initTickets(element, () => ({ client, current, agent, actorID }), () => language.value, showError,
  { show: () => workspace.show("tickets"), detail: () => workspace.showDetail() });
const lifecycle = initLifecycle(() => ({ client, current, agent, actorID }), () => void sync(), (room) => {
  if (current?.id === room.id) { current = { ...current, ...room }; renderRoom(); }
});

// Before signing in, errors belong under the form that was sent, not at the
// foot of the conversation pane where nobody is looking.
const loginSection = element("login");
let loginForm: HTMLFormElement | undefined;
loginSection.addEventListener("submit", event => { loginForm = event.target as HTMLFormElement; }, true);

/**
 * The signed-in session and its open conversation, kept for this tab only, so
 * a reload returns to the same place. Cleared on sign-out and when the server
 * refuses the token.
 */
interface SavedSession { token: string; conversation?: string }
const sessionKey = "im.session";
let savedSession: SavedSession | undefined;
function readSession(): SavedSession | undefined {
  try {
    const value: unknown = JSON.parse(sessionStorage.getItem(sessionKey) ?? "null");
    if (value && typeof value === "object" && typeof (value as SavedSession).token === "string") {
      const { token, conversation } = value as SavedSession;
      return { token, conversation: typeof conversation === "string" ? conversation : undefined };
    }
  } catch { /* unreadable or unavailable: start signed out */ }
  return undefined;
}
function saveSession(value?: SavedSession) {
  savedSession = value;
  try {
    if (value) sessionStorage.setItem(sessionKey, JSON.stringify(value));
    else sessionStorage.removeItem(sessionKey);
  } catch { /* storage unavailable: a reload signs out */ }
}
/** A conversation to reopen once the restored session's inbox has loaded. */
let restoreConversation: string | undefined;

function showError(cause: unknown) {
  const unauthorized = cause instanceof APIError && cause.status === 401;
  // A session the server no longer accepts must not come back on reload.
  if (unauthorized) saveSession();
  errorLabel = conversationErrorLabel(cause);
  // Before signing in, a refused token was never a session of this person.
  if (unauthorized && !loginSection.hidden) errorLabel = "invalidToken";
  const text = errorLabel ? labelFor(errorLabel) : cause instanceof Error ? cause.message : String(cause);
  if (!loginSection.hidden && loginForm) {
    error.textContent = "";
    formError(loginForm, text);
    return;
  }
  error.textContent = text;
}

function clearError() {
  errorLabel = undefined;
  error.textContent = "";
  if (loginForm) formError(loginForm, "");
}

/** On a phone the list and the conversation are separate screens; opening one shows it. */
function revealConversation() {
  if (current) workspace.showDetail();
}

// Errors before signing in show on the sign-in card; afterwards under the conversation.
const chatSection = document.querySelector<HTMLElement>(".chat")!;
const loginCard = document.querySelector<HTMLElement>(".login-card")!;
loginCard.append(error);

const visitorDetails = element<HTMLDetailsElement>("visitor-panel");
const visitorPanel = new VisitorPanel(visitorDetails, () => language.value);
// Wide screens dock the visitor details beside the conversation, always open.
const docked = window.matchMedia("(min-width: 1280px)");
const dockVisitor = () => { if (docked.matches) visitorDetails.open = true; };
docked.addEventListener("change", dockVisitor);
dockVisitor();
visitorDetails.querySelector("summary")!.addEventListener("click", event => { if (docked.matches) event.preventDefault(); });

/** The knowledge side panel: docked beside the conversation on wide screens, a sheet otherwise. */
const kbPanel = element("kb-panel");
const kbToggle = element<HTMLButtonElement>("kb-toggle");
function knowledgePanel(open: boolean, focus = true) {
  kbPanel.hidden = !open;
  kbToggle.setAttribute("aria-expanded", String(open));
  if (open) {
    knowledgeSide.show();
    knowledgeSide.render();
    if (focus) element("kb-query").focus();
  } else if (focus) (kbToggle.offsetParent ? kbToggle : chatMore).focus();
}

/**
 * Conversation actions beyond the main one sit in a "More" menu. On phones the
 * header keeps only back, title and this menu, which then also lists the
 * actions shown inline on wider screens and the visitor details.
 */
const chatMore = element<HTMLButtonElement>("chat-more");
const chatMenu = element("chat-menu");
const visitorSheet = element<HTMLDialogElement>("visitor-sheet");
const visitorHome = document.createComment("visitor details");
visitorDetails.before(visitorHome);
function openVisitorSheet() {
  element("visitor-sheet-title").textContent = visitorDetails.querySelector("summary")!.textContent;
  visitorSheet.append(visitorDetails);
  visitorDetails.open = true;
  visitorSheet.showModal();
}
visitorSheet.addEventListener("close", () => {
  visitorHome.after(visitorDetails);
  dockVisitor();
  chatMore.focus();
});
element("visitor-sheet-close").onclick = () => visitorSheet.close();
initMenu(chatMore, chatMenu, () => {
  chatMenu.querySelectorAll<HTMLButtonElement>("[data-proxy]").forEach(proxy => {
    const name = proxy.dataset.proxy!;
    if (name === "visitor") {
      proxy.hidden = visitorDetails.hidden;
      proxy.textContent = visitorDetails.querySelector("summary")!.textContent;
      return;
    }
    const real = element<HTMLButtonElement>(name);
    proxy.hidden = real.hidden;
    proxy.disabled = real.disabled;
    proxy.textContent = name === "kb-toggle" ? labelFor("knowledge") : real.textContent;
  });
});
chatMenu.addEventListener("click", event => {
  const proxy = (event.target as HTMLElement).closest<HTMLButtonElement>("[data-proxy]");
  if (!proxy) return;
  if (proxy.dataset.proxy === "visitor") openVisitorSheet();
  else element(proxy.dataset.proxy!).click();
});
/** Shows the menu button when it has something to offer at the current width. */
function renderChatMenu() {
  chatMore.hidden = !current;
  // Wide screens show every other action inline; only transfer and ticket live in the menu there.
  chatMore.toggleAttribute("data-phone-only", element("room-transfer").hidden && element("ticket-create").hidden);
  if (!current && visitorSheet.open) visitorSheet.close();
}

/** Who wrote a message, as the reader knows them. */
function sender(author: string) {
  if (author === actorID) return labelFor("own");
  if (!agent) return labelFor("supportRole");
  if (author !== current?.requester_id) return labelFor("agentRole");
  const requester = current.requester;
  if (requester?.name) return requester.name;
  return labelFor(requester?.kind === "guest" ? "requesterGuest" : requester?.kind === "merchant" ? "requesterMerchant" : "customerRole");
}
kbToggle.onclick = () => knowledgePanel(kbPanel.hidden);
kbPanel.addEventListener("keydown", event => {
  if (event.key === "Escape") { event.preventDefault(); knowledgePanel(false); }
});
const tenantName = element("tenant-name");
const launch = new URLSearchParams(location.search);
if (launch.get("tenant")) element<HTMLInputElement>("tenant").value = launch.get("tenant")!.trim().slice(0, 63);

/**
 * The Web demo reads the discussed item from ?item_type=, ?item_id=, ?item_title=, ?item_url= and ?item_price=.
 * A product with a title is also offered as a card (?item_image= and ?item_field=Label:Value add to it).
 */
function launchItem(): ContextItem | undefined {
  const type = launch.get("item_type");
  const item: ContextItem = {
    type: type === "product" || type === "order" || type === "service" || type === "other" ? type : undefined,
    id: launch.get("item_id") ?? undefined, title: launch.get("item_title") ?? undefined,
    url: launch.get("item_url") ?? undefined, price: launch.get("item_price") ?? undefined,
    variant_id: launch.get("item_variant_id") ?? undefined, variant: launch.get("item_variant") ?? undefined,
  };
  return Object.values(item).some(Boolean) ? item : undefined;
}

const launchedCard = launchCard(launch);
const cardOfferBox = element("card-offer");
/** Conversations whose card offer was sent or dismissed; remembered for the tab. */
const cardHandled = new Set<string>();
const cardKeys = new Map<string, string>();
const handledKey = (id: string) => "card-offer:" + id;
function cardDone(id: string) {
  cardHandled.add(id);
  try { sessionStorage.setItem(handledKey(id), "1"); } catch { /* the set still holds it */ }
}
function cardWasHandled(id: string) {
  if (cardHandled.has(id)) return true;
  try { return sessionStorage.getItem(handledKey(id)) === "1"; } catch { return false; }
}

/** Offers the launched product once per conversation, to the requester only, never automatically. */
function renderCardOffer(canWrite: boolean) {
  const room = current;
  const offering = !agent && canWrite && !!room && !!launchedCard && !cardWasHandled(room.id) &&
    !messages.some((message) => message.kind === "card" && message.author_id === actorID);
  if (!offering || !room || !launchedCard) {
    cardOfferBox.hidden = true;
    cardOfferBox.replaceChildren();
    delete cardOfferBox.dataset.for;
    return;
  }
  const key = room.id + "|" + language.value;
  if (cardOfferBox.dataset.for === key) return;
  cardOfferBox.dataset.for = key;
  cardOfferBox.hidden = false;
  cardOfferBox.replaceChildren(cardOffer(launchedCard, language.value, async () => {
    if (!client) return;
    try {
      const card = await offeredCard(client, room.id, launchedCard);
      if (!card || !client) return;
      // One key per conversation and variant, so a retry of the same card is not sent twice.
      const attempt = room.id + "|" + (card.variant_id ?? "");
      const requestKey = cardKeys.get(attempt) ?? crypto.randomUUID();
      cardKeys.set(attempt, requestKey);
      await client.sendCard(room.id, card, requestKey);
      cardDone(room.id);
      await sync();
    } catch (error) { showError(error); }
  }, () => {
    cardDone(room.id);
    renderRoom();
  }));
}

/**
 * The card to send for the page's product. Without the catalog, the page's card
 * as it is. With it, a product with variants goes with the page's variant when
 * that is complete; otherwise the customer chooses one first (undefined when
 * they cancel). A product the catalog does not know goes without a variant.
 */
async function offeredCard(active: SupportClient, room: string, card: Card): Promise<Card | undefined> {
  if (!catalogEnabled || !card.id) return card;
  let product: CatalogProduct;
  try {
    product = await active.catalogProduct(card.id, room);
  } catch (cause) {
    if (cause instanceof APIError && cause.status === 404) return { ...card, variant_id: undefined };
    throw cause;
  }
  if (!product.variants.length) return { ...card, variant_id: undefined };
  const selected = product.variants.find((variant) => variant.id === card.variant_id);
  if (selected) return variantCard(card, product, selected);
  const chosen = await chooseVariant(product, language.value, initialSelection(product, "", launch.get("item_variant") ?? ""), cardCopy(language.value).send);
  return chosen && variantCard(card, product, chosen);
}

function requesterLabel(room?: Pick<InboxItem, "requester">) {
  if (!agent || !room?.requester) return "";
  const { kind, shop, name } = room.requester;
  const kinds = { guest: "requesterGuest", customer: "requesterCustomer", merchant: "requesterMerchant" } as const;
  return [labelFor(kinds[kind]), shop, name].filter(Boolean).join(" · ");
}

function renderRoom() {
  if (savedSession && client && !restoreConversation && savedSession.conversation !== current?.id) {
    saveSession({ token: savedSession.token, conversation: current?.id });
  }
  callPanel.render();
  lifecycle.render();
  tickets.render();
  element("title").textContent = current?.subject || labelFor("select");
  element("title").title = current?.subject ?? "";
  element("title").closest(".chat")?.toggleAttribute("data-empty", !current);
  visitorPanel.render(agent && current?.channel === "chat" ? current.id : undefined);
  element("detail").textContent = current ? [current.closed_at ? lifecycle.closed() : labelFor(current.agent_id ? "assigned" : "waiting"), requesterLabel(current)].filter(Boolean).join(" · ") : labelFor("selectHint");
  const canWrite = !!current && !current.closed_at && (!agent || current.agent_id === actorID);
  claim.hidden = !agent || !current || !!current.agent_id || !!current.closed_at;
  kbToggle.hidden = !agent || !current;
  renderChatMenu();
  if (kbToggle.hidden && !kbPanel.hidden) knowledgePanel(false, false);
  knowledgeSide.render();
  quickReplies.render();
  productPicker.render();
  composer.hidden = !canWrite || (current?.channel === "email" && !current.email_reply_enabled);
  attachments.render(client, current?.id, canWrite && current?.channel !== "email");
  renderCardOffer(canWrite && current?.channel !== "email");
  const atBottom = log.scrollHeight - log.scrollTop - log.clientHeight < 48;
  queueBanner.render(client, current, agent);
  earlierButton.textContent = labelFor(earlier === "loading" ? "earlierLoading" : earlier === "failed" ? "earlierFailed" : "earlier");
  earlierButton.disabled = earlier === "loading";
  log.replaceChildren(...(messages.length && earlier !== "none" ? [earlierButton] : []), ...messages.map((message) => {
    const bubble = document.createElement("article");
    const bot = message.kind === "bot";
    bubble.className = bot ? "bubble bot" : message.author_id === actorID ? "bubble own" : "bubble";
    const label = document.createElement("small");
    const time = new Date(message.created_at).toLocaleTimeString(language.value, { hour: "2-digit", minute: "2-digit" });
    if (bot) {
      const tag = document.createElement("span");
      tag.className = "bot-tag";
      tag.textContent = queueCopy(language.value).bot;
      label.append(tag, " · " + time);
    } else label.textContent = sender(message.author_id) + " · " + time;
    const text = document.createElement("p");
    text.textContent = message.body;
    bubble.append(label);
    if (message.kind === "card" && message.card) {
      bubble.classList.add("has-card");
      bubble.append(cardView(message.card, language.value, agent && message.author_id !== actorID));
    } else if (message.body) bubble.append(text);
    // Agents can keep their own sent text as a quick reply.
    if (agent && !bot && message.author_id === actorID && message.kind !== "card" && message.body && !message.attachment && current?.channel !== "email") {
      bubble.classList.add("has-action");
      bubble.append(quickReplies.saveAction(message.body));
    }
    if (bot && message.bot && current && !agent) {
      const room = current.id;
      bubble.append(...botExtras(message.bot, language.value, (article, target) => {
        target.textContent = "…";
        client?.suggestedArticle(room, article.id).then(
          (full) => { target.textContent = full.body; },
          () => { target.textContent = queueCopy(language.value).failed; });
      }, () => queueBanner.openForm()));
    }
    if (message.email_delivery) {
      const states = {
        "zh-CN": { queued: "待投递", accepted: "网关已接收", failed: "投递失败" },
        "en-US": { queued: "Queued", accepted: "Gateway accepted", failed: "Delivery failed" },
        "ms-MY": { queued: "Dalam giliran", accepted: "Gerbang menerima", failed: "Penghantaran gagal" },
      };
      const delivery = document.createElement("small");
      delivery.textContent = (states[language.value as keyof typeof states] ?? states["zh-CN"])[message.email_delivery];
      bubble.append(delivery);
    }
    if (client && current && message.attachment) {
      bubble.append(attachments.message(client, current.id, message.sequence, message.attachment));
    }
    if (message.author_id === actorID && (current?.peer_read_sequence ?? 0) >= message.sequence) {
      const receipt = document.createElement("small");
      receipt.textContent = inboxCopy()[5];
      bubble.append(receipt);
    }
    return bubble;
  }));
  if (atBottom) log.scrollTop = log.scrollHeight;
}

async function sync() {
  if (!client) return;
  const source = client;
  if (syncClient === source) { pending = true; return; }
  syncClient = source;
  try {
    do {
      pending = false;
      const searched = query;
      const count = pages;
      let cursor = "";
      const rooms: InboxItem[] = [];
      let partial = false;
      for (let index = 0; index < count; index++) {
        const page = await source.inbox(searched, cursor);
        if (client !== source) return;
        rooms.push(...page.items);
        partial ||= page.partial === true;
        cursor = page.next_cursor ?? "";
        if (!cursor) break;
      }
      if (searched !== query || count !== pages) { pending = true; continue; }
      inboxMore.hidden = !cursor;
      inboxMore.disabled = false;
      inboxStatus.textContent = query && partial ? inboxCopy()[6] : query && rooms.length === 0 ? inboxCopy()[3] : "";
      if (current) {
        const refreshed = rooms.find(({ id }) => id === current?.id);
        if (!refreshed) messages = [];
        current = refreshed;
      }
      if (restoreConversation) {
        const id = restoreConversation;
        restoreConversation = undefined;
        if (!current) {
          current = rooms.find((room) => room.id === id);
          revealConversation();
        }
      }
      roomList.replaceChildren(...rooms.map((room) => {
        const item = document.createElement("li");
        const button = document.createElement("button");
        button.type = "button";
        button.className = "room";
        button.setAttribute("aria-pressed", String(room.id === current?.id));
        const subject = document.createElement("strong");
        subject.textContent = room.subject;
        const progress = document.createElement("small");
        progress.textContent = room.closed_at ? lifecycle.closed() : labelFor(room.agent_id ? "assigned" : agent ? "unassigned" : "waiting");
        if (room.channel === "email") {
          const email = { "zh-CN": "邮件", "ms-MY": "E-mel", "en-US": "Email" };
          progress.textContent += " · " + (email[language.value as keyof typeof email] ?? email["zh-CN"]);
        }
        if (room.closed_at && room.close_reason === "abandoned") progress.textContent += " · " + queueCopy(language.value).abandonedTag;
        if (!room.closed_at && !room.agent_id && room.left_message_at) {
          const tag = document.createElement("span");
          tag.className = "message-tag";
          tag.textContent = queueCopy(language.value).messageTag;
          progress.append(" ", tag);
        }
        button.append(subject, progress);
        const who = requesterLabel(room);
        if (who) {
          const requester = document.createElement("small");
          requester.className = "room-requester";
          requester.textContent = who;
          button.append(requester);
        }
        if (room.first_response_sla) {
          const locale = language.value as keyof typeof firstResponseCopy;
          const text = firstResponseCopy[locale] ?? firstResponseCopy["zh-CN"];
          const sla = document.createElement("small");
          const due = document.createElement("time");
          due.dateTime = room.first_response_sla.due_at;
          due.textContent = new Date(due.dateTime).toLocaleString(locale);
          sla.append(text.title + " · " + text[room.first_response_sla.state] + " · ", due);
          if (room.first_response_sla.escalated_at) sla.append(" · " + text.escalated);
          button.append(sla);
        }
        if (room.unread > 0) {
          const badge = document.createElement("small");
          badge.className = "unread";
          badge.textContent = room.unread + " " + inboxCopy()[4];
          button.append(badge);
        }
        button.onclick = () => {
          if (current?.id !== room.id) {
            messages = [];
            log.replaceChildren();
            element<HTMLTextAreaElement>("text").value = sendDraft?.id === room.id ? sendDraft.body : "";
          }
          current = room;
          renderRoom();
          revealConversation();
          void sync();
        };
        item.append(button);
        return item;
      }));
      if (rooms.length === 0 && !query) roomList.replaceChildren(emptyInbox());
      renderRoom();
      const selected = current;
      if (selected && (!agent || selected.agent_id === actorID)) {
        // A conversation opens at its newest page; older pages load on request.
        if (!messages.length) {
          const newest = await source.earlierHistory(selected.id, selected.last_sequence + 1, historyPage);
          if (client !== source) return;
          if (selected.id === current?.id && !messages.length) {
            messages = newest;
            earlier = newest.length === historyPage && newest[0].sequence > 1 ? "more" : "none";
          }
        }
        // Then it reads forward from the newest message it has, or from the
        // first one still queued for email, whose delivery state may change.
        const queued = messages.find(message => message.email_delivery === "queued");
        let after = queued ? queued.sequence - 1 : messages.at(-1)?.sequence ?? 0;
        while (selected.id === current?.id) {
          const page = await source.history(selected.id, after);
          if (client !== source || selected.id !== current?.id || !page.length) break;
          const last = page[page.length - 1].sequence;
          const from = after;
          messages = [...messages.filter(message => message.sequence <= from), ...page, ...messages.filter(message => message.sequence > last)];
          if (page.length < 100) break;
          after = last;
        }
        if (client !== source) return;
        renderRoom();
        const tail = messages.at(-1)?.sequence;
        if (current?.id === selected.id && tail && tail > (current.read_sequence ?? 0) && document.visibilityState === "visible"
          && log.scrollHeight - log.scrollTop - log.clientHeight < 48) {
          await source.markRead(selected.id, tail);
          if (client === source) pending = true;
        }
      }
    } while (pending && client === source);
  } catch (cause) {
    if (client === source) { inboxMore.disabled = false; showError(cause); }
  } finally {
    if (syncClient === source) syncClient = undefined;
  }
}

const staffUI = initStaffUI(start);
const queueUI = initQueues();
const operations = initOperations(element, language);
const knowledgeSide = initKnowledge("kb-", language, {
  canInsert: () => !!current && !current.closed_at && current.agent_id === actorID,
  insert(body) {
    const composer = element<HTMLTextAreaElement>("text");
    const combined = composer.value ? composer.value + "\n\n" + body : body;
    if (combined.length > composer.maxLength) return false;
    composer.value = combined;
    queueMicrotask(() => composer.focus());
    return true;
  },
  // A sheet covers the reply, so it gets out of the way; the docked panel stays.
  inserted: () => { if (!docked.matches) knowledgePanel(false, false); },
  close: () => knowledgePanel(false),
});
const knowledgeView = initKnowledge("knowledge-", language, {
  canInsert: () => false, insert: () => false, opened: () => workspace.showDetail(),
});
const quickReplies = initQuickReplies({
  language,
  conversation: () => agent ? current : undefined,
  canWrite: () => !!current && !current.closed_at && current.agent_id === actorID && current.channel !== "email",
  organizationName: () => tenantName.dataset.name ?? "",
  agentName: () => agentName,
  showKnowledge: () => workspace.show("knowledge"),
  showDetail: () => workspace.showDetail(),
});
const productPicker = initProductPicker({
  language,
  conversation: () => agent && current && !current.closed_at && current.agent_id === actorID && current.channel !== "email" ? current : undefined,
  sent: () => void sync(),
});
const routingUI = initRouting();

const platformContact = element<HTMLButtonElement>("platform-contact");
platformContact.onclick = async () => {
  const active = client;
  if (!active || platformContact.disabled) return;
  const target = window.open("about:blank", "_blank");
  if (!target) { showError(new Error(labelFor("platformContactBlocked"))); return; }
  platformContact.disabled = true;
  clearError();
  try {
    const session = await active.openPlatformSupport();
    // The new window gets a one-time code, never the session token.
    const handoff = await new SupportClient(session.token).createHandoff();
    target.opener = null;
    target.location.href = location.pathname + location.search + "#handoff=" + encodeURIComponent(handoff.code);
  } catch (cause) {
    target.close();
    showError(cause);
  } finally {
    platformContact.disabled = false;
  }
};

function start(token: string, id: string, isAgent: boolean, admin = false, boundQueue = "") {
  stopWatching?.();
  actorID = id;
  agent = isAgent;
  if (savedSession?.token !== token) saveSession({ token });
  const selectedClient = new SupportClient(token);
  client = selectedClient;
  staffUI.setClient(admin ? selectedClient : undefined);
  operations.setClient(admin ? selectedClient : undefined);
  knowledgeSide.setClient(isAgent ? selectedClient : undefined);
  knowledgeView.setClient(isAgent ? selectedClient : undefined, admin);
  quickReplies.setClient(isAgent ? selectedClient : undefined, isAgent, admin);
  productPicker.setClient();
  agentName = "";
  catalogEnabled = false;
  knowledgePanel(false, false);
  queueUI.setClient(selectedClient, isAgent, admin, boundQueue);
  platformContact.hidden = true;
  visitorPanel.setClient(isAgent ? selectedClient : undefined);
  tenantName.hidden = true;
  void selectedClient.identity().then((info) => {
    if (client !== selectedClient) return;
    tenantName.replaceChildren(Object.assign(document.createElement("span"), { className: "sr-only", textContent: labelFor("tenant") + labelFor("colon") }), info.tenant.name);
    tenantName.title = organizationLine(info.tenant.name, info.tenant.slug);
    tenantName.dataset.name = info.tenant.name;
    tenantName.dataset.slug = info.tenant.slug;
    tenantName.hidden = false;
    agentName = info.name ?? "";
  }, () => undefined);
  void selectedClient.capabilities().then((features) => {
    if (client !== selectedClient) return;
    catalogEnabled = features.catalog === true;
    productPicker.setClient(isAgent ? selectedClient : undefined, catalogEnabled);
    renderRoom();
    if (isAgent) {
      platformContact.dataset.name = features.platform_name ?? "";
      platformContact.textContent = features.platform_name
        ? labelFor("contactParent").replace("{name}", features.platform_name) : labelFor("platformContact");
      platformContact.hidden = !features.platform_support;
    }
  }, () => undefined);
  routingUI.setClient(isAgent ? selectedClient : undefined, admin);
  callPanel.setClient(selectedClient);
  void attachments.connect(selectedClient);
  workspace.setRole(true, isAgent, admin);
  chatSection.append(error);
  element("logout").hidden = false;
  createOpen.hidden = agent;
  searchForm.hidden = false;
  renderInboxLabels();
  tickets.render();
  stopWatching = selectedClient.watch(() => { void sync(); void callPanel.refresh(); }, (state) => {
    if (client !== selectedClient) return;
    connectionLabel = statusLabels[state] ?? "disconnected";
    renderConnection();
  });
  void sync();
}

function onSubmit(id: string, handler: (data: FormData) => Promise<void>) {
  const form = element<HTMLFormElement>(id);
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const button = form.querySelector<HTMLButtonElement>("button:not([type=button])");
    if (button?.disabled) return;
    if (button) button.disabled = true;
    clearError();
    try { await handler(new FormData(form)); }
    catch (cause) { showError(cause); }
    finally { if (button) button.disabled = false; }
  });
}

onSubmit("inbox-search", async (data) => {
  query = String(data.get("query")).trim();
  pages = 1;
  await sync();
});
inboxMore.onclick = () => {
  inboxMore.disabled = true;
  pages++;
  void sync();
};
language.addEventListener("change", event => {
  // Remember only a language the person picked, not the one detected at start.
  if (event.isTrusted) try { localStorage.setItem("im.language", language.value); } catch { /* not remembered */ }
  renderConversationLabels();
  renderInboxLabels();
  renderRoom();
  void sync();
});
/** Prepends the page before the oldest loaded message and keeps the reader's place. */
async function loadEarlier() {
  const source = client;
  const room = current;
  const first = messages[0];
  if (!source || !room || !first || earlier === "none" || earlier === "loading") return;
  earlier = "loading";
  renderRoom();
  try {
    const page = await source.earlierHistory(room.id, first.sequence, historyPage);
    if (client !== source || current?.id !== room.id) return;
    if (messages[0]?.sequence !== first.sequence) {
      // The conversation was reloaded meanwhile; its new window decides.
      if (earlier === "loading") earlier = messages.length ? "more" : "none";
      renderRoom();
      return;
    }
    const height = log.scrollHeight;
    const top = log.scrollTop;
    messages = [...page, ...messages];
    earlier = page.length === historyPage && page[0].sequence > 1 ? "more" : "none";
    renderRoom();
    log.scrollTop = log.scrollHeight - height + top;
  } catch {
    if (client !== source || current?.id !== room.id) return;
    earlier = "failed";
    renderRoom();
  }
}

log.addEventListener("scroll", () => {
  if (earlier === "more" && log.scrollTop < 80) void loadEarlier();
  const tail = messages.at(-1)?.sequence;
  if (tail && tail > (current?.read_sequence ?? 0) && log.scrollHeight - log.scrollTop - log.clientHeight < 48) {
    void sync();
  }
});
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible") void sync();
});

onSubmit("guest", async (data) => {
  const session = await new SupportClient().openGuest(String(data.get("tenant")).trim());
  start(session.token, session.actor_id, false);
});
async function openRequester(token: string) {
  const requester = await new SupportClient(token).identity();
  if (requester.role !== "guest") throw new Error(labelFor("requesterTokenError"));
  start(token, requester.actor_id, false, false, requester.queue_id ?? "");
}
onSubmit("requester", async (data) => {
  await openRequester(String(data.get("token")).trim());
  element<HTMLInputElement>("requester-token").value = "";
});
async function openAgent(token: string) {
  const agent = await new SupportClient(token).identity();
  if (agent.role !== "agent") throw new Error(labelFor("badToken"));
  start(token, agent.actor_id, true, agent.admin);
}
{
  // A page opened for a signed-in person carries a one-time code in the
  // fragment, which is never sent to a server: a workbench opens platform
  // support, and an integrating platform opens the workbench for its staff or
  // the chat for its customers. The code works once, within a minute, so a
  // link cannot be reused or passed on to put someone in another person's chat.
  const fragment = new URLSearchParams(location.hash.slice(1));
  const code = fragment.get("handoff");
  if (code) {
    history.replaceState(null, "", location.pathname + location.search);
    // A window opened from a signed-in tab starts with a copy of its storage;
    // it belongs to the person the code names, never to the opener.
    saveSession();
    void (async () => {
      const session = await new SupportClient().redeemHandoff(code).catch((cause) => {
        throw cause instanceof APIError && cause.status === 401 ? new Error(labelFor("handoffExpired")) : cause;
      });
      const who = await new SupportClient(session.token).identity();
      await (who.role === "agent" ? openAgent(session.token) : openRequester(session.token));
    })().catch(showError);
  } else {
    // After a reload, return to the session and conversation this tab had open.
    const saved = readSession();
    if (saved) {
      savedSession = saved;
      restoreConversation = saved.conversation;
      void new SupportClient(saved.token).identity().then((who) => {
        if (client || savedSession?.token !== saved.token) return;
        if (who.role === "agent") start(saved.token, who.actor_id, true, who.admin);
        else if (who.role === "guest") start(saved.token, who.actor_id, false, false, who.queue_id ?? "");
        else { saveSession(); restoreConversation = undefined; }
      }, (cause) => {
        if (client || savedSession?.token !== saved.token) return;
        restoreConversation = undefined;
        if (cause instanceof APIError && cause.status === 401) saveSession();
      });
    }
  }
}
onSubmit("agent", async (data) => {
  const token = String(data.get("token")).trim();
  await openAgent(token);
  element<HTMLInputElement>("token").value = "";
});
onSubmit("create", async (data) => {
  if (!client) return;
  const subject = String(data.get("subject")).trim();
  const queue = String(data.get("queue") ?? "");
  if (createDraft?.subject !== subject || createDraft.queue !== queue) createDraft = { subject, queue, key: crypto.randomUUID() };
  current = await client.create(subject, createDraft.key, queue, pageContext({ item: launchItem(), locale: language.value }));
  if (query) { query = ""; pages = 1; searchForm.reset(); }
  createDraft = undefined;
  createForm.reset();
  createDialog.close();
  messages = [];
  await sync();
  revealConversation();
});
onSubmit("composer", async (data) => {
  if (!client || !current) return;
  const id = current.id;
  const body = String(data.get("text")).trim();
  if (sendDraft?.id !== id || sendDraft.body !== body) sendDraft = { id, body, key: crypto.randomUUID() };
  await client.send(id, body, sendDraft.key);
  sendDraft = undefined;
  quickReplies.sent(id);
  if (current?.id === id) composer.reset();
  await sync();
});
/**
 * With a keyboard and mouse, Enter sends and Shift+Enter starts a new line, as
 * in most chat tools. Enter that confirms an input-method candidate (Chinese,
 * Japanese and others) never sends. On touch screens Enter keeps adding a line,
 * since the on-screen keyboard has no Shift and the Send button is at hand.
 */
const finePointer = window.matchMedia("(pointer: fine)");
const messageBox = element<HTMLTextAreaElement>("text");
const composerHint = element("composer-hint");
function renderComposerHint() {
  if (finePointer.matches) messageBox.setAttribute("aria-describedby", composerHint.id);
  else messageBox.removeAttribute("aria-describedby");
}
finePointer.addEventListener("change", renderComposerHint);
renderComposerHint();
messageBox.addEventListener("keydown", (event) => {
  if (event.key !== "Enter" || event.shiftKey || event.altKey || event.isComposing || event.keyCode === 229) return;
  if (!finePointer.matches) return;
  event.preventDefault();
  composer.requestSubmit();
});
claim.onclick = async () => {
  if (!client || !current || claim.disabled) return;
  claim.disabled = true;
  clearError();
  try { await client.claim(current.id); }
  catch (cause) { showError(cause); }
  finally { claim.disabled = false; await sync(); }
};
element("logout").onclick = () => {
  stopWatching?.();
  const active = client;
  client = undefined;
  saveSession();
  restoreConversation = undefined;
  staffUI.setClient();
  operations.setClient();
  knowledgeSide.setClient();
  knowledgeView.setClient();
  quickReplies.setClient();
  productPicker.setClient();
  agentName = "";
  catalogEnabled = false;
  knowledgePanel(false, false);
  queueUI.setClient();
  routingUI.setClient();
  platformContact.hidden = true;
  visitorPanel.setClient();
  tenantName.hidden = true;
  lifecycle.reset();
  tickets.reset();
  void active?.logout().catch(() => undefined);
  callPanel.setClient();
  current = undefined;
  messages = [];
  createDraft = undefined;
  sendDraft = undefined;
  createForm.reset();
  composer.reset();
  query = "";
  pages = 1;
  searchForm.reset();
  searchForm.hidden = true;
  inboxMore.hidden = true;
  inboxStatus.textContent = "";
  roomList.replaceChildren();
  workspace.setRole(false);
  loginCard.append(error);
  element("logout").hidden = true;
  createOpen.hidden = true;
  if (createDialog.open) createDialog.close();
  clearError();
  connectionLabel = "signedOut";
  renderConnection();
  renderRoom();
};
// Every module labels itself on change, so a page that starts in another
// language than the HTML relabels once.
if (language.value !== "zh-CN") language.dispatchEvent(new Event("change"));
else renderConversationLabels();
