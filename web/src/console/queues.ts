import type { QueuePolicy, QueuePolicyChange, SupportClient } from "../sdk";
import { Freshness, type View, errorText, h, notice, section, skeleton, t } from "./ui";

/** Queue policies of the admin's own tenant: timers, bot and welcome per queue. */
export function queuesView(client: SupportClient, deny: (cause: unknown) => boolean): View {
  const element = h("div", { class: "view" });
  const body = h("div", { class: "view-body" });
  const freshness = new Freshness();
  let policies: QueuePolicy[] | undefined;
  let editing = "";
  const messages = new Map<string, { text: string; tone: "ok" | "bad" }>();

  const label = (policy: QueuePolicy) => policy.queue === "default" ? t("defaultQueue") : policy.name;
  const minutes = (n: number) => n === 0 ? t("off") : t("minutesValue", { n });
  const own = (value: number | boolean | string | null, shown: string) => value === null ? h("span", { class: "inherited" }, shown) : h("strong", {}, shown);

  function row(policy: QueuePolicy) {
    const e = policy.effective;
    const id = "q-" + policy.queue;
    const head = h("div", { class: "setting-head queue-head" },
      h("div", { class: "setting-name" }, h("strong", { id: id + "-name" }, label(policy))),
      h("dl", { class: "queue-values" },
        h("dt", {}, t("messageMinutes")), h("dd", {}, own(policy.message_minutes, minutes(e.message_minutes))),
        h("dt", {}, t("abandonMinutes")), h("dd", {}, own(policy.abandon_minutes, minutes(e.abandon_minutes))),
        h("dt", {}, t("botSetting")), h("dd", {}, own(policy.bot, e.bot ? t("on") : t("off"))),
        h("dt", {}, t("welcomeText")), h("dd", { class: "queue-welcome" }, policy.welcome ? h("strong", {}, policy.welcome) : h("span", { class: "inherited" }, t("builtInWelcome")))),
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
      value: policy[name] ?? "", placeholder: t("inherit", { value: minutes(policy.effective[name]) }) });
    return h("div", { class: "field" }, h("label", { for: id }, t(key)), input, h("small", {}, t("zeroOff")));
  }

  function editor(policy: QueuePolicy) {
    const botID = "q-" + policy.queue + "-bot", welcomeID = "q-" + policy.queue + "-welcome";
    const bot = h("select", { id: botID, name: "bot" },
      h("option", { value: "" }, t("defaultChoice")), h("option", { value: "on" }, t("on")), h("option", { value: "off" }, t("off"))) as HTMLSelectElement;
    bot.value = policy.bot === null ? "" : policy.bot ? "on" : "off";
    const welcome = h("textarea", { id: welcomeID, name: "welcome", rows: 3, maxlength: 500, placeholder: t("builtInWelcome") }, policy.welcome ?? "");
    const save = h("button", { type: "submit" }, t("save"));
    const cancel = h("button", { type: "button", class: "outline" }, t("cancel"));
    const form = h("form", { class: "editor" },
      h("div", { class: "editor-fields" }, minutesField("message_minutes", "messageMinutes", policy), minutesField("abandon_minutes", "abandonMinutes", policy),
        h("div", { class: "field" }, h("label", { for: botID }, t("botSetting")), bot),
        h("div", { class: "field" }, h("label", { for: welcomeID }, t("welcomeText")), welcome)),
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
        bot: bot.value === "" ? null : bot.value === "on", welcome: String(data.get("welcome") ?? "").trim() || null,
      };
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

  function draw() {
    const nodes: Node[] = [];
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
      policies = await client.queuePolicies();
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
