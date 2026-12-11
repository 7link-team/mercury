import { formError } from "./form-error";
import { initTabs, markTab } from "./workspace";
import {
  APIError, fillQuickReply, quickReplyText, replyLocales,
  type ConversationContext, type InboxItem, type QuickReply, type QuickReplyChange, type QuickReplyInput,
  type QuickReplyTexts, type ReplyLocale, type SupportClient,
} from "./sdk";
import { type SearchSelect, pickerText, queueChoices, searchSelect } from "./search-select";

/**
 * Quick replies in the workbench: the picker above the composer (the ⚡ button
 * or "/" at the start of an empty message), "Save as quick reply" on the
 * agent's own messages, and the Quick replies tab of the Knowledge view.
 */
const copy = {
  "zh-CN": {
    button: "快捷回复", search: "搜索标题、指令或内容", close: "关闭", loading: "正在加载", failed: "无法加载快捷回复。", retry: "重试",
    empty: "没有可用的快捷回复", noMatch: "没有匹配的快捷回复", manage: "管理快捷回复", count: "{n} 条快捷回复，上下方向键选择，Enter 插入，Esc 关闭",
    tooLong: "插入后消息超过 4000 个字符，请先删减输入框中的内容。",
    thisVariant: "此规格", thisProduct: "此商品", queue: "队列", general: "通用", personal: "个人", shared: "共享",
    variant: "规格", product: "商品", uses: "使用 {n} 次",
    save: "存为快捷回复", saveTitle: "存为快捷回复", title: "标题", shortcut: "指令（可选）",
    shortcutHelp: "小写字母、数字和连字符，最多 32 个字符。在输入框中输入 / 加指令即可找到它。",
    textHelp: "最多 2000 个字符。可用占位符：{customer_name} 客户名称、{agent_name} 坐席名称、{product_title} 商品名称、{organization_name} 组织名称。",
    language: "这段文字的语言", text: "内容", texts: "各语言内容",
    textsHelp: "至少填写一种语言，每种最多 2000 个字符。可用占位符：{customer_name} 客户名称、{agent_name} 坐席名称、{product_title} 商品名称、{organization_name} 组织名称。",
    owner: "归属", personalOption: "个人（仅自己可见）", sharedOption: "共享给组织",
    applies: "适用范围", wholeOrg: "整个组织", thisQueue: "此队列（{name}）", thisProductOption: "此商品（{name}）", thisVariantOption: "此规格（{name}）",
    queueOption: "指定队列", productOption: "指定商品", variantOption: "指定商品规格", queueField: "队列", itemField: "商品 ID", variantField: "规格 ID",
    idHelp: "填写平台的商品 ID 和规格 ID，需与会话上下文中上报的 ID 完全一致（区分大小写）。",
    submit: "保存", cancel: "取消", delete: "删除", deleteConfirm: "删除这条快捷回复？此操作无法撤销。",
    stale: "这条回复已被他人修改，已载入最新内容。请重新修改后保存。", saved: "已保存", savedToast: "已存为快捷回复", deleted: "已删除",
    synced: "由平台同步，下次同步会覆盖修改", readOnly: "共享回复由管理员维护，你可以查看和使用。",
    newReply: "新建快捷回复", select: "请选择快捷回复", selectHint: "从列表选择快捷回复查看或编辑，或新建一条。",
    articlesTab: "文章", repliesTab: "快捷回复", all: "全部", ownerFilter: "按归属筛选", more: "加载更多", searchList: "搜索快捷回复",
    titleRequired: "请填写标题。", titleInvalid: "标题只能有一行，最多 80 个字符。",
    shortcutInvalid: "只能使用小写字母、数字和连字符，以字母或数字开头，最多 32 个字符。", shortcutTaken: "这个指令已被使用，请换一个。",
    textRequired: "请至少填写一种语言的内容。", textTooLong: "每种语言最多 2000 个字符。",
    textBraces: "花括号只能用于 {customer_name}、{agent_name}、{product_title}、{organization_name}。", textChars: "内容包含不支持的控制字符。",
    queueRequired: "请选择队列。", itemRequired: "请填写商品 ID。", variantRequired: "请填写规格 ID。", idInvalid: "最多 128 个字符，只能一行。",
    queueMissing: "这个队列不存在或无法访问。", saveFailed: "保存失败，请检查内容后重试。", forbidden: "你没有权限修改这条回复。", notFound: "这条回复已不存在。",
    deleteFailed: "删除失败，请重试。",
  },
  "en-US": {
    button: "Quick replies", search: "Search title, shortcut or text", close: "Close", loading: "Loading", failed: "Could not load quick replies.", retry: "Try again",
    empty: "No quick replies available", noMatch: "No matching quick replies", manage: "Manage quick replies", count: "{n} quick replies. Use the arrow keys to choose, Enter to insert, Esc to close.",
    tooLong: "The message would exceed 4,000 characters. Shorten the message box first.",
    thisVariant: "This variant", thisProduct: "This product", queue: "Queue", general: "General", personal: "Personal", shared: "Shared",
    variant: "Variant", product: "Product", uses: "Used {n} times",
    save: "Save as quick reply", saveTitle: "Save as quick reply", title: "Title", shortcut: "Shortcut (optional)",
    shortcutHelp: "Lowercase letters, numbers and hyphens, up to 32 characters. Type / and the shortcut in the message box to find it.",
    textHelp: "Up to 2,000 characters. Placeholders: {customer_name} customer name, {agent_name} agent name, {product_title} product title, {organization_name} organization name.",
    language: "Language of this text", text: "Text", texts: "Text in each language",
    textsHelp: "Fill in at least one language, up to 2,000 characters each. Placeholders: {customer_name} customer name, {agent_name} agent name, {product_title} product title, {organization_name} organization name.",
    owner: "Owner", personalOption: "Personal (only you)", sharedOption: "Share with the organization",
    applies: "Applies to", wholeOrg: "Whole organization", thisQueue: "This queue ({name})", thisProductOption: "This product ({name})", thisVariantOption: "This variant ({name})",
    queueOption: "A queue", productOption: "A product", variantOption: "A product variant", queueField: "Queue", itemField: "Product ID", variantField: "Variant ID",
    idHelp: "Enter the platform's product and variant IDs exactly as the conversation context reports them (case-sensitive).",
    submit: "Save", cancel: "Cancel", delete: "Delete", deleteConfirm: "Delete this quick reply? This cannot be undone.",
    stale: "Someone else changed this reply. The latest version is loaded; make your changes again and save.", saved: "Saved", savedToast: "Saved as a quick reply", deleted: "Deleted",
    synced: "Synced by the platform; the next sync replaces edits", readOnly: "Shared replies are maintained by administrators. You can view and use them.",
    newReply: "New quick reply", select: "Select a quick reply", selectHint: "Select a quick reply to view or edit it, or create a new one.",
    articlesTab: "Articles", repliesTab: "Quick replies", all: "All", ownerFilter: "Filter by owner", more: "Load more", searchList: "Search quick replies",
    titleRequired: "Enter a title.", titleInvalid: "The title must be one line of up to 80 characters.",
    shortcutInvalid: "Use lowercase letters, numbers and hyphens, starting with a letter or number, up to 32 characters.", shortcutTaken: "This shortcut is already in use. Choose another.",
    textRequired: "Enter the text in at least one language.", textTooLong: "Each language allows up to 2,000 characters.",
    textBraces: "Braces are only allowed in {customer_name}, {agent_name}, {product_title} and {organization_name}.", textChars: "The text contains unsupported control characters.",
    queueRequired: "Choose a queue.", itemRequired: "Enter a product ID.", variantRequired: "Enter a variant ID.", idInvalid: "One line of up to 128 characters.",
    queueMissing: "This queue does not exist or is not available.", saveFailed: "Could not save. Check the fields and try again.", forbidden: "You cannot change this reply.", notFound: "This reply no longer exists.",
    deleteFailed: "Could not delete. Try again.",
  },
  "ms-MY": {
    button: "Balasan pantas", search: "Cari tajuk, pintasan atau teks", close: "Tutup", loading: "Sedang memuatkan", failed: "Balasan pantas tidak dapat dimuatkan.", retry: "Cuba lagi",
    empty: "Tiada balasan pantas tersedia", noMatch: "Tiada balasan pantas yang sepadan", manage: "Urus balasan pantas", count: "{n} balasan pantas. Gunakan kekunci anak panah untuk memilih, Enter untuk memasukkan, Esc untuk menutup.",
    tooLong: "Mesej akan melebihi 4,000 aksara. Pendekkan kotak mesej dahulu.",
    thisVariant: "Varian ini", thisProduct: "Produk ini", queue: "Baris gilir", general: "Umum", personal: "Peribadi", shared: "Dikongsi",
    variant: "Varian", product: "Produk", uses: "Digunakan {n} kali",
    save: "Simpan sebagai balasan pantas", saveTitle: "Simpan sebagai balasan pantas", title: "Tajuk", shortcut: "Pintasan (pilihan)",
    shortcutHelp: "Huruf kecil, nombor dan sempang, sehingga 32 aksara. Taip / dan pintasan dalam kotak mesej untuk mencarinya.",
    textHelp: "Sehingga 2,000 aksara. Pemegang tempat: {customer_name} nama pelanggan, {agent_name} nama ejen, {product_title} nama produk, {organization_name} nama organisasi.",
    language: "Bahasa teks ini", text: "Teks", texts: "Teks dalam setiap bahasa",
    textsHelp: "Isi sekurang-kurangnya satu bahasa, sehingga 2,000 aksara setiap satu. Pemegang tempat: {customer_name} nama pelanggan, {agent_name} nama ejen, {product_title} nama produk, {organization_name} nama organisasi.",
    owner: "Pemilik", personalOption: "Peribadi (hanya anda)", sharedOption: "Kongsi dengan organisasi",
    applies: "Digunakan untuk", wholeOrg: "Seluruh organisasi", thisQueue: "Baris gilir ini ({name})", thisProductOption: "Produk ini ({name})", thisVariantOption: "Varian ini ({name})",
    queueOption: "Baris gilir tertentu", productOption: "Produk tertentu", variantOption: "Varian produk tertentu", queueField: "Baris gilir", itemField: "ID produk", variantField: "ID varian",
    idHelp: "Masukkan ID produk dan ID varian platform tepat seperti yang dilaporkan oleh konteks perbualan (peka huruf besar-kecil).",
    submit: "Simpan", cancel: "Batal", delete: "Padam", deleteConfirm: "Padam balasan pantas ini? Tindakan ini tidak boleh dibuat asal.",
    stale: "Orang lain telah mengubah balasan ini. Versi terkini telah dimuatkan; buat perubahan anda sekali lagi dan simpan.", saved: "Disimpan", savedToast: "Disimpan sebagai balasan pantas", deleted: "Dipadam",
    synced: "Disegerakkan oleh platform; penyegerakan seterusnya menggantikan suntingan", readOnly: "Balasan dikongsi diselenggara oleh pentadbir. Anda boleh melihat dan menggunakannya.",
    newReply: "Balasan pantas baharu", select: "Pilih balasan pantas", selectHint: "Pilih balasan pantas untuk melihat atau menyuntingnya, atau cipta yang baharu.",
    articlesTab: "Artikel", repliesTab: "Balasan pantas", all: "Semua", ownerFilter: "Tapis mengikut pemilik", more: "Muat lagi", searchList: "Cari balasan pantas",
    titleRequired: "Masukkan tajuk.", titleInvalid: "Tajuk mestilah satu baris, sehingga 80 aksara.",
    shortcutInvalid: "Gunakan huruf kecil, nombor dan sempang, bermula dengan huruf atau nombor, sehingga 32 aksara.", shortcutTaken: "Pintasan ini sudah digunakan. Pilih yang lain.",
    textRequired: "Masukkan teks dalam sekurang-kurangnya satu bahasa.", textTooLong: "Setiap bahasa dibenarkan sehingga 2,000 aksara.",
    textBraces: "Tanda kurung kerinting hanya dibenarkan dalam {customer_name}, {agent_name}, {product_title} dan {organization_name}.", textChars: "Teks mengandungi aksara kawalan yang tidak disokong.",
    queueRequired: "Pilih baris gilir.", itemRequired: "Masukkan ID produk.", variantRequired: "Masukkan ID varian.", idInvalid: "Satu baris, sehingga 128 aksara.",
    queueMissing: "Baris gilir ini tidak wujud atau tidak tersedia.", saveFailed: "Tidak dapat disimpan. Semak medan dan cuba lagi.", forbidden: "Anda tidak boleh mengubah balasan ini.", notFound: "Balasan ini tidak lagi wujud.",
    deleteFailed: "Tidak dapat dipadam. Cuba lagi.",
  },
};
type Copy = typeof copy["zh-CN"];
type Key = keyof Copy;
const languageNames: Record<ReplyLocale, string> = { "zh-CN": "简体中文", "en-US": "English", "ms-MY": "Bahasa Melayu" };
const placeholders = /\{(customer_name|agent_name|product_title|organization_name)\}/g;
const shortcutPattern = /^[a-z0-9][a-z0-9-]{0,31}$/;
const unsafeText = /[\u0000-\u0008\u000b-\u001f\u007f-\u009f؜‎‏‪-‮⁦-⁩]/;
const length = (value: string) => Array.from(value).length;
/** The reply language for a conversation locale, as `quickReplyText` picks it. */
export function replyLocale(locale = ""): ReplyLocale {
  return locale.startsWith("zh") ? "zh-CN" : locale.startsWith("ms") ? "ms-MY" : "en-US";
}
/** Inserted text: the placeholders with a known value filled, the rest removed with their braces. */
export function insertedText(text: string, values: Parameters<typeof fillQuickReply>[1]) {
  return fillQuickReply(text, values).replace(placeholders, "");
}

/** The open conversation: where the picker writes and what "save as quick reply" offers as scope. */
export type ReplyTarget = Pick<InboxItem, "id" | "queue_id"> & Partial<Pick<InboxItem, "requester">>;
interface Options {
  language: HTMLSelectElement;
  /** The open conversation, if any. */
  conversation(): ReplyTarget | undefined;
  /** Whether the agent may write in the open conversation now. */
  canWrite(): boolean;
  organizationName(): string;
  /** The signed-in agent's display name, for {agent_name}. */
  agentName(): string;
  /**
   * The management tab's address: rows are links, and opening, filtering and
   * creating change the address, which comes back through `route`.
   */
  address: { link(place: ReplyPlace): string; go(place: ReplyPlace, replace?: boolean): void; tab(tab: KnowledgeTab): void };
}

export type KnowledgeTab = "articles" | "replies";
/** What the address holds for the Quick replies tab. */
export interface ReplyPlace { id?: string; create?: boolean; q?: string; owner?: "personal" | "shared" }

type Scope = "organization" | "queue" | "product" | "variant";
interface ReplyForm {
  form: HTMLFormElement;
  title: HTMLInputElement;
  shortcut: HTMLInputElement;
  texts: Partial<Record<ReplyLocale, HTMLTextAreaElement>>;
  language?: HTMLSelectElement;
  owner: HTMLFieldSetElement;
  shared: HTMLInputElement;
  personal: HTMLInputElement;
  applies: HTMLFieldSetElement;
  /** Management: the kind of scope and its fields. */
  scope?: HTMLSelectElement;
  queue?: HTMLSelectElement;
  /** Searches the queues for `queue`, one page at a time. */
  queuePicker?: SearchSelect;
  item?: HTMLInputElement;
  variant?: HTMLInputElement;
  /** Save dialog: the scopes this conversation offers. */
  choices?: HTMLElement;
  actions: HTMLElement;
  submit: HTMLButtonElement;
  cancel?: HTMLButtonElement;
  remove?: HTMLButtonElement;
  relabel(): void;
}

export function initQuickReplies(options: Options) {
  const { language } = options;
  const t = (key: Key, values: Record<string, string | number> = {}) =>
    ((copy[language.value as keyof typeof copy] ?? copy["zh-CN"])[key]).replace(/\{(n|name)\}/g, (match, name: string) => name in values ? String(values[name]) : match);
  const byID = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  /** The conversation the picker may write into. */
  const target = () => options.canWrite() ? options.conversation() : undefined;
  let client: SupportClient | undefined;
  let agent = false;
  let admin = false;
  const contexts = new Map<string, Promise<ConversationContext>>();

  function contextFor(room: string) {
    let found = contexts.get(room);
    if (!found && client) {
      found = client.conversationContext(room);
      found.catch(() => contexts.delete(room));
      contexts.set(room, found);
    }
    return found ?? Promise.reject(new Error("signed out"));
  }

  /** The label of where a reply applies; `forConversation` speaks of "this" variant or product. */
  function scopeLabel(reply: QuickReply, forConversation: boolean) {
    switch (reply.scope) {
      case "variant": return forConversation ? t("thisVariant") : t("variant") + " · " + reply.variant_id;
      case "product": return forConversation ? t("thisProduct") : t("product") + " · " + reply.item_id;
      case "queue": return reply.queue_name || t("queue");
      default: return t("general");
    }
  }
  function tag(text: string, kind = "") {
    const element = document.createElement("span");
    element.className = "tag" + (kind ? " " + kind : "");
    element.textContent = text;
    return element;
  }

  // ---------------------------------------------------------------- Picker
  const text = byID<HTMLTextAreaElement>("text");
  const composer = byID<HTMLFormElement>("composer");
  const openButton = byID<HTMLButtonElement>("qr-open");
  const picker = byID("qr-picker");
  const list = byID("qr-list");
  const state = byID("qr-picker-state");
  const search = byID<HTMLInputElement>("qr-search");
  const searchField = byID("qr-search-field");
  const closeButton = byID<HTMLButtonElement>("qr-picker-close");
  picker.tabIndex = -1;
  let mode: "slash" | "button" | undefined;
  let room = "";
  let loaded: QuickReply[] = [];
  let complete = false;
  let shown: QuickReply[] = [];
  let active = 0;
  let filter = "";
  let phase: "loading" | "error" | "ready" = "loading";
  /** The conversation whose ranked list is in `loaded`; empty until the first page arrives. */
  let loadedFor = "";
  let generation = 0;
  let searchTimer = 0;
  let selection: [number, number] = [0, 0];
  let slashDismissed = false;
  /** Replies inserted into the unsent message of a conversation; counted once it is sent. */
  let pending: { room: string; ids: Set<string> } | undefined;

  const matches = (reply: QuickReply, query: string) => {
    if (!query) return true;
    const needle = query.toLowerCase();
    return [reply.title, reply.shortcut ?? "", ...Object.values(reply.texts)].some(value => (value ?? "").toLowerCase().includes(needle));
  };
  const combobox = () => mode === "slash" ? text : search;

  async function load(query = "") {
    const session = client;
    const open = target();
    if (!session || !open) return;
    const request = ++generation;
    phase = "loading";
    drawList();
    void contextFor(open.id).catch(() => undefined);
    try {
      const page = await session.quickReplies({ conversation_id: open.id, q: query || undefined, limit: 100 });
      if (request !== generation || client !== session) return;
      if (!query) { loaded = page.items; complete = !page.next_cursor; loadedFor = open.id; }
      shown = query ? page.items : loaded.filter(reply => matches(reply, filter));
      phase = "ready";
    } catch {
      if (request !== generation) return;
      phase = "error";
    }
    active = 0;
    drawList();
    // The first page was not everything: a filter typed meanwhile goes to the server.
    if (!query && phase === "ready" && filter && !complete) setFilter(filter);
  }

  function setFilter(query: string) {
    filter = query.trim();
    window.clearTimeout(searchTimer);
    // Until the ranked list arrives, the filter waits and is applied to it.
    if (loadedFor !== room) return;
    if (!filter || complete) {
      shown = loaded.filter(reply => matches(reply, filter));
      phase = "ready";
      active = 0;
      drawList();
      return;
    }
    // More replies than one page: ask the server, which searches every visible reply.
    searchTimer = window.setTimeout(() => void load(filter), 200);
  }

  function drawList() {
    list.replaceChildren(...(phase === "ready" ? shown : []).map((reply, index) => {
      const option = document.createElement("li");
      option.id = "qr-option-" + index;
      option.setAttribute("role", "option");
      option.setAttribute("aria-selected", String(index === active));
      option.className = "qr-option";
      const top = document.createElement("span");
      top.className = "qr-option-top";
      const title = document.createElement("strong");
      title.textContent = reply.title;
      const badges = document.createElement("span");
      badges.className = "qr-badges";
      badges.append(tag(scopeLabel(reply, true), "tag-scope tag-" + reply.scope));
      if (!reply.shared) badges.append(tag(t("personal"), "tag-personal"));
      top.append(title, badges);
      option.append(top);
      if (reply.shortcut) {
        const shortcut = document.createElement("small");
        shortcut.className = "qr-shortcut";
        shortcut.textContent = "/" + reply.shortcut;
        option.append(shortcut);
      }
      const preview = document.createElement("span");
      preview.className = "qr-preview";
      preview.textContent = quickReplyText(reply, language.value);
      option.append(preview);
      // Keep focus in the message box or the search field while choosing with a pointer.
      option.addEventListener("pointerdown", event => event.preventDefault());
      option.addEventListener("click", () => void insert(reply));
      option.addEventListener("pointermove", () => { if (active !== index) { active = index; markActive(); } });
      return option;
    }));
    state.replaceChildren();
    if (phase === "loading") state.append(statusLine(t("loading"), "qr-loading"));
    else if (phase === "error") {
      const retry = document.createElement("button");
      retry.type = "button";
      retry.className = "link";
      retry.textContent = t("retry");
      retry.onclick = () => { void load(loadedFor === room ? filter : ""); combobox().focus(); };
      state.append(statusLine(t("failed")), retry);
    } else if (!shown.length) {
      state.append(statusLine(filter ? t("noMatch") : t("empty")));
      if (!filter && admin) {
        const manage = document.createElement("button");
        manage.type = "button";
        manage.className = "link";
        manage.textContent = t("manage");
        manage.onclick = () => { close(false); openManagement(); };
        state.append(manage);
      }
    } else state.append(Object.assign(document.createElement("span"), { className: "sr-only", textContent: t("count", { n: shown.length }) }));
    markActive();
  }
  function statusLine(message: string, className = "") {
    const line = document.createElement("p");
    line.textContent = message;
    if (className) line.className = className;
    return line;
  }
  function markActive() {
    const options = Array.from(list.children) as HTMLElement[];
    options.forEach((option, index) => option.setAttribute("aria-selected", String(index === active)));
    const target = combobox();
    const chosen = options[active];
    if (chosen) {
      target.setAttribute("aria-activedescendant", chosen.id);
      chosen.scrollIntoView({ block: "nearest" });
    } else target.removeAttribute("aria-activedescendant");
  }

  function open(next: "slash" | "button") {
    const conversation = target();
    if (!client || !agent || !conversation) return;
    mode = next;
    picker.hidden = false;
    picker.dataset.mode = next;
    searchField.hidden = next === "slash";
    openButton.setAttribute("aria-expanded", "true");
    for (const element of [text, search]) {
      element.removeAttribute("aria-activedescendant");
    }
    if (next === "slash") {
      text.setAttribute("aria-controls", "qr-list");
      text.setAttribute("aria-expanded", "true");
      text.setAttribute("aria-autocomplete", "list");
    } else {
      selection = [text.selectionStart ?? text.value.length, text.selectionEnd ?? text.value.length];
      search.value = "";
      filter = "";
      search.focus();
    }
    // Each opening ranks afresh: counts and replies change while agents work.
    room = conversation.id;
    loadedFor = "";
    loaded = [];
    shown = [];
    void load();
  }

  function close(restoreFocus: boolean) {
    if (!mode) return;
    const was = mode;
    mode = undefined;
    generation++;
    window.clearTimeout(searchTimer);
    picker.hidden = true;
    openButton.setAttribute("aria-expanded", "false");
    for (const name of ["aria-controls", "aria-expanded", "aria-autocomplete", "aria-activedescendant"]) text.removeAttribute(name);
    search.removeAttribute("aria-activedescendant");
    if (restoreFocus || (was === "button" && picker.contains(document.activeElement))) {
      text.focus();
      if (was === "button") text.setSelectionRange(selection[0], selection[1]);
    }
  }

  async function insert(reply: QuickReply) {
    const conversation = target();
    if (!conversation || !mode) return;
    const context = await contextFor(conversation.id).catch(() => undefined);
    if (!mode || target()?.id !== conversation.id) return;
    const item = context?.item;
    const product = item && (!item.type || item.type === "product") ? item.title : undefined;
    const body = insertedText(quickReplyText(reply, context?.locale || language.value), {
      customer_name: context?.requester?.name || conversation.requester?.name,
      product_title: product,
      agent_name: options.agentName(),
      organization_name: options.organizationName(),
    });
    let [start, end] = mode === "slash" ? [0, text.value.length] : selection;
    if (mode === "slash") {
      // Only the "/query" at the start is replaced.
      const token = /^\/\S*/.exec(text.value)?.[0] ?? "";
      [start, end] = [0, token.length];
    }
    const next = text.value.slice(0, start) + body + text.value.slice(end);
    if (next.length > text.maxLength) {
      state.replaceChildren(statusLine(t("tooLong"), "qr-error"));
      return;
    }
    text.value = next;
    const caret = start + body.length;
    pending = pending?.room === conversation.id ? pending : { room: conversation.id, ids: new Set() };
    pending.ids.add(reply.id);
    close(false);
    text.focus();
    text.setSelectionRange(caret, caret);
    text.dispatchEvent(new Event("input", { bubbles: true }));
  }

  /** Arrow keys, Enter and Escape for the open picker; true when handled. */
  function navigate(event: KeyboardEvent) {
    if (!mode) return false;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      if (!shown.length || phase !== "ready") return mode === "button";
      active = (active + (event.key === "ArrowDown" ? 1 : -1) + shown.length) % shown.length;
      markActive();
      return true;
    }
    if (event.key === "Enter" && !event.shiftKey && !event.isComposing && event.keyCode !== 229) {
      if (phase === "ready" && shown[active]) { void insert(shown[active]); return true; }
      // While loading (or in the search field) Enter must not send "/query".
      return phase === "loading" || mode === "button";
    }
    if (event.key === "Escape") {
      if (mode === "slash") slashDismissed = true;
      close(true);
      return true;
    }
    if (event.key === "Tab" && mode === "slash") close(false);
    return false;
  }
  // Capture on the form runs before the message box's own Enter-to-send handler.
  composer.addEventListener("keydown", event => {
    if (event.target !== text && event.target !== search) return;
    if (navigate(event)) { event.preventDefault(); event.stopPropagation(); }
  }, true);
  text.addEventListener("input", () => {
    if (!text.value) { pending = undefined; slashDismissed = false; }
    if (!client || !agent) return;
    const slash = /^\/(\S{0,100})$/.exec(text.value);
    if (!slash) {
      if (mode === "slash") close(false);
      if (!text.value.startsWith("/")) slashDismissed = false;
      return;
    }
    if (slashDismissed || mode === "button") return;
    if (mode !== "slash") { filter = slash[1]; open("slash"); }
    setFilter(slash[1]);
  });
  search.addEventListener("input", () => setFilter(search.value));
  openButton.onclick = () => { if (mode === "button") close(true); else { close(false); open("button"); } };
  closeButton.onclick = () => close(true);
  composer.addEventListener("focusout", event => {
    if (!mode) return;
    const next = event.relatedTarget as Node | null;
    if (next && (picker.contains(next) || (mode === "slash" && next === text) || next === openButton)) return;
    close(false);
  });
  composer.addEventListener("reset", () => { close(false); slashDismissed = false; });

  // ------------------------------------------------- Shared reply form parts
  let formCount = 0;
  function field(form: HTMLElement, labelKey: Key, control: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement, helpKey?: Key) {
    const id = "qrf-" + (++formCount);
    const wrap = document.createElement("div");
    wrap.className = "qr-field";
    const label = document.createElement("label");
    label.htmlFor = control.id = id;
    label.dataset.key = labelKey;
    const describedBy: string[] = [];
    wrap.append(label, control);
    if (helpKey) {
      const help = document.createElement("small");
      help.id = id + "-help";
      help.className = "qr-help";
      help.dataset.key = helpKey;
      describedBy.push(help.id);
      wrap.append(help);
    }
    const error = document.createElement("p");
    error.id = id + "-error";
    error.className = "field-error";
    error.hidden = true;
    describedBy.push(error.id);
    wrap.append(error);
    control.setAttribute("aria-describedby", describedBy.join(" "));
    form.append(wrap);
    return wrap;
  }
  function fieldError(control: HTMLElement, message = "") {
    const holder = control.closest(".qr-field, fieldset")!;
    const error = holder.querySelector<HTMLElement>(":scope > .field-error")!;
    error.textContent = message;
    error.hidden = !message;
    if (control instanceof HTMLFieldSetElement) control.toggleAttribute("data-invalid", !!message);
    else if (message) control.setAttribute("aria-invalid", "true");
    else control.removeAttribute("aria-invalid");
  }
  function clearErrors(reply: ReplyForm) {
    reply.form.querySelectorAll<HTMLElement>(".field-error").forEach(error => { error.textContent = ""; error.hidden = true; });
    reply.form.querySelectorAll("[aria-invalid]").forEach(control => control.removeAttribute("aria-invalid"));
    formError(reply.form, "");
  }
  function radio(name: string, value: string, labelKey: Key) {
    const label = document.createElement("label");
    label.className = "qr-choice";
    const input = document.createElement("input");
    input.type = "radio";
    input.name = name;
    input.value = value;
    const span = document.createElement("span");
    span.dataset.key = labelKey;
    label.append(input, span);
    return { label, input, span };
  }
  function fieldset(legendKey: Key) {
    const set = document.createElement("fieldset");
    set.className = "qr-fieldset";
    const legend = document.createElement("legend");
    legend.dataset.key = legendKey;
    const error = document.createElement("p");
    error.className = "field-error";
    error.hidden = true;
    set.append(legend, error);
    return set;
  }

  function buildForm(form: HTMLFormElement, kind: "save" | "manage"): ReplyForm {
    form.replaceChildren();
    if (kind === "save") {
      const heading = document.createElement("h2");
      heading.id = "qr-save-title";
      heading.dataset.key = "saveTitle";
      form.append(heading);
    }
    const title = Object.assign(document.createElement("input"), { maxLength: 80, required: true, autocomplete: "off" });
    field(form, "title", title);
    const shortcut = Object.assign(document.createElement("input"), { maxLength: 32, autocomplete: "off", spellcheck: false });
    shortcut.setAttribute("autocapitalize", "none");
    shortcut.pattern = "[a-z0-9][a-z0-9\\-]{0,31}";
    field(form, "shortcut", shortcut, "shortcutHelp");
    const texts: ReplyForm["texts"] = {};
    let languageSelect: HTMLSelectElement | undefined;
    if (kind === "save") {
      languageSelect = document.createElement("select");
      for (const code of replyLocales) languageSelect.append(new Option(languageNames[code], code));
      field(form, "language", languageSelect);
      const body = Object.assign(document.createElement("textarea"), { rows: 5, maxLength: 2000 });
      field(form, "text", body, "textHelp");
      for (const code of replyLocales) texts[code] = body;
    } else {
      const set = fieldset("texts");
      set.classList.add("qr-texts");
      const help = document.createElement("small");
      help.className = "qr-help";
      help.dataset.key = "textsHelp";
      help.id = "qrf-texts-help";
      set.setAttribute("aria-describedby", help.id);
      set.append(help);
      for (const code of replyLocales) {
        const area = Object.assign(document.createElement("textarea"), { rows: 4, maxLength: 2000 });
        area.lang = code;
        const wrap = field(form, "text", area);
        const label = wrap.querySelector("label")!;
        delete label.dataset.key;
        label.textContent = languageNames[code];
        label.lang = code;
        set.append(wrap);
        texts[code] = area;
      }
      form.append(set);
    }
    const owner = fieldset("owner");
    const personal = radio("owner-" + kind, "personal", "personalOption");
    const shared = radio("owner-" + kind, "shared", "sharedOption");
    personal.input.checked = true;
    owner.append(personal.label, shared.label);
    form.append(owner);
    const applies = fieldset("applies");
    form.append(applies);
    const reply: ReplyForm = {
      form, title, shortcut, texts, language: languageSelect, owner, shared: shared.input, personal: personal.input, applies,
      actions: document.createElement("div"), submit: document.createElement("button"),
      relabel() {
        form.querySelectorAll<HTMLElement>("[data-key]").forEach(element => { element.textContent = t(element.dataset.key as Key); });
        reply.submit.textContent = t("submit");
        if (reply.cancel) reply.cancel.textContent = t("cancel");
        if (reply.remove) reply.remove.textContent = t("delete");
        reply.queuePicker?.relabel();
      },
    };
    if (kind === "save") {
      reply.choices = document.createElement("div");
      reply.choices.className = "qr-choices";
      applies.append(reply.choices);
    } else {
      const scope = document.createElement("select");
      for (const [value, key] of [["organization", "wholeOrg"], ["queue", "queueOption"], ["product", "productOption"], ["variant", "variantOption"]] as const) {
        const option = new Option("", value);
        option.dataset.key = key;
        scope.append(option);
      }
      const queue = document.createElement("select");
      const item = Object.assign(document.createElement("input"), { maxLength: 128, autocomplete: "off", spellcheck: false });
      const variant = Object.assign(document.createElement("input"), { maxLength: 128, autocomplete: "off", spellcheck: false });
      const scopeWrap = document.createElement("div");
      scopeWrap.className = "qr-scope";
      // The kind select repeats the legend for assistive technology; the fields below carry their own labels.
      field(scopeWrap, "applies", scope).querySelector("label")!.classList.add("sr-only");
      field(scopeWrap, "queueField", queue).dataset.scope = "queue";
      field(scopeWrap, "itemField", item, "idHelp").dataset.scope = "product variant";
      field(scopeWrap, "variantField", variant).dataset.scope = "variant";
      applies.append(scopeWrap);
      const queuePicker = searchSelect(queue, { load: queueChoices(() => client), text: () => pickerText(language.value, "queue") });
      Object.assign(reply, { scope, queue, queuePicker, item, variant });
      scope.addEventListener("change", () => showScopeFields(reply));
    }
    const actions = reply.actions;
    actions.className = "dialog-actions qr-actions";
    reply.submit.type = "submit";
    actions.append(reply.submit);
    if (kind === "save") {
      reply.cancel = Object.assign(document.createElement("button"), { type: "button", className: "outline" });
      actions.append(reply.cancel);
    } else {
      reply.remove = Object.assign(document.createElement("button"), { type: "button", className: "outline danger-outline" });
      actions.append(reply.remove);
    }
    form.append(actions);
    for (const input of [personal.input, shared.input]) input.addEventListener("change", () => showOwner(reply));
    return reply;
  }
  function showOwner(reply: ReplyForm) {
    // Save dialog: a personal reply applies everywhere; a shared one chooses where.
    if (reply.choices) reply.applies.hidden = !reply.shared.checked;
  }
  function showScopeFields(reply: ReplyForm) {
    const kind = reply.scope?.value ?? "organization";
    reply.applies.querySelectorAll<HTMLElement>("[data-scope]").forEach(wrap => {
      wrap.hidden = !wrap.dataset.scope!.split(" ").includes(kind);
    });
  }

  /** Checks what the server would refuse, so most mistakes show under their field. */
  function validate(reply: ReplyForm): boolean {
    clearErrors(reply);
    let first: HTMLElement | undefined;
    const fail = (control: HTMLElement, key: Key) => { fieldError(control, t(key)); first ??= control; };
    const title = reply.title.value.trim();
    if (!title) fail(reply.title, "titleRequired");
    else if (length(title) > 80 || /[\r\n]/.test(title) || unsafeText.test(title)) fail(reply.title, "titleInvalid");
    const shortcut = reply.shortcut.value.trim();
    if (shortcut && !shortcutPattern.test(shortcut)) fail(reply.shortcut, "shortcutInvalid");
    const areas = Array.from(new Set(Object.values(reply.texts)));
    let any = false;
    for (const area of areas) {
      const value = area.value.trim();
      any ||= !!value;
      if (length(value) > 2000) fail(area, "textTooLong");
      else if (unsafeText.test(value.replace(/\r\n/g, "\n"))) fail(area, "textChars");
      else if (/[{}]/.test(value.replace(placeholders, ""))) fail(area, "textBraces");
    }
    if (!any) fail(areas[0], "textRequired");
    if (reply.scope) {
      const kind = reply.scope.value as Scope;
      const id = (input: HTMLInputElement, key: Key) => {
        const value = input.value.trim();
        if (!value) fail(input, key);
        else if (length(value) > 128 || unsafeText.test(value) || /[\r\n]/.test(value)) fail(input, "idInvalid");
      };
      if (kind === "queue" && !reply.queue!.value) fail(reply.queuePicker!.input, "queueRequired");
      if (kind === "product" || kind === "variant") id(reply.item!, "itemRequired");
      if (kind === "variant") id(reply.variant!, "variantRequired");
    }
    first?.focus();
    return !first;
  }
  /** Places a refused save under the field it concerns, or under the form. */
  function apiError(reply: ReplyForm, cause: unknown) {
    const status = cause instanceof APIError ? cause.status : 0;
    if (status === 409) { fieldError(reply.shortcut, t("shortcutTaken")); reply.shortcut.focus(); return; }
    if (status === 404 && reply.scope?.value === "queue") { fieldError(reply.queuePicker!.input, t("queueMissing")); reply.queuePicker!.input.focus(); return; }
    if (status === 404 && reply.choices) { fieldError(reply.applies, t("queueMissing")); return; }
    formError(reply.form, t(status === 403 ? "forbidden" : status === 404 ? "notFound" : "saveFailed"));
  }
  function scopeFields(reply: ReplyForm): Pick<QuickReplyInput, "queue_id" | "item_id" | "variant_id"> {
    if (reply.choices) {
      if (!reply.shared.checked) return {};
      const chosen = reply.choices.querySelector<HTMLInputElement>("input:checked");
      return chosen?.value ? JSON.parse(chosen.value) as Pick<QuickReplyInput, "queue_id" | "item_id" | "variant_id"> : {};
    }
    const kind = reply.scope!.value as Scope;
    return {
      queue_id: kind === "queue" ? reply.queue!.value : "",
      item_id: kind === "product" || kind === "variant" ? reply.item!.value.trim() : "",
      variant_id: kind === "variant" ? reply.variant!.value.trim() : "",
    };
  }
  function textsOf(reply: ReplyForm): QuickReplyTexts {
    if (reply.language) return { [reply.language.value as ReplyLocale]: reply.texts["zh-CN"]!.value.trim() };
    const texts: QuickReplyTexts = {};
    for (const code of replyLocales) {
      const value = reply.texts[code]!.value.trim();
      if (value) texts[code] = value;
    }
    return texts;
  }

  // ---------------------------------------------------- Save from a message
  const saveDialog = byID<HTMLDialogElement>("qr-save-dialog");
  const saveForm = buildForm(byID<HTMLFormElement>("qr-save-form"), "save");
  let saveRoom = "";
  let saveOpener: HTMLElement | undefined;
  let saving = false;
  saveForm.cancel!.onclick = () => saveDialog.close();
  saveDialog.addEventListener("close", () => { saveOpener?.isConnected ? saveOpener.focus() : text.focus(); saveOpener = undefined; });

  async function openSave(body: string, opener: HTMLElement) {
    const conversation = options.conversation();
    if (!client || !conversation) return;
    saveOpener = opener;
    saveRoom = conversation.id;
    clearErrors(saveForm);
    saveForm.title.value = "";
    saveForm.shortcut.value = "";
    saveForm.texts["zh-CN"]!.value = body.slice(0, 2000);
    saveForm.personal.checked = true;
    saveForm.owner.hidden = !admin;
    saveForm.language!.value = replyLocale(language.value);
    saveForm.choices!.replaceChildren();
    showOwner(saveForm);
    saveForm.relabel();
    saveDialog.showModal();
    saveForm.title.focus();
    const active = client;
    const context = await contextFor(conversation.id).catch(() => undefined);
    if (client !== active || saveRoom !== conversation.id || !saveDialog.open) return;
    if (context?.locale) saveForm.language!.value = replyLocale(context.locale);
    // Scopes from the conversation, most specific last; the most specific is preselected.
    const choices: [Key, string, Pick<QuickReplyInput, "queue_id" | "item_id" | "variant_id">][] = [["wholeOrg", "", {}]];
    if (conversation.queue_id) choices.push(["thisQueue", context?.queue_name || conversation.queue_id, { queue_id: conversation.queue_id }]);
    const item = context?.item;
    if (item?.id && (!item.type || item.type === "product")) {
      choices.push(["thisProductOption", item.title || item.id, { item_id: item.id }]);
      if (item.variant_id) choices.push(["thisVariantOption", item.variant || item.variant_id, { item_id: item.id, variant_id: item.variant_id }]);
    }
    saveForm.choices!.replaceChildren(...choices.map(([key, name, scope], index) => {
      const choice = radio("qr-save-scope", Object.keys(scope).length ? JSON.stringify(scope) : "", key);
      choice.input.checked = index === choices.length - 1;
      choice.span.dataset.name = name;
      return choice.label;
    }));
    relabelChoices();
  }
  function relabelChoices() {
    saveForm.choices?.querySelectorAll<HTMLElement>("[data-key]").forEach(span => {
      span.textContent = t(span.dataset.key as Key, { name: span.dataset.name ?? "" });
    });
  }
  saveForm.form.addEventListener("submit", async event => {
    event.preventDefault();
    const active = client;
    if (!active || saving || !validate(saveForm)) return;
    saving = true;
    saveForm.submit.disabled = true;
    try {
      await active.createQuickReply({
        shared: admin && saveForm.shared.checked, title: saveForm.title.value.trim(),
        shortcut: saveForm.shortcut.value.trim() || undefined, texts: textsOf(saveForm), ...scopeFields(saveForm),
      });
      saveDialog.close();
      toast(t("savedToast"));
      manageStale = true;
      if (!picker.hidden) loaded = [];
    } catch (cause) {
      apiError(saveForm, cause);
    } finally {
      saving = false;
      saveForm.submit.disabled = false;
    }
  });

  const toastBox = document.createElement("p");
  toastBox.className = "qr-toast";
  toastBox.setAttribute("role", "status");
  toastBox.hidden = true;
  document.body.append(toastBox);
  let toastTimer = 0;
  function toast(message: string) {
    toastBox.textContent = message;
    toastBox.hidden = false;
    window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => { toastBox.hidden = true; }, 4000);
  }

  /** The action on an agent's own sent text message. */
  function saveAction(body: string) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "icon-button ghost bubble-action";
    button.title = t("save");
    button.innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 4h12v16l-6-4.5L6 20z"/><path d="M12 7.5v5M9.5 10h5"/></svg>';
    button.append(Object.assign(document.createElement("span"), { className: "sr-only", textContent: t("save") }));
    button.onclick = () => void openSave(body, button);
    return button;
  }

  // ------------------------------------------------------- Management tab
  const view = byID("knowledge-view");
  const tabList = byID("knowledge-tabs");
  const manageList = byID("qrm-results");
  const manageStatus = byID("qrm-status");
  const manageMore = byID<HTMLButtonElement>("qrm-more");
  const manageQuery = byID<HTMLInputElement>("qrm-query");
  const ownerGroup = byID("qrm-owner");
  const heading = byID("qrm-heading");
  const headingState = byID("qrm-state");
  const notice = byID("qrm-notice");
  const newButton = byID<HTMLButtonElement>("qrm-new");
  const editor = buildForm(byID<HTMLFormElement>("qrm-editor"), "manage");
  const deleteDialog = byID<HTMLDialogElement>("qr-delete-dialog");
  let manageEntries: QuickReply[] = [];
  let manageCursor = "";
  let manageQueryValue = "";
  let manageOwner: "" | "personal" | "shared" = "";
  let manageLoaded = false;
  let manageStale = false;
  let manageGeneration = 0;
  let selected: QuickReply | undefined;
  let creating = false;
  let busy = false;
  let tab: "articles" | "replies" = "articles";

  /** Shows a tab; the Quick replies list loads through `route`. */
  function selectTab(next: KnowledgeTab) {
    tab = next;
    view.dataset.tab = next;
    const chosen = tabList.querySelector<HTMLElement>(`[data-knowledge-tab="${next}"]`)!;
    markTab(tabList, chosen);
    tabList.querySelectorAll<HTMLElement>("[role=tab]").forEach(button => {
      byID(button.getAttribute("aria-controls")!).hidden = button !== chosen;
    });
    renderManage();
  }
  initTabs(tabList, chosen => options.address.tab(chosen.dataset.knowledgeTab as KnowledgeTab));
  /** The address of what the tab shows now. */
  const place = (): ReplyPlace => ({ id: selected?.id ?? (creating ? undefined : missing || undefined), create: creating || undefined,
    q: manageQueryValue || undefined, owner: manageOwner || undefined });
  /** A reply the address named that the server did not return. */
  let missing = "";
  let opening = 0;
  /** Opens the reply the address names, from the list when it is there. */
  async function openByID(id: string) {
    const listed = manageEntries.find(reply => reply.id === id);
    if (listed) { missing = ""; openReply(listed); return; }
    const active = client;
    if (!active) return;
    const request = ++opening;
    try {
      const reply = await active.quickReply(id);
      if (request !== opening || client !== active) return;
      missing = "";
      openReply(reply);
    } catch (cause) {
      if (request !== opening || client !== active) return;
      openReply(undefined, false);
      missing = id;
      notice.textContent = t(cause instanceof APIError && (cause.status === 404 || cause.status === 403) ? "notFound" : "failed");
    }
  }

  async function manageSearch(append: boolean) {
    const active = client;
    if (!active) return;
    const request = ++manageGeneration;
    if (!append) manageStatus.textContent = t("loading");
    manageMore.disabled = true;
    try {
      const page = await active.quickReplies({ q: manageQueryValue || undefined, owner: manageOwner || undefined, cursor: append ? manageCursor : undefined, limit: 30 });
      if (request !== manageGeneration || client !== active) return;
      manageEntries = append ? [...manageEntries, ...page.items] : page.items;
      manageCursor = page.next_cursor ?? "";
      manageLoaded = true;
      manageStale = false;
      manageStatus.textContent = manageEntries.length ? "" : manageQueryValue ? t("noMatch") : t("empty");
    } catch {
      if (request !== manageGeneration) return;
      manageStatus.textContent = t("failed");
    } finally {
      if (request === manageGeneration) { manageMore.disabled = false; drawManage(); }
    }
  }

  function drawManage() {
    manageMore.hidden = !manageCursor;
    manageMore.textContent = t("more");
    manageList.replaceChildren(...manageEntries.map(reply => {
      const entry = document.createElement("li");
      const button = document.createElement("a");
      button.className = "item qr-item";
      button.href = options.address.link({ ...place(), id: reply.id, create: undefined });
      if (reply.id === selected?.id) button.setAttribute("aria-current", "page");
      const top = document.createElement("span");
      top.className = "item-top";
      const title = document.createElement("strong");
      title.textContent = reply.title;
      top.append(title, tag(reply.shared ? t("shared") : t("personal"), reply.shared ? "" : "tag-personal"));
      const meta = document.createElement("small");
      meta.className = "item-meta qr-meta";
      if (reply.shortcut) meta.append(Object.assign(document.createElement("span"), { className: "qr-shortcut", textContent: "/" + reply.shortcut }));
      meta.append(tag(scopeLabel(reply, false), "tag-scope tag-" + reply.scope));
      meta.append(Object.assign(document.createElement("span"), { textContent: t("uses", { n: reply.use_count.toLocaleString(language.value) }) }));
      button.append(top, meta);
      entry.append(button);
      return entry;
    }));
  }

  function setOwnerFilter(value: typeof manageOwner) {
    manageOwner = value;
    ownerGroup.querySelectorAll<HTMLButtonElement>("[data-owner]").forEach(button => button.setAttribute("aria-pressed", String(button.dataset.owner === value)));
  }
  ownerGroup.addEventListener("click", event => {
    const button = (event.target as HTMLElement).closest<HTMLButtonElement>("[data-owner]");
    if (!button) return;
    options.address.go({ ...place(), owner: (button.dataset.owner || undefined) as ReplyPlace["owner"] });
  });
  byID<HTMLFormElement>("qrm-search-form").addEventListener("submit", event => {
    event.preventDefault();
    options.address.go({ ...place(), q: manageQuery.value.trim() || undefined });
  });
  manageQuery.addEventListener("input", () => {
    if (!manageQuery.value && manageQueryValue) options.address.go({ ...place(), q: undefined }, true);
  });
  manageMore.onclick = () => void manageSearch(true);
  newButton.onclick = () => { options.address.go({ ...place(), id: undefined, create: true }); editor.title.focus(); };

  function fillEditor(reply?: QuickReply) {
    clearErrors(editor);
    editor.title.value = reply?.title ?? "";
    editor.shortcut.value = reply?.shortcut ?? "";
    for (const code of replyLocales) editor.texts[code]!.value = reply?.texts[code] ?? "";
    editor.shared.checked = !!reply?.shared;
    editor.personal.checked = !reply?.shared;
    const kind: Scope = reply?.scope ?? "organization";
    editor.scope!.value = kind;
    editor.queuePicker!.set(reply?.queue_id ? { value: reply.queue_id, label: reply.queue_name || reply.queue_id } : undefined);
    editor.item!.value = reply?.item_id ?? "";
    editor.variant!.value = reply?.variant_id ?? "";
    showScopeFields(editor);
  }
  function openReply(reply?: QuickReply, create = !reply) {
    selected = reply;
    creating = create;
    notice.textContent = "";
    fillEditor(reply);
    drawManage();
    renderManage();
  }

  function renderManage() {
    newButton.hidden = !client;
    const label = t("newReply");
    newButton.title = label;
    newButton.querySelector(".sr-only")!.textContent = label;
    const open = creating || !!selected;
    editor.form.hidden = !open;
    const editable = creating || !!selected?.editable;
    editor.form.querySelectorAll<HTMLElement>("input, textarea, select").forEach(control => {
      (control as HTMLInputElement).disabled = !editable || busy;
    });
    // The owner is chosen once, when the reply is created, and only administrators may share.
    editor.owner.hidden = !creating || !admin;
    editor.actions.hidden = !editable;
    editor.submit.disabled = busy;
    editor.remove!.hidden = creating;
    editor.remove!.disabled = busy;
    heading.textContent = creating ? t("newReply") : selected ? selected.title : t("select");
    const facts: string[] = [];
    if (selected) facts.push(selected.shared ? t("shared") : t("personal"), scopeLabel(selected, false));
    headingState.textContent = selected ? facts.join(" · ") : creating ? "" : t("selectHint");
    const notes: string[] = [];
    if (selected?.external_key) notes.push(t("synced"));
    if (selected && !selected.editable) notes.push(t("readOnly"));
    let note = editor.form.querySelector<HTMLElement>(".qr-note");
    if (!notes.length) note?.remove();
    else {
      if (!note) {
        note = document.createElement("p");
        note.className = "qr-note";
        editor.form.prepend(note);
      }
      note.textContent = notes.join(" ");
    }
  }

  editor.form.addEventListener("input", () => { if (notice.textContent) notice.textContent = ""; });
  editor.form.addEventListener("submit", async event => {
    event.preventDefault();
    const active = client;
    if (!active || busy || !validate(editor)) return;
    busy = true;
    renderManage();
    const before = selected;
    try {
      let saved: QuickReply;
      if (creating || !before) {
        saved = await active.createQuickReply({
          shared: admin && editor.shared.checked, title: editor.title.value.trim(),
          shortcut: editor.shortcut.value.trim() || undefined, texts: textsOf(editor),
          ...Object.fromEntries(Object.entries(scopeFields(editor)).filter(([, value]) => value)),
        });
      } else {
        const change: QuickReplyChange = { title: editor.title.value.trim(), shortcut: editor.shortcut.value.trim(), texts: textsOf(editor), ...scopeFields(editor) };
        saved = await active.updateQuickReply(before, change);
      }
      if (client !== active) return;
      const created = creating || !before;
      selected = saved;
      creating = false;
      fillEditor(saved);
      notice.textContent = t("saved");
      // A new reply gets its own address once saved.
      if (created) options.address.go({ ...place(), id: saved.id, create: undefined }, true);
      await manageSearch(false);
    } catch (cause) {
      if (client !== active) return;
      if (cause instanceof APIError && cause.status === 409 && before && !creating) {
        // A stale revision and a taken shortcut both answer 409; the current copy tells them apart.
        const fresh = await active.quickReply(before.id).catch(() => undefined);
        if (fresh && fresh.revision !== before.revision) {
          selected = fresh;
          fillEditor(fresh);
          notice.textContent = t("stale");
          void manageSearch(false);
        } else apiError(editor, cause);
      } else if (cause instanceof APIError && cause.status === 404 && before && !creating && editor.scope!.value !== "queue") {
        selected = undefined;
        notice.textContent = t("notFound");
        void manageSearch(false);
      } else apiError(editor, cause);
    } finally {
      busy = false;
      renderManage();
    }
  });
  editor.remove!.onclick = () => {
    if (!selected) return;
    byID("qr-delete-text").textContent = t("deleteConfirm");
    byID("qr-delete-confirm").textContent = t("delete");
    byID("qr-delete-cancel").textContent = t("cancel");
    deleteDialog.returnValue = "";
    deleteDialog.showModal();
  };
  deleteDialog.addEventListener("close", async () => {
    const reply = selected;
    const active = client;
    if (deleteDialog.returnValue !== "delete" || !reply || !active) { editor.remove!.focus(); return; }
    busy = true;
    renderManage();
    try {
      await active.deleteQuickReply(reply.id);
      selected = undefined;
      options.address.go({ ...place(), id: undefined }, true);
      notice.textContent = t("deleted");
      await manageSearch(false);
      newButton.focus();
    } catch (cause) {
      if (cause instanceof APIError && cause.status === 404) {
        selected = undefined;
        notice.textContent = t("notFound");
        void manageSearch(false);
      } else formError(editor.form, t(cause instanceof APIError && cause.status === 403 ? "forbidden" : "deleteFailed"));
    } finally {
      busy = false;
      renderManage();
    }
  });

  function openManagement() {
    options.address.tab("replies");
    tabList.querySelector<HTMLElement>('[data-knowledge-tab="replies"]')!.focus();
  }

  function relabel() {
    const label = t("button");
    openButton.title = label;
    openButton.querySelector(".sr-only")!.textContent = label;
    byID("qr-picker-title").textContent = label;
    closeButton.title = t("close");
    closeButton.querySelector(".sr-only")!.textContent = t("close");
    search.placeholder = t("search");
    search.setAttribute("aria-label", t("search"));
    byID("knowledge-tab-articles").textContent = t("articlesTab");
    byID("knowledge-tab-replies").textContent = t("repliesTab");
    byID("qrm-query-label").textContent = t("searchList");
    manageQuery.placeholder = t("searchList");
    ownerGroup.setAttribute("aria-label", t("ownerFilter"));
    const ownerKeys = { "": "all", personal: "personal", shared: "shared" } as const;
    ownerGroup.querySelectorAll<HTMLElement>("[data-owner]").forEach(button => { button.textContent = t(ownerKeys[button.dataset.owner as keyof typeof ownerKeys]); });
    saveForm.relabel();
    relabelChoices();
    editor.relabel();
    if (mode) drawList();
    if (manageLoaded) {
      if (manageStatus.textContent) manageStatus.textContent = manageEntries.length ? "" : manageQueryValue ? t("noMatch") : t("empty");
      drawManage();
    }
    renderManage();
  }
  language.addEventListener("change", relabel);
  relabel();
  selectTab("articles");
  setOwnerFilter("");

  return {
    saveAction,
    /** Shows the ⚡ button to agents who can write, and follows the open conversation. */
    render() {
      const current = target()?.id ?? "";
      openButton.hidden = !agent || !client || !current;
      if (mode && room !== current) close(false);
      if (pending && pending.room !== current) pending = undefined;
    },
    /** Counts the replies inserted into a message once that message is sent. */
    sent(conversation: string) {
      const inserted = pending;
      pending = undefined;
      if (!client || inserted?.room !== conversation) return;
      for (const id of inserted.ids) void client.useQuickReply(id).catch(() => undefined);
      loaded = [];
    },
    openManagement,
    selectTab,
    /** Shows what the address holds: the search and owner filter, then the reply, a new one or nothing. */
    route(next: ReplyPlace) {
      const q = next.q ?? "";
      const owner = next.owner ?? "";
      if (q !== manageQueryValue || owner !== manageOwner || !manageLoaded || manageStale) {
        manageQueryValue = manageQuery.value = q;
        setOwnerFilter(owner);
        void manageSearch(false);
      }
      if (next.create) { if (!creating) { missing = ""; openReply(undefined); } return; }
      if (!next.id) { if (selected || creating || missing) { missing = ""; opening++; openReply(undefined, false); notice.textContent = ""; } return; }
      if (next.id !== selected?.id && next.id !== missing) void openByID(next.id);
    },
    /** The open reply's title, or the new-reply label. */
    title: () => creating ? t("newReply") : selected?.title,
    setClient(next?: SupportClient, isAgent = false, isAdmin = false) {
      close(false);
      if (saveDialog.open) saveDialog.close();
      if (deleteDialog.open) deleteDialog.close();
      client = next;
      agent = isAgent;
      admin = isAdmin;
      editor.queuePicker!.reset();
      contexts.clear();
      pending = undefined;
      loaded = [];
      manageEntries = [];
      manageCursor = manageQueryValue = manageQuery.value = "";
      manageLoaded = manageStale = false;
      manageGeneration++;
      selected = undefined;
      creating = false;
      missing = "";
      opening++;
      manageStatus.textContent = notice.textContent = "";
      setOwnerFilter("");
      drawManage();
      selectTab("articles");
      this.render();
    },
  };
}
