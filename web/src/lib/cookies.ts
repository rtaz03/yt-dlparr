// The browser's saved cookies (design: Cookies, "In the browser"): one
// Netscape cookies.txt under the IndexedDB key `cookies`, in its own
// database so it never shares a store with the job history. The text leaves
// this module only for a job's request; the UI shows the summary, never the
// values, and no message here ever echoes the text.

import { createStore, del, get, set, type UseStore } from "idb-keyval";

export type CookiesSummary = {
  /** Cookie lines, including `#HttpOnly_` ones. */
  entryCount: number;
  /** Their domains, without a leading dot, sorted. */
  domains: string[];
};

export type SavedCookies = CookiesSummary & {
  text: string;
  /** ISO 8601. */
  savedAt: string;
};

const key = "cookies";
const maxBytes = 200 * 1024;
const fields = 7;
const httpOnly = "#HttpOnly_";

let store: UseStore | undefined;

// Created on first use: jsdom and old browsers have no indexedDB, and the
// form must still render there (as if nothing were saved).
function cookiesStore(): UseStore | undefined {
  if (typeof indexedDB === "undefined") return undefined;
  store ??= createStore("yt-dlparr-cookies", "cookies");
  return store;
}

function lines(text: string): string[] {
  return text.split("\n").map((l) => l.replace(/\r$/, ""));
}

export function summarise(text: string): CookiesSummary {
  let entryCount = 0;
  const domains = new Set<string>();
  for (const raw of lines(text)) {
    const line = raw.startsWith(httpOnly) ? raw.slice(httpOnly.length) : raw;
    if (line.startsWith("#")) continue;
    const parts = line.split("\t");
    if (parts.length !== fields) continue;
    entryCount++;
    const domain = (parts[0] ?? "").replace(/^\./, "");
    if (domain !== "") domains.add(domain);
  }
  return { entryCount, domains: [...domains].sort() };
}

/**
 * The server's checks (design: Cookies, "Format"), plus a file with no
 * entries; returns the message to show, or undefined when the text is fine.
 */
export function checkCookies(text: string): string | undefined {
  if (new TextEncoder().encode(text).length > maxBytes) {
    return "Cookies must be at most 200 KiB.";
  }
  if (text.includes("\0")) {
    return "Cookies must be UTF-8 text without NUL bytes.";
  }
  const all = lines(text);
  for (const [i, line] of all.entries()) {
    if (line.trim() === "" || line.startsWith("#")) continue;
    if (line.split("\t").length !== fields) {
      return `Line ${i + 1} isn't a cookies.txt entry. Export the file again in Netscape format.`;
    }
  }
  if (summarise(text).entryCount === 0)
    return "No cookies found. Export cookies.txt while signed in.";
  return undefined;
}

export async function loadCookies(): Promise<SavedCookies | undefined> {
  const s = cookiesStore();
  if (!s) return undefined;
  return get<SavedCookies>(key, s);
}

export async function saveCookies(
  text: string,
  now: Date = new Date(),
): Promise<SavedCookies> {
  const saved: SavedCookies = {
    text,
    savedAt: now.toISOString(),
    ...summarise(text),
  };
  const s = cookiesStore();
  if (s) await set(key, saved, s);
  return saved;
}

export async function removeCookies(): Promise<void> {
  const s = cookiesStore();
  if (s) await del(key, s);
}
