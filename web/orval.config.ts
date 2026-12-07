import { defineConfig } from "orval";

export default defineConfig({
  api: {
    input: {
      target: "../api/openapi.yaml",
      filters: { tags: ["info", "jobs", "probes"] },
    },
    output: {
      target: "./src/api/gen/api.ts",
      client: "fetch",
      mode: "tags-split",
      clean: ["!zod/**"],
      indexFiles: false,
      formatter: "biome",
      mock: { generators: [{ type: "msw" }] },
      override: {
        mutator: { path: "./src/api/fetch.ts", name: "apiFetch" },
      },
    },
  },
  zod: {
    input: {
      target: "../api/openapi.yaml",
      filters: { tags: ["info", "jobs"] },
    },
    output: {
      target: "./src/api/gen/zod/api.ts",
      client: "zod",
      mode: "tags-split",
      clean: true,
      indexFiles: false,
      formatter: "biome",
      override: { zod: { strict: { body: true } } },
    },
  },
});
