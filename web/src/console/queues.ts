import { replyLocales, type GuestAccess, type QueuePolicy, type QueuePolicyChange, type Replies, type ReplyLocale, type SupportClient } from "../sdk";
import { Freshness, type View, errorText, h, notice, section, skeleton, t } from "./ui";

/** Queue policies of the admin's own organization: timers, bot and automatic replies per queue. */

/** Language names in their own language, as language pickers show them. */
const localeNames: Record<ReplyLocale, string> = { "zh-CN": "中文", "en-US": "English", "ms-MY": "Bahasa Melayu" };
const replyKinds = ["welcome", "offline"] as const;
export function queuesView(client: SupportClient, deny: (cause: unknown) => boolean): View {
  const element = h("div", { class: "view" });
  const body = h("div", { class: "view-body" });
  const freshness = new Freshness();
  let policies: QueuePolicy[] | undefined;
  let guests: GuestAccess | undefined;
  let guestMessage: { text: string; tone: "ok" | "bad" } | undefined;
  let editing = "";
  const messages = new Map<string, { text: string; tone: "ok" | "bad" }>();

  const label = (policy: QueuePolicy) => policy.queue === "default" ? t("defaultQueue") : policy.name;
  const minutes = (n: number) => n === 0 ? t("off") : t("minutesValue", { n });
  const own = (value: number | boolean | string | null, shown: string) => value === null ? h("span", { class: "inherited" }, shown) : h("strong", {}, shown);

  /** Which languages this level words itself; the rest are inherited. */
  function ownReplies(replies: Replies) {
    const set = replyLocales.filter(locale => replyKinds.some(kind => replies[kind]?.[locale]));
    return set.length ? h("strong", {}, t("repliesOwn", { languages: set.map(locale => localeNames[locale]).join(", ") })) : h("span", { class: "inherited" }, t("repliesInherited"));
  }

  function replyFields(policy: QueuePolicy) {
    return replyKinds.map(kind => h("fieldset", { class: "field reply-set" },
      h("legend", {}, t(kind === "welcome" ? "welcomeText" : "offlineText")),
      ...replyLocales.map(locale => {
        const id = "q-" + policy.queue + "-" + kind + "-" + locale;
        return h("div", { class: "reply-field" }, h("label", { for: id, lang: locale }, localeNames[locale]),
          h("textarea", { id, name: kind + ":" + locale, rows: 3, maxlength: 500, lang: locale, placeholder: policy.inherited.replies[kind]?.[locale] ?? "" },
            policy.replies[kind]?.[locale] ?? ""));
      })));
  }

  function row(policy: QueuePolicy) {
    const e = policy.effective;
    const id = "q-" + policy.queue;
    const head = h("div", { class: "setting-head queue-head" },
      h("div", { class: "setting-name" }, h("strong", { id: id + "-name" }, label(policy))),
      h("dl", { class: "queue-values" },
        h("dt", {}, t("messageMinutes")), h("dd", {}, own(policy.message_minutes, minutes(e.message_minutes))),
        h("dt", {}, t("abandonMinutes")), h("dd", {}, own(policy.abandon_minutes, minutes(e.abandon_minutes))),
        h("dt", {}, t("botSetting")), h("dd", {}, own(policy.bot, e.bot ? t("on") : t("off"))),
        h("dt", {}, t("repliesText")), h("dd", {}, ownReplies(policy.replies))),
      h("div", { class: "setting-actions" }));
    const edit = h("button", { type: "button", class: "outline", "aria-expanded": String(editing === policy.queue), "aria-describedby": id + "-name" }, t("edit"));
    edit.addEventListener("click", () => { editing = editing === policy.queue ? "" : policy.queue; messages.delete(policy.queue); draw(); });
    head.querySelector(".setting-actions")!.append(edit);
    const message = messages.get(policy.queue);
    return h("article", { class: "setting" }, head,
      editing === policy.queue ? editor(policy) : null,
      message ? notice(message.text, message.tone === "ok" ? "info" : "bad") : null);
  }

  function minutesField(name: "message_minutes" | "abandon_minutes", key: "messageMinutes" | "abandonMinutes", policy: QueuePolicy) {
    const id = "q-" + policy.queue + "-" + name;
    const input = h("input", { id, name, type: "number", inputmode: "numeric", min: 0, max: 1440, step: 1,
      value: policy[name] ?? "", placeholder: t("inherit", { value: minutes(policy.inherited[name]) }) });
    return h("div", { class: "field" }, h("label", { for: id }, t(key)), input, h("small", {}, t("zeroOff")));
  }

  function editor(policy: QueuePolicy) {
    const botID = "q-" + policy.queue + "-bot";
    const bot = h("select", { id: botID, name: "bot" },
      h("option", { value: "" }, t("defaultChoice")), h("option", { value: "on" }, t("on")), h("option", { value: "off" }, t("off"))) as HTMLSelectElement;
    bot.value = policy.bot === null ? "" : policy.bot ? "on" : "off";
    const save = h("button", { type: "submit" }, t("save"));
    const cancel = h("button", { type: "button", class: "outline" }, t("cancel"));
    const form = h("form", { class: "editor" },
      h("div", { class: "editor-fields" }, minutesField("message_minutes", "messageMinutes", policy), minutesField("abandon_minutes", "abandonMinutes", policy),
        h("div", { class: "field" }, h("label", { for: botID }, t("botSetting")), bot)),
      h("p", { class: "hint" }, t("repliesHint")),
      h("div", { class: "reply-sets" }, ...replyFields(policy)),
      h("div", { class: "actions" }, save, cancel));
    cancel.addEventListener("click", () => { editing = ""; draw(); });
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
          messages.set(policy.queue, { text: t("zeroOff"), tone: "bad" });
          draw();
          return;
        }
      }
      save.disabled = true;
      save.textContent = t("saving");
      try {
        await client.updateQueuePolicy(policy.queue, change);
        messages.set(policy.queue, { text: t("saved"), tone: "ok" });
        editing = "";
        await load();
      } catch (cause) {
        if (deny(cause)) return;
        messages.set(policy.queue, { text: errorText(cause), tone: "bad" });
        draw();
      }
    });
    return form;
  }

  /** With a platform, anonymous chat is closed until the administrator opens it. */
  function guestSection() {
    if (!guests?.applies) return null;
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
      draw();
    });
    return section(t("guestAccess"), h("article", { class: "setting" },
      h("div", { class: "setting-head" },
        h("div", { class: "setting-name" }, h("label", { for: "guest-open" }, h("strong", {}, t("guestOpen"))), h("p", { class: "lead" }, t("guestOpenHint"))),
        h("div", { class: "setting-actions" }, toggle)),
      guestMessage ? notice(guestMessage.text, guestMessage.tone === "ok" ? "info" : "bad") : null));
  }

  function draw() {
    const nodes: Node[] = [];
    const guestNode = guestSection();
    if (guestNode) nodes.push(guestNode);
    if (!policies) nodes.push(freshness.failed ? notice(t("loadFailed") + " " + freshness.error, "bad") : skeleton(3));
    else nodes.push(section(t("queues"), ...policies.map(row)));
    body.replaceChildren(...nodes);
  }

  function render() {
    element.replaceChildren(h("div", { class: "page-head" }, h("div", { class: "history-heading" }, h("h1", {}, t("navQueues")), h("p", { class: "lead" }, t("queuesLead")))), body);
    draw();
  }

  async function load() {
    try {
      [policies, guests] = await Promise.all([client.queuePolicies(), client.guestAccess().catch(() => undefined)]);
      freshness.ok();
    } catch (cause) {
      if (deny(cause)) return;
      freshness.fail(cause);
    }
    draw();
  }

  render();
  return { element, load, render, poll: false };
}
