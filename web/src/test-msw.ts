import { faker } from "@faker-js/faker";
import { afterAll, afterEach, beforeAll, beforeEach, expect } from "vitest";
import { server } from "./test-server.ts";

const seed = 20261206;
faker.seed(seed);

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
