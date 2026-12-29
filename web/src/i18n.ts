import en from "./i18n/en.json";
import it from "./i18n/it.json";
import type { Text } from "./types";

export type Key = keyof typeof it;
type Lang = "it" | "en";

// Typing both files as Record<Key, string> makes a missing key a build error.
const messages: Record<Lang, Record<Key, string>> = { it, en };

function initial(): Lang {
  const saved = localStorage.getItem("kubesouls.lang");
  if (saved === "it" || saved === "en") return saved;
  return navigator.language.startsWith("it") ? "it" : "en";
}

let lang: Lang = initial();
document.documentElement.lang = lang;

export function toggleLang(): void {
  lang = lang === "it" ? "en" : "it";
  localStorage.setItem("kubesouls.lang", lang);
  document.documentElement.lang = lang;
}

export function currentLang(): Lang {
  return lang;
}

/** Translates a key and fills its {placeholders}. */
export function t(key: Key, vars: Record<string, string | number> = {}): string {
  return messages[lang][key].replace(/\{(\w+)\}/g, (_, name: string) => String(vars[name] ?? ""));
}

/** Picks the current language from a text that comes with a mission. */
export function pick(text: Text): string {
  return text[lang];
}
