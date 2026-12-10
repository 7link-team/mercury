import type { Card, CardField } from "./sdk";

type Locale = "zh-CN" | "en-US" | "ms-MY";

const copy = {
  "zh-CN": {
    offer: "要发送你正在浏览的商品吗？", send: "发送", dismiss: "不用了", open: "查看商品",
    unverified: "顾客提供，未经核实", card: "商品卡片", verified: "商家已核实", outOfStock: "缺货",
    productID: "商品编号", openLabel: "查看商品：{title}（在新标签页打开）",
  },
  "en-US": {
    offer: "Send the item you are viewing?", send: "Send", dismiss: "Not now", open: "View item",
    unverified: "Provided by the customer, not verified", card: "Product card", verified: "Verified by the store", outOfStock: "Out of stock",
    productID: "Product ID", openLabel: "View item: {title} (opens in a new tab)",
  },
  "ms-MY": {
    offer: "Hantar item yang sedang anda lihat?", send: "Hantar", dismiss: "Bukan sekarang", open: "Lihat item",
    unverified: "Diberikan oleh pelanggan, belum disahkan", card: "Kad produk", verified: "Disahkan oleh kedai", outOfStock: "Kehabisan stok",
    productID: "ID produk", openLabel: "Lihat item: {title} (dibuka dalam tab baharu)",
  },
} satisfies Record<Locale, Record<string, string>>;

export const cardCopy = (language: string) => copy[(language in copy ? language : "zh-CN") as Locale];

const https = (value: string | null) => {
  if (!value) return undefined;
  try {
    const parsed = new URL(value);
    return parsed.protocol === "https:" && !parsed.username && !parsed.password ? parsed.href : undefined;
  } catch {
    return undefined;
  }
};

const line = (value: string | null, max: number) => {
  const text = value?.replace(/[\p{Cc}‎‏؜‪-‮⁦-⁩]/gu, " ").replace(/\s+/g, " ").trim();
  return text ? [...text].slice(0, max).join("") : undefined;
};

/**
 * The product a page opened support for: ?item_title= (required), ?item_id=,
 * ?item_variant_id=, ?item_price=, ?item_image=, ?item_url= and up to four ?item_field=Label:Value.
 * Only products become cards; other item types stay context only.
 */
export function launchCard(params: URLSearchParams): Card | undefined {
  const type = params.get("item_type");
  const title = line(params.get("item_title"), 120);
  if (!title || (type && type !== "product")) return undefined;
  const fields: CardField[] = [];
  for (const raw of params.getAll("item_field").slice(0, 4)) {
    const [label, ...rest] = raw.split(":");
    const name = line(label, 32), value = line(rest.join(":"), 120);
    if (name && value) fields.push({ label: name, value });
  }
  const card: Card = { template: "product", title };
  const id = line(params.get("item_id"), 128), price = line(params.get("item_price"), 32);
  const image = https(params.get("item_image")), url = https(params.get("item_url"));
  if (id) card.id = id;
  // The variant the page has selected (?item_variant_id=); it needs the product ID.
  const variant = id && line(params.get("item_variant_id"), 128);
  if (variant) card.variant_id = variant;
  if (price) card.price = price;
  if (image) card.image = image;
  if (url) card.url = url;
  if (fields.length) card.fields = fields;
  return card;
}

/** A decorative outline icon from SVG path data. */
function icon(paths: string[], weight: number) {
  const ns = "http://www.w3.org/2000/svg";
  const element = document.createElementNS(ns, "svg");
  element.setAttribute("viewBox", "0 0 24 24");
  element.setAttribute("aria-hidden", "true");
  element.setAttribute("fill", "none");
  element.setAttribute("stroke", "currentColor");
  element.setAttribute("stroke-width", String(weight));
  element.setAttribute("stroke-linecap", "round");
  element.setAttribute("stroke-linejoin", "round");
  for (const d of paths) {
    const path = document.createElementNS(ns, "path");
    path.setAttribute("d", d);
    element.append(path);
  }
  return element;
}

/**
 * A product image in a box of fixed shape, so loading never shifts the
 * layout: lazy, without a referrer, and a shopping bag in its place when there
 * is no HTTPS image or it fails to load. `show` swaps the image, for pickers
 * where the chosen variant changes the picture.
 */
export function productMedia(className: string, source?: string, alt = "") {
  const box = document.createElement("span");
  box.className = "product-media " + className;
  const placeholder = document.createElement("span");
  placeholder.className = "product-media-placeholder";
  placeholder.append(icon(["M5 8h14l-1 12H6L5 8Z", "M9 8V6a3 3 0 0 1 6 0v2"], 1.5));
  const picture = document.createElement("img");
  picture.alt = alt;
  picture.loading = "lazy";
  picture.decoding = "async";
  picture.referrerPolicy = "no-referrer";
  picture.onerror = () => { picture.remove(); box.append(placeholder); };
  function show(value?: string) {
    const image = https(value ?? null);
    if (!image) {
      picture.remove();
      picture.removeAttribute("src");
      box.append(placeholder);
      return;
    }
    if (picture.isConnected && picture.getAttribute("src") === image) return;
    placeholder.remove();
    picture.src = image;
    box.append(picture);
  }
  show(source);
  return { element: box, show };
}

/**
 * A card as it appears in the conversation: the image on top, the title, the
 * price and stock, the variant's options, "View item", then the product ID and
 * whether the store verified it. Images and links come from the shop, never
 * through the server; the image is sent without a referrer. `compact` lays the
 * card out in a row, for the offer above the composer.
 */
export function cardView(card: Card, language: string, unverified: boolean, compact = false) {
  const text = cardCopy(language);
  const box = document.createElement("div");
  box.className = compact ? "product-card compact" : "product-card";
  box.setAttribute("role", "group");
  box.setAttribute("aria-label", text.card + ": " + card.title);
  const url = https(card.url ?? null);
  const link = () => {
    const anchor = document.createElement("a");
    anchor.href = url!;
    anchor.target = "_blank";
    anchor.rel = "noopener noreferrer";
    return anchor;
  };
  // The image repeats the title's link: one more place to click, not one more tab stop.
  const media = productMedia("product-card-media", card.image, card.title);
  if (url) {
    const anchor = link();
    anchor.className = "product-card-media-link";
    anchor.tabIndex = -1;
    anchor.setAttribute("aria-hidden", "true");
    anchor.append(media.element);
    box.append(anchor);
  } else box.append(media.element);

  const body = document.createElement("div");
  body.className = "product-card-body";
  const title = url ? link() : document.createElement("strong");
  title.className = "product-card-title";
  title.title = card.title;
  title.textContent = card.title;
  body.append(title);
  if (card.price || card.available === false) {
    const row = document.createElement("div");
    row.className = "product-card-line";
    if (card.price) {
      const price = document.createElement("span");
      price.className = "product-card-price";
      price.textContent = card.price;
      row.append(price);
    }
    // Stock is shown in words, never by colour alone.
    if (card.available === false) row.append(stockBadge(text.outOfStock));
    body.append(row);
  }
  if (card.fields?.length) {
    const list = document.createElement("dl");
    list.className = "product-card-options";
    for (const field of card.fields) {
      const item = document.createElement("div");
      const label = document.createElement("dt");
      label.textContent = field.label;
      const value = document.createElement("dd");
      value.textContent = field.value;
      item.append(label, value);
      list.append(item);
    }
    body.append(list);
  }
  if (url) {
    const open = link();
    open.className = "product-card-open";
    open.setAttribute("aria-label", text.openLabel.replace("{title}", card.title));
    open.append(text.open, icon(["M14 4h6v6", "M20 4l-9 9", "M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"], 2));
    body.append(open);
  }
  const trust = card.source === "catalog" ? "verified" : unverified ? "unverified" : undefined;
  if (card.id || trust) {
    const foot = document.createElement("div");
    foot.className = "product-card-foot";
    if (card.id) {
      const id = document.createElement("span");
      id.className = "product-card-id";
      // A click selects the whole ID, ready to copy.
      const value = document.createElement("code");
      value.textContent = card.id;
      id.append(text.productID + " ", value);
      foot.append(id);
    }
    if (trust) {
      const note = document.createElement("span");
      note.className = trust === "verified" ? "product-card-verified" : "product-card-note";
      note.textContent = text[trust];
      foot.append(note);
    }
    body.append(foot);
  }
  box.append(body);
  return box;
}

/** "Out of stock" as a labelled badge. */
export function stockBadge(label: string) {
  const badge = document.createElement("span");
  badge.className = "stock-badge";
  badge.textContent = label;
  return badge;
}

/** The prompt above the composer: a preview of the card with Send and Not now. */
export function cardOffer(card: Card, language: string, send: () => Promise<void>, dismiss: () => void) {
  const text = cardCopy(language);
  const section = document.createElement("section");
  section.className = "card-offer";
  section.setAttribute("aria-label", text.offer);
  const question = document.createElement("p");
  question.textContent = text.offer;
  const actions = document.createElement("div");
  actions.className = "card-offer-actions";
  const sendButton = document.createElement("button");
  sendButton.type = "button";
  sendButton.textContent = text.send;
  sendButton.onclick = () => {
    sendButton.disabled = true;
    send().finally(() => { sendButton.disabled = false; });
  };
  const later = document.createElement("button");
  later.type = "button";
  later.className = "outline";
  later.textContent = text.dismiss;
  later.onclick = dismiss;
  actions.append(sendButton, later);
  section.append(question, cardView(card, language, false, true), actions);
  return section;
}
