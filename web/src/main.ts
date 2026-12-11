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
import { chooseVariant, initProductPicker, initialSelection, selectedVariant, variantCard } from "./catalog";
import { VisitorPanel } from "./visitor";
import { conversationErrorLabel, conversationLabel, type ConversationLabel } from "./conversation-copy";
import { botExtras, createQueueBanner, queueCopy } from "./queue-banner";
import { initLoginTabs, initMenu, initWorkspace, type View } from "./workspace";
import { formatWorkbench, lastLocation, parseWorkbench, startHistory, workbenchOwns, type Navigator, type WorkbenchRoute } from "./routes";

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
let admin = false;
/** The inbox as last listed. */
let inboxRooms: InboxItem[] = [];
/** A conversation the address named that the inbox does not have for this person. */
let missingConversation = "";
/** The conversation being fetched because the address named it. */
let openingConversation = "";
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
  // Knowledge and reports load what their address names (apply).
  view(view) { if (view === "tickets") tickets.show(); },
  panel(panel) {
    if (panel === "staff") staffUI.show();
    else if (panel === "queues") queueUI.show();
    else if (panel === "schedule") routingUI.showSchedule();
  },
  tab: panel => nav.go(formatWorkbench({ page: "admin", panel })),
  closed: () => nav.up(background || home()),
  back: () => nav.up(listAddress()),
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
  renderTitle();
  element<HTMLAnchorElement>("help-link").href = "/help/" + encodeURIComponent(language.value);
  element("not-found-title").textContent = labelFor("notFoundTitle");
  element("not-found-body").textContent = labelFor("notFoundBody");
  element("not-found-home").textContent = labelFor("notFoundHome");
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
  if (errorLabel) {
    const loginError = loginForm?.querySelector(".form-error");
    if (loginError && !loginSection.hidden) loginError.textContent = labelFor(errorLabel);
    else error.textContent = labelFor(errorLabel);
  }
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
    const start = document.createElement("a");
    start.className = "link-button";
    start.href = formatWorkbench({ page: "conversations", create: true });
    start.textContent = labelFor("startChat");
    item.append(hint, start);
  }
  return item;
}
/** The new-conversation dialog has an address of its own (/conversations/new). */
createOpen.onclick = () => nav.go(formatWorkbench({ page: "conversations", create: true, q: query || undefined }));
element("create-cancel").onclick = () => createDialog.close();
createDialog.addEventListener("close", () => {
  createForm.reset();
  createDraft = undefined;
  if (route.page === "conversations" && route.create) nav.up(formatWorkbench({ page: "conversations", q: query || undefined }));
});
// Clearing the search box shows every conversation again.
searchQuery.addEventListener("input", () => {
  if (!searchQuery.value && query) nav.go(inboxAddress(current?.id, ""), { replace: true });
});
const attachments = new AttachmentPanel(element, () => language.value, () => void sync(), showError);
const callPanel = new CallPanel({
  panel: element("call-panel"), text: element("call-status"), error: element("call-error"),
  start: element("call-start"), accept: element("call-accept"), decline: element("call-decline"),
  end: element("call-end"), join: element("call-join"), mute: element("call-mute"),
  playback: element("call-play"),
}, () => current?.agent_id && !current.closed_at && current.channel !== "email" ? current.id : undefined,
() => actorID, () => language.value);
const tickets = initTickets(element, () => ({ client, current, agent, actorID }), () => language.value, showError, {
  link: place => formatWorkbench({ page: "tickets", ...place }),
  go: place => nav.go(formatWorkbench({ page: "tickets", ...place })),
});
const lifecycle = initLifecycle(() => ({ client, current, agent, actorID }), () => void sync(), (room) => {
  if (current?.id === room.id) { current = { ...current, ...room }; renderRoom(); }
});

// Before signing in, errors belong under the form that was sent, not at the
// foot of the conversation pane where nobody is looking.
const loginSection = element("login");
let loginForm: HTMLFormElement | undefined;
loginSection.addEventListener("submit", event => { loginForm = event.target as HTMLFormElement; }, true);

/**
 * The signed-in session, kept for this tab only, so a reload stays signed in;
 * the address says what was open. Cleared on sign-out and when the server
 * refuses the token.
 */
interface SavedSession { token: string }
const sessionKey = "im.session";
let savedSession: SavedSession | undefined;
function readSession(): SavedSession | undefined {
  try {
    const value: unknown = JSON.parse(sessionStorage.getItem(sessionKey) ?? "null");
    if (value && typeof value === "object" && typeof (value as SavedSession).token === "string") return { token: (value as SavedSession).token };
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
/**
 * Launch parameters (?tenant=, ?lang= and the integrator's ?item_…) come on the
 * entry address. They are kept for the tab, so after the page moves on to
 * /conversations a reload still knows the product the customer came from.
 */
const launch = (() => {
  const entry = parseWorkbench(location.pathname).page === "entry";
  try {
    if (!entry) return new URLSearchParams(sessionStorage.getItem("im.launch") ?? "");
    if (location.search) sessionStorage.setItem("im.launch", location.search);
    else sessionStorage.removeItem("im.launch");
  } catch { /* storage unavailable: the address alone */ }
  return new URLSearchParams(entry ? location.search : "");
})();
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
let launchRoom = "";
try {
  if (parseWorkbench(location.pathname, location.search).page === "entry") sessionStorage.removeItem("im.launch-room");
  else launchRoom = sessionStorage.getItem("im.launch-room") ?? "";
} catch { /* unavailable storage */ }
function rememberLaunchRoom(id: string) {
  launchRoom = id;
  try { sessionStorage.setItem("im.launch-room", id); } catch { /* unavailable storage */ }
}
const cardOfferBox = element("card-offer");
const cardKeys = new Map<string, string>();
let olderCard: Card | undefined;
let checkedCardHistory = false;
/** The launched product and variant, as one key; dismissals and sent variants are remembered under it. */
const launchKey = launchedCard ? [launchedCard.id ?? launchedCard.title, launchedCard.variant_id ?? launch.get("item_variant") ?? ""].join("|") : "";
const offerKey = (room: string, kind: "dismissed" | "sent") => "im.card-offer:" + kind + ":" + room + "|" + launchKey;
function remembered(room: string, kind: "dismissed" | "sent") {
  try { return localStorage.getItem(offerKey(room, kind)) ?? undefined; } catch { return undefined; }
}
function remember(room: string, kind: "dismissed" | "sent", value: string) {
  try { localStorage.setItem(offerKey(room, kind), value); } catch { /* the bar shows again after a reload */ }
}
/** The catalog lookup follows the context write, which grants this room access to the product. */
const barProducts = new Map<string, Promise<CatalogProduct | undefined>>();
function barProduct(active: SupportClient, room: string, id: string) {
  let product = barProducts.get(room);
  if (!product) {
    product = updateContextItem(active, room).then(() => active.catalogProduct(id, room)).catch(() => undefined);
    barProducts.set(room, product);
  }
  return product;
}

/**
 * Whether the conversation's last card is the launched product and variant,
 * which hides the bar: the page's variant ID, or the variant the customer
 * chose when they last sent it from this page.
 */
function lastCardIsLaunched(room: string) {
  if (!launchedCard) return false;
  const last = latestCard(messages) ?? olderCard;
  if (!last || (last.id ?? last.title) !== (launchedCard.id ?? launchedCard.title)) return false;
  const variant = launchedCard.variant_id ?? remembered(room, "sent") ?? "";
  return (last.variant_id ?? "") === variant;
}

function latestCard(page: Message[]) {
  for (let index = page.length - 1; index >= 0; index--) {
    if (page[index].kind === "card" && page[index].card) return page[index].card;
  }
}

/** The page's variant as option values, such as "White / L", from "Colour: White / Size: L". */
function describedValues(described: string) {
  return described.split(/[/,;，；|]/).map((part) => part.split(/[:：]/).slice(1).join(":").trim() || part.trim()).filter(Boolean);
}

/**
 * What the bar says about the variant: the chosen values when the page chose
 * every option, the chosen ones and the options still to choose, or a prompt
 * when the catalog says the product varies and the page chose none.
 */
function variantState(product: CatalogProduct | undefined) {
  const text = cardCopy(language.value);
  const described = launch.get("item_variant") ?? "";
  const variant = product?.variants.find((item) => item.id === launchedCard?.variant_id);
  if (product && variant) return product.options.map((option) => variant.options[option.name]).filter(Boolean).join(" / ");
  if (!product || !product.variants.length) return describedValues(described).join(" / ");
  const selection = initialSelection(product, "", described);
  const chosen = product.options.filter((option) => selection[option.name]);
  if (!chosen.length) return text.chooseVariant;
  const open = product.options.filter((option) => !selection[option.name]).map((option) => text.toChoose.replace("{name}", option.name));
  return [chosen.map((option) => selection[option.name]).join(" / "), ...open].join(" · ");
}

/**
 * Shows the product the customer came from above the composer on every page
 * load, to the requester only, and never sends it by itself. It is hidden when
 * the conversation's last card is that product and variant, or after the
 * customer dismissed it for this conversation, product and variant.
 */
function renderCardOffer(canWrite: boolean) {
  const room = current;
  const offering = !agent && canWrite && !!room && room.id === launchRoom && !!launchedCard
    && checkedCardHistory && !remembered(room.id, "dismissed") && !lastCardIsLaunched(room.id);
  if (!offering || !room || !launchedCard) {
    cardOfferBox.hidden = true;
    cardOfferBox.replaceChildren();
    delete cardOfferBox.dataset.for;
    return;
  }
  const key = room.id + "|" + language.value + "|" + catalogEnabled;
  if (cardOfferBox.dataset.for === key) return;
  cardOfferBox.dataset.for = key;
  cardOfferBox.hidden = false;
  const draw = (product?: CatalogProduct) => {
    if (cardOfferBox.dataset.for !== key) return;
    const selection = product && initialSelection(product, launchedCard.variant_id, launch.get("item_variant") ?? "");
    const variant = product && selection ? selectedVariant(product, selection) : undefined;
    const card = product && variant ? variantCard(launchedCard, product, variant) :
      product ? { ...launchedCard, image: launchedCard.image ?? product.image, price: launchedCard.price ?? product.price, url: launchedCard.url ?? product.url } : launchedCard;
    cardOfferBox.replaceChildren(cardOffer(card, language.value, async () => {
      if (!client) return;
      try {
        const active = client;
        const sent = await offeredCard(active, room.id, launchedCard);
        if (!sent || client !== active || current?.id !== room.id) return;
        // One key per conversation and variant, so a retry of the same card is not sent twice.
        const attempt = room.id + "|" + (sent.variant_id ?? "");
        const requestKey = cardKeys.get(attempt) ?? crypto.randomUUID();
        cardKeys.set(attempt, requestKey);
        await active.sendCard(room.id, sent, requestKey);
        remember(room.id, "sent", sent.variant_id ?? "");
        await sync();
      } catch (error) { showError(error); }
    }, () => {
      remember(room.id, "dismissed", "1");
      renderRoom();
    }, variantState(product)));
  };
  draw();
  if (catalogEnabled && client && launchedCard.id) void barProduct(client, room.id, launchedCard.id).then((product) => { if (product) draw(product); });
}

/**
 * Points the requester's open conversation at the product they came back
 * from, once per page load; the server keeps the rest of its context.
 */
const contextUpdates = new Map<string, Promise<unknown>>();
function updateContextItem(active: SupportClient, room: string): Promise<unknown> {
  const previous = contextUpdates.get(room);
  if (previous) return previous;
  const item = pageContext({ item: launchItem() }).item;
  const update = item ? active.changeConversationItem(room, item) : Promise.resolve();
  contextUpdates.set(room, update);
  return update;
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
    await updateContextItem(active, room);
    product = await active.catalogProduct(card.id, room);
  } catch (cause) {
    if (cause instanceof APIError && cause.status === 404) return { ...card, variant_id: undefined };
    throw cause;
  }
  if (!product.variants.length) return { ...card, variant_id: undefined };
  const selection = initialSelection(product, card.variant_id, launch.get("item_variant") ?? "");
  const selected = selectedVariant(product, selection);
  if (selected) return variantCard(card, product, selected);
  const chosen = await chooseVariant(product, language.value, selection, cardCopy(language.value).send);
  return chosen && variantCard(card, product, chosen);
}

function requesterLabel(room?: Pick<InboxItem, "requester">) {
  if (!agent || !room?.requester) return "";
  const { kind, shop, name } = room.requester;
  const kinds = { guest: "requesterGuest", customer: "requesterCustomer", merchant: "requesterMerchant" } as const;
  return [labelFor(kinds[kind]), shop, name].filter(Boolean).join(" · ");
}

function renderRoom() {
  callPanel.render();
  lifecycle.render();
  tickets.render();
  element("title").textContent = current?.subject || labelFor(missingConversation ? "unavailableResource" : "select");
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
  if (!agent && client && canWrite && current?.channel === "chat" && current.id === launchRoom) {
    void updateContextItem(client, current.id).catch(() => undefined);
  }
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
  renderTitle();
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
        // The open conversation may be beyond the pages listed: ask for it alone.
        const id = current.id;
        const refreshed = rooms.find((room) => room.id === id) ?? await source.conversation(id).catch((cause) => {
          if (cause instanceof APIError && (cause.status === 404 || cause.status === 403)) return undefined;
          throw cause;
        });
        if (client !== source) return;
        if (current?.id === id) {
          if (!refreshed) { messages = []; missingConversation = id; }
          current = refreshed;
        }
      }
      roomList.replaceChildren(...rooms.map((room) => {
        const item = document.createElement("li");
        const button = document.createElement("a");
        button.className = "room";
        button.dataset.id = room.id;
        button.href = inboxAddress(room.id);
        if (room.id === current?.id) button.setAttribute("aria-current", "page");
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
        item.append(button);
        return item;
      }));
      if (rooms.length === 0 && !query) roomList.replaceChildren(emptyInbox());
      inboxRooms = rooms;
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
        if (selected.id === current?.id && selected.id === launchRoom && launchedCard && !checkedCardHistory) {
          let before = messages[0]?.sequence ?? 1;
          if (!latestCard(messages)) {
            while (before > 1) {
              const page = await source.earlierHistory(selected.id, before, historyPage);
              if (client !== source || current?.id !== selected.id) return;
              olderCard = latestCard(page);
              if (olderCard || page.length < historyPage) break;
              before = page[0].sequence;
            }
          }
          checkedCardHistory = true;
        }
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
const queueUI = initQueues(queue => nav.go(formatWorkbench({ page: "admin", panel: "queues", id: queue || undefined })));
const operations = initOperations(element, language, place => nav.go(formatWorkbench({ page: "operations", ...place })));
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
  canInsert: () => false, insert: () => false,
  address: {
    link: place => formatWorkbench({ page: "articles", ...place }),
    go: (place, replace) => nav.go(formatWorkbench({ page: "articles", ...place }), { replace }),
  },
});
const quickReplies = initQuickReplies({
  language,
  conversation: () => agent ? current : undefined,
  canWrite: () => !!current && !current.closed_at && current.agent_id === actorID && current.channel !== "email",
  organizationName: () => tenantName.dataset.name ?? "",
  agentName: () => agentName,
  address: {
    link: place => formatWorkbench({ page: "quick-replies", ...place }),
    go: (place, replace) => nav.go(formatWorkbench({ page: "quick-replies", ...place }), { replace }),
    tab: tab => nav.go(formatWorkbench({ page: tab === "replies" ? "quick-replies" : "articles" })),
  },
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
    target.location.href = "/#handoff=" + encodeURIComponent(handoff.code);
  } catch (cause) {
    target.close();
    showError(cause);
  } finally {
    platformContact.disabled = false;
  }
};

function start(token: string, id: string, isAgent: boolean, isAdmin = false, boundQueue = "", tenant = "") {
  stopWatching?.();
  actorID = id;
  agent = isAgent;
  admin = isAdmin;
  scope = tenant + "/" + id;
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
  const arriving = !isAgent && nav.route().page === "entry" && !!launchItem();
  nav.go(landing(), { replace: true });
  void sync();
  if (arriving) void continueLaunched(selectedClient, boundQueue);
}

/**
 * A customer who arrives from a product page continues their most recent open
 * conversation in the queue they were sent to (any queue when unbound), or
 * starts one about the product when they have none.
 */
async function continueLaunched(active: SupportClient, queue: string) {
  const arrival = here();
  let target = formatWorkbench({ page: "conversations", create: true });
  try {
    let cursor = "";
    while (client === active && here() === arrival) {
      const result = await active.inbox("", cursor);
      const open = result.items.find((room) => !room.closed_at && room.channel === "chat" && (!queue || room.queue_id === queue));
      if (open) {
        if (client !== active || here() !== arrival) return;
        rememberLaunchRoom(open.id);
        target = formatWorkbench({ page: "conversations", id: open.id });
        break;
      }
      cursor = result.next_cursor ?? "";
      if (!cursor) break;
    }
  } catch { return; }
  // The customer may have moved on while the list loaded.
  if (client === active && here() === arrival) nav.go(target, { replace: true });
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

// A search is part of the address; the open conversation stays open.
onSubmit("inbox-search", async (data) => nav.go(inboxAddress(current?.id, String(data.get("query")).trim())));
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
  renderTitle();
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
  const tenant = String(data.get("tenant")).trim();
  const session = await new SupportClient().openGuest(tenant);
  start(session.token, session.actor_id, false, false, "", tenant.toLowerCase());
});
async function openRequester(token: string) {
  const requester = await new SupportClient(token).identity();
  if (requester.role !== "guest") throw new Error(labelFor("requesterTokenError"));
  start(token, requester.actor_id, false, false, requester.queue_id ?? "", requester.tenant.slug);
}
onSubmit("requester", async (data) => {
  await openRequester(String(data.get("token")).trim());
  element<HTMLInputElement>("requester-token").value = "";
});
async function openAgent(token: string) {
  const agent = await new SupportClient(token).identity();
  if (agent.role !== "agent") throw new Error(labelFor("badToken"));
  start(token, agent.actor_id, true, agent.admin, "", agent.tenant.slug);
}
// ------------------------------------------------------------------ Addresses
// Every view, open item, editor and drawer has its own address (docs/routing.md):
// links and actions change the address, and apply() shows what it names.

/** The route last applied. */
let route: WorkbenchRoute = { page: "entry" };
/** Whose remembered address this is: organization and person. */
let scope = "";
/** The address under the admin drawer, where closing it returns. */
let background = "";
/** The last address of each rail view, which its rail item leads back to. */
const sectionLinks: Partial<Record<View, string>> = {};
const notFound = element("not-found");
const here = () => location.pathname + location.search;
const home = () => agent ? "/inbox" : "/conversations";
/** A conversation's address on this person's side, keeping the search unless one is given. */
function inboxAddress(id?: string, q = query) {
  return formatWorkbench(agent ? { page: "inbox", id, q: q || undefined } : { page: "conversations", id, q: q || undefined });
}
/** The list an open item belongs to, where the phone's back button returns. */
function listAddress() {
  switch (route.page) {
    case "inbox": case "conversations": return inboxAddress();
    case "tickets": return formatWorkbench({ page: "tickets", status: route.status });
    case "articles": return formatWorkbench({ page: "articles", q: route.q });
    case "quick-replies": return formatWorkbench({ page: "quick-replies", q: route.q, owner: route.owner });
    default: return home();
  }
}

/**
 * The route as this person may open it. Agents and customers share
 * conversation links (/inbox/conversations/{id} and /conversations/{id});
 * undefined when the role cannot open it, which shows the not-found page.
 */
function permitted(next: WorkbenchRoute): WorkbenchRoute | undefined {
  switch (next.page) {
    case "inbox": return agent ? next : { page: "conversations", id: next.id, q: next.q };
    case "conversations": return !agent ? next : { page: "inbox", id: next.create ? undefined : next.id, q: next.q };
    case "tickets": case "quick-replies": return agent ? next : undefined;
    case "articles": return agent && (!next.create || admin) ? next : undefined;
    case "operations": case "admin": return agent && admin ? next : undefined;
    default: return undefined;
  }
}

/**
 * Where a person goes on signing in. A deep link is kept. The bare entry (/)
 * goes to the person's last address while their role may still open it, else
 * to their inbox; a customer who arrives with a product (?item_…) starts at
 * the conversation list until continueLaunched finds their open conversation.
 */
function landing() {
  const current = nav.route();
  if (current.page !== "entry") {
    const allowed = permitted(current);
    return allowed ? formatWorkbench(allowed) : here();
  }
  if (!agent && launchItem()) return home();
  const last = scope ? lastLocation.read(scope) : undefined;
  if (last) {
    const url = new URL(last, location.origin);
    const remembered = permitted(parseWorkbench(url.pathname, url.search));
    if (remembered) return formatWorkbench(remembered);
  }
  return home();
}

function showNotFound(on: boolean) {
  notFound.hidden = !on;
  if (!on) return;
  workspace.closeDrawer();
  if (createDialog.open) createDialog.close();
  loginSection.hidden = true;
  document.querySelectorAll<HTMLElement>("#main > .view, #main > .page-view").forEach(view => { view.hidden = true; });
  workspace.setPane(false);
}

/** Opens the conversation the address names, from the inbox or on its own; none for a list address. */
async function selectConversation(id = "") {
  if (id === (current?.id ?? "") && !missingConversation && !openingConversation) return;
  if (id && (id === missingConversation || id === openingConversation)) return;
  if (current?.id !== id) {
    messages = [];
    earlier = "none";
    log.replaceChildren();
    element<HTMLTextAreaElement>("text").value = id && sendDraft?.id === id ? sendDraft.body : "";
  }
  missingConversation = "";
  openingConversation = "";
  current = id ? inboxRooms.find((room) => room.id === id) : undefined;
  roomList.querySelectorAll<HTMLAnchorElement>("a.room").forEach(link => {
    if (link.dataset.id === id) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  });
  const source = client;
  if (id && !current && source) {
    openingConversation = id;
    renderRoom();
    try {
      const item = await source.conversation(id);
      if (client !== source || openingConversation !== id) return;
      current = item;
    } catch (cause) {
      if (client !== source || openingConversation !== id) return;
      missingConversation = id;
      if (!(cause instanceof APIError && (cause.status === 404 || cause.status === 403))) showError(cause);
    } finally {
      if (openingConversation === id) openingConversation = "";
    }
  }
  renderRoom();
  if (current) void sync();
}

function apply(next: WorkbenchRoute) {
  route = next;
  const allowed = client ? permitted(next) : undefined;
  const missing = next.page === "not-found" || (!!client && next.page !== "entry" && !allowed);
  showNotFound(missing);
  if (missing || !client) {
    if (!client && !missing) loginSection.hidden = false;
    renderTitle();
    return;
  }
  if (!allowed) { nav.go(landing(), { replace: true }); return; }
  // One address per view: parents, the other side's conversation links and unknown filters settle on the canonical one.
  const address = formatWorkbench(allowed);
  if (address !== here()) { nav.go(address, { replace: true }); return; }
  route = allowed;
  lastLocation.write(scope, address);
  if (allowed.page === "admin") {
    workspace.open(allowed.panel);
    if (allowed.panel === "queues") queueUI.route(allowed.id);
    renderTitle();
    return;
  }
  background = address;
  workspace.closeDrawer();
  const view: View = allowed.page === "inbox" || allowed.page === "conversations" ? "conversations"
    : allowed.page === "articles" || allowed.page === "quick-replies" ? "knowledge" : allowed.page === "tickets" ? "tickets" : "operations";
  sectionLinks[view] = address;
  workspace.setLinks(sectionLinks);
  workspace.show(view);
  const item = "id" in allowed && !!allowed.id || "create" in allowed && !!allowed.create && allowed.page !== "conversations";
  workspace.setPane(item);
  switch (allowed.page) {
    case "inbox":
    case "conversations": {
      const q = allowed.q ?? "";
      if (q !== query) {
        query = searchQuery.value = q;
        pages = 1;
        void sync();
      }
      const create = allowed.page === "conversations" && !!allowed.create;
      if (create && !createDialog.open) {
        // A conversation about the launched product is named after it until the customer types another subject.
        const subject = element<HTMLInputElement>("subject");
        if (!subject.value && !agent) subject.value = launchItem()?.title?.slice(0, 160) ?? "";
        createDialog.showModal();
        element<HTMLInputElement>("subject").focus();
      } else if (!create && createDialog.open) createDialog.close();
      void selectConversation(allowed.id);
      break;
    }
    case "tickets": tickets.route({ id: allowed.id, status: allowed.status }); break;
    case "articles":
      quickReplies.selectTab("articles");
      knowledgeView.route({ id: allowed.id, create: allowed.create, q: allowed.q });
      break;
    case "quick-replies":
      quickReplies.selectTab("replies");
      quickReplies.route({ id: allowed.id, create: allowed.create, q: allowed.q, owner: allowed.owner });
      break;
    case "operations": operations.route({ from: allowed.from, to: allowed.to, queue: allowed.queue }); break;
  }
  renderTitle();
}

/** The tab title names the open item and the view. */
function renderTitle() {
  const parts: (string | undefined)[] = [];
  if (!notFound.hidden) parts.push(labelFor("notFoundTitle"));
  else if (!client) parts.push(labelFor("signInTitle"));
  else {
    switch (route.page) {
      case "inbox": case "conversations":
        parts.push(current?.subject || (missingConversation ? labelFor("unavailableResource") : undefined), labelFor("conversations"));
        break;
      case "tickets": parts.push(tickets.title(), labelFor("tickets")); break;
      case "articles": parts.push(knowledgeView.title(), labelFor("knowledge")); break;
      case "quick-replies": parts.push(quickReplies.title(), labelFor("quickReplies")); break;
      case "operations": parts.push(labelFor("operations")); break;
      case "admin": parts.push(labelFor(route.panel), labelFor("admin")); break;
    }
  }
  document.title = [...parts, labelFor("brand")].filter(Boolean).join(" · ");
}
// Item headings change as details load; the title follows them.
const headings = new MutationObserver(() => renderTitle());
for (const id of ["ticket-heading", "knowledge-heading", "qrm-heading"]) headings.observe(element(id), { childList: true, characterData: true, subtree: true });

const nav: Navigator<WorkbenchRoute> = startHistory({
  parse: parseWorkbench,
  owns: workbenchOwns,
  apply,
  scrollers: [
    { selector: ".list-scroll" }, { selector: "#messages", bottom: true }, { selector: ".detail-scroll" },
    { selector: ".timeline", bottom: true }, { selector: ".page-scroll" }, { selector: ".drawer-body" },
  ],
});

{
  // A page opened for a signed-in person carries a one-time code in the
  // fragment, which is never sent to a server: a workbench opens platform
  // support, and an integrating platform opens the workbench for its staff or
  // the chat for its customers. The code works once, within a minute, so a
  // link cannot be reused or passed on to put someone in another person's chat.
  const fragment = new URLSearchParams(location.hash.slice(1));
  const code = fragment.get("handoff");
  if (code) {
    history.replaceState(history.state, "", location.pathname + location.search);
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
    // After a reload, return to the session this tab had; the address says what was open.
    const saved = readSession();
    if (saved) {
      savedSession = saved;
      void new SupportClient(saved.token).identity().then((who) => {
        if (client || savedSession?.token !== saved.token) return;
        if (who.role === "agent") start(saved.token, who.actor_id, true, who.admin, "", who.tenant.slug);
        else if (who.role === "guest") start(saved.token, who.actor_id, false, false, who.queue_id ?? "", who.tenant.slug);
        else saveSession();
      }, (cause) => {
        if (client || savedSession?.token !== saved.token) return;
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
  const created = await client.create(subject, createDraft.key, queue, pageContext({ item: launchItem(), locale: language.value }));
  createDraft = undefined;
  if (launchItem() && !launchRoom) {
    rememberLaunchRoom(created.id);
    contextUpdates.set(created.id, Promise.resolve());
  }
  // The new conversation takes the dialog's place in history; the address closes the dialog.
  nav.go(formatWorkbench({ page: "conversations", id: created.id }), { replace: true });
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
  rememberLaunchRoom("");
  barProducts.clear();
  contextUpdates.clear();
  cardKeys.clear();
  olderCard = undefined;
  checkedCardHistory = false;
  saveSession();
  scope = "";
  admin = false;
  inboxRooms = [];
  missingConversation = openingConversation = background = "";
  for (const view of Object.keys(sectionLinks) as View[]) delete sectionLinks[view];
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
  nav.go("/", { replace: true });
};
// Every module labels itself on change, so a page that starts in another
// language than the HTML relabels once.
if (language.value !== "zh-CN") language.dispatchEvent(new Event("change"));
else renderConversationLabels();
