import "fake-indexeddb/auto";
import { createStore, get, set } from "idb-keyval";
import { afterEach, describe, expect, it } from "vitest";
import { cookieEntry as entry } from "@/test-fakes.ts";
import {
  checkCookies,
  loadCookies,
  removeCookies,
  saveCookies,
  summarise,
} from "./cookies.ts";

const jar = [
  "# Netscape HTTP Cookie File",
  "# This is a generated file! Do not edit.",
  "",
  entry(".youtube.com", "SID"),
  entry(".youtube.com", "HSID"),
  `#HttpOnly_${entry(".google.com", "SSID")}`,
  entry("accounts.google.com", "LSID"),
  "",
].join("\n");

afterEach(async () => {
  await removeCookies();
});

describe("summarise", () => {
  it("counts entries, including #HttpOnly_ ones, and lists their domains", () => {
    expect(summarise(jar)).toEqual({
      entryCount: 4,
      domains: ["accounts.google.com", "google.com", "youtube.com"],
    });
  });

  it("reads CRLF line endings", () => {
    expect(summarise(jar.replaceAll("\n", "\r\n")).entryCount).toBe(4);
  });
});

describe("checkCookies", () => {
  it("accepts a Netscape cookies.txt", () => {
    expect(checkCookies(jar)).toBeUndefined();
  });

  it("names the bad line without echoing it", () => {
    const msg = checkCookies(`${jar}\nsecret-value not a cookie\n`);
    expect(msg).toBe(
      "Line 9 isn't a cookies.txt entry. Export the file again in Netscape format.",
    );
    expect(msg).not.toContain("secret");
  });

  it("refuses text with a NUL byte", () => {
    expect(checkCookies(`${jar}\0`)).toBe(
      "Cookies must be UTF-8 text without NUL bytes.",
    );
  });

  it("refuses more than 200 KiB, counted in bytes", () => {
    const big = `# ${"é".repeat(102_400)}\n`;
    expect(checkCookies(big)).toBe("Cookies must be at most 200 KiB.");
  });

  it("refuses a file with no entries", () => {
    expect(checkCookies("# Netscape HTTP Cookie File\n")).toBe(
      "No cookies found. Export cookies.txt while signed in.",
    );
  });
});

describe("storage", () => {
  it("has nothing saved at first", async () => {
    expect(await loadCookies()).toBeUndefined();
  });

  it("saves the text with its summary and date, and loads it back", async () => {
    const now = new Date("2026-12-06T10:00:00Z");
    const saved = await saveCookies(jar, now);
    expect(saved).toEqual({
      text: jar,
      savedAt: "2026-12-06T10:00:00.000Z",
      entryCount: 4,
      domains: ["accounts.google.com", "google.com", "youtube.com"],
    });
    expect(await loadCookies()).toEqual(saved);
  });

  it("drops a stored record that doesn't have the saved cookies' shape", async () => {
    const raw = createStore("yt-dlparr-cookies", "cookies");
    await set("cookies", { text: jar, savedAt: 1, entryCount: "4" }, raw);
    expect(await loadCookies()).toBeUndefined();
    expect(await get("cookies", raw)).toBeUndefined();
  });

  it("replaces and removes them", async () => {
    await saveCookies(jar);
    const other = entry(".vimeo.com", "a");
    await saveCookies(other);
    expect((await loadCookies())?.domains).toEqual(["vimeo.com"]);
    await removeCookies();
    expect(await loadCookies()).toBeUndefined();
  });
});
