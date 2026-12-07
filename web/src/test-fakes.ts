// Test doubles shared by the web tests: an EventSource the test drives by
// hand, jobs from the generated faker factory, a cookies.txt entry, problem
// responses, a failing /readyz, a log of the requests MSW answered, and a
// render counter for components.

import { HttpResponse, http } from "msw";
import { type FunctionComponent, memo, type ReactNode } from "react";
import type { Job } from "@/api/client.ts";
import { getGetJobResponseMock } from "@/api/gen/jobs/jobs.msw.ts";
import type { EventSourceLike } from "@/lib/events.ts";
import { server } from "@/test-server.ts";

export class FakeEventSource implements EventSourceLike {
  static instances: FakeEventSource[] = [];
  readonly url: string;
  readyState = 0;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  closed = false;
  private listeners = new Map<string, ((e: MessageEvent) => void)[]>();

  constructor(url: string) {
    this.url = url;
    FakeEventSource.instances.push(this);
  }

  addEventListener(type: string, fn: (e: MessageEvent) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn]);
  }

  close() {
    this.closed = true;
    this.readyState = 2;
  }

  open() {
    this.readyState = 1;
    this.onopen?.();
  }

  emit(type: string, data: unknown) {
    const text = typeof data === "string" ? data : JSON.stringify(data);
    for (const fn of this.listeners.get(type) ?? []) {
      fn(new MessageEvent(type, { data: text }));
    }
  }

  fail(closed: boolean) {
    this.readyState = closed ? 2 : 0;
    this.onerror?.();
  }
}

/**
 * A job from Orval's faker factory with `patch` on top. Anything a test
 * checks it sets here; the rest is random (seeded per test in test-msw.ts),
 * except `meta`, which is left out unless `patch` sets it, since it replaces
 * the title. Nothing it holds is shared with `patch`.
 */
export function job(patch: Partial<Job> = {}): Job {
  const { meta, ...rest } = getGetJobResponseMock(patch);
  return structuredClone(patch.meta === undefined ? rest : { ...rest, meta });
}

/** One cookies.txt entry for `domain` with a fixed expiry and value. */
export function cookieEntry(domain: string, name: string): string {
  return [domain, "TRUE", "/", "TRUE", "1798761600", name, "secret-value"].join(
    "\t",
  );
}

/** An RFC 9457 problem response, as the server sends errors. */
export function problem(status: number, body: Record<string, unknown> = {}) {
  return HttpResponse.json(
    { type: "about:blank", title: "Error", status, detail: "", ...body },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

/**
 * A /readyz 503 with `body` (one `[+]` or `[-]` line per check), as the
 * server answers while a check fails. Orval's handler only answers 200.
 */
export function notReady(body: string) {
  return http.get("*/readyz", () =>
    HttpResponse.text(body, { status: 503, headers: { "Retry-After": "5" } }),
  );
}

/**
 * Records every request the MSW server sees from now until the test ends,
 * each a clone whose body can still be read.
 */
export function trackRequests() {
  const seen: Request[] = [];
  server.events.on("request:start", ({ request }) => {
    seen.push(request.clone());
  });
  return {
    to(method: string, path: string): Request[] {
      return seen.filter(
        (r) => r.method === method && new URL(r.url).pathname === path,
      );
    },
    methods(): string[] {
      return seen.map((r) => r.method);
    },
  };
}

type Render<P> = (props: P) => ReactNode;

type Memoised<P> = {
  $$typeof: symbol;
  type: Render<P>;
  compare: ((a: P, b: P) => boolean) | null;
};

function isMemo<P>(c: unknown): c is Memoised<P> {
  return (
    typeof c === "object" &&
    c !== null &&
    (c as Memoised<P>).$$typeof === Symbol.for("react.memo")
  );
}

/**
 * Stands in for a component (for vi.mock), calling onRender each time it
 * renders. A memoised component stays memoised with the same comparison, so
 * the count is the real one's.
 */
export function countRenders<P extends object>(
  component: unknown,
  onRender: (props: P) => void,
): FunctionComponent<P> {
  const inner = isMemo<P>(component)
    ? component.type
    : (component as Render<P>);
  const counted = (props: P) => {
    onRender(props);
    return inner(props);
  };
  if (!isMemo<P>(component)) return counted;
  return memo(counted, component.compare ?? undefined) as FunctionComponent<P>;
}
