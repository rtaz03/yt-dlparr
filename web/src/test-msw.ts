// Setup for both Vitest projects: the MSW server answers fetch, a request
// no handler matches fails the test, and faker restarts from the same seed
// in each test (and for fixtures built at import), so failures reproduce.

import { faker } from "@faker-js/faker";
import { afterAll, afterEach, beforeAll, beforeEach, expect } from "vitest";
import { server } from "./test-server.ts";

const seed = 20261206;
faker.seed(seed);

// The app fetches relative paths, which only resolve against a page; the
// unit project runs in Node, so it gets the page jsdom would have.
globalThis.location ??= new URL(
  "http://localhost:3000/",
) as unknown as Location;

let unhandled: string[] = [];

beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
});

beforeEach(() => {
  faker.seed(seed);
  unhandled = [];
  server.events.on("request:unhandled", ({ request }) => {
    unhandled.push(`${request.method} ${new URL(request.url).pathname}`);
  });
});

afterEach(() => {
  server.resetHandlers();
  server.events.removeAllListeners();
  expect(unhandled, "requests no handler answered").toEqual([]);
});

afterAll(() => {
  server.close();
});
