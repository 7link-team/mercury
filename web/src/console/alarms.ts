import type { ConsoleLive, ConsoleOverview } from "../sdk";
import { duration, h, num, percent, t } from "./ui";

export type Level = "critical" | "warning" | "info";
export interface Alarm { level: Level; text: string }

const order: Record<Level, number> = { critical: 0, warning: 1, info: 2 };

/** Alarms for a tenant's live figures; the thresholds are listed in docs/console.md. */
export function liveAlarms(live: ConsoleLive): Alarm[] {
  const { conversations: c, agents: a, users: u, messages: m } = live;
  const alarms: Alarm[] = [];
  const day = c.last_24h;
  const abandoned = day.abandoned ?? 0;
  if (c.waiting > 0 && a.accepting === 0) alarms.push({ level: "critical", text: t("alarmNoAgents", { count: num(c.waiting) }) });
  if (c.waiting > 0 && c.oldest_wait_seconds > 300) alarms.push({ level: "warning", text: t("alarmOldestWait", { time: duration(c.oldest_wait_seconds) }) });
  if (day.first_response_breaches > 0) alarms.push({ level: "warning", text: t("alarmBreaches", { count: num(day.first_response_breaches) }) });
  if (a.capacity && a.active_conversations / a.capacity >= 0.9) alarms.push({ level: "warning", text: t("alarmLoad", { rate: percent(a.active_conversations / a.capacity) }) });
  if (day.closed && abandoned / day.closed >= 0.2) alarms.push({ level: "warning", text: t("alarmAbandon", { rate: percent(abandoned / day.closed) }) });
  if (!u || !m) alarms.push({ level: "warning", text: t("realtimeUnavailable") });
  else if (u.partial) alarms.push({ level: "warning", text: t("partial") });
  return alarms.sort((x, y) => order[x.level] - order[y.level]);
}

/** Alarms for the platform's dependencies and background work. */
export function overviewAlarms(overview: ConsoleOverview): Alarm[] {
  const alarms: Alarm[] = [];
  for (const dependency of overview.dependencies) {
    if (!dependency.up) alarms.push({ level: "critical", text: t("alarmDependency", { name: dependency.name }) });
  }
  if (!overview.realtime) alarms.push({ level: "warning", text: t("realtimeUnavailable") });
  else {
    const unattended = overview.tenants.filter(tenant => tenant.waiting > 0 && tenant.agents_connected === 0);
    if (unattended.length) {
      alarms.push({ level: "warning", text: t("alarmUnattended", { count: num(unattended.length), tenants: unattended.slice(0, 3).map(tenant => tenant.slug).join(", ") + (unattended.length > 3 ? "…" : "") }) });
    }
  }
  if (overview.outbox.oldest_seconds > 60) alarms.push({ level: "warning", text: t("alarmOutbox", { count: num(overview.outbox.pending), time: duration(overview.outbox.oldest_seconds) }) });
  for (const feed of overview.geoip) {
    if (!feed.loaded) alarms.push({ level: "info", text: t("alarmGeoip", { feed: feed.feed }) });
  }
  return alarms.sort((x, y) => order[x.level] - order[y.level]);
}

const levelKey = { critical: "levelCritical", warning: "levelWarning", info: "levelInfo" } as const;

/** The alarm strip: a calm "all clear" line, or one row per alarm, most severe first. */
export function alarmPanel(alarms: Alarm[]) {
  if (!alarms.length) {
    return h("section", { class: "alarms is-clear", "aria-label": t("alarmsTitle") },
      h("p", { role: "status" }, h("span", { class: "alarm-dot", "aria-hidden": "true" }), t("alarmsNone")));
  }
  const worst = alarms[0].level;
  return h("section", { class: "alarms is-" + worst, "aria-label": t("alarmsTitle") },
    h("h2", {}, t("alarmsTitle"), h("span", { class: "alarm-count" }, num(alarms.length))),
    h("ul", { role: worst === "critical" ? "alert" : "status" }, ...alarms.map(alarm =>
      h("li", { class: "level-" + alarm.level },
        h("span", { class: "alarm-level" }, t(levelKey[alarm.level])), h("span", {}, alarm.text)))));
}
