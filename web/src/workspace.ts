/**
 * The workbench frame: the icon rail, the main views it switches between, the
 * shared admin drawer, list/detail panes on phones, the header settings menu
 * and the sign-in tabs. Modules own their content; this only shows and hides.
 */
export type View = "conversations" | "tickets" | "knowledge" | "operations";
export type Panel = "staff" | "queues" | "schedule" | "capacity";
type Label = (key: string) => string;

const views: View[] = ["conversations", "tickets", "knowledge", "operations"];
const byID = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

/** Roving focus and arrow keys for a row of tabs; `select` runs on click and on arrows. */
function tabs(list: HTMLElement, select: (tab: HTMLButtonElement) => void) {
  const all = () => Array.from(list.querySelectorAll<HTMLButtonElement>("[role=tab]")).filter(tab => !tab.hidden);
  list.addEventListener("click", event => {
    const tab = (event.target as HTMLElement).closest<HTMLButtonElement>("[role=tab]");
    if (tab) select(tab);
  });
  list.addEventListener("keydown", event => {
    const items = all();
    const index = items.indexOf(document.activeElement as HTMLButtonElement);
    const next = { ArrowRight: index + 1, ArrowLeft: index - 1, Home: 0, End: items.length - 1 }[event.key];
    if (index < 0 || next === undefined) return;
    event.preventDefault();
    const tab = items[(next + items.length) % items.length];
    select(tab);
    tab.focus();
  });
}
function mark(list: HTMLElement, chosen: HTMLElement) {
  list.querySelectorAll<HTMLButtonElement>("[role=tab]").forEach(tab => {
    tab.setAttribute("aria-selected", String(tab === chosen));
    tab.tabIndex = tab === chosen ? 0 : -1;
  });
}
export { tabs as initTabs, mark as markTab };

export interface WorkspaceHooks {
  view(view: View): void;
  panel(panel: Panel): void;
  /** A drawer tab was chosen. */
  tab(panel: Panel): void;
  /** The person closed the drawer (button, backdrop or Esc). */
  closed(): void;
  /** The back button of an open item on a phone. */
  back(): void;
}

/**
 * The workbench shows what the address names (main.ts reads it); this only
 * shows and hides. Rail items are links to their views, so they open in a new
 * tab as well, and the address bar decides which one is current.
 */
export function initWorkspace(label: Label, hooks: WorkspaceHooks) {
  const main = byID("main");
  const rail = byID("rail");
  const items = Array.from(rail.querySelectorAll<HTMLAnchorElement>("[data-rail]"));
  const drawer = byID<HTMLDialogElement>("admin-drawer");
  const drawerTabs = byID("drawer-tabs");
  const phone = window.matchMedia("(max-width: 690px)");
  let current: View = "conversations";
  let panel: Panel = "staff";
  let opener: HTMLElement | undefined;
  /** Set while the drawer closes because the address changed, not because the person closed it. */
  let closing = false;

  function active() {
    const shown = drawer.open ? panel : current;
    for (const item of items) {
      const name = item.dataset.rail!;
      const on = name === shown || (drawer.open && name === "admin");
      if (on) item.setAttribute("aria-current", "page");
      else item.removeAttribute("aria-current");
    }
  }

  function show(view: View) {
    current = view;
    main.dataset.view = view;
    for (const name of views) byID(name + "-view").hidden = name !== view || !main.hasAttribute("data-signed-in");
    active();
    hooks.view(view);
  }

  function open(next: Panel) {
    const changed = panel !== next || !drawer.open;
    panel = next;
    drawer.querySelectorAll<HTMLElement>("[data-drawer-panel]").forEach(section => { section.hidden = section.dataset.drawerPanel !== next; });
    const tab = drawerTabs.querySelector<HTMLElement>(`[data-drawer="${next}"]`)!;
    mark(drawerTabs, tab);
    byID("drawer-title").textContent = label(next);
    if (!drawer.open) {
      opener = document.activeElement as HTMLElement | null ?? undefined;
      drawer.showModal();
    }
    rail.querySelector<HTMLAnchorElement>("[data-rail=admin]")!.href = "/admin/" + next;
    active();
    if (changed) hooks.panel(next);
  }

  function closeDrawer() {
    if (!drawer.open) return;
    closing = true;
    drawer.close();
    closing = false;
  }

  drawer.addEventListener("close", () => {
    active();
    if (opener?.isConnected && !opener.closest("dialog")) opener.focus();
    opener = undefined;
    if (!closing) hooks.closed();
  });
  // A click on the backdrop (outside the sheet) closes it, as in most side sheets.
  drawer.addEventListener("click", event => { if (event.target === drawer) drawer.close(); });
  byID("drawer-close").onclick = () => drawer.close();
  tabs(drawerTabs, tab => hooks.tab(tab.dataset.drawer as Panel));

  /** Phones show one pane at a time: the list, or the item the address opens. */
  function setPane(detail: boolean) {
    document.body.dataset.pane = detail ? "detail" : "list";
  }
  for (const id of ["chat-back", "ticket-back", "article-back", "qrm-back"]) byID(id).onclick = () => hooks.back();

  // Header settings: inline on wide screens, a small menu on phones.
  const prefsToggle = byID<HTMLButtonElement>("prefs-toggle");
  const prefs = byID("mast-prefs");
  const mast = prefs.closest<HTMLElement>(".mast")!;
  function prefsOpen(open: boolean, restore = false) {
    mast.toggleAttribute("data-prefs-open", open);
    prefsToggle.setAttribute("aria-expanded", String(open));
    if (open) prefs.querySelector<HTMLElement>("select, button, a")?.focus();
    else if (restore) prefsToggle.focus();
  }
  prefsToggle.onclick = () => prefsOpen(!mast.hasAttribute("data-prefs-open"));
  document.addEventListener("click", event => {
    const target = event.target as Node;
    if (mast.hasAttribute("data-prefs-open") && !prefs.contains(target) && !prefsToggle.contains(target)) prefsOpen(false);
  });
  mast.addEventListener("keydown", event => {
    if (event.key === "Escape" && mast.hasAttribute("data-prefs-open")) { event.preventDefault(); prefsOpen(false, true); }
  });
  phone.addEventListener("change", () => { if (!phone.matches) prefsOpen(false); });

  function relabel() {
    rail.setAttribute("aria-label", label("workspace"));
    // Navigation labels use the short form where a language has a long one.
    for (const item of items) item.querySelector(".rail-label")!.textContent = label(item.dataset.rail === "knowledge" ? "knowledgeNav" : item.dataset.rail!);
    drawerTabs.querySelectorAll<HTMLElement>("[data-drawer]").forEach(tab => { tab.textContent = label(tab.dataset.drawer!); });
    if (drawer.open) byID("drawer-title").textContent = label(panel);
    byID("drawer-close").querySelector(".sr-only")!.textContent = label("close");
    byID("drawer-close").title = label("close");
    for (const id of ["chat-back", "ticket-back", "article-back", "qrm-back"]) {
      byID(id).querySelector(".sr-only")!.textContent = label("back");
      byID(id).title = label("back");
    }
    prefsToggle.querySelector(".sr-only")!.textContent = label("preferences");
    prefsToggle.title = label("preferences");
  }

  return {
    relabel,
    show,
    setPane,
    open,
    closeDrawer,
    view: () => current,
    /** Where each rail item leads: the last address of its view. */
    setLinks(links: Partial<Record<View, string>>) {
      for (const item of items) {
        const link = links[item.dataset.rail as View];
        if (link) item.href = link;
      }
    },
    /** Signed in as an agent shows the rail; admins also get the admin items. */
    setRole(signedIn: boolean, agent = false, admin = false) {
      closeDrawer();
      main.toggleAttribute("data-signed-in", signedIn);
      rail.hidden = !agent;
      rail.querySelectorAll<HTMLElement>("[data-admin]").forEach(item => { item.hidden = !admin; });
      byID("login").hidden = signedIn;
      for (const name of views) byID(name + "-view").hidden = name !== current || !signedIn;
    },
  };
}

/**
 * A menu button: arrow keys move between items, Home and End jump, Esc closes
 * and returns focus to the button, Tab or a click elsewhere closes it.
 * `prepare` runs before opening so items can show or hide themselves.
 */
export function initMenu(button: HTMLButtonElement, menu: HTMLElement, prepare: () => void) {
  const items = () => Array.from(menu.querySelectorAll<HTMLButtonElement>("[role=menuitem]"))
    .filter(item => !item.hidden && item.offsetParent !== null);
  function close(restore: boolean) {
    if (menu.hidden) return;
    menu.hidden = true;
    button.setAttribute("aria-expanded", "false");
    if (restore) button.focus();
  }
  function open(last = false) {
    prepare();
    menu.hidden = false;
    button.setAttribute("aria-expanded", "true");
    const list = items();
    (last ? list.at(-1) : list[0])?.focus();
  }
  button.addEventListener("click", () => { if (menu.hidden) open(); else close(true); });
  button.addEventListener("keydown", event => {
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    event.preventDefault();
    open(event.key === "ArrowUp");
  });
  menu.addEventListener("keydown", event => {
    const list = items();
    const index = list.indexOf(document.activeElement as HTMLButtonElement);
    if (event.key === "Escape") { event.preventDefault(); close(true); return; }
    if (event.key === "Tab") { close(false); return; }
    const next = { ArrowDown: index + 1, ArrowUp: index - 1, Home: 0, End: list.length - 1 }[event.key];
    if (next === undefined || !list.length) return;
    event.preventDefault();
    list[(next + list.length) % list.length].focus();
  });
  // Close first (focus back on the button), then the item acts and may move focus on.
  menu.addEventListener("click", event => {
    if ((event.target as HTMLElement).closest("[role=menuitem]")) close(true);
  }, true);
  document.addEventListener("click", event => {
    const target = event.target as Node;
    if (!menu.contains(target) && !button.contains(target)) close(false);
  });
  return { close: () => close(false) };
}

/** Sign-in as tabs: guest, customer token and staff (with invitation and agent-token forms). */
export function initLoginTabs(label: Label) {
  const list = document.querySelector<HTMLElement>("#login [role=tablist]")!;
  const staff = byID("login-staff");
  function select(tab: HTMLButtonElement) {
    mark(list, tab);
    list.querySelectorAll<HTMLButtonElement>("[role=tab]").forEach(other => {
      byID(other.getAttribute("aria-controls")!).hidden = other !== tab;
    });
  }
  tabs(list, select);
  function staffView(view: string, focus = false) {
    staff.querySelectorAll<HTMLFormElement>("[data-staff-view]").forEach(form => { form.hidden = form.dataset.staffView !== view; });
    staff.querySelectorAll<HTMLButtonElement>("[data-staff-show]").forEach(link => { link.hidden = link.dataset.staffShow === view; });
    if (focus) staff.querySelector<HTMLInputElement>(`[data-staff-view="${view}"] input`)?.focus();
  }
  staff.querySelectorAll<HTMLButtonElement>("[data-staff-show]").forEach(link => {
    link.onclick = () => staffView(link.dataset.staffShow!, true);
  });
  // An activated invitation leads straight back to signing in.
  byID("staff-accept").addEventListener("reset", () => staffView("signin"));
  staffView("signin");
  return {
    relabel() {
      byID("login-title").textContent = label("signInTitle");
      byID("guest-entry").textContent = label("loginGuest");
      byID("requester-entry").textContent = label("loginCustomer");
      byID("staff-entry").textContent = label("loginStaff");
      byID("guest-hint").textContent = label("guestHint");
      byID("requester-hint").textContent = label("requesterHint");
      byID("staff-hint").textContent = label("staffHint");
      byID("signin-entry").textContent = label("backToSignIn");
      byID("agent-entry").textContent = label("useAgentToken");
    },
  };
}
