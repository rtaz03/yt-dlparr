import { createStore, del, get, set, type UseStore } from "idb-keyval";

export type CookiesSummary = {
  entryCount: number;
  domains: string[];
};

export type SavedCookies = CookiesSummary & {
  text: string;
  savedAt: string;
};

const key = "cookies";
const maxBytes = 200 * 1024;
const fields = 7;
const httpOnly = "#HttpOnly_";

let store: UseStore | undefined;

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
  const [{ parseSavedCookies }, stored] = await Promise.all([
    import("./record-schemas.ts"),
    get<unknown>(key, s),
  ]);
  if (stored === undefined) return undefined;
  const saved = parseSavedCookies(stored);
  if (!saved) await del(key, s);
  return saved;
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

export async function restoreCookies(saved: SavedCookies): Promise<void> {
  const s = cookiesStore();
  if (s) await set(key, saved, s);
}

export async function removeCookies(): Promise<void> {
  const s = cookiesStore();
  if (s) await del(key, s);
}
