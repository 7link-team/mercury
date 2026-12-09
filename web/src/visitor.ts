import { describeUserAgent, type ConversationContext, type SupportClient } from "./sdk";

const translations = {
  "zh-CN": {
    title: "访客信息", loading: "加载中", failed: "无法加载访客信息", none: "未记录", identity: "身份", signedIn: "已登录（集成方核实）",
    guest: "访客（未登录）", customer: "用户", merchant: "商家", ip: "IP 地址", location: "位置", channel: "渠道", page: "来源页面",
    referrer: "来路", device: "设备", localeZone: "语言 / 时区", app: "应用", item: "咨询对象", attributes: "已核实信息",
    started: "发起时间", reported: "以下渠道、页面与咨询对象由客户端上报，未经核实。", tenant: "当前租户",
    channels: { web: "网页", h5: "移动网页（H5）", app: "App", desktop: "桌面客户端", mini_program: "小程序" },
    items: { product: "商品", order: "订单", service: "服务", other: "其他" }, mobile: "移动设备", desktop: "电脑",
  },
  "en-US": {
    title: "Visitor details", loading: "Loading", failed: "Could not load visitor details", none: "Not recorded", identity: "Identity", signedIn: "Signed in (verified by the integration)",
    guest: "Guest (not signed in)", customer: "Customer", merchant: "Merchant", ip: "IP address", location: "Location", channel: "Channel", page: "Page",
    referrer: "Referrer", device: "Device", localeZone: "Language / time zone", app: "App", item: "Asking about", attributes: "Verified details",
    started: "Started", reported: "The channel, page, and item below are reported by the client and not verified.", tenant: "Tenant",
    channels: { web: "Website", h5: "Mobile web (H5)", app: "App", desktop: "Desktop app", mini_program: "Mini program" },
    items: { product: "Product", order: "Order", service: "Service", other: "Other" }, mobile: "Mobile", desktop: "Computer",
  },
  "ms-MY": {
    title: "Butiran pelawat", loading: "Sedang memuatkan", failed: "Butiran pelawat tidak dapat dimuatkan", none: "Tidak direkodkan", identity: "Identiti", signedIn: "Log masuk (disahkan oleh integrasi)",
    guest: "Pelawat (tidak log masuk)", customer: "Pelanggan", merchant: "Peniaga", ip: "Alamat IP", location: "Lokasi", channel: "Saluran", page: "Halaman",
    referrer: "Perujuk", device: "Peranti", localeZone: "Bahasa / zon waktu", app: "Aplikasi", item: "Bertanya tentang", attributes: "Butiran disahkan",
    started: "Dimulakan", reported: "Saluran, halaman dan item di bawah dilaporkan oleh klien dan belum disahkan.", tenant: "Penyewa",
    channels: { web: "Laman web", h5: "Web mudah alih (H5)", app: "Aplikasi", desktop: "Aplikasi desktop", mini_program: "Program mini" },
    items: { product: "Produk", order: "Pesanan", service: "Perkhidmatan", other: "Lain-lain" }, mobile: "Mudah alih", desktop: "Komputer",
  },
};

export type VisitorCopy = (typeof translations)["zh-CN"];
export function visitorCopy(locale: string): VisitorCopy {
  return translations[locale as keyof typeof translations] ?? translations["zh-CN"];
}

function link(address: string, text = address) {
  try {
    if (!/^https?:$/.test(new URL(address).protocol)) return document.createTextNode(text);
  } catch { return document.createTextNode(text); }
  const anchor = document.createElement("a");
  anchor.href = address;
  anchor.target = "_blank";
  anchor.rel = "noopener noreferrer nofollow";
  anchor.textContent = text;
  return anchor;
}

/** Shows what agents know about the requester of the selected conversation. */
export class VisitorPanel {
  private cache = new Map<string, Promise<ConversationContext>>();
  private client?: SupportClient;
  private shown?: string;

  constructor(private readonly panel: HTMLDetailsElement, private readonly locale: () => string) {}

  setClient(client?: SupportClient) {
    this.client = client;
    this.cache.clear();
    this.render(undefined);
  }

  render(room: string | undefined) {
    const client = this.client;
    const changed = this.shown !== room;
    this.shown = room;
    this.panel.hidden = !client || !room;
    if (!client || !room) return;
    const copy = visitorCopy(this.locale());
    this.panel.querySelector("summary")!.textContent = copy.title;
    const facts = this.panel.querySelector("dl")!;
    let loading = this.cache.get(room);
    if (!loading) {
      loading = client.conversationContext(room);
      loading.catch(() => this.cache.delete(room));
      this.cache.set(room, loading);
    }
    const pending = document.createElement("p");
    pending.textContent = copy.loading;
    if (changed || !facts.childElementCount) facts.replaceChildren(pending);
    loading.then((context) => {
      if (this.shown === room && this.client === client) facts.replaceChildren(...this.facts(context, visitorCopy(this.locale())));
    }, () => {
      if (this.shown !== room) return;
      const failed = document.createElement("p");
      failed.textContent = copy.failed;
      facts.replaceChildren(failed);
    });
  }

  private facts(context: ConversationContext, copy: VisitorCopy) {
    const rows: Node[] = [];
    const row = (label: string, ...value: (Node | string | undefined)[]) => {
      const parts = value.filter((part): part is Node | string => !!part);
      const term = document.createElement("dt");
      term.textContent = label;
      const detail = document.createElement("dd");
      if (parts.length) detail.append(...parts); else detail.textContent = copy.none;
      rows.push(term, detail);
    };
    const requester = context.requester;
    const kind = requester.kind === "guest" ? copy.guest : requester.kind === "merchant" ? copy.merchant : copy.customer;
    row(copy.identity, [kind, requester.shop, requester.name].filter(Boolean).join(" · ") + (requester.kind === "guest" ? "" : " — " + copy.signedIn));
    if (requester.attributes && Object.keys(requester.attributes).length) {
      row(copy.attributes, Object.entries(requester.attributes).map(([label, value]) => label + ": " + value).join(" · "));
    }
    row(copy.ip, context.client_ip);
    const place = context.location;
    let country = place?.country_code;
    if (country) {
      try { country = new Intl.DisplayNames([this.locale()], { type: "region" }).of(country) ?? country; } catch { /* keep the code */ }
    }
    row(copy.location, [country, place?.region, place?.city].filter((part, index, all) => part && all.indexOf(part) === index).join(" · ") || undefined);
    const device = describeUserAgent(context.user_agent);
    const deviceText = [device.os, device.app || device.browser, context.user_agent ? (device.mobile ? copy.mobile : copy.desktop) : ""].filter(Boolean).join(" · ");
    const deviceValue = document.createElement("span");
    deviceValue.textContent = deviceText;
    if (context.user_agent) deviceValue.title = context.user_agent;
    row(copy.device, deviceText ? deviceValue : undefined);
    row(copy.started, context.created_at ? new Date(context.created_at).toLocaleString(this.locale()) : undefined);
    const note = document.createElement("dt");
    note.className = "visitor-note";
    note.textContent = copy.reported;
    rows.push(note);
    row(copy.channel, context.channel ? copy.channels[context.channel] : undefined);
    if (context.app_name || context.app_version || context.app_platform) {
      row(copy.app, [context.app_name, context.app_version, context.app_platform].filter(Boolean).join(" · "));
    }
    const page = context.page_url ? link(context.page_url, context.page_title ? context.page_title + " — " + context.page_url : context.page_url) : context.page_title;
    row(copy.page, page);
    row(copy.referrer, context.referrer ? link(context.referrer) : undefined);
    row(copy.localeZone, [context.locale, context.time_zone].filter(Boolean).join(" · ") || undefined);
    const item = context.item;
    if (item) {
      const label = [item.type ? copy.items[item.type] : "", item.title].filter(Boolean).join(" · ");
      row(copy.item, item.url ? link(item.url, label || item.url) : label, item.id ? " · ID " + item.id : undefined, item.price ? " · " + item.price : undefined);
    } else {
      row(copy.item);
    }
    return rows;
  }
}
