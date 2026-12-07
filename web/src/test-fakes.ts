// Test doubles shared by the web tests: an EventSource the test drives by
// hand, a sample job, a cookies.txt entry, and a fetch router answering JSON
// per method and path.

import { vi } from "vitest";
import type { Job } from "@/api/client.ts";
import type { EventSourceLike } from "@/lib/events.ts";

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

export const sampleJob: Job = {
  id: "job-1",
  url: "https://example.com/watch?v=1",
  kind: "audio",
  options: { audioOnly: true, audioFormat: "mp3" },
  state: "queued",
  phase: null,
  progress: null,
  error: null,
  errorCode: null,
  createdAt: "2026-12-06T10:00:00Z",
  startedAt: null,
  finishedAt: null,
  expiresAt: null,
  files: [],
};

/** A fresh job: nothing it holds is shared with `sampleJob` or `patch`. */
export function makeJob(patch: Partial<Job>): Job {
  return structuredClone({ ...sampleJob, ...patch });
}

/** One cookies.txt entry for `domain` with a fixed expiry and value. */
export function cookieEntry(domain: string, name: string): string {
  return [domain, "TRUE", "/", "TRUE", "1798761600", name, "secret-value"].join(
    "\t",
  );
}

export function jsonResponse(status: number, body?: unknown): Response {
  if (status === 204) return new Response(null, { status });
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

type Route = (init?: RequestInit) => Response | Promise<Response>;

/** Stubs fetch with "METHOD /path" routes; anything else is a 404. */
export function routeFetch(routes: Record<string, Route>) {
  const fetchMock = vi.fn(async (path: string, init?: RequestInit) => {
    const route = routes[`${init?.method ?? "GET"} ${path}`];
    if (!route) {
      return jsonResponse(404, {
        type: "about:blank",
        title: "Not Found",
        status: 404,
        detail: "No such route.",
      });
    }
    return route(init);
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

export function callsTo(
  fetchMock: ReturnType<typeof routeFetch>,
  method: string,
  path: string,
) {
  return fetchMock.mock.calls.filter(
    ([p, init]) => p === path && (init?.method ?? "GET") === method,
  );
}
