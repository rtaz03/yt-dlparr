// The server's event stream (design: Events): `job`, `progress` and
// `job-removed` on GET /api/events. connectEvents calls onOpen on every
// (re)connect so the caller refetches the job list, since events sent while
// disconnected are lost. When the browser gives up (an HTTP error, or the
// server dropping a subscriber that fell behind), a new stream opens later.

import type { Job, Progress } from "@/api/client.ts";
import { newestFirst } from "@/lib/history.ts";

export type JobEvent =
  | { type: "job"; job: Job }
  | { type: "progress"; progress: Progress }
  | { type: "removed"; id: string };

/** The part of EventSource that connectEvents uses. */
export type EventSourceLike = {
  readonly readyState: number;
  onopen: (() => void) | null;
  onerror: (() => void) | null;
  addEventListener(type: string, fn: (e: MessageEvent) => void): void;
  close(): void;
};

export type EventHandlers = {
  onOpen: () => void;
  onEvent: (event: JobEvent) => void;
};

export type ConnectOptions = {
  create?: (url: string) => EventSourceLike;
  /** The wait before a new stream, read each time one drops. */
  retryMs?: () => number;
};

const eventsURL = "/api/events";
/** The wait until /api/info's `eventsRetryMs` arrives. */
export const defaultRetryMs = 3000;
const closed = 2;

function parse(data: unknown): unknown {
  if (typeof data !== "string") return undefined;
  try {
    return JSON.parse(data);
  } catch {
    return undefined;
  }
}

function isObject(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function toEvent(type: string, data: unknown): JobEvent | undefined {
  const body = parse(data);
  if (!isObject(body)) return undefined;
  if (type === "job" && typeof body.id === "string") {
    return { type: "job", job: body as unknown as Job };
  }
  if (type === "progress" && typeof body.jobId === "string") {
    return { type: "progress", progress: body as unknown as Progress };
  }
  if (type === "job-removed" && typeof body.id === "string") {
    return { type: "removed", id: body.id };
  }
  return undefined;
}

export function connectEvents(
  handlers: EventHandlers,
  options: ConnectOptions = {},
): () => void {
  const create =
    options.create ??
    ((url: string) => new EventSource(url) as EventSourceLike);
  const retryMs = options.retryMs ?? (() => defaultRetryMs);
  let source: EventSourceLike | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;

  const open = () => {
    const es = create(eventsURL);
    source = es;
    es.onopen = () => handlers.onOpen();
    es.onerror = () => {
      if (es.readyState !== closed || stopped) return;
      es.close();
      timer = setTimeout(open, retryMs());
    };
    for (const type of ["job", "progress", "job-removed"]) {
      es.addEventListener(type, (e) => {
        const event = toEvent(type, e.data);
        if (event) handlers.onEvent(event);
      });
    }
  };

  open();
  return () => {
    stopped = true;
    clearTimeout(timer);
    source?.close();
  };
}

/** The job list after an event; the same array when nothing changes. */
export function applyEvent(jobs: Job[], event: JobEvent): Job[] {
  switch (event.type) {
    case "job": {
      const rest = jobs.filter((j) => j.id !== event.job.id);
      return [...rest, event.job].sort(newestFirst);
    }
    case "progress": {
      const p = event.progress;
      const i = jobs.findIndex((j) => j.id === p.jobId);
      const target = jobs[i];
      if (target?.state !== "running") return jobs;
      const next = [...jobs];
      next[i] = { ...target, progress: p, phase: p.phase };
      return next;
    }
    case "removed":
      return jobs.filter((j) => j.id !== event.id);
  }
}
