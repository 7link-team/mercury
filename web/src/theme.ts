/**
 * Light, dark or follow the system. The choice is kept per browser and shared
 * by every page; the inline script in each HTML head applies it before paint.
 */
export type ThemeChoice = "light" | "dark" | "system";
type Locale = "zh-CN" | "en-US" | "ms-MY";

const storageKey = "mercury.theme";
const system = window.matchMedia("(prefers-color-scheme: dark)");
const listeners = new Set<() => void>();

const copy: Record<Locale, { group: string } & Record<ThemeChoice, string>> = {
  "zh-CN": { group: "外观", light: "浅色", dark: "深色", system: "跟随系统" },
  "en-US": { group: "Appearance", light: "Light", dark: "Dark", system: "Match system" },
  "ms-MY": { group: "Penampilan", light: "Cerah", dark: "Gelap", system: "Ikut sistem" },
};

const icons: Record<ThemeChoice, string> = {
  light: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  dark: '<path d="M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5a8.5 8.5 0 1 0 11 11z"/>',
  system: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>',
};

export function themeChoice(): ThemeChoice {
  try {
    const saved = localStorage.getItem(storageKey);
    if (saved === "light" || saved === "dark") return saved;
  } catch { /* storage unavailable: follow the system */ }
  return "system";
}

/** Whether the page is currently drawn dark. */
export function isDark(): boolean {
  const choice = themeChoice();
  return choice === "dark" || (choice === "system" && system.matches);
}

function apply(choice: ThemeChoice) {
  if (choice === "system") delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = choice;
}

export function setTheme(choice: ThemeChoice) {
  try {
    if (choice === "system") localStorage.removeItem(storageKey);
    else localStorage.setItem(storageKey, choice);
  } catch { /* keep the choice for this page only */ }
  apply(choice);
  for (const listener of listeners) listener();
}

/** Calls back whenever the drawn scheme may have changed. */
export function onThemeChange(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

system.addEventListener("change", () => {
  if (themeChoice() === "system") for (const listener of listeners) listener();
});
window.addEventListener("storage", event => {
  if (event.key !== storageKey) return;
  apply(themeChoice());
  for (const listener of listeners) listener();
});
apply(themeChoice());

function localeOf(value: string): Locale {
  if (value.startsWith("zh")) return "zh-CN";
  if (value.startsWith("ms")) return "ms-MY";
  return "en-US";
}

/**
 * A three-way switch for a header. Arrow keys move between the options, as in
 * any radio group. Call `relabel` after the page language changes.
 */
export function themeSwitch(language: string): HTMLElement & { relabel(language: string): void } {
  const group = Object.assign(document.createElement("div"), { relabel(_language: string) {} });
  group.className = "theme-switch";
  group.setAttribute("role", "radiogroup");
  const choices: ThemeChoice[] = ["light", "dark", "system"];
  const buttons = choices.map(choice => {
    const button = document.createElement("button");
    button.type = "button";
    button.setAttribute("role", "radio");
    button.dataset.choice = choice;
    button.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">' + icons[choice] + "</svg>";
    button.addEventListener("click", () => { setTheme(choice); sync(); });
    group.append(button);
    return button;
  });
  const sync = () => {
    const current = themeChoice();
    for (const button of buttons) {
      const on = button.dataset.choice === current;
      button.setAttribute("aria-checked", String(on));
      button.tabIndex = on ? 0 : -1;
    }
  };
  group.addEventListener("keydown", event => {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[event.key];
    if (!step) return;
    event.preventDefault();
    const index = (choices.indexOf(themeChoice()) + step + choices.length) % choices.length;
    setTheme(choices[index]);
    sync();
    buttons[index].focus();
  });
  group.relabel = (value: string) => {
    const text = copy[localeOf(value)];
    group.setAttribute("aria-label", text.group);
    for (const button of buttons) {
      const label = text[button.dataset.choice as ThemeChoice];
      button.setAttribute("aria-label", label);
      button.title = label;
    }
  };
  onThemeChange(sync);
  group.relabel(language);
  sync();
  return group;
}
