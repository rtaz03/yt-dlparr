import { defineConfig } from "orval";

// Generates the typed fetch client in src/api/gen from the OpenAPI spec.
// Run through `just generate`; never edit the output. Probes are plain text
// for orchestrators, not the UI, so only the info and jobs tags are kept.
export default defineConfig({
  api: {
    input: {
      target: "../api/openapi.yaml",
      filters: { tags: ["info", "jobs"] },
    },
    output: {
      target: "./src/api/gen/api.ts",
      client: "fetch",
      mode: "tags-split",
      // The zod target below writes into gen/zod and cleans it itself.
      clean: ["!zod/**"],
      // Every generated file carries Orval's header; the index files would not.
      indexFiles: false,
      formatter: "biome",
      // MSW handlers and faker factories beside each tag file
      // (*.msw.ts), for the tests only: plugins/test-only-modules.ts fails
      // the build if one reaches the bundle.
      mock: { generators: [{ type: "msw" }] },
      // Every call goes through apiFetch, which reads non-JSON error bodies
      // (such as a proxy's 502 page) without throwing.
      override: {
        mutator: { path: "./src/api/fetch.ts", name: "apiFetch" },
      },
    },
  },
  // Zod schemas from the same spec, so the form validates as the spec does
  // before submitting. The server stays the authority.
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
      // additionalProperties: false becomes a strict object only when asked.
      override: { zod: { strict: { body: true } } },
    },
  },
});
