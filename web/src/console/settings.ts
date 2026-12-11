import { APIError, type ConsoleSetting, type ConsoleSettingChange, type ConsoleSettingValue, type SupportClient } from "../sdk";
import { Freshness, type ConsoleAddress, type View, badge, dateTime, duration, errorText, h, notice, num, t, table, tCount, tOr } from "./ui";

/** The sources accepted by `geoip.sources` when the server does not list them in `limits.values`. */
const geoipSources = ["geolite2", "ip2location", "dbip", "ip2region"];

interface Draft {
  value: string | boolean | string[];
  reason: string;
  confirm?: "save" | "reset";
  busy?: boolean;
  message?: { text: string; tone: "bad" | "warn" };
}

const control = /[\u0000-\u001f\u007f]/;
const fieldID = (name: string, part: string) => "setting-" + name.replace(/[^a-z0-9_-]/gi, "_") + "-" + part;

/** Shows a server value in the editor's input format. Durations may arrive as seconds or as Go text. */
function editable(setting: ConsoleSetting): Draft["value"] {
  const { type, value } = setting;
  if (type === "boolean") return value === true;
  if (type === "list") return Array.isArray(value) ? value.map(String) : [];
  if (type === "secret") return "";
  if (type === "duration" && typeof value === "number") return goDuration(value);
  if (type === "duration" && typeof value === "string") return tidyDuration(value);
  return value === null || value === undefined ? "" : String(value);
}

/** Shortens Go durations such as "12h0m0s" to "12h". */
function tidyDuration(value: string) {
  return value.replace(/(\d)m0s$/, "$1m").replace(/(\d)h0m$/, "$1h").replace(/^0s$/, "0s");
}

function goDuration(seconds: number) {
  if (seconds % 3600 === 0) return seconds / 3600 + "h";
  if (seconds % 60 === 0) return seconds / 60 + "m";
  return seconds + "s";
}

function display(setting: ConsoleSetting): Node | string {
  const { type, value } = setting;
  if (setting.secret || type === "secret") return badge(setting.configured ? t("configured") : t("notConfigured"), setting.configured ? "ok" : "");
  if (type === "boolean") return value ? t("on") : t("off");
  if (type === "list") return Array.isArray(value) && value.length ? value.join(", ") : t("empty");
  if (type === "duration" && typeof value === "number") return duration(value);
  if (type === "duration" && typeof value === "string") return tidyDuration(value);
  if ((type === "integer" || type === "number") && typeof value === "number") return num(value, 3);
  return value === null || value === "" ? t("empty") : String(value);
}

function limits(setting: ConsoleSetting) {
  const l = setting.limits;
  if (!l) return "";
  const part = (value: number | string | undefined) => typeof value === "number" ? num(value, 3) : value ?? "";
  if (l.values?.length) return l.values.join(", ");
  if (setting.type === "duration" && typeof l.min === "number" && typeof l.max === "number") return goDuration(l.min) + "–" + goDuration(l.max);
  if (l.min !== undefined || l.max !== undefined) return part(l.min) + "–" + part(l.max);
  if (l.min_length !== undefined || l.max_length !== undefined) return t("length", { range: part(l.min_length ?? 0) + "–" + part(l.max_length) });
  return "";
}

/** Runtime settings for operators, grouped, each with an inline editor. */
export function settingsView(client: SupportClient, deny: (cause: unknown) => boolean, address: ConsoleAddress): View {
  const element = h("div", { class: "view" });
  const freshness = new Freshness();
  const drafts = new Map<string, Draft>();
  const notes = new Map<string, string>();
  let settings: ConsoleSetting[] | undefined;
  let request = 0;
  /** The setting whose editor the address opens (/console/settings/{name}). */
  let wanted = "";

  /** Opens the wanted setting's editor once the list has it; editors of other settings close. */
  function openWanted() {
    for (const name of drafts.keys()) if (name !== wanted) drafts.delete(name);
    const setting = settings?.find(item => item.name === wanted);
    if (setting?.editable && !drafts.has(wanted)) {
      drafts.set(wanted, { value: editable(setting), reason: "" });
      notes.delete(wanted);
      return true;
    }
    return false;
  }

  function render() {
    const focused = document.activeElement?.id;
    const nodes: Node[] = [h("h1", {}, t("navSettings")), h("p", { class: "lead" }, t("settingsHelp"))];
    if (!settings) nodes.push(freshness.line(false));
    else if (freshness.failed) nodes.push(freshness.line(true));
    if (settings && !settings.length) nodes.push(notice(t("noSettings")));
    if (settings && wanted && !settings.some(setting => setting.name === wanted)) nodes.push(notice(t("notFound") + " · " + wanted, "warn"));
    const groups = new Map<string, ConsoleSetting[]>();
    for (const setting of settings ?? []) groups.set(setting.group, [...groups.get(setting.group) ?? [], setting]);
    for (const [group, items] of groups) {
      const id = "group-" + group.replace(/[^a-z0-9_-]/gi, "_");
      nodes.push(h("section", { class: "panel", "aria-labelledby": id }, h("h2", { id }, tOr("group_" + group, group)), ...items.map(row)));
    }
    element.replaceChildren(...nodes);
    if (focused) document.getElementById(focused)?.focus();
  }

  function row(setting: ConsoleSetting) {
    const draft = drafts.get(setting.name);
    const edit = h("button", { type: "button", class: "outline", id: fieldID(setting.name, "edit"), disabled: !setting.editable || !!draft,
      "aria-describedby": setting.editable ? undefined : fieldID(setting.name, "locked") }, t("edit"));
    edit.addEventListener("click", () => address.go({ page: "settings", setting: setting.name }));
    const range = limits(setting);
    return h("article", { class: "setting", id: fieldID(setting.name, "row") },
      h("div", { class: "setting-head" },
        h("div", { class: "setting-name" }, h("strong", {}, tOr("setting:" + setting.name, setting.name)), h("code", {}, setting.name), badge(t(("source_" + setting.source) as "source_console"), "source-" + setting.source)),
        h("div", { class: "setting-value" }, display(setting)),
        h("div", { class: "setting-limits" }, range ? h("small", {}, t("limits") + ": " + range) : null),
        h("div", { class: "setting-actions" }, edit)),
      setting.editable ? null : h("p", { class: "hint", id: fieldID(setting.name, "locked") }, setting.secret || setting.type === "secret" ? t("secretLocked") : t("notEditable")),
      draft ? editor(setting, draft) : null,
      notes.has(setting.name) ? h("p", { class: "notice ok", role: "status" }, notes.get(setting.name)!) : null);
  }

  function valueField(setting: ConsoleSetting, draft: Draft) {
    const id = fieldID(setting.name, "value");
    const l = setting.limits ?? {};
    const label = h("label", { for: id }, t("value"));
    switch (setting.type) {
      case "boolean": {
        const input = h("input", { id, type: "checkbox", role: "switch", checked: draft.value === true, "aria-labelledby": id + "-label" }) as HTMLInputElement;
        const state = h("span", {}, draft.value === true ? t("on") : t("off"));
        input.addEventListener("change", () => { draft.value = input.checked; state.textContent = input.checked ? t("on") : t("off"); });
        return h("div", { class: "field" }, h("span", { class: "field-label", id: id + "-label" }, t("value")),
          h("label", { class: "switch", for: id }, input, state));
      }
      case "list": {
        const chosen = draft.value as string[];
        const options = l.values?.length ? l.values : geoipSources;
        return h("fieldset", { class: "field options", id }, h("legend", {}, t("value")), ...options.map(option => {
          const box = h("input", { type: "checkbox", value: option, checked: chosen.includes(option), id: id + "-" + option }) as HTMLInputElement;
          box.addEventListener("change", () => {
            const now = (draft.value as string[]).filter(item => item !== option);
            draft.value = box.checked ? options.filter(item => now.includes(item) || item === option) : now;
          });
          return h("label", { class: "check", for: box.id }, box, h("span", {}, option));
        }));
      }
      default: {
        const kind = setting.type;
        const numeric = kind === "integer" || kind === "number";
        const help = kind === "duration" ? t("durationHelp") : kind === "url" ? t("urlHelp") : kind === "secret" ? t("secretHelp") : "";
        const input = h("input", {
          id, value: kind === "secret" ? undefined : String(draft.value),
          type: numeric ? "number" : kind === "secret" ? "password" : kind === "url" ? "url" : "text",
          step: kind === "integer" ? 1 : numeric ? "any" : undefined,
          min: numeric && typeof l.min === "number" ? l.min : undefined, max: numeric && typeof l.max === "number" ? l.max : undefined,
          maxlength: kind === "url" ? 2048 : l.max_length, minlength: kind === "secret" ? l.min_length ?? 1 : undefined,
          required: numeric || kind === "secret" || kind === "duration",
          inputmode: kind === "integer" ? "numeric" : numeric ? "decimal" : undefined,
          autocomplete: kind === "secret" ? "new-password" : "off", spellcheck: "false",
          "aria-describedby": help ? id + "-help" : undefined,
        }) as HTMLInputElement;
        if (kind === "secret") input.value = String(draft.value);
        input.addEventListener("input", () => { draft.value = input.value; });
        return h("div", { class: "field" }, label, input, help ? h("small", { id: id + "-help" }, help) : null);
      }
    }
  }

  function editor(setting: ConsoleSetting, draft: Draft) {
    const reasonID = fieldID(setting.name, "reason");
    const reason = h("input", { id: reasonID, maxlength: 200, required: true, autocomplete: "off", value: draft.reason, "aria-describedby": reasonID + "-help" }) as HTMLInputElement;
    reason.addEventListener("input", () => { draft.reason = reason.value; reason.setCustomValidity(""); });
    const fields = h("fieldset", { class: "editor-fields", disabled: !!draft.confirm || !!draft.busy },
      valueField(setting, draft),
      h("div", { class: "field" }, h("label", { for: reasonID }, t("reason")), reason, h("small", { id: reasonID + "-help" }, t("reasonHelp"))));
    const actions = h("div", { class: "actions" });
    const button = (text: string, kind: string, id: string, onClick: () => void, type: "button" | "submit" = "button") => {
      const element = h("button", { type, class: kind, id: fieldID(setting.name, id), disabled: !!draft.busy }, text);
      if (type === "button") element.addEventListener("click", onClick);
      return element;
    };
    if (draft.confirm) {
      actions.append(
        h("p", { class: "confirm" }, draft.confirm === "save" ? t("confirmSave") : t("confirmReset")),
        button(draft.busy ? t("saving") : t("confirm"), draft.confirm === "reset" ? "danger" : "", "confirm", () => void apply(setting, draft)),
        button(t("back"), "outline", "back", () => { draft.confirm = undefined; render(); document.getElementById(fieldID(setting.name, "save"))?.focus(); }));
    } else {
      actions.append(button(t("save"), "", "save", () => undefined, "submit"));
      if (setting.source === "console") actions.append(button(t("reset"), "outline", "reset", () => ask("reset")));
      actions.append(button(t("cancel"), "outline", "cancel", () => {
        drafts.delete(setting.name);
        address.up({ page: "settings" });
        document.getElementById(fieldID(setting.name, "edit"))?.focus();
      }));
    }
    const form = h("form", { class: "editor" }, fields,
      draft.message ? h("p", { class: "notice " + draft.message.tone, role: "alert", id: fieldID(setting.name, "message") }, draft.message.text) : null,
      actions);
    function ask(kind: "save" | "reset") {
      const text = draft.reason.trim();
      reason.setCustomValidity(text.length < 1 || text.length > 200 || control.test(text) ? t("reasonInvalid") : "");
      if (kind === "reset" ? !reason.reportValidity() : !form.reportValidity()) return;
      draft.confirm = kind;
      draft.message = undefined;
      render();
      document.getElementById(fieldID(setting.name, "confirm"))?.focus();
    }
    form.addEventListener("submit", event => { event.preventDefault(); ask("save"); });
    return form;
  }

  function payload(setting: ConsoleSetting, draft: Draft): ConsoleSettingValue {
    const { type } = setting;
    if (type === "integer") return Number.parseInt(String(draft.value), 10);
    if (type === "number") return Number(draft.value);
    if (type === "boolean") return draft.value === true;
    if (type === "list") return (draft.value as string[]).map(item => item.toLowerCase());
    return type === "secret" ? String(draft.value) : String(draft.value).trim();
  }

  async function apply(setting: ConsoleSetting, draft: Draft) {
    const kind = draft.confirm;
    draft.busy = true;
    render();
    const reason = draft.reason.trim();
    try {
      if (kind === "reset") await client.resetConsoleSetting(setting.name, setting.revision, reason);
      else await client.updateConsoleSetting(setting.name, payload(setting, draft), setting.revision, reason);
      drafts.delete(setting.name);
      notes.set(setting.name, kind === "reset" ? t("resetDone") : t("saved"));
      if (wanted === setting.name) address.up({ page: "settings" });
      await load();
      document.getElementById(fieldID(setting.name, "edit"))?.focus();
      return;
    } catch (cause) {
      if (deny(cause)) return;
      draft.busy = false;
      draft.confirm = undefined;
      if (cause instanceof APIError && cause.status === 409) {
        await load();
        const fresh = settings?.find(item => item.name === setting.name);
        draft.message = { text: fresh && !fresh.editable ? t("secretLocked") : t("conflict"), tone: "warn" };
      } else draft.message = { text: errorText(cause), tone: "bad" };
    }
    render();
    document.getElementById(fieldID(setting.name, "message"))?.focus();
  }

  async function load() {
    const generation = ++request;
    try {
      const result = await client.consoleSettings();
      if (generation !== request) return;
      settings = result;
      freshness.ok();
    } catch (cause) {
      if (generation !== request || deny(cause)) return;
      freshness.fail(cause);
    }
    const opened = wanted ? openWanted() : false;
    render();
    if (opened) focusWanted();
  }

  function focusWanted() {
    document.getElementById(fieldID(wanted, "row"))?.scrollIntoView({ block: "nearest" });
    document.getElementById(fieldID(wanted, "value"))?.focus({ preventScroll: true });
  }

  return {
    element, load, render, poll: false,
    route(next, shown) {
      if (next.page !== "settings") return;
      const before = wanted;
      wanted = next.setting ?? "";
      const opened = openWanted();
      if (!shown || (before === wanted && !opened)) return;
      render();
      if (wanted) focusWanted();
    },
    title: () => wanted ? tOr("setting:" + wanted, wanted) : undefined,
  };
}

function changeValue(value: unknown) {
  if (value === null || value === undefined) return t("unset");
  if (typeof value === "string") return value === "" ? t("empty") : value;
  if (Array.isArray(value)) return value.length ? value.join(", ") : t("empty");
  if (typeof value === "boolean") return value ? t("on") : t("off");
  return typeof value === "number" ? num(value, 3) : JSON.stringify(value);
}

/** Formats a recorded value; durations are shortened and secrets stay hidden. */
function historyValue(name: string, value: unknown): string {
  if (value === "***") return t("secretUpdated");
  if (name === "geoip.update_interval" && typeof value === "string") return tidyDuration(value);
  return changeValue(value);
}

type ChangeKind = "set" | "change" | "reset";
const changeKind = (c: ConsoleSettingChange): ChangeKind =>
  c.new_value === null || c.new_value === undefined ? "reset" : c.old_value === null || c.old_value === undefined ? "set" : "change";

function dayKey(iso: string) {
  const d = new Date(iso);
  return d.getFullYear() + "-" + (d.getMonth() + 1) + "-" + d.getDate();
}

function dayLabel(iso: string) {
  const date = new Date(iso);
  const today = new Date();
  const yesterday = new Date(today.getTime() - 86400000);
  const full = new Intl.DateTimeFormat(document.documentElement.lang || undefined, { month: "long", day: "numeric", weekday: "long" }).format(date);
  if (dayKey(iso) === dayKey(today.toISOString())) return t("today") + " · " + full;
  if (dayKey(iso) === dayKey(yesterday.toISOString())) return t("yesterday") + " · " + full;
  return new Intl.DateTimeFormat(document.documentElement.lang || undefined, { year: "numeric", month: "long", day: "numeric", weekday: "long" }).format(date);
}

function changeEntry(c: ConsoleSettingChange): HTMLElement {
  const kind = changeKind(c);
  const who = c.changed_by_login || c.changed_by;
  const lang = document.documentElement.lang || undefined;
  const clockText = new Intl.DateTimeFormat(lang, { hour: "2-digit", minute: "2-digit" }).format(new Date(c.changed_at));
  const garbled = c.reason.includes("�");
  const line = (sign: "−" | "+", text: string, tone: string, label: string) =>
    h("div", { class: "diff-line " + tone },
      h("span", { class: "diff-sign", "aria-hidden": "true" }, sign),
      h("span", { class: "sr-only" }, label + ": "),
      h("span", { class: "diff-text" }, text));
  const lines: HTMLElement[] = [];
  if (kind !== "set") lines.push(line("−", historyValue(c.name, c.old_value), "is-removed", t("before")));
  lines.push(kind === "reset"
    ? line("+", t("resetTarget"), "is-fallback", t("after"))
    : line("+", historyValue(c.name, c.new_value), "is-added", t("after")));
  return h("li", { class: "entry entry-" + kind },
    h("time", { class: "entry-time", datetime: c.changed_at, title: dateTime(c.changed_at) }, clockText),
    h("div", { class: "entry-body" },
      h("p", { class: "entry-title" },
        h("span", { class: "entry-setting" }, tOr("setting:" + c.name, c.name)),
        h("span", { class: "entry-kind" }, t(kind === "set" ? "kindSet" : kind === "reset" ? "kindReset" : "kindChange"))),
      h("p", { class: "entry-key" }, c.name),
      h("div", { class: "diff" }, ...lines),
      h("p", { class: "entry-reason" + (garbled ? " is-garbled" : "") },
        h("span", { class: "entry-who" }, who), h("span", { class: "sr-only" }, " " + t("reason")), (lang ?? "").startsWith("zh") ? "：" : ": ", c.reason,
        garbled ? h("span", { class: "entry-flag" }, t("garbled")) : null)));
}

/** The change history of runtime settings, newest first, 50 per page. */
export function historyView(client: SupportClient, deny: (cause: unknown) => boolean, address: ConsoleAddress): View {
  const element = h("div", { class: "view" });
  const freshness = new Freshness();
  let changes: ConsoleSettingChange[] | undefined;
  let more = false;
  let busy = false;
  let request = 0;
  let settingFilter = "";
  let search = "";
  let typing = 0;

  function filters(names: string[]) {
    const select = h("select", { id: "history-setting" }, h("option", { value: "" }, t("allSettings")),
      ...names.map(name => h("option", { value: name, selected: name === settingFilter }, tOr("setting:" + name, name)))) as HTMLSelectElement;
    select.addEventListener("change", () => {
      settingFilter = select.value;
      render();
      document.getElementById("history-setting")?.focus();
      address.go({ page: "history", setting: settingFilter || undefined, q: search.trim() || undefined });
    });
    const input = h("input", { id: "history-search", type: "search", value: search, placeholder: t("searchHistory"), autocomplete: "off" }) as HTMLInputElement;
    input.addEventListener("input", () => {
      search = input.value;
      // The address follows the search after a pause, replacing the entry rather than adding one per word.
      window.clearTimeout(typing);
      typing = window.setTimeout(() => address.go({ page: "history", setting: settingFilter || undefined, q: search.trim() || undefined }, true), 400);
      const at = input.selectionStart;
      render();
      const next = document.getElementById("history-search") as HTMLInputElement | null;
      next?.focus();
      if (next && at !== null) next.setSelectionRange(at, at);
    });
    return h("div", { class: "history-filters" },
      h("label", {}, h("span", { class: "sr-only" }, t("filterSetting")), select),
      h("label", { class: "grow" }, h("span", { class: "sr-only" }, t("searchHistory")), input),
      h("p", { class: "history-count", role: "status" }, tCount("historyCount", changes?.length ?? 0)));
  }

  function render() {
    const nodes: Node[] = [h("div", { class: "history-heading" },
      h("h1", {}, t("navHistory")),
      h("p", { class: "lead" }, t("historyLead")))];
    if (!changes || freshness.failed) nodes.push(freshness.line(!!changes));
    if (changes && !changes.length) nodes.push(notice(t("noChanges")));
    if (changes?.length) {
      const names = [...new Set(changes.map(c => c.name))].sort();
      nodes.push(filters(names));
      const needle = search.trim().toLowerCase();
      const shown = changes.filter(c => (!settingFilter || c.name === settingFilter) &&
        (!needle || (c.changed_by_login + " " + c.reason + " " + c.name + " " + tOr("setting:" + c.name, c.name)).toLowerCase().includes(needle)));
      if (!shown.length) nodes.push(notice(t("noMatches")));
      const groups = new Map<string, ConsoleSettingChange[]>();
      for (const change of shown) {
        const key = dayKey(change.changed_at);
        groups.set(key, [...groups.get(key) ?? [], change]);
      }
      if (shown.length) {
        nodes.push(h("div", { class: "ledger" }, ...[...groups.values()].map(group =>
          h("section", { class: "ledger-day", "aria-label": dayLabel(group[0].changed_at) },
            h("h2", { class: "ledger-date" }, dayLabel(group[0].changed_at)),
            h("ol", { class: "ledger-entries" }, ...group.map(changeEntry))))));
      }
    }
    if (more) {
      const button = h("button", { type: "button", class: "outline history-more", id: "history-more", disabled: busy }, busy ? t("loading") : t("more"));
      button.addEventListener("click", () => void page(true));
      nodes.push(button);
    }
    element.replaceChildren(...nodes);
  }

  async function page(append: boolean) {
    const generation = ++request;
    busy = true;
    if (append) render();
    try {
      const result = await client.consoleSettingChanges(append ? changes?.at(-1)?.id ?? "" : "");
      if (generation !== request) return;
      changes = append ? [...changes ?? [], ...result] : result;
      more = result.length === 50;
      freshness.ok();
    } catch (cause) {
      if (generation !== request || deny(cause)) return;
      freshness.fail(cause);
    }
    busy = false;
    render();
    if (append) document.getElementById("history-more")?.focus();
  }

  return {
    element, load: () => page(false), render, poll: false,
    route(next, shown) {
      if (next.page !== "history") return;
      const setting = next.setting ?? "";
      const q = next.q ?? "";
      if (setting === settingFilter && q === search.trim()) return;
      settingFilter = setting;
      search = q;
      if (shown) render();
    },
  };
}
