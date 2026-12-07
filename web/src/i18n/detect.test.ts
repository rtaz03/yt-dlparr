import { describe, expect, it } from "vitest";
import { detectLocale, matchLocale } from "./detect.ts";

describe("detectLocale", () => {
  it("prefers the saved choice", () => {
    expect(detectLocale("de", ["fr-FR", "en"])).toBe("de");
  });

  it("accepts a saved pseudo-locale", () => {
    expect(detectLocale("ar-XB", ["fr"])).toBe("ar-XB");
  });

  it("ignores a saved choice it doesn't support", () => {
    expect(detectLocale("xx", ["fr-FR"])).toBe("fr");
  });

  it("then takes the first browser language it supports", () => {
    expect(detectLocale(null, ["ko-KR", "ja-JP", "de"])).toBe("ja");
  });

  it("falls back to English", () => {
    expect(detectLocale(null, ["ko", "it"])).toBe("en");
    expect(detectLocale(undefined, [])).toBe("en");
  });

  it("never picks a pseudo-locale from the browser", () => {
    expect(detectLocale(null, ["ar-XB", "en-XA"])).toBe("en");
  });
});

describe("matchLocale", () => {
  it.each([
    ["en", "en"],
    ["en-GB", "en"],
    ["ES-mx", "es"],
    ["de-AT", "de"],
    ["fr-CA", "fr"],
    ["pt-BR", "pt-BR"],
    ["pt", "pt-BR"],
    ["pt-PT", "pt-BR"],
    ["zh", "zh-Hans"],
    ["zh-CN", "zh-Hans"],
    ["zh-SG", "zh-Hans"],
    ["zh-Hans-HK", "zh-Hans"],
    ["ja-JP", "ja"],
  ])("maps %s to %s", (tag, locale) => {
    expect(matchLocale(tag)).toBe(locale);
  });

  it.each(["zh-TW", "zh-Hant", "zh-HK", "ko", "", "not a tag!"])(
    "matches nothing for %j",
    (tag) => {
      expect(matchLocale(tag)).toBeUndefined();
    },
  );
});
