import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Job, Progress } from "@/api/client.ts";
import { FakeEventSource, job as fakeJob } from "@/test-fakes.ts";
import { applyEvent, connectEvents, type JobEvent } from "./events.ts";

const base = fakeJob({
  id: "job-1",
  options: { audioOnly: true },
  state: "running",
  phase: "downloading",
  startedAt: "2026-12-06T10:00:01Z",
});

function job(patch: Partial<Job>): Job {
  return { ...base, ...patch };
}

const progress: Progress = {
  jobId: "job-1",
  phase: "downloading",
  percent: 42.1,
  downloadedBytes: 1000,
  totalBytes: 2000,
  speed: 500,
  eta: 3,
  pass: 1,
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
    expect(applyEvent([base], { type: "removed", id: "job-1" })).toEqual([]);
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
      { create: (url) => new FakeEventSource(url) },
    );
    return { onOpen, events, close };
  }

  it("listens on /api/events and parses the three events", () => {
    const { events } = connect();
    const es = FakeEventSource.instances[0];
    expect(es?.url).toBe("/api/events");
    es?.emit("job", JSON.stringify(base));
    es?.emit("progress", JSON.stringify(progress));
    es?.emit("job-removed", JSON.stringify({ id: "job-1" }));
    expect(events).toEqual([
      { type: "job", job: base },
      { type: "progress", progress },
      { type: "removed", id: "job-1" },
    ]);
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
      { create: (url) => new FakeEventSource(url), retryMs: () => delay },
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
