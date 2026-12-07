import { describe, expect, it } from "vitest";
import { testOnlyModules } from "./test-only-modules.ts";

describe("testOnlyModules", () => {
  it("finds the mocks, faker and the test helpers", () => {
    const caught = [
      "/w/node_modules/msw/lib/core/index.mjs",
      "/w/node_modules/@mswjs/interceptors/lib/node/index.mjs",
      "/w/node_modules/@faker-js/faker/dist/index.js",
      "/w/src/api/gen/jobs/jobs.msw.ts",
      "/w/src/test-fakes.ts",
      "/w/src/test-server.ts",
      "/w/src/lib/events.test.ts",
      "/w/src/App.integ.test.tsx",
    ];
    expect(testOnlyModules(caught)).toEqual(caught);
  });

  it("passes the app's own modules", () => {
    expect(
      testOnlyModules([
        "/w/src/main.tsx",
        "/w/src/api/gen/jobs/jobs.ts",
        "/w/src/api/gen/zod/jobs/jobs.ts",
        "/w/node_modules/react/index.js",
        "\0vite/preload-helper.js",
      ]),
    ).toEqual([]);
  });
});
