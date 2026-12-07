import { readFileSync } from "node:fs";
import path from "node:path";
import { lingui } from "@lingui/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import license, { type Dependency } from "rollup-plugin-license";
import { defineConfig, type Plugin } from "vite";
import { devNotices } from "./plugins/dev-notices.ts";
import { keepGitkeep } from "./plugins/keep-gitkeep.ts";
import { sonnerStyles } from "./plugins/sonner-styles.ts";
import { noTestOnlyModules } from "./plugins/test-only-modules.ts";

const outDir = "dist";
const nodeModules = path.resolve(import.meta.dirname, "node_modules");

function noticeEntry(dep: Dependency): string {
  const source =
    typeof dep.repository === "string" ? dep.repository : dep.repository?.url;
  return [
    `Name: ${dep.name}`,
    `Version: ${dep.version}`,
    `License: ${dep.license}`,
    ...(source ? [`Source: ${source}`] : []),
    "",
    dep.licenseText?.trim() ||
      "The package ships no licence file; the licence above is its own declaration.",
    ...(dep.noticeText ? ["", dep.noticeText.trim()] : []),
  ].join("\n");
}

function cssImportedPackages(): string[] {
  const css = readFileSync(
    path.resolve(import.meta.dirname, "src/index.css"),
    "utf8",
  );
  return [...css.matchAll(/^@import "([^"./][^"]*)";/gm)].map(
    ([, spec = ""]) => {
      const parts = spec.split("/");
      const name = spec.startsWith("@") ? parts.slice(0, 2) : parts.slice(0, 1);
      return path.join(nodeModules, ...name, "package.json");
    },
  );
}

function thirdPartyNotices(): Plugin {
  const notices = license({
    thirdParty: {
      includePrivate: false,
      output: {
        file: path.resolve(
          import.meta.dirname,
          outDir,
          "third-party-notices.txt",
        ),
        template: (deps) =>
          `${deps
            .toSorted((a, b) => (a.name ?? "").localeCompare(b.name ?? ""))
            .map(noticeEntry)
            .join("\n\n---\n\n")}\n`,
      },
    },
  });
  const scan = notices.renderChunk as (
    this: unknown,
    code: string,
    chunk: { modules: Record<string, { renderedLength: number }> },
    options: { sourcemap: boolean },
  ) => unknown;
  const finish = notices.generateBundle as (this: unknown) => void;
  return {
    name: "third-party-notices",
    apply: "build",
    renderChunk(code, chunk) {
      const modules: Record<string, { renderedLength: number }> = {};
      for (const [id, info] of Object.entries(chunk.modules)) {
        const css = id.startsWith(nodeModules) && id.endsWith(".css");
        modules[id] = { renderedLength: css ? 1 : info.renderedLength };
      }
      for (const id of cssImportedPackages()) {
        modules[id] = { renderedLength: 1 };
      }
      scan.call(this, code, { modules }, { sourcemap: false });
      return null;
    },
    generateBundle() {
      finish.call(this);
    },
  };
}

export default defineConfig({
  plugins: [
    lingui({ macroTransform: true }),
    react(),
    tailwindcss(),
    thirdPartyNotices(),
    devNotices(path.resolve(import.meta.dirname, outDir)),
    noTestOnlyModules(),
    sonnerStyles(),
    keepGitkeep(path.resolve(import.meta.dirname, outDir)),
  ],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    fs: {
      allow: [
        import.meta.dirname,
        path.resolve(import.meta.dirname, "../api/testdata"),
      ],
    },
    proxy: {
      "/api": "http://localhost:8080",
      "/livez": "http://localhost:8080",
      "/readyz": "http://localhost:8080",
    },
  },
  build: {
    outDir,
    emptyOutDir: true,
    rolldownOptions: {
      treeshake: {
        moduleSideEffects: [
          { test: /\/node_modules\/lodash\.debounce\//, sideEffects: false },
        ],
      },
    },
  },
});
