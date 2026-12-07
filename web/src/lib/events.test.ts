import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Job, Progress } from "@/api/client.ts";
import { FakeEventSource, job as fakeJob } from "@/test-fakes.ts";
import { applyEvent, connectEvents, type JobEvent } from "./events.ts";
import * as schemas from "./record-schemas.ts";

const id = "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3b";

const base = fakeJob({
  id,
  options: { audioOnly: true },
  state: "running",
  phase: "downloading",
  startedAt: "2026-12-06T10:00:01Z",
});

function job(patch: Partial<Job>): Job {
  return { ...base, ...patch };
}

const progress: Progress = {
  jobId: id,
  phase: "downloading",
  percent: 42.1,
  downloadedBytes: 1000,
  totalBytes: 2000,
  speed: 500,
  eta: 3,
  pass: 1,
  retry: null,
  step: "download",
  stepPercent: null,
  doneSteps: [],
  doneBytes: 0,
};

describe("applyEvent", () => {
  it("adds a new job newest first", () => {
    const older = job({ id: "a", createdAt: "2026-12-06T09:00:00Z" });
    const newer = job({ id: "b", createdAt: "2026-12-06T11:00:00Z" });
    const out = applyEvent([older], { type: "job", job: newer });
    expect(out.map((j) => j.id)).toEqual(["b", "a"]);
  });

  it("replaces a known job", () => {
    const out = applyEvent([base], {
      type: "job",
      job: job({ state: "completed", phase: null }),
    });
    expect(out).toHaveLength(1);
    expect(out[0]?.state).toBe("completed");
  });

  it("puts progress on its running job and moves its phase", () => {
    const out = applyEvent([base], {
      type: "progress",
      progress: { ...progress, phase: "postprocessing" },
    });
    expect(out[0]?.progress?.percent).toBe(42.1);
    expect(out[0]?.phase).toBe("postprocessing");
  });

  it("ignores progress for an unknown or finished job", () => {
    const done = job({ state: "completed", phase: null, progress: null });
    expect(
      applyEvent([done], { type: "progress", progress })[0]?.progress,
    ).toBeNull();
    const jobs = [job({ id: "other" })];
    expect(applyEvent(jobs, { type: "progress", progress })).toBe(jobs);
  });

  it("drops a removed job", () => {
    expect(applyEvent([base], { type: "removed", id })).toEqual([]);
  });
});

describe("connectEvents", () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  function connect() {
    const onOpen = vi.fn();
    const events: JobEvent[] = [];
    const close = connectEvents(
      { onOpen, onEvent: (e) => events.push(e) },
      { create: (url) => new FakeEventSource(url), schemas },
    );
    return { onOpen, events, close };
  }

  it("listens on /api/events and parses the three events", () => {
    const { events } = connect();
    const es = FakeEventSource.instances[0];
    expect(es?.url).toBe("/api/events");
    es?.emit("job", JSON.stringify(base));
    es?.emit("progress", JSON.stringify(progress));
    es?.emit("job-removed", JSON.stringify({ id }));
    expect(events).toEqual([
      { type: "job", job: base },
      { type: "progress", progress },
      { type: "removed", id },
    ]);
  });

  it("takes a job with its main file and its nfo", () => {
    const { events } = connect();
    const files = [
      { id: "f1", name: "T.mp4", size: 9, savedPath: "T.mp4", role: "main" },
      { id: "f2", name: "T.nfo", size: 1, savedPath: "T.nfo", role: "nfo" },
    ] as const;
    const withNFO = { ...base, files: [...files] };
    FakeEventSource.instances[0]?.emit("job", JSON.stringify(withNFO));
    expect(events).toEqual([{ type: "job", job: withNFO }]);
  });

  it("drops a file without a role or with an unknown one", () => {
    const { events } = connect();
    const es = FakeEventSource.instances[0];
    const file = { id: "f1", name: "T.mp4", size: 9, savedPath: null };
    es?.emit("job", JSON.stringify({ ...base, files: [file] }));
    es?.emit(
      "job",
      JSON.stringify({ ...base, files: [{ ...file, role: "info-json" }] }),
    );
    expect(events).toEqual([]);
  });

  it("drops events that don't match the spec's schemas", () => {
    const { events } = connect();
    const es = FakeEventSource.instances[0];
    const { files: _, ...noFiles } = base;
    es?.emit("job", JSON.stringify(noFiles));
    es?.emit("job", JSON.stringify({ ...base, state: "exploded" }));
    es?.emit("progress", JSON.stringify({ ...progress, percent: "42" }));
    es?.emit("job-removed", JSON.stringify({ id: 7 }));
    expect(events).toEqual([]);
  });

  it("holds events until the schemas load, then delivers them in order", async () => {
    let load: (s: typeof schemas) => void = () => {};
    const events: JobEvent[] = [];
    const stop = connectEvents(
      { onOpen: vi.fn(), onEvent: (e) => events.push(e) },
      {
        create: (url) => new FakeEventSource(url),
        schemas: new Promise((resolve) => {
          load = resolve;
        }),
      },
    );
    const es = FakeEventSource.instances[0];
    es?.emit("job", JSON.stringify(base));
    es?.emit("job-removed", JSON.stringify({ id }));
    expect(events).toEqual([]);
    load(schemas);
    await vi.waitFor(() => expect(events).toHaveLength(2));
    expect(events).toEqual([
      { type: "job", job: base },
      { type: "removed", id },
    ]);
    stop();
  });

  it("reports the stream open only after delivering the held events", async () => {
    let load: (s: typeof schemas) => void = () => {};
    const seen: string[] = [];
    const stop = connectEvents(
      {
        onOpen: () => seen.push("open"),
        onEvent: (e) => seen.push(e.type),
      },
      {
        create: (url) => new FakeEventSource(url),
        schemas: new Promise((resolve) => {
          load = resolve;
        }),
      },
    );
    const es = FakeEventSource.instances[0];
    es?.emit("job", JSON.stringify(base));
    es?.open();
    es?.emit("job-removed", JSON.stringify({ id }));
    expect(seen).toEqual([]);
    load(schemas);
    await vi.waitFor(() => expect(seen).toHaveLength(3));
    expect(seen).toEqual(["job", "removed", "open"]);
    stop();
  });

  it("still reports every open when the schemas fail to load", async () => {
    let fail: (err: Error) => void = () => {};
    const onOpen = vi.fn();
    connectEvents(
      { onOpen, onEvent: vi.fn() },
      {
        create: (url) => new FakeEventSource(url),
        schemas: new Promise((_, reject) => {
          fail = reject;
        }),
      },
    );
    const es = FakeEventSource.instances[0];
    es?.open();
    fail(new Error("chunk failed"));
    await vi.waitFor(() => expect(onOpen).toHaveBeenCalledTimes(1));
    es?.fail(false);
    es?.open();
    expect(onOpen).toHaveBeenCalledTimes(2);
  });

  it("skips data that isn't JSON", () => {
    const { events } = connect();
    FakeEventSource.instances[0]?.emit("job", "not json");
    expect(events).toEqual([]);
  });

  it("calls onOpen on every (re)connect so the caller refetches", () => {
    const { onOpen } = connect();
    const es = FakeEventSource.instances[0];
    es?.open();
    es?.fail(false);
    es?.open();
    expect(onOpen).toHaveBeenCalledTimes(2);
  });

  it("opens a new stream when the browser gives up on the old one", () => {
    const { onOpen } = connect();
    FakeEventSource.instances[0]?.fail(true);
    expect(FakeEventSource.instances).toHaveLength(1);
    vi.advanceTimersByTime(3000);
    expect(FakeEventSource.instances).toHaveLength(2);
    FakeEventSource.instances[1]?.open();
    expect(onOpen).toHaveBeenCalledTimes(1);
  });

  it("waits the delay the caller gives at the time the stream drops", () => {
    let delay = 5000;
    connectEvents(
      { onOpen: vi.fn(), onEvent: vi.fn() },
      {
        create: (url) => new FakeEventSource(url),
        retryMs: () => delay,
        schemas,
      },
    );
    delay = 7000;
    FakeEventSource.instances[0]?.fail(true);
    vi.advanceTimersByTime(6999);
    expect(FakeEventSource.instances).toHaveLength(1);
    vi.advanceTimersByTime(1);
    expect(FakeEventSource.instances).toHaveLength(2);
  });

  it("closes the stream and stops reconnecting", () => {
    const { close } = connect();
    const es = FakeEventSource.instances[0];
    es?.fail(true);
    close();
    vi.advanceTimersByTime(10_000);
    expect(es?.closed).toBe(true);
    expect(FakeEventSource.instances).toHaveLength(1);
  });
});
