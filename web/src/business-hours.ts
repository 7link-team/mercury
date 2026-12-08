import type { BusinessDate, BusinessHours } from "./sdk";

interface ExceptionRow {
  date: HTMLInputElement;
  kind: HTMLSelectElement;
  start: HTMLInputElement;
  end: HTMLInputElement;
  remove: HTMLButtonElement;
}

const copy = {
  "zh-CN": { schedule: "计时日历", always: "全天", business: "营业时间", zone: "IANA 时区", suggestion: "检测到的时区", applies: "营业日与时间", start: "营业开始", end: "营业结束", invalid: "请选择营业日，并填写有效且按先后排列的 HH:MM 时间。", exception: "日期例外", add: "添加日期", remove: "移除", date: "日期", closed: "休息", open: "特别营业", invalidDate: "请填写不同的日期和有效的营业时间。", days: ["周日", "周一", "周二", "周三", "周四", "周五", "周六"] },
  "en-US": { schedule: "SLA calendar", always: "Always", business: "Business hours", zone: "IANA time zone", suggestion: "Detected time zone", applies: "Business days and hours", start: "Opening time", end: "Closing time", invalid: "Select business days and enter valid HH:MM times in order.", exception: "Date exceptions", add: "Add date", remove: "Remove", date: "Date", closed: "Closed", open: "Special hours", invalidDate: "Enter distinct dates and valid opening hours.", days: ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"] },
  "ms-MY": { schedule: "Kalendar SLA", always: "Sepanjang masa", business: "Waktu operasi", zone: "Zon waktu IANA", suggestion: "Zon waktu dikesan", applies: "Hari dan waktu operasi", start: "Waktu buka", end: "Waktu tutup", invalid: "Pilih hari operasi dan masukkan waktu HH:MM yang sah mengikut urutan.", exception: "Pengecualian tarikh", add: "Tambah tarikh", remove: "Buang", date: "Tarikh", closed: "Tutup", open: "Waktu khas", invalidDate: "Masukkan tarikh berbeza dan waktu operasi yang sah.", days: ["Ahd", "Isn", "Sel", "Rab", "Kha", "Jum", "Sab"] },
};

function format(minutes: number) {
  return String(Math.floor(minutes / 60)).padStart(2, "0") + ":" + String(minutes % 60).padStart(2, "0");
}

function parse(value: string) {
  if (!/^(?:[01]\d|2[0-3]):[0-5]\d$|^24:00$/.test(value)) return -1;
  const [hour, minute] = value.split(":").map(Number);
  return hour * 60 + minute;
}

export function initBusinessHours(fieldset: HTMLFieldSetElement, language: HTMLSelectElement) {
  const text = () => copy[language.value as keyof typeof copy] ?? copy["zh-CN"];
  const zoneDefault = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  const legend = document.createElement("legend");
  const mode = document.createElement("select");
  mode.id = "sla-calendar-mode";
  mode.add(new Option("", "always"));
  mode.add(new Option("", "business"));
  const modeLabel = document.createElement("label");
  modeLabel.htmlFor = mode.id;
  const business = document.createElement("div");
  const zone = document.createElement("input");
  zone.id = "sla-time-zone";
  zone.maxLength = 64;
  const zoneLabel = document.createElement("label");
  zoneLabel.htmlFor = zone.id;
  const suggestion = document.createElement("small");
  suggestion.id = "sla-time-zone-suggestion";
  zone.setAttribute("aria-describedby", suggestion.id);
  const applies = document.createElement("p");
  const error = document.createElement("p");
  error.setAttribute("role", "alert");
  business.append(zoneLabel, zone, suggestion, applies);
  const rows = Array.from({ length: 7 }, (_, weekday) => {
    const row = document.createElement("div");
    row.className = "sla-day";
    const enabled = document.createElement("input");
    enabled.type = "checkbox";
    const day = document.createElement("span");
    const label = document.createElement("label");
    label.append(enabled, day);
    const start = document.createElement("input");
    const end = document.createElement("input");
    for (const input of [start, end]) {
      input.placeholder = "HH:MM";
      input.maxLength = 5;
    }
    enabled.onchange = () => sync();
    row.append(label, start, end);
    business.append(row);
    return { weekday, enabled, day, start, end };
  });
  const heading = document.createElement("p");
  const exceptionList = document.createElement("div");
  const add = document.createElement("button");
  add.type = "button";
  add.className = "outline";
  business.append(heading, exceptionList, add);
  const exceptions: ExceptionRow[] = [];
  add.onclick = () => {
    if (exceptions.length < 100) {
      const row = addException();
      translate();
      row.date.focus();
    }
  };

  function addException(saved?: BusinessDate): ExceptionRow {
    const group = document.createElement("div");
    group.className = "sla-exception";
    const date = document.createElement("input");
    date.type = "date";
    date.value = saved?.date ?? "";
    const kind = document.createElement("select");
    kind.add(new Option("", "closed"));
    kind.add(new Option("", "open"));
    kind.value = saved?.closed === false ? "open" : "closed";
    const start = document.createElement("input");
    const end = document.createElement("input");
    for (const input of [start, end]) {
      input.placeholder = "HH:MM";
      input.maxLength = 5;
    }
    start.value = format(saved?.start_minute ?? 540);
    end.value = format(saved?.end_minute ?? 1020);
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "outline";
    const row = { date, kind, start, end, remove };
    remove.onclick = () => {
      exceptions.splice(exceptions.indexOf(row), 1);
      group.remove();
      add.disabled = false;
      add.focus();
    };
    const syncKind = () => {
      start.hidden = end.hidden = start.disabled = end.disabled = kind.value === "closed";
    };
    kind.onchange = syncKind;
    syncKind();
    group.append(date, kind, start, end, remove);
    exceptionList.append(group);
    exceptions.push(row);
    add.disabled = exceptions.length >= 100;
    return row;
  }
  fieldset.append(legend, modeLabel, mode, business, error);

  function sync() {
    const hoursEnabled = mode.value === "business";
    business.hidden = !hoursEnabled;
    zone.disabled = !hoursEnabled;
    zone.required = hoursEnabled;
    rows.forEach(row => {
      row.start.disabled = row.end.disabled = !hoursEnabled || !row.enabled.checked;
    });
    error.textContent = "";
  }

  function translate() {
    const labels = text();
    legend.textContent = labels.schedule;
    modeLabel.textContent = labels.schedule;
    mode.options[0].textContent = labels.always;
    mode.options[1].textContent = labels.business;
    zoneLabel.textContent = labels.zone;
    suggestion.textContent = labels.suggestion + " · " + zoneDefault;
    applies.textContent = labels.applies;
    heading.textContent = labels.exception;
    add.textContent = labels.add;
    exceptions.forEach(row => {
      row.date.setAttribute("aria-label", labels.date);
      row.kind.setAttribute("aria-label", labels.exception);
      row.kind.options[0].textContent = labels.closed;
      row.kind.options[1].textContent = labels.open;
      row.start.setAttribute("aria-label", labels.start);
      row.end.setAttribute("aria-label", labels.end);
      row.remove.textContent = labels.remove;
    });
    rows.forEach(row => {
      const label = labels.days[row.weekday];
      row.day.textContent = label;
      row.start.setAttribute("aria-label", label + " " + labels.start);
      row.end.setAttribute("aria-label", label + " " + labels.end);
    });
  }

  mode.onchange = sync;
  language.addEventListener("change", translate);
  translate();

  return {
    set(hours?: BusinessHours) {
      mode.value = hours?.mode ?? "always";
      zone.value = hours?.time_zone ?? zoneDefault;
      exceptions.length = 0;
      exceptionList.replaceChildren();
      add.disabled = false;
      hours?.exceptions?.forEach(addException);
      translate();
      rows.forEach(row => {
        const saved = hours?.days?.find(day => day.weekday === row.weekday);
        row.enabled.checked = !!saved || (hours?.mode !== "business" && row.weekday >= 1 && row.weekday <= 5);
        row.start.value = format(saved?.start_minute ?? 540);
        row.end.value = format(saved?.end_minute ?? 1020);
      });
      sync();
    },
    disable(value: boolean) { fieldset.disabled = value; },
    value(): BusinessHours | undefined {
      error.textContent = "";
      if (mode.value === "always") return { mode: "always" };
      const days = rows.filter(row => row.enabled.checked).map(row => ({
        weekday: row.weekday, start_minute: parse(row.start.value), end_minute: parse(row.end.value),
      }));
      if (!days.length || days.some(day => day.start_minute < 0 || day.end_minute <= day.start_minute)) {
        error.textContent = text().invalid;
        return;
      }
      const dates = new Set<string>();
      const overrides: BusinessDate[] = [];
      for (const row of exceptions) {
        const date = row.date.value;
        const closed = row.kind.value === "closed";
        const start = parse(row.start.value);
        const end = parse(row.end.value);
        if (!date || dates.has(date) || (!closed && (start < 0 || end <= start))) {
          error.textContent = text().invalidDate;
          row.date.focus();
          return;
        }
        dates.add(date);
        overrides.push(closed ? { date, closed } : { date, closed, start_minute: start, end_minute: end });
      }
      return { mode: "business", time_zone: zone.value.trim(), days, exceptions: overrides };
    },
  };
}
