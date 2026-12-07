import { readFileSync } from "node:fs";
import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import license, { type Dependency } from "rollup-plugin-license";
import { defineConfig, type Plugin } from "vite";
import { devNotices } from "./plugins/dev-notices.ts";
import { sonnerStyles } from "./plugins/sonner-styles.ts";
import { noTestOnlyModules } from "./plugins/test-only-modules.ts";

const outDir = "dist";
const nodeModules = path.resolve(import.meta.dirname, "node_modules");

// One entry per package in the bundle, in the same plain-text layout as the
// image's Go notices.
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

// Tailwind inlines the packages src/index.css @imports, so they never become
// modules; each one stands in as a path inside its package folder.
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

// rollup-plugin-license writes dist/third-party-notices.txt. It counts only
// modules with rendered JavaScript, which drops CSS packages (the fonts and
// Tailwind's own CSS) whose output lands in the CSS asset, so those are
// counted here too. Its renderChunk result is dropped: there is no banner.
// This wrapper calls the plugin's own hooks with a narrowed chunk, which its
// types don't promise, so package.json pins it to an exact version, and
// web/embed_test.go checks the built notices still list react and Geist.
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
    react(),
    tailwindcss(),
    thirdPartyNotices(),
    devNotices(path.resolve(import.meta.dirname, outDir)),
    noTestOnlyModules(),
    sonnerStyles(),
  ],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    // Vite serves only web/ by default; the contract test imports the shared
    // request table from api/testdata. Without this it passes only from
    // Vitest's transform cache, and fails on a clean clone or any edit.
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
      // usehooks-ts imports lodash.debounce at its top level for its debounce
      // hooks, which the app doesn't use. lodash.debounce is CommonJS and
      // doesn't declare itself side-effect free, so without this its code
      // stays in the bundle unused. A rule leaves every other module to its
      // package's own sideEffects field.
      treeshake: {
        moduleSideEffects: [
          { test: /\/node_modules\/lodash\.debounce\//, sideEffects: false },
        ],
      },
    },
  },
});
