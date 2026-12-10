import "./theme.css";
import "./console.css";
import { themeSwitch } from "./theme";
import { APIError, type SessionInfo, SupportClient } from "./sdk";
import { liveView } from "./console/live";
import { overviewView } from "./console/overview";
import { queuesView } from "./console/queues";
import { historyView, settingsView } from "./console/settings";
import { type Key, type Locale, type View, errorText, h, initialLocale, locales, onLocale, setLocale, t, timeZone } from "./console/ui";

const byID = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const main = byID<HTMLElement>("main");
const nav = byID<HTMLElement>("nav");
const navList = byID<HTMLUListElement>("nav-list");
const toggle = byID<HTMLButtonElement>("nav-toggle");
const backdrop = byID<HTMLElement>("nav-backdrop");
const language = byID<HTMLSelectElement>("language");
const who = byID<HTMLElement>("who");
const signOutButton = byID<HTMLButtonElement>("sign-out");
const tokenKey = "console.session";

type Route = "live" | "queues" | "overview" | "settings" | "history";
const routeLabels: Record<Route, Key> = { live: "navLive", queues: "navQueues", overview: "navOverview", settings: "navSettings", history: "navHistory" };

let client: SupportClient | undefined;
let session: SessionInfo | undefined;
let views: Partial<Record<Route, View>> = {};
let route: Route = "live";
let timer = 0;
let polling = 0;
let screen: "login" | "denied" | "views" | "loading" = "loading";
let loginMessage = "";

const storage = {
  get() { try { return sessionStorage.getItem(tokenKey) ?? ""; } catch { return ""; } },
  set(token: string) { try { sessionStorage.setItem(tokenKey, token); } catch { /* the session lasts for this page only */ } },
  clear() { try { sessionStorage.removeItem(tokenKey); } catch { /* nothing stored */ } },
};

for (const [value, name] of locales) language.append(new Option(name, value));
const appearance = themeSwitch(document.documentElement.lang);
language.after(appearance);
setLocale(initialLocale());
language.value = document.documentElement.lang;
language.addEventListener("change", () => {
  try { localStorage.setItem("console.language", language.value); } catch { /* not remembered */ }
  setLocale(language.value as Locale);
});
onLocale(() => { chrome(); if (screen === "views") views[route]?.render(); else show(); });

/** Updates the localized header, navigation, and role line. */
function chrome() {
  document.title = t("title");
  byID("brand").textContent = t("title");
  byID("skip").textContent = t("skip");
  byID("zone").textContent = t("timeZone") + ": " + timeZone();
  byID("language-label").textContent = t("language");
  appearance.relabel(document.documentElement.lang);
  byID("nav-toggle-label").textContent = nav.classList.contains("open") ? t("closeMenu") : t("menu");
  byID("nav-close").textContent = t("closeMenu");
  nav.setAttribute("aria-label", t("title"));
  signOutButton.textContent = t("signOut");
  const help = byID<HTMLAnchorElement>("help-link");
  help.textContent = t("help");
  help.href = "help.html?lang=" + encodeURIComponent(document.documentElement.lang || "en-US") + "#console";
  who.textContent = session ? session.tenant.name + " · " + (session.operator ? t("operator") : t("tenantAdmin")) : "";
  navList.replaceChildren(...Object.keys(views).map(name => {
    const link = h("a", { href: "#" + name, "aria-current": name === route ? "page" : undefined }, navIcon(name as Route), h("span", {}, t(routeLabels[name as Route])));
    link.addEventListener("click", () => closeNav());
    return h("li", {}, link);
  }));
}

// Lucide outlines (ISC licence), drawn inline so the console needs no icon font.
const navIcons: Record<Route, string> = {
  live: '<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>',
  queues: '<line x1="10" x2="14" y1="2" y2="2"/><line x1="12" x2="15" y1="14" y2="11"/><circle cx="12" cy="14" r="8"/>',
  overview: '<rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/>',
  settings: '<path d="M20 7h-9"/><path d="M14 17H5"/><circle cx="17" cy="17" r="3"/><circle cx="7" cy="7" r="3"/>',
  history: '<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>',
};

function navIcon(route: Route): SVGSVGElement {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "icon");
  svg.setAttribute("aria-hidden", "true");
  svg.innerHTML = navIcons[route];
  return svg;
}

function openNav(open: boolean) {
  nav.classList.toggle("open", open);
  document.body.classList.toggle("nav-open", open);
  toggle.setAttribute("aria-expanded", String(open));
  backdrop.hidden = !open;
  byID("nav-toggle-label").textContent = open ? t("closeMenu") : t("menu");
  if (open) nav.querySelector<HTMLElement>("[aria-current=page], a")?.focus();
}
const closeNav = () => { if (nav.classList.contains("open")) openNav(false); };
toggle.addEventListener("click", () => openNav(!nav.classList.contains("open")));
backdrop.addEventListener("click", () => { openNav(false); toggle.focus(); });
byID("nav-close").addEventListener("click", () => { openNav(false); toggle.focus(); });
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && nav.classList.contains("open")) { openNav(false); toggle.focus(); }
});

/** Renders the screen that is not a data view: sign-in, loading, or no access. */
function show() {
  const signedIn = screen === "views";
  nav.hidden = toggle.hidden = !signedIn;
  signOutButton.hidden = screen === "login" || screen === "loading";
  who.hidden = !signedIn;
  if (screen === "loading") main.replaceChildren(h("p", { class: "updated", role: "status", "aria-busy": "true" }, t("loading")));
  if (screen === "denied") {
    main.replaceChildren(h("section", { class: "state-page", "aria-labelledby": "denied-title" },
      h("h1", { id: "denied-title" }, t("noAccess")), h("p", {}, t("noAccessBody"))));
  }
  if (screen === "login") main.replaceChildren(setupAvailable ? setupForm() : loginForm());
}

/** Set once per page: the server offers setup only before the first administrator exists. */
let setupAvailable = false;
let setupCodeRequired = false;
void new SupportClient().setupState().then(state => {
  setupAvailable = state.available;
  setupCodeRequired = !!state.code_required;
  if (setupAvailable && screen === "login") show();
}, () => undefined);

function setupForm() {
  const field = (name: string, label: Key, attrs: Record<string, string | number | boolean>, hint?: Key) =>
    h("div", { class: "field" }, h("label", { for: "setup-" + name }, t(label)),
      h("input", { id: "setup-" + name, name, required: true, ...(hint ? { "aria-describedby": "setup-" + name + "-hint" } : {}), ...attrs }),
      hint ? h("small", { id: "setup-" + name + "-hint", class: "hint" }, t(hint)) : null);
  const message = h("p", { role: "alert", id: "setup-message" });
  const submit = h("button", { type: "submit" }, t("setupSubmit"));
  const form = h("form", { class: "login", "aria-labelledby": "setup-title" },
    h("h1", { id: "setup-title" }, t("setupTitle")), h("p", { class: "lead" }, t("setupHelp")),
    field("name", "orgName", { maxlength: 160, autocomplete: "organization" }),
    field("slug", "orgSlug", { maxlength: 63, pattern: "[a-z0-9][a-z0-9\-]{0,62}", autocapitalize: "none", spellcheck: false }, "orgSlugHint"),
    field("login", "login", { maxlength: 64, autocomplete: "username", autocapitalize: "none" }),
    field("password", "password", { type: "password", minlength: 12, maxlength: 256, autocomplete: "new-password" }, "passwordHint"),
    setupCodeRequired ? field("code", "setupCode", { maxlength: 12, autocomplete: "one-time-code", autocapitalize: "characters", spellcheck: false }, "setupCodeHint") : null,
    message, submit);
  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (submit.disabled) return;
    const data = new FormData(form);
    submit.disabled = true;
    try {
      const created = await new SupportClient().setupFirstAdmin({ name: String(data.get("name")).trim(), slug: String(data.get("slug")).trim(),
        login: String(data.get("login")).trim(), password: String(data.get("password")),
        code: setupCodeRequired ? String(data.get("code")).trim() : "" });
      setupAvailable = false;
      storage.set(created.token);
      await start(created.token);
    } catch (cause) {
      submit.disabled = false;
      message.className = "notice bad";
      message.textContent = cause instanceof APIError && cause.status === 403 && setupCodeRequired ? t("setupCodeWrong") : errorText(cause);
      if (cause instanceof APIError && cause.status === 403) {
        // Someone else may have finished setup meanwhile.
        void new SupportClient().setupState().then(state => { if (!state.available) { setupAvailable = false; show(); } }, () => undefined);
      }
    }
  });
  return form;
}

function loginForm() {
  const field = (name: string, label: Key, attrs: Record<string, string | number | boolean>) =>
    h("div", { class: "field" }, h("label", { for: "login-" + name }, t(label)), h("input", { id: "login-" + name, name, required: true, ...attrs }));
  const message = h("p", { class: loginMessage ? "notice bad" : "", role: "alert", id: "login-message" }, loginMessage);
  const submit = h("button", { type: "submit" }, t("signIn"));
  const form = h("form", { class: "login", "aria-labelledby": "login-title" },
    h("h1", { id: "login-title" }, t("signInTitle")), h("p", { class: "lead" }, t("signInHelp")),
    field("tenant", "tenant", { maxlength: 63, autocomplete: "organization" }),
    field("login", "login", { maxlength: 64, autocomplete: "username" }),
    field("password", "password", { type: "password", maxlength: 256, autocomplete: "current-password" }),
    message, submit);
  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (submit.disabled) return;
    const data = new FormData(form);
    submit.disabled = true;
    try {
      const created = await new SupportClient().staffLogin(String(data.get("tenant")).trim(), String(data.get("login")).trim(), String(data.get("password")));
      storage.set(created.token);
      loginMessage = "";
      await start(created.token);
    } catch (cause) {
      submit.disabled = false;
      message.className = "notice bad";
      message.textContent = cause instanceof APIError && cause.status < 500 ? t("signInFailed") : errorText(cause);
    }
  });
  return form;
}

/** Handles authorization failures from any view. Returns true when the screen changed. */
function deny(cause: unknown) {
  if (!(cause instanceof APIError)) return false;
  if (cause.status === 401) { reset(t("sessionExpired")); return true; }
  if (cause.status === 403) { stopPolling(); views = {}; screen = "denied"; chrome(); show(); return true; }
  return false;
}

async function start(token: string) {
  const next = new SupportClient(token);
  client = next;
  screen = "loading";
  show();
  try {
    const info = await next.identity();
    if (client !== next) return;
    session = info;
    if (info.role !== "agent" || !info.admin) { screen = "denied"; chrome(); show(); signOutButton.hidden = false; return; }
    // One row is enough to know whether to offer the picker; it loads its own pages.
    const hasChildren = await next.consoleChildren({ limit: 1 }).then(page => page.items.length > 0, () => false);
    if (client !== next) return;
    views = { live: liveView(next, !!info.operator, info.tenant, deny, hasChildren), queues: queuesView(next, deny) };
    if (info.operator) {
      views.overview = overviewView(next, deny);
      views.settings = settingsView(next, deny);
      views.history = historyView(next, deny);
    }
    screen = "views";
    show();
    navigate();
  } catch (cause) {
    if (client !== next) return;
    if (!deny(cause)) reset(errorText(cause));
  }
}

function reset(message = "") {
  stopPolling();
  storage.clear();
  client = session = undefined;
  views = {};
  loginMessage = message;
  screen = "login";
  closeNav();
  chrome();
  show();
}

signOutButton.addEventListener("click", () => {
  const active = client;
  reset();
  void active?.logout().catch(() => undefined);
});

/** Shows the view named by the location hash, falling back to the live dashboard. */
function navigate() {
  if (screen !== "views") return;
  const wanted = location.hash.slice(1) as Route;
  const next = views[wanted] ? wanted : "live";
  const changed = next !== route || main.firstElementChild !== views[next]!.element;
  route = next;
  chrome();
  if (!changed) return;
  const view = views[route]!;
  view.render();
  main.replaceChildren(view.element);
  stopPolling();
  void refresh(view);
  if (wanted && document.activeElement !== toggle) main.focus({ preventScroll: true });
}
addEventListener("hashchange", navigate);

function stopPolling() { clearTimeout(timer); timer = 0; polling++; }

/** Loads a view, then polls it every 5 seconds while the page is visible and the view is shown. */
async function refresh(view: View) {
  stopPolling();
  const generation = ++polling;
  await view.load();
  if (generation === polling && view.poll && views[route] === view && document.visibilityState === "visible" && screen === "views") {
    timer = window.setTimeout(() => void refresh(view), 5000);
  }
}
document.addEventListener("visibilitychange", () => {
  const view = views[route];
  if (document.visibilityState !== "visible") stopPolling();
  else if (view?.poll && screen === "views") void refresh(view);
});

chrome();
// An integrating platform opens the console for a signed-in administrator with
// #handoff=<code>: a one-time code, valid for a minute, never the session token.
const fragment = new URLSearchParams(location.hash.slice(1));
const handoff = fragment.get("handoff");
if (handoff || fragment.has("staff")) history.replaceState(null, "", location.pathname + location.search);
void (async () => {
  if (handoff) {
    try { storage.set((await new SupportClient().redeemHandoff(handoff)).token); } catch { /* expired or used: sign in instead */ }
  }
  const saved = storage.get();
  if (saved) await start(saved);
  else { screen = "login"; show(); }
})();
