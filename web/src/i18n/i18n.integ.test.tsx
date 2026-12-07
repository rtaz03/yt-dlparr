import { afterEach, beforeEach, describe, expect, it } from "vitest";
import {
  activate,
  chooseLocale,
  i18n,
  localeKey,
  useSourceLocale,
} from "./i18n.ts";

beforeEach(async () => {
  localStorage.clear();
  await activate("en");
});

afterEach(async () => {
  localStorage.clear();
  await activate("en");
});

describe("activate", () => {
  it("sets the page's language and direction", async () => {
    expect(await activate("ar-XB")).toBe(true);
    expect(document.documentElement.lang).toBe("ar-XB");
    expect(document.documentElement.dir).toBe("rtl");
  });

  it("ignores a locale the app doesn't have", async () => {
    expect(await activate("xx")).toBe(false);
    expect(i18n.locale).toBe("en");
  });
});

describe("chooseLocale", () => {
  it("remembers a locale once it is active", async () => {
    await chooseLocale("ja");
    expect(localStorage.getItem(localeKey)).toBe("ja");
    expect(i18n.locale).toBe("ja");
  });

  it("remembers nothing for a locale that fails to activate", async () => {
    await chooseLocale("xx");
    expect(localStorage.getItem(localeKey)).toBeNull();
    expect(i18n.locale).toBe("en");
  });
});

describe("useSourceLocale", () => {
  it("falls back to the source language with its page language and direction", async () => {
    await activate("ar-XB");
    useSourceLocale();
    expect(i18n.locale).toBe("en");
    expect(document.documentElement.lang).toBe("en");
    expect(document.documentElement.dir).toBe("ltr");
  });
});
