import { i18n, type Messages } from "@lingui/core";
import { localeDir } from "./locales.ts";

export { i18n };

export const localeKey = "yt-dlparr:locale";

type Catalog = { messages: Messages };

function loadCatalog(locale: string): Promise<Catalog> {
  return import(`../locales/${locale}/messages.po`) as Promise<Catalog>;
}

export async function loadLocale(locale: string): Promise<void> {
  const { messages } = await loadCatalog(locale);
  i18n.loadAndActivate({ locale, messages });
}

let latest = 0;

export async function activate(locale: string): Promise<void> {
  const call = ++latest;
  const { messages } = await loadCatalog(locale);
  if (call !== latest) return;
  i18n.loadAndActivate({ locale, messages });
  if (typeof document === "undefined") return;
  const root = document.documentElement;
  root.lang = locale;
  root.dir = localeDir(locale);
}

export function saveLocale(locale: string): void {
  try {
    localStorage.setItem(localeKey, locale);
  } catch {}
}

export function savedLocale(): string | null {
  try {
    return localStorage.getItem(localeKey);
  } catch {
    return null;
  }
}

export function chooseLocale(locale: string): Promise<void> {
  saveLocale(locale);
  return activate(locale);
}
