import path from "node:path";
import type { ExtractedMessage, ExtractorType } from "@lingui/conf";
import { codeId } from "../src/i18n/code-id.ts";

const codesFile = "codes.gen.ts";
const entry = /^ {2}([a-z0-9_]+): \{ template: ("(?:[^"\\]|\\.)*"), params: /gm;

type CodeMessage = { id: string; message: string; line: number };

function entries(source: string): CodeMessage[] {
  return [...source.matchAll(entry)].map((m) => ({
    id: codeId(m[1] ?? ""),
    message: JSON.parse(m[2] ?? '""') as string,
    line: source.slice(0, m.index).split("\n").length,
  }));
}

export function codeMessages(
  source: string,
): { id: string; message: string }[] {
  return entries(source).map(({ id, message }) => ({ id, message }));
}

export function codesExtractor(): ExtractorType {
  return {
    match: (filename) => path.basename(filename) === codesFile,
    extract(filename, code, onMessageExtracted) {
      for (const { id, message, line } of entries(code)) {
        const extracted: ExtractedMessage = {
          id,
          message,
          origin: [filename, line],
          comment: "A message from the server.",
        };
        onMessageExtracted(extracted);
      }
    },
  };
}
