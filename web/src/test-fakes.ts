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

export function job(patch: Partial<Job> = {}): Job {
  const { meta, ...rest } = getGetJobResponseMock(patch);
  if (patch.options === undefined) {
    rest.options = { ...rest.options, subtitleLangs: "en" };
  }
  if (patch.files === undefined) {
    rest.files = rest.files.map((f, i) => ({
      ...f,
      role: i === 0 ? "main" : "nfo",
    }));
  }
  return structuredClone(patch.meta === undefined ? rest : { ...rest, meta });
}

export function cookieEntry(domain: string, name: string): string {
  return [domain, "TRUE", "/", "TRUE", "1798761600", name, "secret-value"].join(
    "\t",
  );
}

export function problem(status: number, body: Record<string, unknown> = {}) {
  return HttpResponse.json(
    { type: "about:blank", title: "Error", status, detail: "", ...body },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

export function notReady(body: string) {
  return http.get("*/readyz", () =>
    HttpResponse.text(body, { status: 503, headers: { "Retry-After": "5" } }),
  );
}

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
