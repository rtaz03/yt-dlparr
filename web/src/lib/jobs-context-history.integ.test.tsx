import "fake-indexeddb/auto";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getListJobsMockHandler } from "@/api/gen/jobs/jobs.msw.ts";
import { FakeEventSource, job, trackRequests } from "@/test-fakes.ts";
import { act, render, screen, waitFor } from "@/test-render.tsx";
import { server } from "@/test-server.ts";
import * as history from "./history.ts";
import { JobsProvider, useJobsState } from "./jobs-context.tsx";

const gate = vi.hoisted(() => {
  let open: () => void = () => {};
  let opened = Promise.resolve();
  return {
    close() {
      opened = new Promise((resolve) => {
        open = resolve;
      });
    },
    open: () => open(),
    wait: () => opened,
  };
});

vi.mock("./history.ts", async (importOriginal) => {
  const real = await importOriginal<typeof import("./history.ts")>();
  return {
    ...real,
    listHistory: async () => {
      const records = await real.listHistory();
      await gate.wait();
      return records;
    },
  };
});

beforeEach(async () => {
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  await history.clearHistory();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

function ExpiredTitles() {
  const { expired } = useJobsState();
  return (
    <ul>
      {expired.map((r) => (
        <li key={r.id}>{String(r.meta?.title)}</li>
      ))}
    </ul>
  );
}

describe("JobsProvider before the history loads", () => {
  it("records a job event that arrives before this browser's records load", async () => {
    const known = job({ id: "job-1", state: "running" });
    await history.recordJob(known);
    gate.close();
    server.use(getListJobsMockHandler([]));
    const requests = trackRequests();
    render(
      <JobsProvider loadCookies={async () => undefined}>
        <ExpiredTitles />
      </JobsProvider>,
    );
    const es = FakeEventSource.instances.at(-1);
    await act(async () => {
      es?.open();
    });
    await waitFor(() =>
      expect(requests.to("GET", "/api/jobs")).toHaveLength(1),
    );
    await act(async () => {
      es?.emit("job", { ...known, meta: { title: "Now named" } });
    });
    await act(async () => {
      gate.open();
    });
    await waitFor(async () => {
      const [r] = await history.listHistory();
      expect(r?.meta).toEqual({ title: "Now named" });
    });
    await act(async () => {
      es?.emit("job-removed", { id: known.id });
    });
    expect(await screen.findByText("Now named")).toBeTruthy();
  });
});
