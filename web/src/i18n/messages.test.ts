import { afterAll, beforeEach, describe, expect, it } from "vitest";
import { messageTemplates } from "./codes.gen.ts";
import { loadLocale } from "./i18n.ts";
import { codeMessage, messageFor } from "./messages.ts";

beforeEach(async () => {
  await loadLocale("en");
});

afterAll(async () => {
  await loadLocale("en");
});

describe("messageFor", () => {
  it("fills a code's English template with its params", () => {
    expect(
      messageFor({
        code: "url_too_long",
        params: { maxBytes: 2048 },
        detail: "ignored",
      }),
    ).toBe("The URL is too long (at most 2048 bytes).");
  });

  it("falls back to the detail for a code it doesn't know", () => {
    expect(
      messageFor({
        code: "from_a_newer_server",
        params: {},
        detail: "A message from a newer server.",
      }),
    ).toBe("A message from a newer server.");
  });

  it("renders every code as its English template", () => {
    for (const [code, { template, params }] of Object.entries(
      messageTemplates,
    )) {
      const values = Object.fromEntries(params.map((p) => [p, "X"]));
      expect(messageFor({ code, params: values, detail: "" }), code).toBe(
        template.replace(/\{[A-Za-z0-9]+\}/g, "X"),
      );
    }
  });

  it("follows the active locale", async () => {
    await loadLocale("en-XA");
    const shown = messageFor({
      code: "url_too_long",
      params: { maxBytes: 2048 },
      detail: "ignored",
    });
    expect(shown).not.toBe("The URL is too long (at most 2048 bytes).");
    expect(shown).toContain("2048");
  });
});

describe("codeMessage", () => {
  it("renders a code the web app raises itself", () => {
    expect(codeMessage("cookies_bad_line", { line: 3 })).toBe(
      "Line 3 isn't a cookies.txt entry. Export the file again in Netscape format.",
    );
  });
});
