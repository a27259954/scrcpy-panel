import { createContext, useContext } from "react";
import { en, type Messages } from "./en";
import { es } from "./es";
import { ja } from "./ja";
import { ko } from "./ko";
import { zhCN } from "./zh-CN";
import { zhTW } from "./zh-TW";

export type { Messages };

const locales: Record<string, { name: string; messages: Messages }> = {
  en: { name: "English", messages: en },
  "zh-CN": { name: "简体中文", messages: zhCN },
  "zh-TW": { name: "繁體中文", messages: zhTW },
  es: { name: "Español", messages: es },
  ja: { name: "日本語", messages: ja },
  ko: { name: "한국어", messages: ko },
};

export const languages = Object.entries(locales).map(([tag, { name }]) => ({ tag, name }));

/** Picks the supported language closest to the system's. */
export function systemLanguage(): string {
  for (const tag of navigator.languages) {
    if (/^zh\b/i.test(tag)) return /hant|tw|hk|mo/i.test(tag) ? "zh-TW" : "zh-CN";
    const base = tag.split("-")[0].toLowerCase();
    if (locales[base]) return base;
  }
  return "en";
}

export const messagesFor = (tag: string): Messages => (locales[tag] ?? locales.en).messages;

const Context = createContext<Messages>(en);
export const MessagesProvider = Context.Provider;
export const useMessages = () => useContext(Context);

export function optionLabel(t: Messages, key: string): string {
  const entry = (t.option as Record<string, string | readonly [string, string]>)[key];
  return typeof entry === "string" ? entry : (entry?.[0] ?? key);
}

export function optionHint(t: Messages, key: string): string | undefined {
  const entry = (t.option as Record<string, string | readonly [string, string]>)[key];
  return Array.isArray(entry) ? entry[1] : undefined;
}

export function valueLabel(t: Messages, key: string, value: string): string {
  return (t.value as Record<string, Record<string, string>>)[key]?.[value] ?? value;
}
