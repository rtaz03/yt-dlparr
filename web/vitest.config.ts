import { defineConfig, mergeConfig } from "vitest/config";
import viteConfig from "./vite.config.ts";

// The design's test layers: `unit` is pure code in Node (*.test.ts, with the
// Vite plugins' tests in plugins/; a stray *.test.tsx runs here too rather
// than not at all), `integ`
// renders components in jsdom with Testing Library (*.integ.test.tsx). Both
// answer fetch from MSW (src/test-msw.ts). Each project extends the Vite
// config above for its plugins and aliases.
// Playwright's journeys in e2e/ run separately (playwright.config.ts).
export default mergeConfig(
  viteConfig,
  defineConfig({
    test: {
      globals: false,
      projects: [
        {
          extends: true,
          test: {
            name: "unit",
            include: ["src/**/*.test.{ts,tsx}", "plugins/**/*.test.ts"],
            exclude: ["src/**/*.integ.test.tsx"],
            environment: "node",
            setupFiles: ["./src/test-msw.ts"],
          },
        },
        {
          extends: true,
          test: {
            name: "integ",
            include: ["src/**/*.integ.test.tsx"],
            environment: "jsdom",
            setupFiles: ["./src/test-msw.ts", "./src/test-setup.ts"],
          },
        },
      ],
    },
  }),
);
