import "./help.css";
import en from "./help/en-US";
import ms from "./help/ms-MY";
import zh from "./help/zh-CN";
import { architecture } from "./help/architecture";
import type { Block, Chapter, HelpContent, HelpLocale, Rich, Sample } from "./help/types";

/**
 * Public help center. The page is rendered from structured content with DOM
 * APIs only (no innerHTML), so no text is ever interpreted as markup.
 */

/** The architecture chapter (diagrams) follows the B2B2C chapter in every locale. */
function withArchitecture(help: HelpContent): HelpContent {
  const at = help.chapters.findIndex(entry => entry.id === "b2b2c") + 1;
  const chapters = [...help.chapters];
  chapters.splice(at > 0 ? at : chapters.length, 0, architecture(help.locale));
  return { ...help, chapters };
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
const darkScheme = window.matchMedia("(prefers-color-scheme: dark)");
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
      startOnLoad: false, securityLevel: "strict", theme: darkScheme.matches ? "dark" : "neutral",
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

darkScheme.addEventListener("change", () => {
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

function chapter(entry: Chapter, ui: HelpContent["ui"]) {
  return el("section", { class: "chapter", "aria-labelledby": entry.id },
    el("h2", { id: entry.id }, entry.title),
    ...(entry.intro ?? []).map(item => block(item, ui)),
    ...entry.sections.map(part => el("section", { class: "part", "aria-labelledby": part.id },
      el("h3", { id: part.id }, part.title),
      ...part.blocks.map(item => block(item, ui)))),
    el("p", { class: "to-top" }, el("a", { href: "#top" }, ui.backToTop)));
}

function contentsList(help: HelpContent) {
  return el("ol", { class: "toc-list" }, ...help.chapters.map(entry =>
    el("li", {},
      el("a", { href: "#" + entry.id, "data-target": entry.id }, entry.title),
      el("ol", {}, ...entry.sections.map(part => el("li", {}, el("a", { href: "#" + part.id, "data-target": part.id }, part.title)))))));
}

let teardown: (() => void) | undefined;

function render() {
  teardown?.();
  const help = contents[state.locale];
  const { ui } = help;
  document.documentElement.lang = state.locale;
  document.title = ui.title + " · " + ui.brand;

  const select = el("select", { id: "help-language" }, ...languages.map(([value, label]) => {
    const option = el("option", { value }, label);
    option.selected = value === state.locale;
    return option;
  }));
  select.addEventListener("change", () => switchLocale(select.value as HelpLocale));

  const header = el("header", { class: "help-mast" },
    el("a", { class: "help-brand", href: "./" }, ui.brand),
    el("nav", { class: "help-links", "aria-label": ui.brand },
      el("a", { href: "./" }, ui.openApp),
      el("a", { href: "./console.html" }, ui.console),
      el("a", { href: "/docs" }, ui.apiReference)),
    el("div", { class: "help-language" }, el("label", { for: "help-language" }, ui.language), select));

  const menu = el("details", { class: "toc-menu" }, el("summary", {}, ui.contents), contentsList(help));
  menu.open = wide.matches;
  const toc = el("nav", { class: "help-toc", "aria-label": ui.contents }, menu);
  toc.addEventListener("click", event => {
    if ((event.target as Element).closest("a") && !wide.matches) menu.open = false;
  });
  const syncMenu = () => { menu.open = wide.matches; };
  wide.addEventListener("change", syncMenu);

  const main = el("main", { id: "content", class: "help-content", tabindex: "-1" },
    el("h1", {}, ui.title),
    el("p", { class: "tagline" }, ui.tagline),
    ...help.chapters.map(entry => chapter(entry, ui)));

  const root = document.getElementById("help")!;
  root.replaceChildren(
    el("a", { class: "skip", href: "#content" }, ui.skip),
    el("div", { id: "top" }),
    header,
    el("div", { class: "help-layout" }, toc, main));

  // Mark the section being read in the table of contents.
  const headings = Array.from(main.querySelectorAll<HTMLElement>("h2[id], h3[id]"));
  const links = new Map(Array.from(toc.querySelectorAll<HTMLAnchorElement>("a[data-target]")).map(link => [link.dataset.target!, link]));
  let frame = 0;
  const update = () => {
    frame = 0;
    let current = headings[0]?.id ?? "";
    for (const heading of headings) {
      if (heading.getBoundingClientRect().top <= 120) current = heading.id;
      else break;
    }
    if (current === state.current && links.get(current)?.hasAttribute("aria-current")) return;
    state.current = current;
    for (const [id, link] of links) {
      if (id === current) link.setAttribute("aria-current", "location");
      else link.removeAttribute("aria-current");
    }
  };
  const schedule = () => { if (!frame) frame = window.requestAnimationFrame(update); };
  const observer = "IntersectionObserver" in window ? new IntersectionObserver(schedule, { rootMargin: "0px 0px -60% 0px" }) : undefined;
  headings.forEach(heading => observer?.observe(heading));
  window.addEventListener("scroll", schedule, { passive: true });
  update();

  teardown = () => {
    observer?.disconnect();
    window.removeEventListener("scroll", schedule);
    wide.removeEventListener("change", syncMenu);
    if (frame) window.cancelAnimationFrame(frame);
  };
}

function scrollToId(id: string) {
  const target = id ? document.getElementById(id) : null;
  // Instant: smooth scrolling would be cut short by layout work right after a render.
  if (target) target.scrollIntoView({ block: "start", behavior: "instant" });
  else window.scrollTo({ top: 0, behavior: "instant" });
}

function switchLocale(locale: HelpLocale) {
  const reading = state.current;
  state = { locale, current: "" };
  store(locale);
  const url = new URL(location.href);
  url.searchParams.set("lang", locale);
  history.replaceState(history.state, "", url.pathname + url.search + url.hash);
  render();
  // Keep the reader in the same place after the text changes length.
  if (reading && window.scrollY > 0) scrollToId(reading);
  document.getElementById("help-language")?.focus({ preventScroll: true });
}

render();
if (location.hash) {
  // The anchor did not exist when the browser parsed the URL; jump to it now and keep it.
  history.scrollRestoration = "manual";
  scrollToId(decodeURIComponent(location.hash.slice(1)));
}
