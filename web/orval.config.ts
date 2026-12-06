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
      clean: true,
      // Every generated file carries Orval's header; the index files would not.
      indexFiles: false,
      formatter: "biome",
      // Every call goes through apiFetch, which reads non-JSON error bodies
      // (such as a proxy's 502 page) without throwing.
      override: {
        mutator: { path: "./src/api/fetch.ts", name: "apiFetch" },
      },
    },
  },
});
