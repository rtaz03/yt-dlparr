import { defineConfig, mergeConfig } from "vitest/config";
import viteConfig from "./vite.config.ts";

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
            setupFiles: ["./src/test-msw.ts", "./src/test-i18n.ts"],
          },
        },
        {
          extends: true,
          test: {
            name: "integ",
            include: ["src/**/*.integ.test.tsx"],
            environment: "jsdom",
            setupFiles: [
              "./src/test-msw.ts",
              "./src/test-i18n.ts",
              "./src/test-setup.ts",
            ],
          },
        },
      ],
    },
  }),
);
