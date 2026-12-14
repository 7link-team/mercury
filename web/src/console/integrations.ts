import {
  APIError, type Integration, type IntegrationChange, type IntegrationDocument, type IntegrationKind, type IntegrationProbe, type IntegrationResult,
  type Integrations, type SupportClient,
} from "../sdk";
import { type ConsoleRoute, type IntegrationTab, formatConsole, formatHelp, integrationKinds, integrationName, integrationTabs, singleIntegrations } from "../routes";
import { type ConsoleAddress, type Key, type View, Freshness, badge, dateTime, errorText, h, locale, notice, t, table, tCount } from "./ui";

/**
 * Integrations (docs/provider-config.md, phase C1): the platform operator
 * edits, tests and resets the notification providers. Each tab lists the
 * items of one kind with their source; an item opens in a drawer at
 * /console/integrations/{tab}/{name}, its test in a dialog over it at
 * …/test. Secrets are write-only: the server says only whether one is set.
 * SMS providers and the email gateway show their delivery report URL, whose
 * key the server generates on the first save and replaces on a rotation.
 * Without IM_SETTINGS_KEY, or for a kind IM_CONSOLE_LOCK names, the page is
 * read-only and tests still run.
 */

type Route = Extract<ConsoleRoute, { page: "integrations" }>;
type ItemTab = Exclude<IntegrationTab, "changes">;

const tabLabels: Record<IntegrationTab, Key> = {
  push: "intTabPush", sms: "intTabSMS", routes: "intTabRoutes", email: "intTabEmail", whatsapp: "intTabWhatsApp", changes: "intTabChanges",
};
const kindLabels: Record<IntegrationKind, Key> = {
  push_app: "intKindPush", sms: "intKindSMS", sms_routes: "intKindRoutes", email: "intKindEmail", whatsapp: "intKindWhatsApp",
};
const actionLabels: Record<IntegrationChange["action"], [Key, string]> = {
  save: ["intActionSave", "state-ok"], disable: ["intActionDisable", "state-muted"], reset: ["intActionReset", "state-warn"], test: ["intActionTest", ""],
};
const outcomeTone: Record<string, string> = { accepted: "state-ok", retry: "state-warn", rejected: "state-bad", invalid_endpoint: "state-bad" };

/** One editable field of a document; a dot separates a nested field. */
interface Field {
  path: string; label: Key; type?: "text" | "url" | "bool" | "select" | "secret" | "key";
  required?: boolean; hint?: Key; options?: string[]; placeholder?: string; pattern?: string; maxlength?: number; minlength?: number;
  /** Push: the section the field belongs to. */
  section?: "apns" | "fcm";
  /** SMS: the provider type the field belongs to. */
  smsType?: "aliyun" | "onewaysms";
  /** Key files: the extension the picker offers. */
  accept?: string;
}

const fields: Record<IntegrationKind, Field[]> = {
  push_app: [
    { path: "apns.key", label: "intFieldApnsKey", type: "key", required: true, section: "apns", accept: ".p8", hint: "intHintApnsKey" },
    { path: "apns.key_id", label: "intFieldKeyID", required: true, section: "apns", maxlength: 64 },
    { path: "apns.team_id", label: "intFieldTeamID", required: true, section: "apns", maxlength: 64 },
    { path: "apns.topic", label: "intFieldTopic", required: true, section: "apns", maxlength: 200, hint: "intHintTopic" },
    { path: "apns.pushkit", label: "intFieldPushKit", type: "bool", section: "apns", hint: "intHintPushKit" },
    { path: "apns.sandbox", label: "intFieldSandbox", type: "bool", section: "apns", hint: "intHintSandbox" },
    { path: "fcm.project_id", label: "intFieldProjectID", required: true, section: "fcm", maxlength: 200 },
    { path: "fcm.credentials", label: "intFieldCredentials", type: "key", required: true, section: "fcm", accept: ".json,application/json", hint: "intHintCredentials" },
  ],
  sms: [
    { path: "type", label: "intFieldType", type: "select", required: true, options: ["aliyun", "onewaysms"] },
    { path: "access_key_id", label: "intFieldAccessKeyID", required: true, smsType: "aliyun", maxlength: 200 },
    { path: "access_key_secret", label: "intFieldAccessKeySecret", type: "secret", required: true, smsType: "aliyun" },
    { path: "sign_name", label: "intFieldSignName", required: true, smsType: "aliyun", maxlength: 200 },
    { path: "username", label: "intFieldUsername", required: true, smsType: "onewaysms", maxlength: 200 },
    { path: "password", label: "intFieldPassword", type: "secret", required: true, smsType: "onewaysms" },
    { path: "sender_id", label: "intFieldSenderID", required: true, smsType: "onewaysms", maxlength: 200 },
    { path: "prefix", label: "intFieldPrefix", smsType: "onewaysms", maxlength: 40, hint: "intHintPrefix" },
    { path: "endpoint", label: "intFieldEndpoint", type: "url", hint: "intHintEndpoint", maxlength: 2048 },
  ],
  // The routes keep the shared callback_key of IM_PUSH_CONFIG for the v2.1.0 report URLs without showing it.
  sms_routes: [],
  email: [
    { path: "url", label: "intFieldGatewayURL", type: "url", required: true, maxlength: 2048, hint: "intHintHTTPS" },
    { path: "token", label: "intFieldToken", type: "secret", required: true, minlength: 32, maxlength: 256, hint: "intHintToken" },
    { path: "from", label: "intFieldFrom", required: true, maxlength: 200, placeholder: "Example <noreply@example.com>" },
    { path: "message_id_domain", label: "intFieldMessageDomain", required: true, maxlength: 200, pattern: "[^.\\s]+(\\.[^.\\s]+)+", placeholder: "mail.example.com" },
    { path: "public_url", label: "intFieldPublicURL", type: "url", required: true, maxlength: 2048, hint: "intHintPublicURL" },
  ],
  whatsapp: [
    { path: "phone_number_id", label: "intFieldPhoneNumberID", required: true, pattern: "[0-9]{1,32}", maxlength: 32 },
    { path: "access_token", label: "intFieldAccessToken", type: "secret", required: true },
    { path: "app_secret", label: "intFieldAppSecret", type: "secret", required: true, minlength: 32, maxlength: 256, hint: "intHintAppSecret" },
    { path: "verify_token", label: "intFieldVerifyToken", type: "secret", required: true, minlength: 16, hint: "intHintVerifyToken" },
    { path: "api_version", label: "intFieldAPIVersion", pattern: "v[0-9]{1,3}\\.[0-9]", placeholder: "v21.0", maxlength: 8 },
    { path: "endpoint", label: "intFieldEndpoint", type: "url", placeholder: "https://graph.facebook.com", maxlength: 2048 },
  ],
};

/** An SMS route prefix: `*` or up to 8 digits of a dialing code without a leading zero. */
const prefixPattern = /^(\*|[1-9][0-9]{0,7})$/;
const control = /[\u0000-\u001f\u007f]/;
const maxKeyBytes = 64 * 1024;

function read(document: IntegrationDocument | undefined, path: string): unknown {
  let value: unknown = document;
  for (const part of path.split(".")) value = value && typeof value === "object" ? (value as Record<string, unknown>)[part] : undefined;
  return value;
}
function write(document: IntegrationDocument, path: string, value: unknown) {
  const parts = path.split(".");
  let parent = document;
  for (const part of parts.slice(0, -1)) {
    if (!parent[part] || typeof parent[part] !== "object") parent[part] = {};
    parent = parent[part] as IntegrationDocument;
  }
  parent[parts.at(-1)!] = value;
}
const isSet = (value: unknown) => !!value && typeof value === "object" && (value as { set?: boolean }).set === true;

interface Secret {
  /** Whether a value is stored (console or environment). */
  set: boolean;
  /** keep: send it back unchanged; replace: send `value`; clear: send "". */
  mode: "keep" | "replace" | "clear";
  value: string;
  /** The key file read into `value`. */
  file?: string;
}

interface Draft {
  kind: IntegrationKind; tab: ItemTab; name: string; creating: boolean; base?: Integration;
  values: Record<string, string | boolean>;
  secrets: Record<string, Secret>;
  sections: { apns: boolean; fcm: boolean };
  routes: { prefix: string; provider: string }[];
  enabled: boolean;
  reason: string;
  confirm?: "save" | "reset" | "rotate";
  busy?: boolean;
  message?: { text: string; tone: "bad" | "warn" };
  /** The report key was just rotated: the new URL shows with a reminder to paste it. */
  rotated?: boolean;
  /** Field errors the browser cannot check, by field ID. */
  invalid?: string;
  /** The document as loaded, to test the item in effect while nothing changed. */
  initial?: string;
}

interface Probe { channel: "apns" | "pushkit" | "fcm"; to: string; text: string; subject: string; template: string; locale: string; params: string; reason: string }

/** Sorted routes: `*` last, longer prefixes first, as the server matches them. */
function sortRoutes(routes: Record<string, unknown>) {
  return Object.entries(routes).map(([prefix, provider]) => ({ prefix, provider: String(provider) }))
    .sort((a, b) => (a.prefix === "*" ? 1 : 0) - (b.prefix === "*" ? 1 : 0) || b.prefix.length - a.prefix.length || a.prefix.localeCompare(b.prefix));
}

/** A one-line description of an item for the list. */
function summary(item: Integration): string {
  const d = item.document;
  const text = (path: string) => { const value = read(d, path); return typeof value === "string" ? value : ""; };
  switch (item.kind) {
    case "push_app": {
      const parts: string[] = [];
      if (read(d, "apns")) parts.push("APNs " + text("apns.topic") + (read(d, "apns.pushkit") ? " · PushKit" : "") + (read(d, "apns.sandbox") ? " · " + t("intSandbox") : ""));
      if (read(d, "fcm")) parts.push("FCM " + text("fcm.project_id"));
      return parts.join(" / ") || t("intNoProviders");
    }
    case "sms": return text("type") === "aliyun" ? "Aliyun · " + text("sign_name") : text("type") === "onewaysms" ? "OneWaySMS · " + text("sender_id") : text("type");
    case "sms_routes": {
      const routes = sortRoutes((read(d, "routes") ?? {}) as Record<string, unknown>);
      return routes.length ? routes.map(route => route.prefix + " → " + route.provider).join(", ") : t("intNoRoutes");
    }
    case "email": return text("from") + " · " + text("url");
    case "whatsapp": return t("intFieldPhoneNumberID") + " " + text("phone_number_id");
  }
}

/** The full delivery report URL of an item, on this console's origin. */
const reportURL = (item?: Integration) => item?.report_path ? location.origin + item.report_path : "";

/** A copy button and the status line it reports to. */
function copyControl(url: string, id: string, name: string): Node[] {
  const state = h("span", { class: "copy-state", role: "status", id: id + "-state" });
  const button = h("button", { type: "button", class: "outline small", id, "aria-label": t("intReportCopyLabel", { name }) }, t("intReportCopy"));
  button.addEventListener("click", () => {
    const done = (ok: boolean) => { state.textContent = t(ok ? "intReportCopied" : "intReportCopyFailed"); };
    const clipboard = navigator.clipboard;
    if (!clipboard?.writeText) { done(false); return; }
    clipboard.writeText(url).then(() => done(true), () => done(false));
  });
  return [button, state];
}

export function integrationsView(client: SupportClient, deny: (cause: unknown) => boolean, address: ConsoleAddress): View {
  const element = h("div", { class: "view" });
  const freshness = new Freshness();
  let data: Integrations | undefined;
  let tab: IntegrationTab = "push";
  /** The item the address opens, "new" for a new one. */
  let wanted = "";
  let testing = false;
  let draft: Draft | undefined;
  let notes = new Map<string, string>();
  let request = 0;
  // Changes tab
  let changes: IntegrationChange[] | undefined;
  let changesKind = "";
  let changesFailed = "";
  let more = false;
  let busy = false;
  let changesRequest = 0;

  const kindOf = (name: ItemTab) => integrationKinds[name] as IntegrationKind;
  const route = (change: Partial<Route> = {}): Route => ({ page: "integrations", tab, ...change });
  const kindInfo = (kind: IntegrationKind) => data?.kinds.find(info => info.kind === kind);
  const locked = (kind: IntegrationKind) => !!kindInfo(kind)?.locked;
  const readOnly = (kind: IntegrationKind) => !data?.editable || locked(kind);
  const items = (kind: IntegrationKind) => data?.items.filter(item => item.kind === kind) ?? [];

  // ------------------------------------------------------------------ Drawer
  const drawer = h("dialog", { class: "drawer", "aria-labelledby": "integration-title" }) as HTMLDialogElement;
  const dialog = h("dialog", { class: "drawer test-dialog", "aria-labelledby": "integration-test-title" }) as HTMLDialogElement;
  // A dialog's close event arrives after close() returns, so the handlers go up only while the address still names what closed.
  drawer.addEventListener("close", () => {
    draft = undefined;
    drawer.replaceChildren();
    const up = !!wanted;
    wanted = "";
    testing = false;
    if (dialog.open) dialog.close();
    if (up) address.up(route({ item: undefined, test: undefined }));
  });
  drawer.addEventListener("click", event => { if (event.target === drawer) drawer.close(); });
  dialog.addEventListener("close", () => {
    result = undefined;
    testError = "";
    if (!testing || !wanted) return;
    testing = false;
    address.up(route({ item: wanted, test: undefined }));
  });
  dialog.addEventListener("click", event => { if (event.target === dialog) dialog.close(); });

  function newDraft(itemTab: ItemTab, name: string): Draft {
    const kind = kindOf(itemTab);
    const creating = name === "new" || !items(kind).some(item => item.name === name);
    const base = creating ? undefined : items(kind).find(item => item.name === name);
    const document = base?.document ?? {};
    const next: Draft = {
      kind, tab: itemTab, name: name === "new" ? "" : name, creating: name === "new" || !base, base, values: {}, secrets: {},
      sections: { apns: !!read(document, "apns") || (!base && kind === "push_app"), fcm: !!read(document, "fcm") },
      routes: kind === "sms_routes" ? sortRoutes((read(document, "routes") ?? {}) as Record<string, unknown>) : [],
      enabled: !base?.disabled, reason: "",
    };
    if (kind === "sms_routes" && !next.routes.length) next.routes = [{ prefix: "*", provider: "" }];
    for (const field of fields[kind]) {
      const value = read(document, field.path);
      if (field.type === "secret" || field.type === "key") {
        const set = isSet(value);
        next.secrets[field.path] = { set, mode: set ? "keep" : "replace", value: "" };
      } else if (field.type === "bool") next.values[field.path] = value === true;
      else next.values[field.path] = typeof value === "string" ? value : field.type === "select" && !base ? field.options![0] : "";
    }
    if (base) next.initial = JSON.stringify(documentOf(next));
    return next;
  }

  /** Whether a field applies to the draft: its push section is on, or it belongs to the chosen SMS type. */
  const applies = (d: Draft, field: Field) =>
    (!field.section || d.sections[field.section]) && (!field.smsType || d.values.type === field.smsType);

  /** The document to save or test: secrets kept as {"set": true}, cleared as "", replaced by their new value. */
  function documentOf(d: Draft): IntegrationDocument {
    const document: IntegrationDocument = {};
    if (d.kind === "push_app") {
      if (d.sections.apns) document.apns = {};
      if (d.sections.fcm) document.fcm = {};
    }
    for (const field of fields[d.kind]) {
      if (!applies(d, field)) continue;
      if (field.type === "secret" || field.type === "key") {
        const secret = d.secrets[field.path];
        if (secret.mode === "keep" && secret.set) write(document, field.path, { set: true });
        else if (secret.mode === "clear") write(document, field.path, "");
        else if (secret.value) write(document, field.path, secret.value);
        continue;
      }
      const value = d.values[field.path];
      if (field.type === "bool") { if (value === true) write(document, field.path, true); continue; }
      const text = String(value ?? "").trim();
      if (text) write(document, field.path, text);
    }
    if (d.kind === "sms_routes") document.routes = Object.fromEntries(d.routes.map(row => [row.prefix.trim(), row.provider]));
    return document;
  }

  /** Checks what the browser's constraints cannot: names, routes and key content. Returns the ID of the first bad field. */
  function check(d: Draft): string | undefined {
    const fail = (id: string, key: Key, values: Record<string, string> = {}) => { d.invalid = id; d.message = { text: t(key, values), tone: "bad" }; return id; };
    d.invalid = undefined;
    if (d.creating && d.tab !== "routes" && d.tab !== "email" && d.tab !== "whatsapp") {
      if (!integrationName.test(d.name)) return fail("int-name", "intNameInvalid");
      if (items(d.kind).some(item => item.name === d.name)) return fail("int-name", "intNameTaken");
    }
    if (d.kind === "push_app" && !d.sections.apns && !d.sections.fcm) return fail("int-section-apns", "intNeedProvider");
    for (const field of fields[d.kind]) {
      if (!applies(d, field) || (field.type !== "secret" && field.type !== "key")) continue;
      const secret = d.secrets[field.path];
      const id = fieldID(field.path);
      const present = secret.mode === "keep" ? secret.set : secret.mode === "replace" && !!secret.value;
      if (field.required && !present) return fail(id, "intSecretRequired", { field: t(field.label) });
      if (secret.mode === "replace" && secret.value) {
        if (field.minlength && secret.value.length < field.minlength) return fail(id, "intSecretShort", { field: t(field.label), min: String(field.minlength) });
        if (field.maxlength && secret.value.length > field.maxlength) return fail(id, "intSecretLong", { field: t(field.label), max: String(field.maxlength) });
        if (field.type === "secret" && control.test(secret.value)) return fail(id, "intSecretControl", { field: t(field.label) });
        if (field.path === "fcm.credentials" && secret.value.trim().startsWith("{")) {
          try { JSON.parse(secret.value); } catch { return fail(id, "intKeyNotJSON"); }
        }
      }
    }
    if (d.kind === "sms_routes") {
      const seen = new Set<string>();
      for (const [index, row] of d.routes.entries()) {
        const prefix = row.prefix.trim();
        if (!prefixPattern.test(prefix)) return fail("int-route-prefix-" + index, "intRoutePrefixInvalid");
        if (seen.has(prefix)) return fail("int-route-prefix-" + index, "intRouteDuplicate", { prefix });
        seen.add(prefix);
        if (!row.provider) return fail("int-route-provider-" + index, "intRouteProvider", { prefix });
      }
      if (!seen.has("*")) return fail("int-route-add", "intRouteDefault");
    }
    return undefined;
  }

  const fieldID = (path: string) => "int-field-" + path.replace(/[^a-z0-9_]/gi, "-");

  // ------------------------------------------------------------------ Form
  function textField(d: Draft, field: Field, disabled: boolean) {
    const id = fieldID(field.path);
    const help = field.hint ? h("small", { id: id + "-hint" }, t(field.hint)) : null;
    if (field.type === "bool") {
      const input = h("input", { id, type: "checkbox", role: "switch", checked: d.values[field.path] === true, disabled }) as HTMLInputElement;
      input.addEventListener("change", () => { d.values[field.path] = input.checked; });
      return h("div", { class: "field" }, h("label", { class: "switch", for: id }, input, h("span", {}, t(field.label))), help);
    }
    if (field.type === "select") {
      const select = h("select", { id, required: true, disabled },
        ...field.options!.map(option => h("option", { value: option, selected: d.values[field.path] === option }, t(("intType_" + option) as Key)))) as HTMLSelectElement;
      select.addEventListener("change", () => { d.values[field.path] = select.value; renderDrawer(); document.getElementById(id)?.focus(); });
      return h("div", { class: "field" }, h("label", { for: id }, t(field.label), " ", h("code", {}, field.path)), select, help);
    }
    const input = h("input", {
      id, type: field.type === "url" ? "url" : "text", value: String(d.values[field.path] ?? ""), required: field.required, disabled,
      maxlength: field.maxlength, pattern: field.pattern, placeholder: field.placeholder, autocomplete: "off", spellcheck: "false", autocapitalize: "none",
      "aria-describedby": help ? id + "-hint" : undefined, "aria-invalid": d.invalid === id ? "true" : undefined,
    }) as HTMLInputElement;
    input.addEventListener("input", () => { d.values[field.path] = input.value; });
    return h("div", { class: "field" }, h("label", { for: id }, t(field.label), " ", h("code", {}, field.path)), input, help);
  }

  /** A write-only field: "Set" or "Not set", with Replace and Clear; a key field also reads a file. */
  function secretField(d: Draft, field: Field, disabled: boolean) {
    const id = fieldID(field.path);
    const secret = d.secrets[field.path];
    const state = secret.mode === "clear" ? badge(t("intSecretCleared"), "state-warn")
      : secret.mode === "replace" && secret.value ? badge(t("intSecretNew"), "state-ok")
      : secret.set ? badge(t("intSecretSet"), "state-ok") : badge(t("intSecretNotSet"), "state-muted");
    const button = (label: Key, onClick: () => void, suffix: string) => {
      const element = h("button", { type: "button", class: "outline small", id: id + "-" + suffix, disabled }, t(label));
      element.addEventListener("click", () => {
        onClick();
        renderDrawer();
        [id, id + "-keep", id + "-replace"].map(next => document.getElementById(next)).find(Boolean)?.focus();
      });
      return element;
    };
    const controls: Node[] = [];
    if (secret.set && secret.mode === "keep") {
      controls.push(button("intReplace", () => { secret.mode = "replace"; secret.value = ""; }, "replace"));
      if (!field.required) controls.push(button("intClear", () => { secret.mode = "clear"; }, "clear"));
    } else if (secret.set) controls.push(button("intKeep", () => { secret.mode = "keep"; secret.value = ""; secret.file = undefined; }, "keep"));
    else if (secret.mode === "clear") controls.push(button("intKeep", () => { secret.mode = "replace"; }, "keep"));
    const legacyFile = field.type === "key" ? read(d.base?.document, field.path === "apns.key" ? "apns.key_file" : "fcm.credentials_file") : undefined;
    const parts: Node[] = [h("div", { class: "secret-head" }, h("span", { class: "field-label", id: id + "-label" }, t(field.label), " ", h("code", {}, field.path)),
      h("span", { class: "secret-state", role: "status" }, state, ...controls))];
    if (typeof legacyFile === "string" && legacyFile) parts.push(h("small", { class: "hint" }, t("intKeyFromFile", { path: legacyFile })));
    if (secret.mode === "replace") {
      const describedBy = field.hint ? id + "-hint" : undefined;
      if (field.type === "key") {
        const picker = h("input", { type: "file", id: id + "-file", accept: field.accept, disabled, class: "file-input" }) as HTMLInputElement;
        picker.addEventListener("change", () => {
          const file = picker.files?.[0];
          if (!file) return;
          if (file.size > maxKeyBytes) { d.message = { text: t("intKeyTooLarge"), tone: "bad" }; renderDrawer(); return; }
          void file.text().then(content => {
            secret.value = content;
            secret.file = file.name + " · " + t("intBytes", { n: String(file.size) });
            d.message = undefined;
            renderDrawer();
            document.getElementById(id + "-file")?.focus();
          });
        });
        const area = h("textarea", { id, rows: 3, disabled, autocomplete: "off", spellcheck: "false", class: "secret-text",
          placeholder: t(field.path === "apns.key" ? "intPasteKey" : "intPasteJSON"), "aria-labelledby": id + "-label", "aria-describedby": describedBy,
          "aria-invalid": d.invalid === id ? "true" : undefined }) as HTMLTextAreaElement;
        if (!secret.file) area.value = secret.value;
        area.addEventListener("input", () => { secret.value = area.value; secret.file = undefined; });
        parts.push(h("div", { class: "key-input" },
          h("label", { class: "button outline small file-button", for: id + "-file" }, t(field.path === "apns.key" ? "intChooseP8" : "intChooseJSON")), picker,
          secret.file ? h("span", { class: "key-loaded" }, t("intKeyLoaded", { file: secret.file })) : null), area);
      } else {
        const input = h("input", { id, type: "password", autocomplete: "new-password", spellcheck: "false", disabled, value: secret.value,
          minlength: field.minlength, maxlength: field.maxlength, "aria-labelledby": id + "-label", "aria-describedby": describedBy,
          placeholder: secret.set ? t("intSecretNewPlaceholder") : "", "aria-invalid": d.invalid === id ? "true" : undefined }) as HTMLInputElement;
        input.addEventListener("input", () => { secret.value = input.value; });
        parts.push(input);
      }
    }
    if (field.hint) parts.push(h("small", { id: id + "-hint" }, t(field.hint)));
    return h("div", { class: "field secret-field" }, ...parts);
  }

  function routesField(d: Draft, disabled: boolean) {
    const providers = items("sms").filter(item => !item.disabled).map(item => item.name);
    const rows = d.routes.map((row, index) => {
      const prefixID = "int-route-prefix-" + index;
      const prefix = h("input", { id: prefixID, value: row.prefix, required: true, maxlength: 8, inputmode: "numeric", pattern: "\\*|[1-9][0-9]{0,7}", disabled,
        autocomplete: "off", "aria-label": t("intRoutePrefix") + " " + (index + 1), "aria-invalid": d.invalid === prefixID ? "true" : undefined }) as HTMLInputElement;
      prefix.addEventListener("input", () => { row.prefix = prefix.value; });
      const providerID = "int-route-provider-" + index;
      const known = providers.includes(row.provider) || !row.provider ? providers : [...providers, row.provider];
      const select = h("select", { id: providerID, required: true, disabled, "aria-label": t("intRouteProviderLabel") + " " + (index + 1),
        "aria-invalid": d.invalid === providerID ? "true" : undefined },
        h("option", { value: "" }, t("intChooseProvider")),
        ...known.map(name => h("option", { value: name, selected: name === row.provider }, name + (providers.includes(name) ? "" : " " + t("intMissingProvider"))))) as HTMLSelectElement;
      select.addEventListener("change", () => { row.provider = select.value; });
      const remove = h("button", { type: "button", class: "outline icon-button", id: "int-route-remove-" + index, disabled: disabled || d.routes.length === 1,
        "aria-label": t("intRouteRemove", { prefix: row.prefix || String(index + 1) }) }, "×");
      remove.addEventListener("click", () => { d.routes.splice(index, 1); renderDrawer(); document.getElementById("int-route-add")?.focus(); });
      return h("li", { class: "route-row" }, prefix, h("span", { class: "route-arrow", "aria-hidden": "true" }, "→"), select, remove);
    });
    const add = h("button", { type: "button", class: "outline small", id: "int-route-add", disabled: disabled || d.routes.length >= 256 }, t("intRouteAdd"));
    add.addEventListener("click", () => {
      d.routes.push({ prefix: "", provider: "" });
      renderDrawer();
      document.getElementById("int-route-prefix-" + (d.routes.length - 1))?.focus();
    });
    return h("fieldset", { class: "field routes-field" }, h("legend", {}, t("intRoutes")),
      h("small", { class: "hint" }, t("intRoutesHint")),
      providers.length ? null : notice(t("intNoSMSProviders"), "warn"),
      h("div", { class: "route-head", "aria-hidden": "true" }, h("span", {}, t("intRoutePrefix")), h("span", {}), h("span", {}, t("intRouteProviderLabel"))),
      h("ol", { class: "route-rows" }, ...rows), add);
  }

  function statusLine(item: Integration | undefined, kind: IntegrationKind) {
    if (!item) return h("p", { class: "integration-badges" }, badge(t("intNew"), "state-muted"));
    return h("p", { class: "integration-badges" },
      badge(t(item.source === "console" ? "source_console" : "source_environment"), "source-" + item.source),
      item.source === "console" && item.environment ? badge(t("intInEnvironment"), "state-muted") : null,
      item.disabled ? badge(t("intDisabled"), "state-muted") : null,
      item.problem === "unreadable" ? badge(t("intUnreadable"), "state-bad") : null,
      item.problem === "locked" || locked(kind) ? badge(t("intLocked"), "state-warn") : null);
  }

  function banners(kind: IntegrationKind): Node[] {
    const nodes: Node[] = [];
    if (data && !data.editable) nodes.push(notice(t("intNoKey"), "warn"));
    if (locked(kind)) nodes.push(notice(t("intLockedKind", { kind: t(kindLabels[kind]) }), "warn"));
    return nodes;
  }

  function renderDrawer() {
    const d = draft;
    if (!d || !data) return;
    const focused = document.activeElement?.id;
    const frozen = readOnly(d.kind);
    const disabled = frozen || !!d.confirm || !!d.busy;
    const title = d.creating && !singleIntegrations.includes(d.tab) ? t(d.tab === "push" ? "intAddPush" : "intAddSMS")
      : t(kindLabels[d.kind]) + (singleIntegrations.includes(d.tab) ? "" : " · " + d.name);
    const close = h("button", { type: "button", class: "outline icon-button", "aria-label": t("close") }, "×");
    close.addEventListener("click", () => drawer.close());
    const body: Node[] = [statusLine(d.base, d.kind), ...banners(d.kind)];
    if (d.base?.problem === "unreadable") body.push(notice(t("intUnreadableHint"), "bad"));
    if (d.base?.updated_at) body.push(h("p", { class: "hint" }, t("intUpdated", { time: dateTime(d.base.updated_at) })));
    if (d.kind === "sms") body.push(h("p", { class: "hint" }, t("intSMSRoutesHint")));
    const report = reportSection(d, frozen);
    if (report) body.push(report);
    const form = h("form", { class: "editor drawer-form integration-form", novalidate: false });
    const groups: Node[] = [];
    if (d.creating && !singleIntegrations.includes(d.tab)) {
      const name = h("input", { id: "int-name", value: d.name, required: true, maxlength: 64, pattern: "[a-z][a-z0-9_\\-]{0,63}", disabled, autocomplete: "off",
        autocapitalize: "none", spellcheck: "false", "aria-describedby": "int-name-hint", "aria-invalid": d.invalid === "int-name" ? "true" : undefined }) as HTMLInputElement;
      name.addEventListener("input", () => { d.name = name.value; });
      groups.push(h("div", { class: "field" }, h("label", { for: "int-name" }, t(d.tab === "push" ? "intAppID" : "intProviderName")), name,
        h("small", { id: "int-name-hint" }, t(d.tab === "push" ? "intAppIDHint" : "intNameHint"))));
    }
    if (d.kind === "push_app") {
      for (const section of ["apns", "fcm"] as const) {
        const id = "int-section-" + section;
        const toggle = h("input", { id, type: "checkbox", role: "switch", checked: d.sections[section], disabled }) as HTMLInputElement;
        toggle.addEventListener("change", () => { d.sections[section] = toggle.checked; renderDrawer(); document.getElementById(id)?.focus(); });
        const inner = d.sections[section] ? fields.push_app.filter(field => field.section === section).map(field => fieldNode(d, field, disabled)) : [];
        groups.push(h("fieldset", { class: "field provider-section" },
          h("legend", { class: "sr-only" }, section === "apns" ? "APNs" : "FCM"),
          h("label", { class: "switch section-switch", for: id }, toggle, h("span", {}, t(section === "apns" ? "intUseAPNs" : "intUseFCM"))), ...inner));
      }
    } else {
      if (d.kind === "sms_routes") groups.push(routesField(d, disabled));
      for (const field of fields[d.kind]) if (applies(d, field)) groups.push(fieldNode(d, field, disabled));
    }
    const enabledID = "int-enabled";
    const enabled = h("input", { id: enabledID, type: "checkbox", role: "switch", checked: d.enabled, disabled }) as HTMLInputElement;
    enabled.addEventListener("change", () => { d.enabled = enabled.checked; });
    groups.push(h("div", { class: "field" }, h("label", { class: "switch", for: enabledID }, enabled, h("span", {}, t("intEnabled"))),
      h("small", {}, t("intEnabledHint"))));
    if (!frozen) {
      const reason = h("input", { id: "int-reason", maxlength: 200, required: true, autocomplete: "off", value: d.reason, disabled: !!d.confirm || !!d.busy,
        "aria-describedby": "int-reason-help" }) as HTMLInputElement;
      reason.addEventListener("input", () => { d.reason = reason.value; reason.setCustomValidity(""); });
      groups.push(h("div", { class: "field" }, h("label", { for: "int-reason" }, t("reason")), reason, h("small", { id: "int-reason-help" }, t("reasonHelp"))));
    }
    const actions = h("div", { class: "actions drawer-actions" });
    const button = (label: string, kind: string, id: string, onClick?: () => void) => {
      const element = h("button", { type: onClick ? "button" : "submit", class: kind, id, disabled: !!d.busy }, label);
      if (onClick) element.addEventListener("click", onClick);
      return element;
    };
    const resetLabel = d.base?.environment ? "intResetEnv" : "intRemove";
    if (d.confirm) {
      const text = d.confirm === "reset" ? t(d.base?.environment ? "intConfirmResetEnv" : "intConfirmRemove")
        : d.confirm === "rotate" ? t("intConfirmRotate") : t(d.enabled ? "intConfirmSave" : "intConfirmDisable");
      actions.append(h("p", { class: "confirm" }, text),
        button(d.busy ? t("saving") : t("confirm"), d.confirm === "save" ? "" : "danger", "int-confirm", () => void apply(d)),
        button(t("back"), "outline", "int-back", () => { d.confirm = undefined; renderDrawer(); document.getElementById("int-save")?.focus(); }));
    } else {
      if (!frozen) actions.append(button(t("save"), "", "int-save"));
      const test = button(t("intTest"), "outline", "int-test", () => address.go(route({ tab: d.tab, item: d.creating && !singleIntegrations.includes(d.tab) ? "new" : d.name, test: true })));
      actions.append(test);
      if (!frozen && d.base?.source === "console") actions.append(button(t(resetLabel), "outline", "int-reset", () => ask("reset")));
      actions.append(button(t("cancel"), "outline", "int-cancel", () => drawer.close()));
    }
    form.append(h("fieldset", { class: "editor-fields", disabled: !!d.confirm || !!d.busy }, ...groups),
      ...(d.message ? [h("p", { class: "notice " + d.message.tone, role: "alert", id: "int-message", tabindex: -1 }, d.message.text)] : []),
      actions);
    function ask(kind: "save" | "reset" | "rotate") {
      const reasonInput = document.getElementById("int-reason") as HTMLInputElement | null;
      const text = d!.reason.trim();
      reasonInput?.setCustomValidity(text.length < 1 || text.length > 200 || control.test(text) ? t("reasonInvalid") : "");
      if (kind !== "save" ? !reasonInput?.reportValidity() : !form.reportValidity()) return;
      if (kind === "save" && check(d!)) { renderDrawer(); reveal("int-message"); document.getElementById(d!.invalid!)?.focus({ preventScroll: true }); return; }
      d!.confirm = kind;
      d!.message = undefined;
      renderDrawer();
      document.getElementById("int-confirm")?.focus();
    }
    form.addEventListener("submit", event => { event.preventDefault(); if (!frozen && !d.confirm) ask("save"); });
    rotateRequest = () => ask("rotate");
    drawer.replaceChildren(h("div", { class: "drawer-head" }, h("h2", { id: "integration-title" }, title), close),
      h("div", { class: "drawer-body" }, ...body, form));
    if (focused) document.getElementById(focused)?.focus();
  }

  /** Asks to rotate the report key of the open item: set by renderDrawer, which owns the reason and confirmation. */
  let rotateRequest = () => {};

  /** SMS providers and the email gateway: the delivery report URL to copy, where to paste it, and the key rotation. */
  function reportSection(d: Draft, frozen: boolean): Node | null {
    if (d.kind !== "sms" && d.kind !== "email") return null;
    const url = reportURL(d.base);
    const title = h("h3", { id: "int-report-title" }, t("intReportURL"));
    if (!url) return h("section", { class: "report-url", "aria-labelledby": "int-report-title" }, title,
      h("p", { class: "hint" }, t(d.base && d.kind === "sms" ? "intReportNoKey" : "intReportPending")));
    const type = d.kind === "email" ? "email" : read(d.base?.document, "type") === "aliyun" ? "aliyun" : "onewaysms";
    const name = d.kind === "email" ? t(kindLabels[d.kind]) : d.name;
    const field = h("input", { id: "int-report-url", class: "report-input", readonly: true, value: url, spellcheck: "false",
      "aria-labelledby": "int-report-title", "aria-describedby": "int-report-hint" }) as HTMLInputElement;
    field.addEventListener("focus", () => field.select());
    const nodes: (Node | null)[] = [title, d.rotated ? h("p", { class: "notice ok", role: "status", id: "int-report-done", tabindex: -1 }, t("intRotated")) : null,
      h("div", { class: "report-line" }, field, ...copyControl(url, "int-report-copy", name)),
      h("small", { class: "hint", id: "int-report-hint" }, t(("intReportHint_" + type) as Key), " ", t("intReportSecret"))];
    if (!frozen) {
      const rotate = h("button", { type: "button", class: "outline small", id: "int-rotate", disabled: !!d.confirm || !!d.busy }, t("intRotate"));
      rotate.addEventListener("click", () => rotateRequest());
      nodes.push(h("div", { class: "report-rotate" }, rotate));
    }
    return h("section", { class: "report-url", "aria-labelledby": "int-report-title" }, ...nodes);
  }

  /** Focuses a message and scrolls it clear of the pinned actions. */
  function reveal(id: string) {
    const message = document.getElementById(id);
    message?.focus({ preventScroll: true });
    message?.scrollIntoView({ block: "center" });
  }

  const fieldNode = (d: Draft, field: Field, disabled: boolean) =>
    field.type === "secret" || field.type === "key" ? secretField(d, field, disabled) : textField(d, field, disabled);

  async function apply(d: Draft) {
    const kind = d.confirm;
    d.busy = true;
    renderDrawer();
    const reason = d.reason.trim();
    const name = d.name;
    try {
      if (kind === "rotate") {
        // Only the key changes: the document as loaded, whatever else the form holds.
        const document = { ...JSON.parse(d.initial ?? "{}") as IntegrationDocument, callback_key: { rotate: true } };
        await client.saveIntegration(d.kind, name, { document, disabled: !!d.base?.disabled, revision: d.base!.revision, reason });
        await load();
        if (draft !== d) return;
        draft = newDraft(d.tab, name);
        draft.rotated = true;
        renderDrawer();
        reveal("int-report-done");
        return;
      }
      if (kind === "reset") await client.resetIntegration(d.kind, name, d.base!.revision, reason);
      else await client.saveIntegration(d.kind, name, { document: documentOf(d), disabled: !d.enabled, revision: d.base?.revision ?? "0", reason });
      notes = new Map([[d.kind + "/" + name, t(kind === "reset" ? (d.base?.environment ? "intResetDone" : "intRemoved") : d.enabled ? "intSaved" : "intSavedDisabled")]]);
      wanted = "";
      testing = false;
      drawer.close();
      address.up(route({ item: undefined, test: undefined }));
      await load();
      return;
    } catch (cause) {
      if (deny(cause)) return;
      d.busy = false;
      d.confirm = undefined;
      if (cause instanceof APIError && cause.status === 409) {
        await load();
        d.message = { text: !data?.editable ? t("intNoKey") : locked(d.kind) ? t("intLockedKind", { kind: t(kindLabels[d.kind]) }) : t("intConflict"), tone: "warn" };
        const fresh = items(d.kind).find(item => item.name === name);
        if (fresh) d.base = fresh;
      } else if (cause instanceof APIError && cause.status === 422) d.message = { text: t("intRefused", { reason: errorText(cause) }), tone: "bad" };
      else d.message = { text: errorText(cause), tone: "bad" };
    }
    renderDrawer();
    reveal("int-message");
  }

  // ------------------------------------------------------------------ Test dialog
  let probe: Probe = { channel: "apns", to: "", text: "", subject: "", template: "", locale: "", params: "", reason: "" };
  let result: IntegrationResult | undefined;
  let testError = "";
  let sending = false;

  function channels(d: Draft): Probe["channel"][] {
    if (d.kind !== "push_app") return [];
    const list: Probe["channel"][] = [];
    if (d.sections.apns) list.push("apns");
    if (d.sections.apns && d.values["apns.pushkit"] === true) list.push("pushkit");
    if (d.sections.fcm) list.push("fcm");
    return list;
  }

  function renderTest() {
    const d = draft;
    if (!d) return;
    const focused = document.activeElement?.id;
    const kind = d.kind;
    const close = h("button", { type: "button", class: "outline icon-button", "aria-label": t("close") }, "×");
    close.addEventListener("click", () => dialog.close());
    const field = (id: string, label: Key, input: HTMLElement, hint?: Key) =>
      h("div", { class: "field" }, h("label", { for: id }, t(label)), input, hint ? h("small", { id: id + "-hint" }, t(hint)) : null);
    const text = (id: Exclude<keyof Probe, "channel">, attrs: Record<string, string | number | boolean | undefined>, described = false) => {
      const input = h("input", { id: "int-probe-" + id, value: probe[id], autocomplete: "off", spellcheck: "false", disabled: sending,
        "aria-describedby": described ? "int-probe-" + id + "-hint" : undefined, ...attrs }) as HTMLInputElement;
      input.addEventListener("input", () => { probe[id] = input.value; });
      return input;
    };
    const nodes: Node[] = [h("p", { class: "hint" }, t("intTestLead"))];
    if (kind === "push_app") {
      const available = channels(d);
      if (!available.includes(probe.channel)) probe.channel = available[0] ?? "apns";
      const select = h("select", { id: "int-probe-channel", disabled: sending || !available.length },
        ...available.map(channel => h("option", { value: channel, selected: channel === probe.channel }, t(("channel_" + channel) as Key)))) as HTMLSelectElement;
      select.addEventListener("change", () => { probe.channel = select.value as Probe["channel"]; });
      nodes.push(field("int-probe-channel", "colChannel", select),
        field("int-probe-to", "intProbeToken", text("to", { required: true, maxlength: 4096 })),
        field("int-probe-text", "intProbeText", text("text", { maxlength: 1000 }, true), "intProbeTextHint"));
    } else if (kind === "email") {
      nodes.push(field("int-probe-to", "intProbeEmail", text("to", { required: true, type: "email", maxlength: 254 })),
        field("int-probe-subject", "intProbeSubject", text("subject", { maxlength: 200 }, true), "intProbeSubjectHint"),
        field("int-probe-text", "intProbeText", text("text", { maxlength: 1000 }, true), "intProbeTextHint"));
    } else {
      nodes.push(field("int-probe-to", "intProbePhone", text("to", { required: true, type: "tel", maxlength: 20, placeholder: "+60123456789" }, true), "intProbePhoneHint"),
        field("int-probe-template", kind === "whatsapp" ? "intProbeWhatsAppTemplate" : "intProbeTemplate", text("template", { maxlength: 128 })),
        field("int-probe-params", "intProbeParams", text("params", { maxlength: 1000, placeholder: "code=482913" }, true), "intProbeParamsHint"));
      if (kind === "whatsapp") nodes.push(field("int-probe-locale", "intProbeLocale", text("locale", { maxlength: 35, placeholder: "en_US" })));
      nodes.push(field("int-probe-text", "intProbeText", text("text", { maxlength: 1000 }, true), "intProbeTextHint"));
    }
    nodes.push(field("int-probe-reason", "intProbeReason", text("reason", { maxlength: 200 })));
    if (testError) nodes.push(h("p", { class: "notice bad", role: "alert", id: "int-test-error", tabindex: -1 }, testError));
    if (result) {
      nodes.push(h("section", { class: "test-result", "aria-labelledby": "int-test-result" }, h("h3", { id: "int-test-result" }, t("intTestResult")),
        h("dl", { class: "queue-values record-facts" },
          h("dt", {}, t("colOutcome")), h("dd", {}, badge(t(("intOutcome_" + result.outcome) as Key), outcomeTone[result.outcome] ?? "")),
          h("dt", {}, t("colHTTP")), h("dd", {}, result.status ? String(result.status) : t("intNotReached")),
          result.reason ? h("dt", {}, t("colReason")) : null, result.reason ? h("dd", {}, h("code", {}, result.reason)) : null,
          result.message_id ? h("dt", {}, t("intMessageID")) : null, result.message_id ? h("dd", {}, h("code", {}, result.message_id)) : null)));
    }
    const send = h("button", { type: "submit", id: "int-probe-send", disabled: sending }, sending ? t("intTesting") : t("intSendTest"));
    const done = h("button", { type: "button", class: "outline", id: "int-probe-close" }, t("close"));
    done.addEventListener("click", () => dialog.close());
    const form = h("form", { class: "editor drawer-form" }, h("div", { class: "editor-fields" }, ...nodes),
      h("p", { class: "hint" }, t("intTestNothingSaved")), h("div", { class: "actions drawer-actions" }, send, done));
    form.addEventListener("submit", event => { event.preventDefault(); if (form.reportValidity()) void runTest(); });
    const title = t("intTestTitle", { item: t(kindLabels[kind]) + (singleIntegrations.includes(d.tab) ? "" : " · " + (d.name || "…")) });
    dialog.replaceChildren(h("div", { class: "drawer-head" }, h("h2", { id: "integration-test-title" }, title), close), h("div", { class: "drawer-body" }, form));
    if (focused) document.getElementById(focused)?.focus();
  }

  async function runTest() {
    const d = draft;
    if (!d) return;
    testError = "";
    result = undefined;
    // An unchanged item is tested as it is in effect, which also covers key files the environment names.
    const submitted = documentOf(d);
    const unchanged = !!d.base && JSON.stringify(submitted) === d.initial;
    if (!integrationName.test(d.name) || (!unchanged && check(d))) {
      testError = d.message?.text ?? t("intNameInvalid");
      d.message = undefined;
      d.invalid = undefined;
      renderTest();
      document.getElementById("int-test-error")?.focus();
      return;
    }
    const params: Record<string, string> = {};
    for (const pair of probe.params.split(/[,\n]/)) {
      const at = pair.indexOf("=");
      if (at > 0) params[pair.slice(0, at).trim()] = pair.slice(at + 1).trim();
    }
    const target: IntegrationProbe = { to: probe.to.trim() };
    if (d.kind === "push_app") target.channel = probe.channel;
    if (probe.text.trim()) target.text = probe.text.trim();
    if (d.kind === "email" && probe.subject.trim()) target.subject = probe.subject.trim();
    if (d.kind !== "push_app" && d.kind !== "email") {
      if (probe.template.trim()) target.template = probe.template.trim();
      if (Object.keys(params).length) target.params = params;
      if (d.kind === "whatsapp" && probe.locale.trim()) target.locale = probe.locale.trim();
    }
    sending = true;
    renderTest();
    try {
      result = await client.testIntegration(d.kind, d.name, { document: unchanged ? undefined : submitted, probe: target, reason: probe.reason.trim() || undefined });
    } catch (cause) {
      if (deny(cause)) return;
      testError = cause instanceof APIError && cause.status === 422 ? t("intRefused", { reason: errorText(cause) }) : errorText(cause);
    }
    sending = false;
    renderTest();
    document.getElementById(testError ? "int-test-error" : "int-test-result")?.focus();
  }

  // ------------------------------------------------------------------ Lists
  function tabBar() {
    return h("div", { class: "segmented record-tabs", role: "group", "aria-label": t("intTabs") }, ...integrationTabs.map(name =>
      h("a", { href: formatConsole({ page: "integrations", tab: name }), "aria-current": name === tab ? "page" : undefined }, t(tabLabels[name]))));
  }

  function itemRow(item: Integration, itemTab: ItemTab) {
    const name = singleIntegrations.includes(itemTab) ? t(kindLabels[item.kind]) : item.name;
    const note = notes.get(item.kind + "/" + item.name);
    return h("li", { class: "integration-row" + (item.disabled ? " is-disabled" : ""), id: "int-row-" + item.kind + "-" + item.name },
      h("div", { class: "integration-text" },
        h("p", { class: "integration-name" }, h("strong", {}, name), statusLine(item, item.kind)),
        h("p", { class: "integration-summary" }, summary(item)),
        item.report_path ? h("p", { class: "integration-report" }, h("span", { class: "report-label" }, t("intReportURL")),
          h("code", { class: "report-code", title: reportURL(item) }, reportURL(item)),
          ...copyControl(reportURL(item), "int-copy-" + item.kind + "-" + item.name, name)) : null,
        item.updated_at ? h("p", { class: "hint" }, t("intUpdated", { time: dateTime(item.updated_at) })) : null,
        item.problem === "unreadable" ? h("p", { class: "hint bad-text" }, t("intUnreadableHint")) : null,
        note ? h("p", { class: "notice ok", role: "status" }, note) : null),
      h("div", { class: "integration-actions" },
        h("a", { class: "button outline", id: "int-edit-" + item.kind + "-" + item.name, href: formatConsole(route({ tab: itemTab, item: item.name })),
          "aria-label": t(readOnly(item.kind) ? "intViewItem" : "intEditItem", { name }) }, t(readOnly(item.kind) ? "intView" : "edit")),
        h("a", { class: "button outline", href: formatConsole(route({ tab: itemTab, item: item.name, test: true })), "aria-label": t("intTestItem", { name }) }, t("intTest"))));
  }

  function itemsView(itemTab: ItemTab): Node[] {
    const kind = kindOf(itemTab);
    const list = items(kind);
    const nodes: Node[] = [...banners(kind)];
    const single = singleIntegrations.includes(itemTab);
    const head = h("div", { class: "section-head" }, h("h2", { id: "int-list-title" }, t(tabLabels[itemTab])));
    if (!single && !readOnly(kind)) {
      head.append(h("a", { class: "button", href: formatConsole(route({ tab: itemTab, item: "new" })) }, t(itemTab === "push" ? "intAddPush" : "intAddSMS")));
    }
    const lead = h("p", { class: "hint" }, t(("intLead_" + itemTab) as Key));
    const body: Node[] = [];
    if (!list.length) {
      body.push(notice(t(single ? "intNotConfigured" : itemTab === "push" ? "intNoPush" : "intNoSMS")));
      if (single && !readOnly(kind)) body.push(h("div", { class: "actions" }, h("a", { class: "button", href: formatConsole(route({ tab: itemTab, item: "default" })) }, t("intConfigure"))));
    } else body.push(h("ul", { class: "integration-rows" }, ...list.map(item => itemRow(item, itemTab))));
    if (itemTab === "sms" && list.length && !items("sms_routes").length) body.push(notice(t("intSMSNoRoutes"), "warn"));
    nodes.push(h("section", { class: "panel", "aria-labelledby": "int-list-title" }, head, lead, ...body));
    return nodes;
  }

  function changesView(): Node[] {
    const select = h("select", { id: "int-changes-kind" }, h("option", { value: "" }, t("intAllKinds")),
      ...Object.values(integrationKinds).map(kind => h("option", { value: kind, selected: kind === changesKind }, t(kindLabels[kind])))) as HTMLSelectElement;
    select.addEventListener("change", () => address.go(route({ tab: "changes", kind: select.value || undefined })));
    const nodes: Node[] = [h("div", { class: "history-filters" },
      h("label", {}, h("span", { class: "sr-only" }, t("intFilterKind")), select),
      changes ? h("p", { class: "history-count", role: "status" }, tCount("historyCount", changes.length)) : null)];
    if (!changes && !changesFailed) nodes.push(h("p", { class: "updated", role: "status", "aria-busy": "true" }, t("loading")));
    if (changesFailed) nodes.push(notice(t("loadFailed") + " " + changesFailed, "bad"));
    if (changes && !changes.length) nodes.push(notice(t(changesKind ? "noRecordMatches" : "intNoChanges")));
    if (changes?.length) {
      const documentCell = (change: IntegrationChange) => {
        const before = change.old_document, after = change.new_document;
        if (!before && !after) return "—";
        return h("details", { class: "record-change" }, h("summary", {}, t("showChanges")), h("dl", {},
          before ? h("dt", {}, t("before")) : null, before ? h("dd", {}, h("pre", {}, JSON.stringify(before, null, 1))) : null,
          after ? h("dt", {}, t("after")) : null, after ? h("dd", {}, h("pre", {}, JSON.stringify(after, null, 1))) : null));
      };
      const list = table(t("intTabChanges"), [
        { label: t("colTime"), value: change => h("time", { datetime: change.changed_at }, dateTime(change.changed_at)), primary: true },
        { label: t("intColItem"), value: change => h("span", { class: "stack" }, t(kindLabels[change.kind]), " ", h("code", {}, change.name)) },
        { label: t("colAction"), value: change => badge(t(actionLabels[change.action][0]), actionLabels[change.action][1]) },
        { label: t("intColResult"), value: change => change.result ? h("span", { class: "stack" },
          change.result.outcome ? badge(t(("intOutcome_" + change.result.outcome) as Key), outcomeTone[change.result.outcome] ?? "") : null,
          change.result.status ? " HTTP " + change.result.status : null, change.result.reason ? h("code", {}, " " + change.result.reason) : null,
          change.result.to ? " · " + change.result.to : null) : "—" },
        { label: t("colBy"), value: change => change.changed_by_login || change.changed_by || t("bySystem") },
        { label: t("reason"), value: change => h("span", { class: "reason" }, change.reason || "—") },
        { label: t("colChanges"), value: documentCell },
      ], changes);
      list.classList.add("records-table");
      nodes.push(list);
    }
    if (more) {
      const button = h("button", { type: "button", class: "outline history-more", id: "int-changes-more", disabled: busy }, busy ? t("loading") : t("more"));
      button.addEventListener("click", () => void loadChanges(true));
      nodes.push(button);
    }
    return nodes;
  }

  const body = h("div", { class: "view-body" });
  function render() {
    const focused = document.activeElement?.id;
    const nodes: Node[] = [h("div", { class: "history-heading" }, h("h1", {}, t("navIntegrations")),
      h("p", { class: "lead integrations-lead" }, t("intLead"), " ", h("a", { href: formatHelp(locale(), "channels") }, t("intHelp"))))];
    if (!data || freshness.failed) nodes.push(freshness.line(!!data));
    nodes.push(tabBar());
    if (tab === "changes") nodes.push(...changesView());
    else if (data) nodes.push(...itemsView(tab));
    body.replaceChildren(...nodes);
    if (!element.contains(body)) element.replaceChildren(body, drawer, dialog);
    if (draft && drawer.open) renderDrawer();
    if (draft && dialog.open) renderTest();
    if (focused && !drawer.open) document.getElementById(focused)?.focus();
  }

  /** Opens or closes the editor and the test dialog for the address once the list is loaded. */
  function openWanted() {
    if (!data || tab === "changes" || !wanted) {
      if (dialog.open) dialog.close();
      if (drawer.open) drawer.close();
      return;
    }
    const itemTab = tab as ItemTab;
    const kind = kindOf(itemTab);
    const exists = wanted === "new" || singleIntegrations.includes(itemTab) || items(kind).some(item => item.name === wanted);
    if (!exists) {
      draft = undefined;
      if (dialog.open) dialog.close();
      drawer.replaceChildren(h("div", { class: "drawer-head" }, h("h2", { id: "integration-title" }, t("notFound"))),
        h("div", { class: "drawer-body" }, notice(t("intMissing", { name: wanted }), "warn")));
      const close = h("button", { type: "button", class: "outline icon-button", "aria-label": t("close") }, "×");
      close.addEventListener("click", () => drawer.close());
      drawer.firstElementChild!.append(close);
      if (!drawer.open) drawer.showModal();
      return;
    }
    const key = itemTab + "/" + wanted;
    const fresh = !draft || draftKey !== key;
    if (fresh) {
      draft = newDraft(itemTab, wanted);
      draftKey = key;
      result = undefined;
      testError = "";
    }
    if (!drawer.open) { renderDrawer(); drawer.showModal(); drawer.querySelector<HTMLElement>("input:not([type=file]), select, textarea, button")?.focus(); }
    else if (fresh) renderDrawer();
    if (testing && !dialog.open) {
      renderTest();
      dialog.showModal();
      dialog.querySelector<HTMLElement>("#int-probe-to")?.focus();
    } else if (!testing && dialog.open) dialog.close();
  }
  let draftKey = "";

  async function load() {
    const generation = ++request;
    try {
      const answer = await client.consoleIntegrations();
      if (generation !== request) return;
      data = answer;
      freshness.ok();
    } catch (cause) {
      if (generation !== request || deny(cause)) return;
      freshness.fail(cause);
    }
    render();
    if (tab === "changes") await loadChanges(false);
    else openWanted();
  }

  async function loadChanges(append: boolean) {
    const generation = ++changesRequest;
    busy = true;
    changesFailed = "";
    if (!append) changes = undefined;
    render();
    try {
      const page = await client.consoleIntegrationChanges({ kind: (changesKind || undefined) as IntegrationKind | undefined, after: append ? changes?.at(-1)?.id : undefined });
      if (generation !== changesRequest) return;
      changes = append ? [...changes ?? [], ...page] : page;
      more = page.length === 50;
    } catch (cause) {
      if (generation !== changesRequest || deny(cause)) return;
      changesFailed = errorText(cause);
    }
    busy = false;
    render();
    if (append) document.getElementById("int-changes-more")?.focus();
  }

  return {
    element, load, render, poll: false,
    route(next, shown) {
      if (next.page !== "integrations") return;
      const before = JSON.stringify([tab, changesKind]);
      tab = next.tab ?? "push";
      wanted = next.item ?? "";
      testing = !!next.test;
      changesKind = next.kind ?? "";
      if (!wanted) { draft = undefined; draftKey = ""; }
      if (!shown) return;
      if (before !== JSON.stringify([tab, changesKind])) {
        notes = new Map();
        render();
        if (tab === "changes") void loadChanges(false);
      }
      openWanted();
    },
    title: () => drawer.open ? drawer.querySelector("h2")?.textContent || undefined : undefined,
  };
}
