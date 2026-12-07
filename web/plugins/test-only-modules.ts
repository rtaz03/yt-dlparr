// Fails `vite build` when a module only the tests may use reaches the
// bundle: MSW, faker, Orval's generated *.msw.ts mocks, the test helpers in
// src/test-*.ts, or a test file. They are dev dependencies, and nothing in
// the app imports them; this keeps it that way.

import type { Plugin } from "vite";

const testOnly = [
  /\/node_modules\/(msw|@mswjs|@faker-js)\//,
  /\.msw\.ts$/,
  /\/src\/test-[^/]*\.tsx?$/,
  /\.test\.tsx?$/,
];

/** The ids in `ids` that only the tests may use. */
export function testOnlyModules(ids: Iterable<string>): string[] {
  return [...ids].filter((id) => testOnly.some((re) => re.test(id)));
}

export function noTestOnlyModules(): Plugin {
  return {
    name: "no-test-only-modules",
    apply: "build",
    generateBundle(_, bundle) {
      const ids = Object.values(bundle).flatMap((chunk) =>
        chunk.type === "chunk" ? chunk.moduleIds : [],
      );
      const found = testOnlyModules(ids);
      if (found.length > 0) {
        this.error(`test-only modules in the bundle: ${found.join(", ")}`);
      }
    },
  };
}
