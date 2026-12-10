import "./theme.css";
import "./help.css";
import { isDark, onThemeChange, themeSwitch } from "./theme";
import en from "./help/en-US";
import ms from "./help/ms-MY";
import zh from "./help/zh-CN";
import { architecture } from "./help/architecture";
import type { Block, Chapter, Group, HelpContent, HelpLocale, Rich, Sample } from "./help/types";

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
    if ("href" in segment) return el("a", { href: segment.href }, segment.text);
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
    case "flow":
      return el("ol", { class: "flow", "aria-label": item.label }, ...item.steps.map(step =>
        el("li", { class: "flow-step" }, el("strong", {}, step.title), step.detail ? el("span", {}, step.detail) : null)));
  }
}

/** Links from earlier versions of the single-page help center keep working. */
const aliases: Record<string, string> = {
  overview: "introduction", architecture: "how-it-works", b2b2c: "orgs-queues-context", "b2b2c-revoke": "revoke", "b2b2c-destinations": "who-talks", "b2b2c-queues": "queue-routing", "b2b2c-context": "item-context", "queue-experience": "visitor",
  administration: "workbench", clients: "web-sdk",
};

interface Located { article: Chapter; group: Group; section?: string }

/** Finds the article for an id: an article, one of its sections, or an old chapter id. */
function locate(help: HelpContent, raw: string): Located {
  const id = aliases[raw] ?? raw;
  for (const group of help.groups) {
    for (const article of group.articles) {
      if (article.id === id) return { article, group };
      if (article.sections.some(part => part.id === id)) return { article, group, section: id };
    }
  }
  return { article: help.groups[0].articles[0], group: help.groups[0] };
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
      previous ? el("a", { class: "pager-previous", href: "#" + previous.id }, el("span", {}, ui.previous), el("strong", {}, previous.title)) : el("span"),
      next ? el("a", { class: "pager-next", href: "#" + next.id }, el("span", {}, ui.next), el("strong", {}, next.title)) : el("span")));
}

function menuList(help: HelpContent, current: string) {
  return el("div", { class: "toc-groups" }, ...help.groups.map(group =>
    el("section", { class: "toc-group", "aria-labelledby": "menu-" + group.id },
      el("p", { class: "toc-group-title", id: "menu-" + group.id }, group.title),
      el("ol", { class: "toc-list" }, ...group.articles.map(article => {
        const link = el("a", { href: "#" + article.id, "data-target": article.id }, article.title);
        if (article.id === current) link.setAttribute("aria-current", "page");
        return el("li", {}, link);
      })))));
}

let teardown: (() => void) | undefined;

/** The id in the address: an article, a section, or nothing for the first article. */
function hashId() { return decodeURIComponent(location.hash.slice(1)); }

function render() {
  teardown?.();
  const help = contents[state.locale];
  const { ui } = help;
  const place = locate(help, hashId());
  state.current = place.article.id;
  document.documentElement.lang = state.locale;
  document.title = place.article.title + " · " + ui.title + " · " + ui.brand;

  const select = el("select", { id: "help-language" }, ...languages.map(([value, label]) => {
    const option = el("option", { value }, label);
    option.selected = value === state.locale;
    return option;
  }));
  select.addEventListener("change", () => switchLocale(select.value as HelpLocale));

  const header = el("header", { class: "help-mast" },
    el("a", { class: "help-brand", href: "#" + help.groups[0].articles[0].id }, ui.brand, el("span", { class: "help-brand-sub" }, ui.title)),
    el("nav", { class: "help-links", "aria-label": ui.brand },
      el("a", { href: "./" }, ui.openApp),
      el("a", { href: "./console.html" }, ui.console),
      el("a", { href: "/docs" }, ui.apiReference)),
    el("div", { class: "help-language" }, el("label", { for: "help-language" }, ui.language), select, themeSwitch(state.locale)));

  // The header stays at the top; the sticky contents and anchors follow its height.
  const measure = new ResizeObserver(() => {
    if (!header.isConnected) return measure.disconnect();
    document.documentElement.style.setProperty("--mast-h", header.offsetHeight + "px");
  });
  measure.observe(header);

  const menu = el("details", { class: "toc-menu" }, el("summary", {}, ui.contents), menuList(help, place.article.id));
  menu.open = wide.matches;
  const toc = el("nav", { class: "help-toc", "aria-label": ui.contents }, menu);
  toc.addEventListener("click", event => {
    if ((event.target as Element).closest("a") && !wide.matches) menu.open = false;
  });
  const syncMenu = () => { menu.open = wide.matches; };
  wide.addEventListener("change", syncMenu);

  const main = el("main", { id: "content", class: "help-content", tabindex: "-1" }, articleView(help, place));

  const root = document.getElementById("help")!;
  root.replaceChildren(
    el("a", { class: "skip", href: "#content" }, ui.skip),
    header,
    el("div", { class: "help-layout" }, toc, main));

  teardown = () => { wide.removeEventListener("change", syncMenu); };
  return place;
}

function show(focus: boolean) {
  const place = render();
  // Instant: smooth scrolling would be cut short by the layout work of a new article.
  const target = place.section ? document.getElementById(place.section) : null;
  if (target) target.scrollIntoView({ block: "start", behavior: "instant" });
  else window.scrollTo({ top: 0, behavior: "instant" });
  if (focus) document.getElementById(place.article.id)?.focus({ preventScroll: true });
}

function switchLocale(locale: HelpLocale) {
  state = { locale, current: state.current };
  store(locale);
  const url = new URL(location.href);
  url.searchParams.set("lang", locale);
  history.replaceState(history.state, "", url.pathname + url.search + url.hash);
  show(false);
  document.getElementById("help-language")?.focus({ preventScroll: true });
}

history.scrollRestoration = "manual";
// Each menu entry, section link and pager link changes the hash; the page
// shows that article and moves focus to its title for screen readers.
window.addEventListener("hashchange", () => show(true));
show(false);
