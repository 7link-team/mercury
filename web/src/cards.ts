import type { Card, CardField } from "./sdk";

type Locale = "zh-CN" | "en-US" | "ms-MY";

const copy = {
  "zh-CN": {
    offer: "要发送你正在浏览的商品吗？", send: "发送", dismiss: "不用了", open: "查看商品",
    unverified: "顾客提供，未经核实", card: "商品卡片", verified: "商家已核实", outOfStock: "缺货",
  },
  "en-US": {
    offer: "Send the item you are viewing?", send: "Send", dismiss: "Not now", open: "View item",
    unverified: "Provided by the customer, not verified", card: "Product card", verified: "Verified by the store", outOfStock: "Out of stock",
  },
  "ms-MY": {
    offer: "Hantar item yang sedang anda lihat?", send: "Hantar", dismiss: "Bukan sekarang", open: "Lihat item",
    unverified: "Diberikan oleh pelanggan, belum disahkan", card: "Kad produk", verified: "Disahkan oleh kedai", outOfStock: "Kehabisan stok",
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

/**
 * A card as it appears in the conversation. Images and links come from the
 * shop, never through the server; the image is sent without a referrer.
 */
export function cardView(card: Card, language: string, unverified: boolean) {
  const text = cardCopy(language);
  const box = document.createElement("div");
  box.className = "product-card";
  box.setAttribute("role", "group");
  box.setAttribute("aria-label", text.card + ": " + card.title);
  const image = https(card.image ?? null);
  if (image) {
    const picture = document.createElement("img");
    picture.src = image;
    picture.alt = "";
    picture.loading = "lazy";
    picture.decoding = "async";
    picture.referrerPolicy = "no-referrer";
    picture.onerror = () => picture.remove();
    box.append(picture);
  }
  const body = document.createElement("div");
  body.className = "product-card-body";
  const title = document.createElement("strong");
  title.textContent = card.title;
  body.append(title);
  if (card.price || card.available === false) {
    const line = document.createElement("span");
    line.className = "product-card-line";
    if (card.price) {
      const price = document.createElement("span");
      price.className = "product-card-price";
      price.textContent = card.price;
      line.append(price);
    }
    // Stock is shown in words, never by colour alone.
    if (card.available === false) line.append(stockBadge(text.outOfStock));
    body.append(line);
  }
  if (card.fields?.length) {
    const list = document.createElement("dl");
    for (const field of card.fields) {
      const label = document.createElement("dt");
      label.textContent = field.label;
      const value = document.createElement("dd");
      value.textContent = field.value;
      list.append(label, value);
    }
    body.append(list);
  }
  const link = https(card.url ?? null);
  if (link) {
    const open = document.createElement("a");
    open.href = link;
    open.target = "_blank";
    open.rel = "noopener noreferrer";
    open.textContent = text.open;
    body.append(open);
  }
  if (card.source === "catalog") {
    const note = document.createElement("small");
    note.className = "product-card-verified";
    note.textContent = text.verified;
    body.append(note);
  } else if (unverified) {
    const note = document.createElement("small");
    note.className = "product-card-note";
    note.textContent = text.unverified;
    body.append(note);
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
  section.append(question, cardView(card, language, false), actions);
  return section;
}
