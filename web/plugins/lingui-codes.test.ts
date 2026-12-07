import { readFileSync } from "node:fs";
import path from "node:path";
import type { ExtractedMessage } from "@lingui/conf";
import { describe, expect, it } from "vitest";
import { codeId } from "../src/i18n/code-id.ts";
import { messageTemplates } from "../src/i18n/codes.gen.ts";
import { codeMessages, codesExtractor } from "./lingui-codes.ts";

const codesPath = path.resolve(import.meta.dirname, "../src/i18n/codes.gen.ts");

describe("codeMessages", () => {
  it("reads every code's English template from the generated file", () => {
    const read = codeMessages(readFileSync(codesPath, "utf8"));
    expect(read).toEqual(
      Object.entries(messageTemplates).map(([code, { template }]) => ({
        id: codeId(code),
        message: template,
      })),
    );
  });

  it("decodes JSON escapes in a template", () => {
    const source = `export const messageTemplates = {\n  a_code: { template: "Say \\"hi\\" to \\u003c/b\\u003e.", params: [] },\n};\n`;
    expect(codeMessages(source)).toEqual([
      { id: "msg.a_code", message: 'Say "hi" to </b>.' },
    ]);
  });
});

describe("codesExtractor", () => {
  it("matches only the generated codes file", () => {
    const extractor = codesExtractor();
    expect(extractor.match(codesPath)).toBe(true);
    expect(extractor.match("/x/src/i18n/messages.ts")).toBe(false);
  });

  it("extracts one message per code with its line", async () => {
    const source = readFileSync(codesPath, "utf8");
    const found: ExtractedMessage[] = [];
    await codesExtractor().extract(
      codesPath,
      source,
      (m) => found.push(m),
      {} as never,
    );
    expect(found).toHaveLength(Object.keys(messageTemplates).length);
    const first = found[0];
    expect(first?.id).toBe("msg.url_playlist");
    const line = source
      .split("\n")
      .findIndex((l) => l.includes("url_playlist:"));
    expect(first?.origin).toEqual([codesPath, line + 1]);
  });
});
