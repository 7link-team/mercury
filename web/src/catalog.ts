import { stockBadge } from "./cards";
import { conversationErrorLabel, conversationLabel } from "./conversation-copy";
import { APIError, type Card, type CardField, type CatalogProduct, type CatalogVariant, type InboxItem, type SupportClient } from "./sdk";

/**
 * The product catalog in the clients: the variant chips shared by the agent's
 * product picker (the bag button in the composer) and the customer's variant
 * picker, and the picker itself. See docs/product-catalog.md.
 */
const copy = {
  "zh-CN": {
    button: "商品", search: "搜索商品名称或编号", close: "关闭", back: "返回", loading: "正在加载", empty: "没有找到商品", more: "加载更多",
    current: "当前咨询商品", results: "商品目录", choose: "请选择规格", outOfStock: "缺货", inStock: "有货", send: "发送商品卡片",
    sendNow: "发送", chooseVariant: "选择规格", retry: "重试", failed: "无法加载商品，请重试。", notFound: "这个商品已下架或不存在。",
    cancel: "取消", sendFailed: "发送失败，请重试。", count: "{n} 件商品",
  },
  "en-US": {
    button: "Products", search: "Search products by name or ID", close: "Close", back: "Back", loading: "Loading", empty: "No products found", more: "Load more",
    current: "Product in this conversation", results: "Catalog", choose: "Choose a variant", outOfStock: "Out of stock", inStock: "In stock", send: "Send product card",
    sendNow: "Send", chooseVariant: "Choose variant", retry: "Try again", failed: "Could not load products. Try again.", notFound: "This product is no longer available.",
    cancel: "Cancel", sendFailed: "Could not send. Try again.", count: "{n} products",
  },
  "ms-MY": {
    button: "Produk", search: "Cari produk mengikut nama atau ID", close: "Tutup", back: "Kembali", loading: "Sedang memuatkan", empty: "Tiada produk ditemui", more: "Muat lagi",
    current: "Produk dalam perbualan ini", results: "Katalog", choose: "Pilih varian", outOfStock: "Kehabisan stok", inStock: "Ada stok", send: "Hantar kad produk",
    sendNow: "Hantar", chooseVariant: "Pilih varian", retry: "Cuba lagi", failed: "Produk tidak dapat dimuatkan. Cuba lagi.", notFound: "Produk ini tidak lagi tersedia.",
    cancel: "Batal", sendFailed: "Tidak dapat dihantar. Cuba lagi.", count: "{n} produk",
  },
};
type Key = keyof typeof copy["zh-CN"];
const say = (language: string, key: Key, n?: number) =>
  (copy[language as keyof typeof copy] ?? copy["zh-CN"])[key].replace("{n}", String(n ?? ""));

/** The message for a failed catalog call: the stable codes, then the HTTP status. */
export function catalogError(language: string, cause: unknown) {
  const label = conversationErrorLabel(cause);
  return label ? conversationLabel(language, label) : say(language, "sendFailed");
}

export type Selection = Record<string, string>;
const matching = (product: CatalogProduct, selection: Selection) =>
  product.variants.filter(variant => Object.entries(selection).every(([name, value]) => variant.options[name] === value));

/** The variant a complete selection names; undefined while an option is unchosen. */
export function selectedVariant(product: CatalogProduct, selection: Selection) {
  if (!product.options.every(option => selection[option.name])) return undefined;
  return matching(product, selection)[0];
}

/** The selection of a variant, or the values a page describes ("Colour: Red / Size: L") that the product offers. */
export function initialSelection(product: CatalogProduct, variantID = "", described = ""): Selection {
  const variant = product.variants.find(item => item.id === variantID);
  if (variant) return { ...variant.options };
  const selection: Selection = {};
  for (const part of described.split(/[/,;，；|]/)) {
    const [name, ...rest] = part.split(/[:：]/);
    const option = product.options.find(item => item.name === name?.trim());
    const value = rest.join(":").trim();
    if (option?.values.includes(value) && matching(product, { ...selection, [option.name]: value }).length) selection[option.name] = value;
  }
  return selection;
}

/**
 * A product card from the catalog for a customer: the page's card with the
 * variant's ID, price, image and link, and its option values as the fields.
 */
export function variantCard(card: Card, product: CatalogProduct, variant: CatalogVariant): Card {
  const fields: CardField[] = product.options.map(option => ({ label: option.name, value: variant.options[option.name] }));
  for (const field of card.fields ?? []) if (fields.length < 4 && !fields.some(item => item.label === field.label)) fields.push(field);
  const result: Card = { ...card, id: product.id, variant_id: variant.id, fields };
  const price = variant.price ?? card.price ?? product.price, image = variant.image ?? card.image ?? product.image, url = variant.url ?? card.url ?? product.url;
  if (price) result.price = price;
  if (image) result.image = image;
  if (url) result.url = url;
  return result;
}

function productImage(source?: string) {
  const picture = document.createElement("img");
  picture.alt = "";
  picture.loading = "lazy";
  picture.decoding = "async";
  picture.referrerPolicy = "no-referrer";
  if (source) picture.src = source;
  else picture.hidden = true;
  picture.onerror = () => { picture.hidden = true; };
  return picture;
}

let chooserCount = 0;
/**
 * The product with its options as chips, one radio group per option. Values
 * with no variant in stock for the other chosen values say "Out of stock" in
 * words and stay selectable, since the card can show an out-of-stock variant.
 * Choosing a value that no variant combines with the other choices keeps the
 * new value and drops the choices that conflict with it.
 */
export function variantChooser(product: CatalogProduct, language: string, initial: Selection, changed: (variant?: CatalogVariant) => void) {
  const id = "variant-" + (++chooserCount);
  let selection: Selection = { ...initial };
  const box = document.createElement("div");
  box.className = "variant-chooser";
  const head = document.createElement("div");
  head.className = "variant-head";
  const picture = productImage();
  const summary = document.createElement("div");
  summary.className = "variant-summary";
  const title = document.createElement("strong");
  title.textContent = product.title;
  const price = document.createElement("span");
  price.className = "product-card-price";
  const state = document.createElement("small");
  state.className = "variant-state";
  state.id = id + "-state";
  state.setAttribute("aria-live", "polite");
  summary.append(title, price, state);
  head.append(picture, summary);
  box.append(head);
  const chips: { option: string; value: string; button: HTMLButtonElement; mark: HTMLElement }[] = [];
  for (const [index, option] of product.options.entries()) {
    const group = document.createElement("div");
    group.className = "variant-option";
    const label = document.createElement("span");
    label.className = "variant-label";
    label.id = id + "-" + index;
    label.textContent = option.name;
    const radios = document.createElement("div");
    radios.className = "variant-chips";
    radios.setAttribute("role", "radiogroup");
    radios.setAttribute("aria-labelledby", label.id);
    for (const value of option.values) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "variant-chip";
      button.setAttribute("role", "radio");
      const text = document.createElement("span");
      text.textContent = value;
      const mark = stockBadge(say(language, "outOfStock"));
      button.append(text, mark);
      button.onclick = () => choose(option.name, value);
      button.onkeydown = event => {
        const step = event.key === "ArrowRight" || event.key === "ArrowDown" ? 1 : event.key === "ArrowLeft" || event.key === "ArrowUp" ? -1 : 0;
        const edge = event.key === "Home" ? 0 : event.key === "End" ? option.values.length - 1 : -1;
        if (!step && edge < 0) return;
        event.preventDefault();
        const at = option.values.indexOf(value);
        const next = option.values[edge >= 0 ? edge : (at + step + option.values.length) % option.values.length];
        choose(option.name, next);
        chips.find(chip => chip.option === option.name && chip.value === next)?.button.focus();
      };
      chips.push({ option: option.name, value, button, mark });
      radios.append(button);
    }
    group.append(label, radios);
    box.append(group);
  }

  function choose(option: string, value: string) {
    let next: Selection = { ...selection, [option]: value };
    if (!matching(product, next).length) {
      next = { [option]: value };
      for (const other of product.options) {
        const kept = selection[other.name];
        if (other.name !== option && kept && matching(product, { ...next, [other.name]: kept }).length) next[other.name] = kept;
      }
    }
    selection = next;
    draw();
    changed(selectedVariant(product, selection));
  }

  function draw() {
    const variant = selectedVariant(product, selection);
    for (const chip of chips) {
      const checked = selection[chip.option] === chip.value;
      const others = Object.fromEntries(Object.entries(selection).filter(([name]) => name !== chip.option));
      const inStock = matching(product, { ...others, [chip.option]: chip.value }).some(item => item.available);
      chip.button.setAttribute("aria-checked", String(checked));
      chip.button.toggleAttribute("data-out", !inStock);
      chip.mark.hidden = inStock;
    }
    // One tab stop per group: the chosen chip, or the first.
    for (const option of product.options) {
      const group = chips.filter(chip => chip.option === option.name);
      const focus = group.find(chip => selection[option.name] === chip.value) ?? group[0];
      for (const chip of group) chip.button.tabIndex = chip === focus ? 0 : -1;
    }
    const image = variant?.image ?? product.image;
    if (image && picture.getAttribute("src") !== image) { picture.hidden = false; picture.src = image; }
    else if (!image) picture.hidden = true;
    price.textContent = variant?.price ?? product.price ?? "";
    price.hidden = !price.textContent;
    state.replaceChildren();
    if (!product.variants.length) return;
    if (!variant) state.textContent = say(language, "choose");
    else if (!variant.available) state.append(stockBadge(say(language, "outOfStock")));
    else state.textContent = say(language, "inStock");
  }
  draw();
  return {
    element: box,
    get variant() { return selectedVariant(product, selection); },
    /** Focuses the first chip of the first unchosen option, else the first group. */
    focus() {
      const option = product.options.find(item => !selection[item.name]) ?? product.options[0];
      chips.find(chip => chip.option === option?.name && chip.button.tabIndex === 0)?.button.focus();
    },
  };
}

/**
 * Asks the customer to choose a variant before sending: a dialog on wide
 * screens and a bottom sheet on phones. Resolves with the chosen variant, or
 * undefined when the customer cancels.
 */
export function chooseVariant(product: CatalogProduct, language: string, initial: Selection, sendLabel: string) {
  return new Promise<CatalogVariant | undefined>(resolve => {
    const dialog = document.createElement("dialog");
    dialog.className = "variant-dialog";
    const form = document.createElement("form");
    form.method = "dialog";
    const heading = document.createElement("h2");
    heading.id = "variant-dialog-title";
    heading.textContent = say(language, "choose");
    dialog.setAttribute("aria-labelledby", heading.id);
    const send = document.createElement("button");
    send.value = "send";
    send.textContent = sendLabel;
    const cancel = document.createElement("button");
    cancel.value = "cancel";
    cancel.type = "submit";
    cancel.className = "outline";
    cancel.formNoValidate = true;
    cancel.textContent = say(language, "cancel");
    const chooser = variantChooser(product, language, initial, variant => { send.disabled = !variant; });
    send.disabled = !chooser.variant;
    const actions = document.createElement("div");
    actions.className = "dialog-actions";
    actions.append(send, cancel);
    form.append(heading, chooser.element, actions);
    dialog.append(form);
    document.body.append(dialog);
    dialog.addEventListener("close", () => {
      const variant = dialog.returnValue === "send" ? chooser.variant : undefined;
      dialog.remove();
      resolve(variant);
    });
    dialog.showModal();
    chooser.focus();
  });
}

interface PickerOptions {
  language: HTMLSelectElement;
  /** The conversation the agent may send a card to now: assigned to them, open, not email. */
  conversation(): Pick<InboxItem, "id"> | undefined;
  /** After a card was sent. */
  sent(conversation: string): void;
}

/**
 * The agent's product picker above the composer: search with "Load more",
 * the conversation's product first, then the variant chips and Send.
 * A popover on wide screens and a bottom sheet on phones, like quick replies.
 */
export function initProductPicker(options: PickerOptions) {
  const { language } = options;
  const t = (key: Key, n?: number) => say(language.value, key, n);
  const byID = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const openButton = byID<HTMLButtonElement>("cat-open");
  const picker = byID("cat-picker");
  const text = byID<HTMLTextAreaElement>("text");
  picker.tabIndex = -1;

  const head = document.createElement("div");
  head.className = "qr-picker-head";
  const back = document.createElement("button");
  back.type = "button";
  back.className = "icon-button ghost";
  back.innerHTML = '<svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 6l-6 6 6 6"/></svg><span class="sr-only"></span>';
  const title = document.createElement("strong");
  title.id = "cat-title";
  const close = document.createElement("button");
  close.type = "button";
  close.className = "icon-button ghost";
  close.innerHTML = '<svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M6 6l12 12M18 6 6 18"/></svg><span class="sr-only"></span>';
  head.append(back, title, close);

  const searchView = document.createElement("div");
  searchView.className = "cat-view";
  const field = document.createElement("span");
  field.className = "search-field";
  field.innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" focusable="false"><circle cx="11" cy="11" r="6.5" fill="none" stroke="currentColor" stroke-width="2"/><path d="m16 16 4 4" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>';
  const search = Object.assign(document.createElement("input"), { type: "search", maxLength: 100, autocomplete: "off", enterKeyHint: "search" });
  search.id = "cat-search";
  field.append(search);
  const scroll = document.createElement("div");
  scroll.className = "cat-scroll";
  const currentSection = document.createElement("section");
  currentSection.className = "cat-section";
  const currentHeading = document.createElement("h3");
  currentHeading.id = "cat-current-title";
  const currentList = document.createElement("ul");
  currentList.className = "cat-list";
  currentList.setAttribute("aria-labelledby", currentHeading.id);
  currentSection.append(currentHeading, currentList);
  const resultsSection = document.createElement("section");
  resultsSection.className = "cat-section";
  const resultsHeading = document.createElement("h3");
  resultsHeading.id = "cat-results-title";
  const results = document.createElement("ul");
  results.className = "cat-list";
  results.setAttribute("aria-labelledby", resultsHeading.id);
  const state = document.createElement("div");
  state.className = "qr-picker-state";
  state.setAttribute("role", "status");
  const more = document.createElement("button");
  more.type = "button";
  more.className = "outline cat-more";
  resultsSection.append(resultsHeading, results, state, more);
  scroll.append(currentSection, resultsSection);
  searchView.append(field, scroll);

  const detailView = document.createElement("div");
  detailView.className = "cat-view cat-detail";
  const detailBody = document.createElement("div");
  detailBody.className = "cat-scroll";
  const detailState = document.createElement("div");
  detailState.className = "qr-picker-state";
  detailState.setAttribute("role", "status");
  const sendButton = document.createElement("button");
  sendButton.type = "button";
  sendButton.className = "cat-send";
  detailView.append(detailBody, detailState, sendButton);
  picker.append(head, searchView, detailView);

  let client: SupportClient | undefined;
  let enabled = false;
  let room = "";
  let isOpen = false;
  let view: "search" | "detail" = "search";
  let items: CatalogProduct[] = [];
  let cursor = "";
  let phase: "loading" | "error" | "ready" = "loading";
  let failure: unknown;
  let query = "";
  let generation = 0;
  let timer = 0;
  let contextProduct: { product: CatalogProduct; variant?: string; described?: string } | undefined;
  let product: CatalogProduct | undefined;
  let chooser: ReturnType<typeof variantChooser> | undefined;
  let detailPhase: "loading" | "error" | "ready" = "loading";
  let detailError = "";
  let sending = false;
  /** The request key of the last unfinished send; a retry of the same card reuses it. */
  let attempt: { room: string; product: string; variant: string; key: string } | undefined;
  /** The row that opened the detail view, for focus on Back. */
  let returnTo = "";

  const target = () => enabled && client ? options.conversation() : undefined;

  function row(item: CatalogProduct, variant?: string, described?: string) {
    const li = document.createElement("li");
    const button = document.createElement("button");
    button.type = "button";
    button.className = "cat-item";
    button.dataset.product = item.id;
    const body = document.createElement("span");
    body.className = "cat-item-body";
    const name = document.createElement("strong");
    name.textContent = item.title;
    const meta = document.createElement("span");
    meta.className = "cat-item-meta";
    if (item.price) meta.append(Object.assign(document.createElement("span"), { className: "product-card-price", textContent: item.price }));
    const id = document.createElement("small");
    id.textContent = item.id;
    meta.append(id);
    body.append(name, meta);
    const action = document.createElement("span");
    action.className = "cat-item-action";
    action.textContent = item.variants.length ? t("chooseVariant") : t("sendNow");
    button.append(productImage(item.image), body, action);
    button.onclick = () => {
      returnTo = item.id;
      if (item.variants.length) void showDetail(item, variant, described);
      else void send(item, undefined, button);
    };
    li.append(button);
    return li;
  }

  function drawSearch() {
    const showCurrent = !!contextProduct && !query;
    currentSection.hidden = !showCurrent;
    currentList.replaceChildren(...(showCurrent && contextProduct ? [row(contextProduct.product, contextProduct.variant, contextProduct.described)] : []));
    const shown = items.filter(item => !showCurrent || item.id !== contextProduct?.product.id);
    results.replaceChildren(...(phase === "ready" ? shown : []).map(item => row(item)));
    resultsHeading.hidden = !showCurrent || !shown.length;
    state.replaceChildren();
    if (phase === "loading") state.append(line(t("loading")));
    else if (phase === "error") state.append(line(catalogError(language.value, failure), "qr-error"), retryButton(() => void load(false)));
    else if (!items.length && !showCurrent) state.append(line(t("empty")));
    else state.append(Object.assign(document.createElement("span"), { className: "sr-only", textContent: t("count", shown.length + (showCurrent ? 1 : 0)) }));
    more.hidden = phase !== "ready" || !cursor;
  }
  function line(message: string, className = "") {
    return Object.assign(document.createElement("p"), { textContent: message, className });
  }
  function retryButton(again: () => void) {
    const retry = document.createElement("button");
    retry.type = "button";
    retry.className = "link";
    retry.textContent = t("retry");
    retry.onclick = again;
    return retry;
  }

  /** The first page for the current query, or the next page with `append`. */
  async function load(append: boolean) {
    const session = client;
    if (!session || !isOpen) return;
    const request = ++generation;
    phase = "loading";
    if (!append) { items = []; cursor = ""; }
    drawSearch();
    try {
      const page = await session.catalogProducts({ q: query || undefined, cursor: append ? cursor : undefined });
      if (request !== generation || client !== session) return;
      const known = new Set(items.map(item => item.id));
      items = [...items, ...page.items.filter(item => !known.has(item.id))];
      cursor = page.next_cursor ?? "";
      phase = "ready";
    } catch (cause) {
      if (request !== generation) return;
      failure = cause;
      phase = "error";
    }
    drawSearch();
  }

  /** The conversation's own product (context item of type product), shown first. */
  async function loadContext(session: SupportClient, conversation: string) {
    try {
      const item = (await session.conversationContext(conversation)).item;
      if (!item?.id || (item.type && item.type !== "product")) return;
      const found = await session.catalogProduct(item.id, conversation);
      if (client !== session || room !== conversation || !isOpen) return;
      contextProduct = { product: found, variant: item.variant_id, described: item.variant };
      if (view === "search") drawSearch();
    } catch { /* no product, or not in the catalog: nothing to show first */ }
  }

  async function showDetail(item: CatalogProduct, variant?: string, described?: string) {
    const session = client;
    if (!session) return;
    view = "detail";
    product = undefined;
    chooser = undefined;
    detailPhase = "loading";
    detailError = "";
    drawView();
    drawDetail();
    back.focus();
    // Fresh variants and stock for the chosen product.
    try {
      const fresh = await session.catalogProduct(item.id, room);
      if (client !== session || view !== "detail" || returnTo !== item.id) return;
      setProduct(fresh, initialSelection(fresh, variant, described));
    } catch (cause) {
      if (client !== session || view !== "detail" || returnTo !== item.id) return;
      detailPhase = "error";
      detailError = cause instanceof APIError && cause.status === 404 ? t("notFound") : catalogError(language.value, cause);
      drawDetail();
    }
  }
  function setProduct(fresh: CatalogProduct, selection: Record<string, string>) {
    product = fresh;
    chooser = variantChooser(fresh, language.value, selection, () => { detailError = ""; drawDetail(false); });
    detailPhase = "ready";
    drawDetail();
  }
  function drawDetail(rebuild = true) {
    if (rebuild) {
      detailBody.replaceChildren();
      if (chooser) detailBody.append(chooser.element);
    }
    detailState.replaceChildren();
    if (detailPhase === "loading") detailState.append(line(t("loading")));
    else if (detailPhase === "error") detailState.append(line(detailError, "qr-error"), retryButton(() => { const item = product ?? items.find(entry => entry.id === returnTo) ?? contextProduct?.product; if (item) void showDetail(item); }));
    else if (detailError) detailState.append(line(detailError, "qr-error"));
    sendButton.textContent = t("send");
    sendButton.hidden = detailPhase !== "ready";
    sendButton.disabled = sending || !product || (product.variants.length > 0 && !chooser?.variant);
  }

  async function send(item: CatalogProduct, variant: CatalogVariant | undefined, from: HTMLButtonElement) {
    const session = client;
    const conversation = target();
    if (!session || !conversation || sending) return;
    const variantID = variant?.id ?? "";
    if (attempt?.room !== conversation.id || attempt.product !== item.id || attempt.variant !== variantID) {
      attempt = { room: conversation.id, product: item.id, variant: variantID, key: crypto.randomUUID() };
    }
    sending = true;
    from.disabled = true;
    from.setAttribute("aria-busy", "true");
    if (view === "detail") drawDetail(false);
    try {
      await session.sendCatalogCard(conversation.id, item.id, variantID || undefined, attempt.key);
      attempt = undefined;
      sending = false;
      hide(false);
      text.focus();
      options.sent(conversation.id);
    } catch (cause) {
      sending = false;
      const code = cause instanceof APIError ? cause.message : "";
      // The product changed since the list was loaded: choose again with fresh variants.
      if (code === "variant_required" || code === "unknown_variant") {
        attempt = undefined;
        returnTo = item.id;
        await showDetail(item);
        if (view !== "detail" || returnTo !== item.id) return;
        detailError = catalogError(language.value, cause);
        drawDetail(false);
        return;
      }
      const message = cause instanceof APIError && cause.status === 404 ? t("notFound") : catalogError(language.value, cause);
      if (view === "detail") { detailError = message; drawDetail(false); }
      else state.replaceChildren(line(message, "qr-error"));
    } finally {
      from.disabled = false;
      from.removeAttribute("aria-busy");
      if (view === "detail") drawDetail(false);
    }
  }
  sendButton.onclick = () => { if (product) void send(product, chooser?.variant, sendButton); };

  function drawView() {
    searchView.hidden = view !== "search";
    detailView.hidden = view !== "detail";
    back.hidden = view !== "detail";
    title.textContent = view === "detail" ? t("choose") : t("button");
  }

  function show() {
    const conversation = target();
    if (!client || !conversation) return;
    isOpen = true;
    room = conversation.id;
    view = "search";
    query = search.value = "";
    contextProduct = undefined;
    picker.hidden = false;
    openButton.setAttribute("aria-expanded", "true");
    drawView();
    search.focus();
    void load(false);
    void loadContext(client, room);
  }
  function hide(restoreFocus: boolean) {
    if (!isOpen) return;
    isOpen = false;
    generation++;
    window.clearTimeout(timer);
    picker.hidden = true;
    openButton.setAttribute("aria-expanded", "false");
    product = undefined;
    chooser = undefined;
    detailBody.replaceChildren();
    if (restoreFocus) (openButton.hidden ? text : openButton).focus();
  }
  function toSearch() {
    view = "search";
    drawView();
    drawSearch();
    const origin = picker.querySelector<HTMLButtonElement>(`.cat-item[data-product="${CSS.escape(returnTo)}"]`);
    (origin ?? search).focus();
  }

  search.addEventListener("input", () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => {
      const next = search.value.trim();
      if (next === query) return;
      query = next;
      void load(false);
    }, 300);
  });
  // The picker sits inside the composer form: Enter searches now and never sends the message.
  search.addEventListener("keydown", event => {
    if (event.key !== "Enter" || event.isComposing) return;
    event.preventDefault();
    window.clearTimeout(timer);
    query = search.value.trim();
    void load(false);
  });
  more.onclick = () => void load(true);
  back.onclick = toSearch;
  close.onclick = () => hide(true);
  openButton.onclick = () => { if (isOpen) hide(true); else show(); };
  picker.addEventListener("keydown", event => {
    if (event.key !== "Escape") return;
    event.preventDefault();
    event.stopPropagation();
    hide(true);
  });
  document.addEventListener("pointerdown", event => {
    const node = event.target as Node;
    if (isOpen && !picker.contains(node) && !openButton.contains(node)) hide(false);
  });

  function relabel() {
    openButton.title = t("button");
    openButton.querySelector(".sr-only")!.textContent = t("button");
    back.title = back.querySelector(".sr-only")!.textContent = t("back");
    close.title = close.querySelector(".sr-only")!.textContent = t("close");
    search.placeholder = t("search");
    search.setAttribute("aria-label", t("search"));
    currentHeading.textContent = t("current");
    resultsHeading.textContent = t("results");
    more.textContent = t("more");
    if (!isOpen) return;
    drawView();
    drawSearch();
    if (view === "detail" && product) setProduct(product, chooser?.variant ? { ...chooser.variant.options } : {});
  }
  language.addEventListener("change", relabel);
  relabel();

  return {
    /** Shows the button to the assigned agent when the catalog is on, and follows the open conversation. */
    render() {
      const conversation = target()?.id ?? "";
      openButton.hidden = !conversation;
      if (isOpen && room !== conversation) hide(false);
    },
    setClient(next?: SupportClient, catalog = false) {
      hide(false);
      client = next;
      enabled = catalog;
      attempt = undefined;
      this.render();
    },
  };
}
