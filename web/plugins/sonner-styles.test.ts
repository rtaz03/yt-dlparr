import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { dropStyleInjection, isSonnerEntry } from "./sonner-styles.ts";

const sample = `function __insertCSS(code) {
  if (!code || typeof document == 'undefined') return
}
const x = 1;

__insertCSS("[data-sonner-toaster]{--width:356px}html[dir=\\"ltr\\"]{}");

export { x };
`;

describe("dropStyleInjection", () => {
  it("drops the call that injects the stylesheet and keeps the rest", () => {
    const out = dropStyleInjection(sample);
    expect(out).not.toContain(`__insertCSS("`);
    expect(out).toContain("function __insertCSS(code)");
    expect(out).toContain("export { x };");
  });

  it("fails when the call is missing, so an upgrade can't slip a <style> back in unseen", () => {
    expect(() => dropStyleInjection("const x = 1;")).toThrow(/sonner/);
  });

  it("drops the call from the installed sonner", () => {
    const entry = createRequire(import.meta.url).resolve("sonner");
    const esm = path.join(path.dirname(entry), "index.mjs");
    expect(isSonnerEntry(esm)).toBe(true);
    expect(dropStyleInjection(readFileSync(esm, "utf8"))).not.toMatch(
      /__insertCSS\("/,
    );
  });
});

describe("isSonnerEntry", () => {
  it("matches sonner's entry points only", () => {
    expect(isSonnerEntry("/w/node_modules/sonner/dist/index.mjs")).toBe(true);
    expect(isSonnerEntry("/w/node_modules/sonner/dist/index.js")).toBe(true);
    expect(isSonnerEntry("/w/node_modules/sonner/dist/styles.css")).toBe(false);
    expect(isSonnerEntry("/w/src/components/ui/sonner.tsx")).toBe(false);
  });
});
