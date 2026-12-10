/**
 * A searchable picker for lists that may be too long to load at once, such as
 * queues and staff. It enhances a <select>: the select stays in the form,
 * hidden, holding only the chosen option, so `select.value`, FormData and
 * "change" listeners keep working. The text field searches as you type, the
 * list loads one page at a time from the server, and "More" fetches the next.
 */

import { type StaffRef, type SupportClient, staffName } from "./sdk";

export interface Choice { value: string; label: string }
export interface ChoicePage { items: Choice[]; next?: string }
export interface SearchSelectText { search: string; loading: string; empty: string; failed: string; more: string }

export interface SearchSelect {
  readonly input: HTMLInputElement;
  /** Shows a choice as selected without a "change" event; none clears it. */
  set(choice?: Choice): void;
  /** Re-reads the texts and the label of a fixed choice after a language change. */
  relabel(): void;
  /** Forgets the loaded pages, for a new session or after the list changed. */
  reset(): void;
}

const copy = {
  "zh-CN": { queue: "搜索队列名称", staff: "搜索登录名或姓名", loading: "加载中…", empty: "没有匹配的结果", failed: "加载失败，请重试。", more: "加载更多" },
  "en-US": { queue: "Search queue names", staff: "Search logins or names", loading: "Loading…", empty: "No matches", failed: "Could not load. Try again.", more: "Load more" },
  "ms-MY": { queue: "Cari nama baris gilir", staff: "Cari log masuk atau nama", loading: "Memuatkan…", empty: "Tiada padanan", failed: "Tidak dapat dimuatkan. Cuba lagi.", more: "Muat lagi" },
};

/** The picker texts in a language, for a list of queues or of staff. */
export function pickerText(locale: string, kind: "queue" | "staff"): SearchSelectText {
  const text = copy[locale as keyof typeof copy] ?? copy["zh-CN"];
  return { search: text[kind], loading: text.loading, empty: text.empty, failed: text.failed, more: text.more };
}

/** Pages of the session's queues whose names contain the search text. */
export function queueChoices(client: () => SupportClient | undefined) {
  return async (q: string, cursor: string): Promise<ChoicePage> => {
    const active = client();
    if (!active) return { items: [] };
    const page = await active.queues({ q, cursor, limit: 30 });
    return { items: page.items.map(queue => ({ value: queue.id, label: queue.name })), next: page.next_cursor };
  };
}

/** Pages of enabled staff whose login or name contains the search text. */
export function staffChoices(client: () => SupportClient | undefined) {
  return staffPages((q, after) => client()?.staffMembers({ q, after, enabled: true }));
}

/**
 * Pages from a staff list that returns up to 100 people after a login, such
 * as transfer targets or ticket assignees; undefined when there is no session.
 */
export function staffPages(page: (q: string, after: string) => Promise<StaffRef[]> | undefined) {
  return async (q: string, cursor: string): Promise<ChoicePage> => {
    const rows = await page(q, cursor);
    if (!rows) return { items: [] };
    return {
      items: rows.map(member => ({ value: member.id, label: staffName(member) === member.login ? member.login : staffName(member) + " · " + member.login })),
      next: rows.length === 100 ? rows[rows.length - 1].login : undefined,
    };
  };
}

let count = 0;
const delay = 250;

export function searchSelect(select: HTMLSelectElement, options: {
  /** One page of choices matching the search text, after a cursor. */
  load(query: string, cursor: string): Promise<ChoicePage>;
  /** Choices listed before the server's, such as "All queues"; filtered by the search text here. */
  fixed?(): Choice[];
  text(): SearchSelectText;
}): SearchSelect {
  const id = "search-select-" + ++count;
  const wrap = document.createElement("div");
  wrap.className = "search-select";
  const input = document.createElement("input");
  input.type = "search";
  input.autocomplete = "off";
  input.spellcheck = false;
  input.maxLength = 100;
  input.setAttribute("role", "combobox");
  input.setAttribute("aria-autocomplete", "list");
  input.setAttribute("aria-expanded", "false");
  input.setAttribute("aria-controls", id + "-list");
  // The labels keep pointing at the select, which other code may look up by
  // them; they name the field and move focus to it. A select that is not in
  // the document yet has no labels, so its siblings are searched instead.
  const labels = select.labels.length || !select.id ? Array.from(select.labels)
    : Array.from(select.parentElement?.querySelectorAll<HTMLLabelElement>(`label[for="${CSS.escape(select.id)}"]`) ?? []);
  labels.forEach((label, i) => {
    label.id ||= id + "-label-" + i;
    label.addEventListener("click", event => { event.preventDefault(); input.focus(); });
  });
  if (labels.length) input.setAttribute("aria-labelledby", labels.map(label => label.id).join(" "));
  input.id = id + "-input";
  const list = document.createElement("ul");
  list.id = id + "-list";
  list.className = "search-select-list";
  list.setAttribute("role", "listbox");
  list.hidden = true;
  wrap.append(input, list);
  select.hidden = true;
  select.tabIndex = -1;
  input.required = select.required;
  select.required = false;
  select.after(wrap);

  let chosen: Choice | undefined = select.selectedOptions[0] ? { value: select.value, label: select.selectedOptions[0].text } : undefined;
  let items: Choice[] = [];
  let next = "";
  let phase: "idle" | "loading" | "failed" = "idle";
  let active = -1;
  let query = "";
  let generation = 0;
  let timer = 0;
  /** The first page of the empty search, kept so reopening the picker is instant. */
  let first: ChoicePage | undefined;

  const open = () => !list.hidden;
  function showChosen() {
    input.value = chosen?.label ?? "";
    select.replaceChildren(...(chosen ? [new Option(chosen.label, chosen.value, true, true)] : []));
  }

  function rows(): (Choice | "more")[] {
    const needle = query.trim().toLowerCase();
    const fixed = (options.fixed?.() ?? []).filter(choice => !needle || choice.label.toLowerCase().includes(needle));
    return [...fixed, ...items, ...(next && phase === "idle" ? ["more" as const] : [])];
  }

  function draw() {
    const text = options.text();
    input.placeholder = text.search;
    const all = rows();
    active = Math.min(active, all.length - 1);
    const nodes = all.map((row, i) => {
      const option = document.createElement("li");
      option.id = id + "-" + i;
      option.setAttribute("role", "option");
      option.className = row === "more" ? "search-select-more" : "";
      option.textContent = row === "more" ? text.more : row.label;
      option.setAttribute("aria-selected", String(i === active));
      if (row !== "more" && row.value === chosen?.value) option.dataset.chosen = "";
      option.addEventListener("pointerdown", event => event.preventDefault());
      option.addEventListener("click", () => pick(i));
      return option;
    });
    const status = phase === "loading" ? text.loading : phase === "failed" ? text.failed : all.length ? "" : text.empty;
    if (status) {
      const note = document.createElement("li");
      note.className = "search-select-note";
      note.setAttribute("aria-live", "polite");
      note.textContent = status;
      nodes.push(note);
    }
    list.replaceChildren(...nodes);
    if (active >= 0) {
      input.setAttribute("aria-activedescendant", id + "-" + active);
      list.children[active]?.scrollIntoView({ block: "nearest" });
    } else input.removeAttribute("aria-activedescendant");
  }

  async function fetchPage(more: boolean) {
    const request = ++generation;
    const term = query.trim();
    if (!more && !term && first) {
      items = first.items;
      next = first.next ?? "";
      phase = "idle";
      draw();
      return;
    }
    phase = "loading";
    if (!more) { items = []; next = ""; }
    draw();
    try {
      const page = await options.load(term, more ? next : "");
      if (request !== generation) return;
      if (!more && !term) first = page;
      items = more ? [...items, ...page.items] : page.items;
      next = page.next ?? "";
      phase = "idle";
    } catch {
      if (request !== generation) return;
      phase = "failed";
    }
    draw();
  }

  function show() {
    if (open()) return;
    list.hidden = false;
    input.setAttribute("aria-expanded", "true");
    query = "";
    active = -1;
    // Typing replaces the chosen label rather than searching for it plus the new text.
    input.select();
    void fetchPage(false);
  }
  function hide() {
    if (!open()) return;
    window.clearTimeout(timer);
    generation++;
    list.hidden = true;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
    showChosen();
  }
  function pick(index: number) {
    const row = rows()[index];
    if (!row) return;
    if (row === "more") { active = index; void fetchPage(true); return; }
    const changed = row.value !== chosen?.value;
    chosen = row;
    hide();
    if (changed) select.dispatchEvent(new Event("change", { bubbles: true }));
  }

  input.addEventListener("focus", show);
  input.addEventListener("click", show);
  input.addEventListener("blur", hide);
  input.addEventListener("input", () => {
    if (!open()) { list.hidden = false; input.setAttribute("aria-expanded", "true"); }
    query = input.value;
    active = -1;
    window.clearTimeout(timer);
    timer = window.setTimeout(() => void fetchPage(false), delay);
  });
  input.addEventListener("keydown", event => {
    const total = rows().length;
    switch (event.key) {
      case "ArrowDown":
      case "ArrowUp":
        event.preventDefault();
        if (!open()) { show(); return; }
        if (!total) return;
        active = event.key === "ArrowDown" ? (active + 1) % total : (active <= 0 ? total - 1 : active - 1);
        draw();
        return;
      case "Enter":
        if (open() && active >= 0) { event.preventDefault(); pick(active); }
        return;
      case "Escape":
        if (open()) { event.preventDefault(); hide(); }
        return;
    }
  });

  showChosen();
  return {
    input,
    set(choice) { chosen = choice; showChosen(); },
    relabel() {
      const fixed = chosen && options.fixed?.().find(choice => choice.value === chosen!.value);
      if (fixed) chosen = fixed;
      if (!open()) showChosen();
      input.placeholder = options.text().search;
      if (open()) draw();
    },
    reset() { first = undefined; items = []; next = ""; hide(); },
  };
}
