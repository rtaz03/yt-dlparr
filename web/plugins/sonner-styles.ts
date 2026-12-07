import type { Plugin } from "vite";

const injection = /\n__insertCSS\("(?:[^"\\]|\\.)*"\);?\n/g;

export function isSonnerEntry(id: string): boolean {
  return /\/node_modules\/sonner\/dist\/index\.m?js$/.test(id);
}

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
