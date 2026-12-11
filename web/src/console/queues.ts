import { replyLocales, type GuestAccess, type QueueOverrides, type QueuePolicy, type QueuePolicyChange, type Replies, type ReplyLocale, type SupportClient } from "../sdk";
import { formatConsole, type ConsoleRoute } from "../routes";
import { type ConsoleAddress, type View, errorText, h, notice, section, skeleton, t, tCount } from "./ui";

/**
 * Queue settings of the admin's own organization: timers, bot and automatic
 * replies. The platform creates queues by name, so an organization may have
 * tens of thousands: the organization default is its own block, the queues are
 * a searchable list loaded one page at a time, and one queue is edited at a
 * time in a drawer (a full-screen sheet on phones).
 */

/** Language names in their own language, as language pickers show them. */
const localeNames: Record<ReplyLocale, string> = { "zh-CN": "中文", "en-US": "English", "ms-MY": "Bahasa Melayu" };
const replyKinds = ["welcome", "offline"] as const;
const pageSize = 50;
const searchDelay = 300;

export function queuesView(client: SupportClient, deny: (cause: unknown) => boolean, address: ConsoleAddress): View {
  const element = h("div", { class: "view" });
  const guestSlot = h("div", { class: "view-body" });
  const defaultSlot = h("div", {});
  const listSlot = h("div", { class: "queue-list-body" });
  let organization: QueuePolicy | undefined;
  let organizationError = "";
  let guests: GuestAccess | undefined;
  let guestMessage: { text: string; tone: "ok" | "bad" } | undefined;
  let items: QueueOverrides[] = [];
  let next = "";
  let phase: "loading" | "ready" | "failed" | "more" = "loading";
  let listError = "";
  let query = "";
  let customized = false;
  let request = 0;
  let timer = 0;
  let saved = "";

  const minutes = (n: number) => n === 0 ? t("off") : t("minutesValue", { n });
  const own = (value: number | boolean | string | null, shown: string) => value === null ? h("span", { class: "inherited" }, shown) : h("strong", {}, shown);
  const languages = (replies: Replies) => replyLocales.filter(locale => replyKinds.some(kind => replies[kind]?.[locale]));

  /** Which languages this level words itself; the rest are inherited. */
  function ownReplies(replies: Replies) {
    const set = languages(replies);
    return set.length ? h("strong", {}, t("repliesOwn", { languages: set.map(locale => localeNames[locale]).join(", ") })) : h("span", { class: "inherited" }, t("repliesInherited"));
  }

  /** One line naming only what a queue sets itself. */
  function summary(queue: QueueOverrides) {
    const parts: string[] = [];
    if (queue.message_minutes !== null) parts.push(t("sumMessage", { value: minutes(queue.message_minutes) }));
    if (queue.abandon_minutes !== null) parts.push(t("sumAbandon", { value: minutes(queue.abandon_minutes) }));
    if (queue.bot !== null) parts.push(t("sumBot", { value: queue.bot ? t("on") : t("off") }));
    const set = languages(queue.replies);
    if (set.length) parts.push(t("sumReplies", { languages: set.map(locale => localeNames[locale]).join(", ") }));
    return parts;
  }

  // ------------------------------------------------------------------ Drawer
  const drawer = h("dialog", { class: "drawer", "aria-labelledby": "queue-drawer-title" }) as HTMLDialogElement;
  let editing = "";
  /** A queue the address opened before the view was on screen. */
  let pending = "";
  /** Set while the drawer closes because the address changed. */
  let quiet = false;
  /** The list's address: the drawer of one queue is a child of it. */
  const listRoute = (queue?: string): Extract<ConsoleRoute, { page: "queues" }> => ({ page: "queues", queue, q: query || undefined, customized: customized || undefined });
  drawer.addEventListener("close", () => {
    editing = "";
    drawer.replaceChildren();
    if (!quiet) address.up(listRoute());
  });
  drawer.addEventListener("click", event => { if (event.target === drawer) drawer.close(); });

  function drawerShell(title: string, ...body: (Node | null)[]) {
    const close = h("button", { type: "button", class: "outline icon-button", "aria-label": t("close") }, "×");
    close.addEventListener("click", () => drawer.close());
    drawer.replaceChildren(h("div", { class: "drawer-head" }, h("h2", { id: "queue-drawer-title" }, title), close),
      h("div", { class: "drawer-body" }, ...body));
  }

  async function openDrawer(queue: string, name: string) {
    editing = queue;
    drawerShell(name, skeleton(2));
    if (!drawer.open) drawer.showModal();
    try {
      const policy = await client.queuePolicy(queue);
      if (editing !== queue) return;
      drawerShell(queue === "default" ? t("defaultQueue") : policy.name, editor(policy));
      drawer.querySelector<HTMLInputElement>("input, select, textarea")?.focus();
    } catch (cause) {
      if (deny(cause) || editing !== queue) return;
      const retry = h("button", { type: "button", class: "outline" }, t("retry"));
      retry.addEventListener("click", () => void openDrawer(queue, name));
      drawerShell(name, notice(t("loadFailed") + " " + errorText(cause), "bad"), retry);
    }
  }

  function replyFields(policy: QueuePolicy) {
    return replyKinds.map(kind => h("fieldset", { class: "field reply-set" },
      h("legend", {}, t(kind === "welcome" ? "welcomeText" : "offlineText")),
      ...replyLocales.map(locale => {
        const id = "q-" + kind + "-" + locale;
        return h("div", { class: "reply-field" }, h("label", { for: id, lang: locale }, localeNames[locale]),
          h("textarea", { id, name: kind + ":" + locale, rows: 3, maxlength: 500, lang: locale, placeholder: policy.inherited.replies[kind]?.[locale] ?? "" },
            policy.replies[kind]?.[locale] ?? ""));
      })));
  }

  function minutesField(name: "message_minutes" | "abandon_minutes", key: "messageMinutes" | "abandonMinutes", policy: QueuePolicy) {
    const id = "q-" + name;
    const input = h("input", { id, name, type: "number", inputmode: "numeric", min: 0, max: 1440, step: 1,
      value: policy[name] ?? "", placeholder: t("inherit", { value: minutes(policy.inherited[name]) }) });
    return h("div", { class: "field" }, h("label", { for: id }, t(key)), input, h("small", {}, t("zeroOff")));
  }

  /** Inherit-or-own fields: empty inherits the level above, as before. */
  function editor(policy: QueuePolicy) {
    const bot = h("select", { id: "q-bot", name: "bot" },
      h("option", { value: "" }, t("defaultChoice") + " · " + (policy.inherited.bot ? t("on") : t("off"))),
      h("option", { value: "on" }, t("on")), h("option", { value: "off" }, t("off"))) as HTMLSelectElement;
    bot.value = policy.bot === null ? "" : policy.bot ? "on" : "off";
    const save = h("button", { type: "submit" }, t("save"));
    const cancel = h("button", { type: "button", class: "outline" }, t("cancel"));
    const message = h("div", { class: "editor-message" });
    const form = h("form", { class: "editor drawer-form" },
      h("div", { class: "editor-fields" }, minutesField("message_minutes", "messageMinutes", policy), minutesField("abandon_minutes", "abandonMinutes", policy),
        h("div", { class: "field" }, h("label", { for: "q-bot" }, t("botSetting")), bot)),
      h("p", { class: "hint" }, t("repliesHint")),
      h("div", { class: "reply-sets" }, ...replyFields(policy)),
      message,
      h("div", { class: "actions drawer-actions" }, save, cancel));
    cancel.addEventListener("click", () => drawer.close());
    form.addEventListener("submit", async event => {
      event.preventDefault();
      const data = new FormData(form);
      const number = (name: string) => {
        const raw = String(data.get(name) ?? "").trim();
        return raw === "" ? null : Number(raw);
      };
      const change: QueuePolicyChange = {
        message_minutes: number("message_minutes"), abandon_minutes: number("abandon_minutes"),
        bot: bot.value === "" ? null : bot.value === "on", replies: { welcome: {}, offline: {} },
      };
      for (const kind of replyKinds) {
        for (const locale of replyLocales) {
          const text = String(data.get(kind + ":" + locale) ?? "").trim();
          if (text) change.replies![kind][locale] = text;
        }
      }
      for (const value of [change.message_minutes, change.abandon_minutes]) {
        if (value !== null && value !== undefined && (!Number.isInteger(value) || value < 0 || value > 1440)) {
          message.replaceChildren(notice(t("zeroOff"), "bad"));
          return;
        }
      }
      save.disabled = true;
      save.textContent = t("saving");
      try {
        await client.updateQueuePolicy(policy.queue, change);
        const fresh = await client.queuePolicy(policy.queue);
        saved = policy.queue;
        if (policy.queue === "default") {
          organization = fresh;
          drawDefault();
        } else {
          items = items.map(item => item.queue === fresh.queue ? fresh : item);
          drawList();
        }
        drawer.close();
      } catch (cause) {
        if (deny(cause)) return;
        message.replaceChildren(notice(errorText(cause), "bad"));
        save.disabled = false;
        save.textContent = t("save");
      }
    });
    return form;
  }

  // ------------------------------------------------- Organization default
  function drawDefault() {
    if (!organization) {
      defaultSlot.replaceChildren(section(t("defaultQueue"), organizationError ? notice(t("loadFailed") + " " + organizationError, "bad") : skeleton(1)));
      return;
    }
    const policy = organization;
    const e = policy.effective;
    const edit = h("a", { class: "button outline", href: formatConsole(listRoute("default")), "aria-label": t("editQueue", { name: t("defaultQueue") }) }, t("edit"));
    defaultSlot.replaceChildren(section(t("defaultQueue"),
      h("p", { class: "lead" }, t("defaultLead")),
      h("div", { class: "setting-head queue-head default-head" },
        h("dl", { class: "queue-values" },
          h("dt", {}, t("messageMinutes")), h("dd", {}, own(policy.message_minutes, minutes(e.message_minutes))),
          h("dt", {}, t("abandonMinutes")), h("dd", {}, own(policy.abandon_minutes, minutes(e.abandon_minutes))),
          h("dt", {}, t("botSetting")), h("dd", {}, own(policy.bot, e.bot ? t("on") : t("off"))),
          h("dt", {}, t("repliesText")), h("dd", {}, ownReplies(policy.replies))),
        h("div", { class: "setting-actions" }, edit)),
      saved === "default" ? notice(t("saved")) : null));
  }

  // ------------------------------------------------------------ Queue list
  const search = h("input", { id: "queue-search", type: "search", placeholder: t("searchQueues"), autocomplete: "off", maxlength: 100 }) as HTMLInputElement;
  const searchLabel = h("span", { class: "sr-only" }, t("searchQueues"));
  const filterAll = h("button", { type: "button", "aria-pressed": "true" }, t("filterAll"));
  const filterCustom = h("button", { type: "button", "aria-pressed": "false" }, t("filterCustomized"));
  const filter = h("div", { class: "segmented", role: "group", "aria-label": t("queueFilter") }, filterAll, filterCustom);
  const count = h("p", { class: "history-count", role: "status" });
  const toolbar = h("div", { class: "history-filters queue-toolbar" }, h("label", { class: "grow" }, searchLabel, search), filter, count);
  const listSection = section(t("queues"), toolbar, listSlot);

  // The search and the filter are part of the address; typing replaces the entry instead of adding one per pause.
  search.addEventListener("input", () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => {
      if (search.value.trim() !== query) address.go({ ...listRoute(), q: search.value.trim() || undefined }, true);
    }, searchDelay);
  });
  for (const [button, value] of [[filterAll, false], [filterCustom, true]] as const) {
    button.addEventListener("click", () => { if (customized !== value) address.go({ ...listRoute(), customized: value || undefined }); });
  }

  function row(queue: QueueOverrides) {
    const parts = summary(queue);
    const edit = h("a", { class: "button outline", href: formatConsole(listRoute(queue.queue)), "aria-label": t("editQueue", { name: queue.name }) }, t("edit"));
    return h("li", { class: "queue-row" + (parts.length ? " is-custom" : "") },
      h("div", { class: "queue-row-text" },
        h("strong", { class: "queue-row-name", title: queue.name }, queue.name),
        h("span", { class: parts.length ? "queue-row-summary" : "queue-row-summary inherited" }, parts.length ? parts.join(" · ") : t("usesDefault")),
        saved === queue.queue ? h("span", { class: "queue-row-saved", role: "status" }, t("saved")) : null),
      edit);
  }

  function drawList() {
    count.textContent = phase === "loading" || phase === "failed" ? "" : tCount("queuesShown", items.length);
    const nodes: Node[] = [];
    if (phase === "loading") nodes.push(h("div", { class: "queue-rows skeleton-rows", "aria-busy": "true" }, ...Array.from({ length: 6 }, () => h("div", { class: "queue-row skeleton" }))));
    else if (phase === "failed" && !items.length) {
      const retry = h("button", { type: "button", class: "outline" }, t("retry"));
      retry.addEventListener("click", () => void loadList());
      nodes.push(notice(t("loadFailed") + " " + listError, "bad"), retry);
    } else if (!items.length) {
      nodes.push(notice(query ? t(customized ? "noCustomizedMatches" : "noQueueMatches", { q: query }) : t(customized ? "noCustomized" : "noQueuesYet")));
    } else {
      nodes.push(h("ul", { class: "queue-rows" }, ...items.map(row)));
      if (phase === "failed") nodes.push(notice(t("loadFailed") + " " + listError, "bad"));
      if (next) {
        const more = h("button", { type: "button", class: "outline queue-more", disabled: phase === "more" }, phase === "more" ? t("loading") : t("more"));
        more.addEventListener("click", () => void loadList(true));
        nodes.push(more);
      }
    }
    listSlot.replaceChildren(...nodes);
  }

  async function loadList(more = false) {
    const current = ++request;
    phase = more ? "more" : "loading";
    if (!more) { items = []; next = ""; }
    drawList();
    try {
      const page = await client.queuePolicies({ q: query || undefined, customized: customized || undefined, cursor: more ? next : undefined, limit: pageSize });
      if (current !== request) return;
      items = more ? [...items, ...page.items] : page.items;
      next = page.next_cursor ?? "";
      phase = "ready";
    } catch (cause) {
      if (deny(cause) || current !== request) return;
      listError = errorText(cause);
      phase = "failed";
    }
    drawList();
  }

  // ------------------------------------------------------- Guest access
  /** With a platform, anonymous chat is closed until the administrator opens it. */
  function drawGuests() {
    if (!guests?.applies) { guestSlot.replaceChildren(); return; }
    const toggle = h("input", { id: "guest-open", type: "checkbox", role: "switch" }) as HTMLInputElement;
    toggle.checked = guests.open;
    toggle.addEventListener("change", async () => {
      toggle.disabled = true;
      try {
        guests = await client.setGuestAccess(toggle.checked);
        guestMessage = { text: t("saved"), tone: "ok" };
      } catch (cause) {
        if (deny(cause)) return;
        guestMessage = { text: errorText(cause), tone: "bad" };
      }
      drawGuests();
    });
    guestSlot.replaceChildren(section(t("guestAccess"), h("article", { class: "setting" },
      h("div", { class: "setting-head" },
        h("div", { class: "setting-name" }, h("label", { for: "guest-open" }, h("strong", {}, t("guestOpen"))), h("p", { class: "lead" }, t("guestOpenHint"))),
        h("div", { class: "setting-actions" }, toggle)),
      guestMessage ? notice(guestMessage.text, guestMessage.tone === "ok" ? "info" : "bad") : null)));
  }

  function render() {
    search.placeholder = searchLabel.textContent = t("searchQueues");
    filterAll.textContent = t("filterAll");
    filterCustom.textContent = t("filterCustomized");
    filter.setAttribute("aria-label", t("queueFilter"));
    listSection.querySelector("h2")!.textContent = t("queues");
    element.replaceChildren(h("div", { class: "page-head" }, h("div", { class: "history-heading" }, h("h1", {}, t("navQueues")), h("p", { class: "lead" }, t("queuesLead")))),
      guestSlot, defaultSlot, listSection, drawer);
    drawGuests();
    drawDefault();
    drawList();
    if (editing && drawer.open) void openDrawer(editing, editing === "default" ? t("defaultQueue") : items.find(item => item.queue === editing)?.name ?? "");
  }

  async function load() {
    if (pending) {
      const queue = pending;
      pending = "";
      void openDrawer(queue, queue === "default" ? t("defaultQueue") : "");
    }
    saved = "";
    organizationError = "";
    drawDefault();
    const list = loadList();
    try {
      organization = await client.queuePolicy("default");
    } catch (cause) {
      if (deny(cause)) return;
      organizationError = errorText(cause);
    }
    drawDefault();
    guests = await client.guestAccess().catch(() => undefined);
    drawGuests();
    await list;
  }

  /** The search, the filter and the open queue the address names. */
  function route(next: ConsoleRoute, shown: boolean) {
    if (next.page !== "queues") return;
    const q = next.q ?? "";
    const custom = !!next.customized;
    if (q !== query || custom !== customized) {
      query = q;
      if (document.activeElement !== search) search.value = q;
      customized = custom;
      filterAll.setAttribute("aria-pressed", String(!custom));
      filterCustom.setAttribute("aria-pressed", String(custom));
      if (shown) void loadList();
    }
    if (!next.queue) {
      pending = "";
      if (drawer.open) { quiet = true; drawer.close(); quiet = false; }
    } else if (next.queue !== editing || !drawer.open) {
      if (shown) void openDrawer(next.queue, next.queue === "default" ? t("defaultQueue") : items.find(item => item.queue === next.queue)?.name ?? "");
      else pending = next.queue;
    }
  }

  render();
  return {
    element, load, render, poll: false, route,
    title: () => editing ? drawer.querySelector("h2")?.textContent || undefined : undefined,
  };
}
