/// <reference types="vite/client" />

import "./theme.css";
import "./help.css";
import { isDark, onThemeChange, themeSwitch } from "./theme";
import en from "./help/en-US";
import ms from "./help/ms-MY";
import zh from "./help/zh-CN";
import { architecture } from "./help/architecture";
import { info as releaseInfo } from "./help/release";
import type { Block, Chapter, Group, HelpContent, HelpLocale, Rich, Sample } from "./help/types";
import { type HelpRoute, formatHelp as formatHelpPath, lastLocation, parseHelp, startHistory } from "./routes";

/**
 * Public help center. The page is rendered from structured content with DOM
 * APIs only (no innerHTML), so no text is ever interpreted as markup.
 */

/** The architecture diagrams are the second half of the "How it works" article in every locale. */
function withArchitecture(help: HelpContent): HelpContent {
  const extra = architecture(help.locale);
  const groups = help.groups.map(group => ({
    ...group,
    articles: group.articles.map(article => article.id === "how-it-works"
      ? { ...article, sections: [...article.sections, ...extra.sections] }
      : article),
  }));
  return { ...help, groups };
}

const contents: Record<HelpLocale, HelpContent> = { "zh-CN": withArchitecture(zh), "en-US": withArchitecture(en), "ms-MY": withArchitecture(ms) };
const languages: [HelpLocale, string][] = [["zh-CN", "简体中文"], ["en-US", "English"], ["ms-MY", "Bahasa Melayu"]];
const storageKey = "im.help.lang";
const wide = window.matchMedia("(min-width: 1200px)");
const staticPages = import.meta.env.MODE === "help-pages";
const base = staticPages ? import.meta.env.BASE_URL.replace(/\/$/, "") : "";

function formatHelp(...args: Parameters<typeof formatHelpPath>) {
  return base + formatHelpPath(...args);
}

function supported(value: string | null | undefined): HelpLocale | undefined {
  if (!value) return undefined;
  const lower = value.toLowerCase();
  if (lower.startsWith("zh")) return "zh-CN";
  if (lower.startsWith("ms")) return "ms-MY";
  if (lower.startsWith("en")) return "en-US";
  return undefined;
}

function readStored() {
  try { return window.localStorage.getItem(storageKey); } catch { return null; }
}

function store(locale: HelpLocale) {
  try { window.localStorage.setItem(storageKey, locale); } catch { /* storage unavailable: keep the choice for this page only */ }
}

/** ?lang= first, then the stored choice, then the browser language; anything else is en-US. */
function initialLocale(): HelpLocale {
  return supported(new URLSearchParams(location.search).get("lang")) ?? supported(readStored())
    ?? supported(navigator.language) ?? "en-US";
}

type Attrs = Record<string, string | undefined>;
function el<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Attrs = {}, ...children: (Node | string | null)[]) {
  const node = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    if (value === undefined) continue;
    if (name === "class") node.className = value;
    else node.setAttribute(name, value);
  }
  for (const child of children) {
    if (child === null) continue;
    node.append(typeof child === "string" ? document.createTextNode(child) : child);
  }
  return node;
}

function rich(text: Rich): Node[] {
  const segments = typeof text === "string" ? [text] : text;
  return segments.map(segment => {
    if (typeof segment === "string") return document.createTextNode(segment);
    if ("code" in segment) return el("code", {}, segment.code);
    if ("href" in segment) {
      if (staticPages && segment.href.startsWith("/")) return document.createTextNode(segment.text);
      return el("a", { href: segment.href.startsWith("#") ? addressOf(contents[state.locale], segment.href.slice(1)) : segment.href }, segment.text);
    }
    return el("strong", {}, segment.strong);
  });
}

function richElement<K extends keyof HTMLElementTagNameMap>(tag: K, text: Rich, attrs: Attrs = {}) {
  const node = el(tag, attrs);
  node.append(...rich(text));
  return node;
}

let state = { locale: initialLocale(), current: "" };

function codeBlock(sample: Sample, ui: HelpContent["ui"], caption?: string) {
  const button = el("button", { type: "button", class: "copy", "aria-label": ui.copyLabel.replace("{lang}", sample.lang.toUpperCase()) }, ui.copy);
  const status = el("span", { class: "sr-only", role: "status" });
  let timer = 0;
  const show = (text: string, failed: boolean) => {
    window.clearTimeout(timer);
    button.textContent = text;
    button.classList.toggle("is-failed", failed);
    status.textContent = text;
    timer = window.setTimeout(() => {
      button.textContent = ui.copy;
      button.classList.remove("is-failed");
      status.textContent = "";
    }, 2000);
  };
  button.addEventListener("click", () => {
    const clipboard = navigator.clipboard;
    if (!clipboard?.writeText) { show(ui.copyFailed, true); return; }
    clipboard.writeText(sample.code).then(() => show(ui.copied, false), () => show(ui.copyFailed, true));
  });
  const pre = el("pre", { tabindex: "0" }, el("code", { class: "language-" + sample.lang }, sample.code));
  return el("figure", { class: "code" },
    el("div", { class: "code-head" },
      el("span", { class: "code-lang" }, sample.lang),
      caption ? el("figcaption", {}, caption) : null,
      button, status),
    pre);
}

function table(head: string[], rows: Rich[][]) {
  return el("div", { class: "table-wrap" },
    el("table", {},
      el("thead", {}, el("tr", {}, ...head.map(label => el("th", { scope: "col" }, label)))),
      el("tbody", {}, ...rows.map(row => el("tr", {}, ...row.map((cell, index) => richElement("td", cell, { "data-label": head[index] })))))));
}

/**
 * Diagrams: the Mermaid bundle is fetched only when the first diagram comes
 * near the viewport. Until then, and if rendering fails, the source is shown.
 */
let mermaidLoader: Promise<typeof import("mermaid").default> | undefined;
let diagramCount = 0;
const diagramObserver = "IntersectionObserver" in window
  ? new IntersectionObserver(entries => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      diagramObserver!.unobserve(entry.target);
      void drawDiagram(entry.target as HTMLElement);
    }
  }, { rootMargin: "400px 0px" })
  : undefined;

function loadMermaid() {
  mermaidLoader ??= import("mermaid").then(module => module.default);
  return mermaidLoader.then(mermaid => {
    mermaid.initialize({
      startOnLoad: false, securityLevel: "strict", theme: isDark() ? "dark" : "neutral",
      fontFamily: getComputedStyle(document.body).fontFamily, themeVariables: { fontSize: "14px" },
      flowchart: { htmlLabels: true, useMaxWidth: true }, sequence: { useMaxWidth: true, wrap: true, width: 140, actorMargin: 40 },
    });
    return mermaid;
  });
}

async function drawDiagram(box: HTMLElement) {
  const source = box.dataset.source ?? "";
  try {
    const mermaid = await loadMermaid();
    const { svg } = await mermaid.render("diagram-" + ++diagramCount, source);
    if (!box.isConnected) return;
    // Mermaid output with securityLevel "strict" is sanitized; the sources ship with the page.
    box.innerHTML = svg;
    box.classList.add("is-drawn");
  } catch {
    box.classList.add("is-failed");
  }
}

function diagram(source: string, caption: string) {
  const box = el("div", { class: "diagram-box", role: "img", "aria-label": caption, tabindex: "0" },
    el("pre", { class: "diagram-source" }, source));
  box.dataset.source = source;
  if (diagramObserver) diagramObserver.observe(box);
  else void drawDiagram(box);
  return el("figure", { class: "diagram" }, box, el("figcaption", {}, caption));
}

// Drawn diagrams carry their colors, so they are drawn again when the scheme changes.
onThemeChange(() => {
  document.querySelectorAll<HTMLElement>(".diagram-box.is-drawn").forEach(box => { box.classList.remove("is-drawn"); void drawDiagram(box); });
});

/** Sizes of release files, in the reader's language. */
function fileSize(bytes: number) {
  const [unit, value] = bytes >= 1e6 ? ["megabyte", bytes / 1e6] : ["kilobyte", Math.max(bytes / 1e3, 0.1)];
  return new Intl.NumberFormat(state.locale, { style: "unit", unit, maximumFractionDigits: 1 }).format(value);
}

/** The release this page was built for: version, server image and downloads. */
function releaseBlock(ui: HelpContent["ui"]) {
  const { version, releases, release } = releaseInfo;
  const link = (href: string | null | undefined, text: string) => href ? el("a", { href }, text) : null;
  const all = link(releases, ui.releaseAll);
  if (!release) return el("div", { class: "release" }, el("p", {}, ui.releaseDevelopment.replace("{version}", version), " ", all));
  const date = release.published
    ? new Intl.DateTimeFormat(state.locale, { dateStyle: "long", timeZone: "UTC" }).format(new Date(release.published))
    : "";
  const summary = (date ? ui.releasePublished.replace("{date}", date) : ui.releaseFilesElsewhere).replace("{version}", release.tag);
  const files = release.assets?.length
    ? el("div", { class: "table-wrap" }, el("table", {},
      el("thead", {}, el("tr", {}, el("th", { scope: "col" }, ui.releaseFile), el("th", { scope: "col" }, ui.releaseSize))),
      el("tbody", {}, ...release.assets.map(file => el("tr", {},
        el("td", { "data-label": ui.releaseFile }, el("a", { href: file.url }, file.name)),
        el("td", { "data-label": ui.releaseSize }, fileSize(file.size)))))))
    : null;
  return el("div", { class: "release" },
    el("p", {}, summary, " ", el("a", { href: release.url }, ui.releaseNotes), " · ", all),
    el("p", {}, ui.releaseImage + ": ", el("code", {}, release.image)),
    files,
    files ? el("p", {}, ui.releaseChecksums) : null);
}

function block(item: Block, ui: HelpContent["ui"]): Node {
  switch (item.type) {
    case "p": return richElement("p", item.text);
    case "steps": return el("ol", { class: "steps" }, ...item.items.map(text => richElement("li", text)));
    case "list": return el("ul", { class: "bullets" }, ...item.items.map(text => richElement("li", text)));
    case "note": {
      const title = item.title ?? (item.tone === "warning" ? ui.warning : ui.note);
      return el("aside", { class: "callout is-" + item.tone, role: "note" }, el("strong", { class: "callout-title" }, title), richElement("p", item.text));
    }
    case "table": return table(item.head, item.rows);
    case "code": return codeBlock(item.sample, ui, item.caption);
    case "diagram": return diagram(item.source, item.caption);
    case "release": return releaseBlock(ui);
    case "flow":
      return el("ol", { class: "flow", "aria-label": item.label }, ...item.steps.map(step =>
        el("li", { class: "flow-step" }, el("strong", {}, step.title), step.detail ? el("span", {}, step.detail) : null)));
  }
}

interface Located { article: Chapter; group: Group; section?: string }

/** Finds the article for an id: an article or one of its sections. */
function locate(help: HelpContent, id: string): Located | undefined {
  for (const group of help.groups) {
    for (const article of group.articles) {
      if (article.id === id) return { article, group };
      if (article.sections.some(part => part.id === id)) return { article, group, section: id };
    }
  }
  return undefined;
}

/** The address of an article or section id; content links name ids ("#spring-boot") so they work in every language. */
function addressOf(help: HelpContent, id: string) {
  const place = locate(help, id);
  return place ? formatHelp(help.locale, place.article.id, place.section) : "#" + id;
}

function articleView(help: HelpContent, place: Located) {
  const { ui } = help;
  const { article, group } = place;
  const all = help.groups.flatMap(entry => entry.articles);
  const at = all.indexOf(article);
  const previous = all[at - 1], next = all[at + 1];
  const onPage = article.sections.length > 1
    ? el("nav", { class: "on-page", "aria-label": ui.onThisPage },
      el("p", { class: "on-page-title" }, ui.onThisPage),
      el("ol", {}, ...article.sections.map(part => el("li", {}, el("a", { href: "#" + part.id }, part.title)))))
    : null;
  return el("article", { class: "chapter", "aria-labelledby": article.id },
    el("p", { class: "crumb" }, group.title),
    el("h1", { id: article.id, tabindex: "-1" }, article.title),
    ...(article.intro ?? []).map(item => block(item, ui)),
    onPage,
    ...article.sections.map(part => el("section", { class: "part", "aria-labelledby": part.id },
      el("h2", { id: part.id }, part.title),
      ...part.blocks.map(item => block(item, ui)))),
    el("nav", { class: "pager", "aria-label": ui.previous + " / " + ui.next },
      previous ? el("a", { class: "pager-previous", href: formatHelp(help.locale, previous.id) }, el("span", {}, ui.previous), el("strong", {}, previous.title)) : el("span"),
      next ? el("a", { class: "pager-next", href: formatHelp(help.locale, next.id) }, el("span", {}, ui.next), el("strong", {}, next.title)) : el("span")));
}

/** An address that names no article: said inside the help center, with its menu and a way home. */
const missingCopy: Record<HelpLocale, [string, string, string]> = {
  "zh-CN": ["找不到这篇文章", "地址可能有误，或这篇文章已经不存在。", "返回帮助中心首页"],
  "en-US": ["Article not found", "The address may be wrong, or the article no longer exists.", "Go to the help center home"],
  "ms-MY": ["Artikel tidak ditemui", "Alamat mungkin salah, atau artikel ini tidak lagi wujud.", "Pergi ke laman utama pusat bantuan"],
};
function missingView(help: HelpContent) {
  const [title, body, home] = missingCopy[help.locale];
  return el("article", { class: "chapter", "aria-labelledby": "missing-title" },
    el("h1", { id: "missing-title", tabindex: "-1" }, title),
    el("p", {}, body),
    el("p", {}, el("a", { href: formatHelp(help.locale, help.groups[0].articles[0].id) }, home)));
}

function menuList(help: HelpContent, current: string) {
  return el("div", { class: "toc-groups" }, ...help.groups.map(group =>
    el("section", { class: "toc-group", "aria-labelledby": "menu-" + group.id },
      el("p", { class: "toc-group-title", id: "menu-" + group.id }, group.title),
      el("ol", { class: "toc-list" }, ...group.articles.map(article => {
        const link = el("a", { href: formatHelp(help.locale, article.id), "data-target": article.id }, article.title);
        if (article.id === current) link.setAttribute("aria-current", "page");
        return el("li", {}, link);
      })))));
}

let teardown: (() => void) | undefined;

/** Draws the help center for an article, or the not-found state when `place` is undefined. */
function render(place: Located | undefined) {
  teardown?.();
  const help = contents[state.locale];
  const { ui } = help;
  state.current = place?.article.id ?? "";
  document.documentElement.lang = state.locale;
  document.title = (place ? place.article.title : missingCopy[state.locale][0]) + " · " + ui.title + " · " + ui.brand;

  const select = el("select", { id: "help-language" }, ...languages.map(([value, label]) => {
    const option = el("option", { value }, label);
    option.selected = value === state.locale;
    return option;
  }));
  select.addEventListener("change", () => switchLocale(select.value as HelpLocale));

  const { version, releases, release } = releaseInfo;
  const versionHref = release?.url ?? releases;
  const versionLabel = release ? ui.releaseLabel.replace("{version}", version) : ui.releaseDevelopment.replace("{version}", version);
  const header = el("header", { class: "help-mast" },
    el("a", { class: "help-brand", href: formatHelp(state.locale, help.groups[0].articles[0].id) }, ui.brand, el("span", { class: "help-brand-sub" }, ui.title)),
    versionHref
      ? el("a", { class: "help-version", href: versionHref, "aria-label": versionLabel, title: versionLabel }, version)
      : el("span", { class: "help-version", title: versionLabel }, version),
    !staticPages ? el("nav", { class: "help-links", "aria-label": ui.brand },
      el("a", { href: "/" }, ui.openApp),
      el("a", { href: "/console" }, ui.console),
      el("a", { href: "/docs" }, ui.apiReference)) : null,
    el("div", { class: "help-language" }, el("label", { for: "help-language" }, ui.language), select, themeSwitch(state.locale)));

  // The header stays at the top; the sticky contents and anchors follow its height.
  const measure = new ResizeObserver(() => {
    if (!header.isConnected) return measure.disconnect();
    document.documentElement.style.setProperty("--mast-h", header.offsetHeight + "px");
  });
  measure.observe(header);

  const menu = el("details", { class: "toc-menu" }, el("summary", {}, ui.contents), menuList(help, state.current));
  menu.open = wide.matches;
  const toc = el("nav", { class: "help-toc", "aria-label": ui.contents }, menu);
  toc.addEventListener("click", event => {
    if ((event.target as Element).closest("a") && !wide.matches) menu.open = false;
  });
  const syncMenu = () => { menu.open = wide.matches; };
  wide.addEventListener("change", syncMenu);

  const main = el("main", { id: "content", class: "help-content", tabindex: "-1" }, place ? articleView(help, place) : missingView(help));

  const root = document.getElementById("help")!;
  root.replaceChildren(
    el("a", { class: "skip", href: "#content" }, ui.skip),
    header,
    el("div", { class: "help-layout" }, toc, main));

  teardown = () => { wide.removeEventListener("change", syncMenu); };
}

/** The page drawn last, so a change of fragment alone only scrolls. */
let drawn = "";
const lastHelp = "help";

/**
 * Shows what the address names. The bare entry goes to the remembered article
 * (or the ?lang= language's first one); an old "#id" link goes to the article
 * holding that id; a section id in the path becomes the article with a #section.
 */
/**
 * Moves to the canonical address. The first apply runs while startHistory is
 * still returning, before `nav` exists, so the move waits for it.
 */
function redirect(url: string) {
  queueMicrotask(() => nav.go(url, { replace: true }));
}

function apply(route: HelpRoute) {
  if (route.page === "entry") {
    const linked = supported(route.lang);
    const old = sectionID();
    const remembered = linked || old ? undefined : lastLocation.read(lastHelp);
    const previous = remembered?.startsWith(base + "/help/") ? remembered : undefined;
    const locale = linked ?? state.locale;
    const help = contents[locale];
    const place = old ? locate(help, old) : undefined;
    redirect(place ? formatHelp(locale, place.article.id, place.section) : old ? formatHelp(locale, old)
      : previous ?? formatHelp(locale, help.groups[0].articles[0].id));
    return;
  }
  if (route.page === "article") state.locale = route.locale;
  const help = contents[state.locale];
  if (route.page === "article" && !route.article) { redirect(formatHelp(state.locale, help.groups[0].articles[0].id)); return; }
  const place = route.page === "article" ? locate(help, route.article!) : undefined;
  if (place?.section) { redirect(formatHelp(state.locale, place.article.id, place.section)); return; }
  const key = state.locale + "|" + (place?.article.id ?? location.pathname);
  if (key === drawn) return;
  const first = !drawn;
  drawn = key;
  render(place);
  if (place) lastLocation.write(lastHelp, location.pathname + location.hash);
  // Instant: smooth scrolling would be cut short by the layout work of a new article.
  const target = document.getElementById(sectionID());
  if (target) target.scrollIntoView({ block: "start", behavior: "instant" });
  else window.scrollTo({ top: 0, behavior: "instant" });
  // A new article moves focus to its title for screen readers.
  if (!first) document.querySelector<HTMLElement>("#content h1")?.focus({ preventScroll: true });
}

function sectionID() {
  try { return decodeURIComponent(location.hash.slice(1)); } catch { return ""; }
}

function switchLocale(locale: HelpLocale) {
  state = { locale, current: state.current };
  store(locale);
  nav.go(formatHelp(locale, state.current || undefined) + location.hash, { replace: true });
  document.getElementById("help-language")?.focus({ preventScroll: true });
}

// Menu entries and pager links change the path; section links on the page only the fragment.
const nav = startHistory({
  parse: (path, search) => {
    if (staticPages && (path === base || path === base + "/")) return parseHelp("/help", search);
    return parseHelp(path.startsWith(base + "/") ? path.slice(base.length) : "", search);
  },
  owns: path => path.startsWith(base + "/help/") || path === base + "/help",
  apply,
  scrollers: [{ selector: "html" }],
});
addEventListener("hashchange", () => {
  const route = nav.route();
  if (route.page !== "article" || !route.article || !locate(contents[route.locale], route.article)) return;
  lastLocation.write(lastHelp, location.pathname + location.hash);
});
