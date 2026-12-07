// Sonner adds its stylesheet as a <style> element when it loads, which the
// server's Content-Security-Policy (style-src without 'unsafe-inline') blocks.
// The build drops that one call; src/index.css imports the same rules from
// sonner's published dist/styles.css instead. The dev server pre-bundles
// sonner without this plugin, so there the styles arrive twice, harmlessly:
// the dev server sends no policy.

import type { Plugin } from "vite";

const injection = /\n__insertCSS\("(?:[^"\\]|\\.)*"\);?\n/g;

export function isSonnerEntry(id: string): boolean {
  return /\/node_modules\/sonner\/dist\/index\.m?js$/.test(id);
}

/** code without the call that injects sonner's stylesheet; throws unless there is exactly one. */
export function dropStyleInjection(code: string): string {
  const calls = code.match(injection) ?? [];
  if (calls.length !== 1) {
    throw new Error(
      `sonner-styles: expected one __insertCSS("…") call in sonner, found ${calls.length}; check how this sonner version adds its styles`,
    );
  }
  return code.replace(injection, "\n");
}

export function sonnerStyles(): Plugin {
  return {
    name: "sonner-styles",
    apply: "build",
    transform(code, id) {
      if (!isSonnerEntry(id)) return null;
      return { code: dropStyleInjection(code), map: null };
    },
  };
}
