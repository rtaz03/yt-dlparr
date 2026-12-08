import type { Job, Progress } from "@/api/client.ts";
import { newestFirst } from "@/lib/history.ts";

export type JobEvent =
  | { type: "job"; job: Job }
  | { type: "progress"; progress: Progress }
  | { type: "removed"; id: string };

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
  onGiveUp?: () => Promise<boolean>;
};

export type EventSchemas = {
  parseJob: (value: unknown) => Job | undefined;
  parseProgress: (value: unknown) => Progress | undefined;
};

export type ConnectOptions = {
  create?: (url: string) => EventSourceLike;
  retryMs?: () => number;
  schemas?: EventSchemas | Promise<EventSchemas>;
};

const eventsURL = "/api/events";
export const defaultRetryMs = 3000;
const closed = 2;

let loadedSchemas: EventSchemas | undefined;
let loadingSchemas: Promise<EventSchemas> | undefined;

function loadSchemas(): EventSchemas | Promise<EventSchemas> {
  if (loadedSchemas) return loadedSchemas;
  loadingSchemas ??= import("./record-schemas.ts").then(
    (s) => {
      loadedSchemas = s;
      return s;
    },
    (err: unknown) => {
      loadingSchemas = undefined;
      throw err;
    },
  );
  return loadingSchemas;
}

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

function toEvent(
  schemas: EventSchemas,
  type: string,
  data: unknown,
): JobEvent | undefined {
  const body = parse(data);
  if (!isObject(body)) return undefined;
  if (type === "job") {
    const job = schemas.parseJob(body);
    return job && { type: "job", job };
  }
  if (type === "progress") {
    const progress = schemas.parseProgress(body);
    return progress && { type: "progress", progress };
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
  const given = options.schemas ?? loadSchemas();
  let schemas = given instanceof Promise ? undefined : given;
  const held: [string, unknown][] = [];
  let source: EventSourceLike | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;
  let settled = schemas !== undefined;
  let openHeld = false;

  const releaseOpen = () => {
    settled = true;
    if (openHeld && !stopped) handlers.onOpen();
    openHeld = false;
  };

  const deliver = (s: EventSchemas, type: string, data: unknown) => {
    const event = toEvent(s, type, data);
    if (event) handlers.onEvent(event);
  };

  if (given instanceof Promise) {
    given.then(
      (s) => {
        schemas = s;
        for (const [type, data] of held.splice(0)) {
          if (!stopped) deliver(s, type, data);
        }
        releaseOpen();
      },
      () => {
        held.length = 0;
        releaseOpen();
      },
    );
  }

  const open = () => {
    const es = create(eventsURL);
    source = es;
    es.onopen = () => {
      if (settled) handlers.onOpen();
      else openHeld = true;
    };
    es.onerror = () => {
      if (es.readyState !== closed || stopped) return;
      es.close();
      if (!handlers.onGiveUp) {
        timer = setTimeout(open, retryMs());
        return;
      }
      const reopen = handlers.onGiveUp().catch(() => true);
      timer = setTimeout(() => {
        void reopen.then((ok) => {
          if (ok && !stopped) open();
        });
      }, retryMs());
    };
    for (const type of ["job", "progress", "job-removed"]) {
      es.addEventListener(type, (e) => {
        if (schemas) deliver(schemas, type, e.data);
        else if (!settled) held.push([type, e.data]);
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
