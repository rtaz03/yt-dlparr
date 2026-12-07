import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { LOCALES, sourceLocale } from "../src/i18n/locales.ts";
import { catalogProblems, icuShape, parsePo } from "./catalog-check.ts";

const fixtures = path.resolve(import.meta.dirname, "testdata/catalogs");
const locales = path.resolve(import.meta.dirname, "../src/locales");

function fixture(name: string): string {
  return readFileSync(path.join(fixtures, name), "utf8");
}

function catalog(locale: string): string {
  return readFileSync(path.join(locales, locale, "messages.po"), "utf8");
}

describe("parsePo", () => {
  it("reads entries, joins continued lines and unescapes", () => {
    const po = parsePo(
      'msgid ""\nmsgstr ""\n"Language: fr\\n"\n\n#: a.ts\nmsgid "Say \\"hi\\""\nmsgstr ""\n"Dis "\n"\\"salut\\""\n',
    );
    expect(po.headers.get("Language")).toBe("fr");
    expect(po.messages.get('Say "hi"')).toBe('Dis "salut"');
  });
});

describe("icuShape", () => {
  it("lists placeholders, nested ones included, and plural categories", () => {
    expect(
      icuShape("{n, plural, =0 {none} one {# for {who}} other {# for {who}}}"),
    ).toEqual({
      placeholders: ["n:plural", "who"],
      choices: [{ name: "n", type: "plural", keys: ["one", "other"] }],
    });
  });

  it("ignores braces quoted with apostrophes", () => {
    expect(icuShape("Use '{literal}' for {real}, it's fine.")).toEqual({
      placeholders: ["real"],
      choices: [],
    });
  });
});

describe("catalogProblems", () => {
  it("accepts a complete catalog", () => {
    expect(
      catalogProblems(fixture("source.po"), fixture("good.po"), {
        locale: "fr",
        machineTranslated: true,
      }),
    ).toEqual([]);
  });

  it("catches dropped and renamed placeholders, wrong plurals, missing and stale ids", () => {
    expect(
      catalogProblems(fixture("source.po"), fixture("broken.po"), {
        locale: "fr",
        machineTranslated: true,
      }),
    ).toEqual([
      "header: missing X-Machine-Translated: yes",
      '"Saved {name}.": placeholders {} differ from {name}',
      '"{0, plural, one {# cookie for {domains}.} other {# cookies for {domains}.}}": plural {0} has one, other; fr needs many, one, other',
      '"msg.url_too_long": placeholders {max} differ from {maxBytes}',
      '"Done": missing',
      '"Stale": not in the source catalog',
    ]);
  });
});

describe("the shipped catalogs", () => {
  const source = catalog(sourceLocale);
  for (const { code, machineTranslated } of LOCALES) {
    if (code === sourceLocale) continue;
    it(`${code} has every message with the source's placeholders`, () => {
      expect(
        catalogProblems(source, catalog(code), {
          locale: code,
          machineTranslated,
        }),
      ).toEqual([]);
    });
  }
});
