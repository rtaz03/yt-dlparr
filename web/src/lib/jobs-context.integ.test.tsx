import "fake-indexeddb/auto";
import { act, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Job } from "@/api/client.ts";
import { Toaster } from "@/components/ui/sonner";
import {
  callsTo,
  FakeEventSource,
  jsonResponse,
  makeJob,
  routeFetch,
  sampleJob,
} from "@/test-fakes.ts";
import { clearHistory, listHistory, recordJob } from "./history.ts";
import {
  JobsProvider,
  type JobsProviderProps,
  useJobActions,
  useJobs,
  useJobsState,
} from "./jobs-context.tsx";

type Api = ReturnType<typeof useJobs>;

// Renders the context's state as text and hands the test its functions.
function Probe({ onApi }: { onApi: (api: Api) => void }) {
  const api = useJobs();
  onApi(api);
  return (
    <div>
      <p data-testid="jobs">
        {api.jobs.map((j) => `${j.id}:${j.state}`).join(",")}
      </p>
      <p data-testid="expired">{api.expired.map((r) => r.id).join(",")}</p>
      <p data-testid="active">{api.activeCount}</p>
      <p data-testid="sign-in">{api.signInRequest}</p>
    </div>
  );
}

type Seen = { actions: unknown; state: unknown };

// Records each render's actions and state, to compare their identities.
function Split({ seen }: { seen: Seen[] }) {
  seen.push({ actions: useJobActions(), state: useJobsState() });
  return null;
}

function mount(props: Partial<JobsProviderProps> = {}) {
  let api: Api | undefined;
  const view = render(
    <JobsProvider loadCookies={async () => undefined} {...props}>
      <Probe onApi={(a) => (api = a)} />
      <Toaster />
    </JobsProvider>,
  );
  const es = FakeEventSource.instances.at(-1);
  if (!es) throw new Error("no EventSource");
  return { view, es, api: () => api as Api };
}

function text(id: string) {
  return screen.getByTestId(id).textContent;
}

async function openStream(es: FakeEventSource) {
  await act(async () => {
    es.open();
  });
}

async function emit(es: FakeEventSource, type: string, data: unknown) {
  await act(async () => {
    es.emit(type, data);
  });
}

beforeEach(async () => {
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  await clearHistory();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("JobsProvider", () => {
  it("fetches the jobs on every (re)connect", async () => {
    let list: Job[] = [makeJob({ id: "a" })];
    const fetchMock = routeFetch({
      "GET /api/jobs": () => jsonResponse(200, list),
    });
    const { es } = mount();
    expect(callsTo(fetchMock, "GET", "/api/jobs")).toHaveLength(0);

    await openStream(es);
    await waitFor(() => expect(text("jobs")).toBe("a:queued"));

    list = [makeJob({ id: "b", state: "running" })];
    es.fail(false);
    await openStream(es);
    await waitFor(() => expect(text("jobs")).toBe("b:running"));
    expect(callsTo(fetchMock, "GET", "/api/jobs")).toHaveLength(2);
    expect(text("active")).toBe("1");
  });

  it("applies job, progress and job-removed events", async () => {
    routeFetch({ "GET /api/jobs": () => jsonResponse(200, []) });
    const { es, api } = mount();
    await openStream(es);

    await emit(es, "job", makeJob({ state: "running", phase: "downloading" }));
    expect(text("jobs")).toBe("job-1:running");
    await emit(es, "progress", {
      jobId: "job-1",
      phase: "downloading",
      percent: 50,
      downloadedBytes: 5,
      totalBytes: 10,
      speed: 1,
      eta: 5,
      pass: 1,
    });
    expect(api().jobs[0]?.progress?.percent).toBe(50);
    await emit(es, "job-removed", { id: "job-1" });
    expect(text("jobs")).toBe("");
  });

  it("shows records the server no longer holds as expired, after the server's list", async () => {
    await recordJob(makeJob({ id: "gone", state: "completed" }));
    await recordJob(makeJob({ id: "live" }));
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, [makeJob({ id: "live" })]),
    });
    const { es } = mount();
    expect(text("expired")).toBe("");
    await openStream(es);
    await waitFor(() => expect(text("expired")).toBe("gone"));
    expect(text("jobs")).toBe("live:queued");
  });

  it("records submitted jobs and their later events, never the cookies", async () => {
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, []),
      "POST /api/jobs": () =>
        jsonResponse(201, makeJob({ options: { useCookies: true } })),
    });
    const { es, api } = mount();
    await openStream(es);
    await act(async () => {
      await api().submit({
        url: sampleJob.url,
        options: { useCookies: true },
        cookies: "# Netscape HTTP Cookie File\nsecret-cookie-value",
      });
    });
    expect(text("jobs")).toBe("job-1:queued");
    await emit(
      es,
      "job",
      makeJob({
        state: "failed",
        error: "ERROR: x",
        options: { useCookies: true },
      }),
    );
    await waitFor(async () => {
      const [r] = await listHistory();
      expect(r?.state).toBe("failed");
    });
    const stored = JSON.stringify(await listHistory());
    expect(stored).not.toContain("secret-cookie-value");
    expect(stored).toContain('"useCookies":true');
  });

  it("doesn't record jobs this browser hasn't seen", async () => {
    routeFetch({ "GET /api/jobs": () => jsonResponse(200, []) });
    const { es } = mount();
    await openStream(es);
    await emit(es, "job", makeJob({ id: "someone-else" }));
    expect(text("jobs")).toBe("someone-else:queued");
    expect(await listHistory()).toEqual([]);
  });

  it("downloads the file only in the tab that created the job", async () => {
    const created = makeJob({ options: { downloadToBrowser: true } });
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, []),
      "POST /api/jobs": () => jsonResponse(201, created),
    });
    const downloadA = vi.fn();
    const downloadB = vi.fn();
    const a = mount({ startDownload: downloadA });
    const b = mount({ startDownload: downloadB });
    await openStream(a.es);
    await openStream(b.es);
    await act(async () => {
      await a.api().submit({ url: created.url });
    });

    const done = makeJob({
      ...created,
      state: "completed",
      files: [{ id: "f1", name: "Song.mp3", size: 1, savedPath: null }],
    });
    await emit(a.es, "job", done);
    await emit(b.es, "job", done);
    await emit(a.es, "job", done);

    expect(downloadA).toHaveBeenCalledTimes(1);
    expect(downloadA).toHaveBeenCalledWith("/api/jobs/job-1/files/f1");
    expect(downloadB).not.toHaveBeenCalled();
  });

  it("doesn't download when the job was only saved to the server", async () => {
    const created = makeJob({
      options: { saveToServer: true, downloadToBrowser: false },
    });
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, []),
      "POST /api/jobs": () => jsonResponse(201, created),
    });
    const download = vi.fn();
    const { es, api } = mount({ startDownload: download });
    await openStream(es);
    await act(async () => {
      await api().submit({ url: created.url });
    });
    await emit(es, "job", {
      ...created,
      state: "completed",
      files: [{ id: "f1", name: "a.mp3", size: 1, savedPath: "a.mp3" }],
    });
    expect(download).not.toHaveBeenCalled();
  });

  it("keeps events that arrive before the job's POST answers", async () => {
    const done = makeJob({
      state: "completed",
      files: [{ id: "f1", name: "Fast.mp3", size: 1, savedPath: null }],
    });
    let es: FakeEventSource | undefined;
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, []),
      "POST /api/jobs": () => {
        es?.emit("job", makeJob({ state: "running", phase: "downloading" }));
        es?.emit("job", done);
        return jsonResponse(201, sampleJob);
      },
    });
    const download = vi.fn();
    const view = mount({ startDownload: download });
    es = view.es;
    await openStream(view.es);
    await act(async () => {
      await view.api().submit({ url: sampleJob.url });
    });

    expect(text("jobs")).toBe("job-1:completed");
    expect(download).toHaveBeenCalledWith("/api/jobs/job-1/files/f1");
    expect(await screen.findByText("Downloaded Fast.mp3.")).toBeVisible();
    await waitFor(async () => {
      const [r] = await listHistory();
      expect(r?.state).toBe("completed");
    });
  });

  it("toasts when a job this browser started finishes", async () => {
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, []),
      "POST /api/jobs": () => jsonResponse(201, sampleJob),
    });
    const { es, api } = mount({ startDownload: vi.fn() });
    await openStream(es);
    await act(async () => {
      await api().submit({ url: sampleJob.url });
    });
    await emit(
      es,
      "job",
      makeJob({
        state: "completed",
        files: [{ id: "f1", name: "Toast.mp3", size: 1, savedPath: null }],
      }),
    );
    expect(await screen.findByText("Downloaded Toast.mp3.")).toBeVisible();
  });

  describe("retry", () => {
    const record = {
      url: "https://example.com/watch?v=2",
      options: { audioOnly: true, useCookies: true },
    };

    it("sends the saved cookies when the record used cookies", async () => {
      const fetchMock = routeFetch({
        "POST /api/jobs": () => jsonResponse(201, sampleJob),
      });
      const { api } = mount({
        loadCookies: async () => ({ text: "cookie-text" }),
      });
      let result: string | undefined;
      await act(async () => {
        result = await api().retry(record);
      });
      expect(result).toBe("submitted");
      const [post] = callsTo(fetchMock, "POST", "/api/jobs");
      expect(JSON.parse(post?.[1]?.body as string)).toEqual({
        url: record.url,
        options: record.options,
        cookies: "cookie-text",
      });
    });

    it("asks for the Sign-in tab instead of posting when no cookies are saved", async () => {
      const fetchMock = routeFetch({});
      const { api } = mount();
      let result: string | undefined;
      await act(async () => {
        result = await api().retry(record);
      });
      expect(result).toBe("needs-cookies");
      expect(callsTo(fetchMock, "POST", "/api/jobs")).toHaveLength(0);
      expect(text("sign-in")).toBe("1");
    });

    it("posts without cookies when the record didn't use them", async () => {
      const fetchMock = routeFetch({
        "POST /api/jobs": () => jsonResponse(201, sampleJob),
      });
      const loadCookies = vi.fn(async () => ({ text: "cookie-text" }));
      const { api } = mount({ loadCookies });
      await act(async () => {
        await api().retry({ url: record.url, options: { audioOnly: true } });
      });
      const [post] = callsTo(fetchMock, "POST", "/api/jobs");
      expect(JSON.parse(post?.[1]?.body as string)).toEqual({
        url: record.url,
        options: { audioOnly: true },
      });
      expect(loadCookies).not.toHaveBeenCalled();
    });
  });

  it("removes a job from the server and the history", async () => {
    await recordJob(makeJob({ state: "failed" }));
    const fetchMock = routeFetch({
      "GET /api/jobs": () => jsonResponse(200, [makeJob({ state: "failed" })]),
      "DELETE /api/jobs/job-1": () => jsonResponse(204),
    });
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("jobs")).toBe("job-1:failed"));
    await act(async () => {
      await api().remove("job-1");
    });
    expect(callsTo(fetchMock, "DELETE", "/api/jobs/job-1")).toHaveLength(1);
    expect(text("jobs")).toBe("");
    expect(await listHistory()).toEqual([]);
  });

  it("removes an expired record without calling the server", async () => {
    await recordJob(makeJob({ id: "gone" }));
    const fetchMock = routeFetch({
      "GET /api/jobs": () => jsonResponse(200, []),
    });
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("expired")).toBe("gone"));
    await act(async () => {
      await api().remove("gone");
    });
    expect(fetchMock.mock.calls.map(([, i]) => i?.method ?? "GET")).toEqual([
      "GET",
    ]);
    expect(text("expired")).toBe("");
  });

  it("cancels a job and shows the server's answer", async () => {
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, [makeJob({ state: "running" })]),
      "POST /api/jobs/job-1/cancel": () =>
        jsonResponse(200, makeJob({ state: "cancelled" })),
    });
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("jobs")).toBe("job-1:running"));
    await act(async () => {
      await api().cancel("job-1");
    });
    expect(text("jobs")).toBe("job-1:cancelled");
  });

  it("keeps a cancelled event that arrives before the cancel answers", async () => {
    let es: FakeEventSource | undefined;
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, [makeJob({ state: "running" })]),
      "POST /api/jobs/job-1/cancel": () => {
        es?.emit("job", makeJob({ state: "cancelled" }));
        return jsonResponse(200, makeJob({ state: "running" }));
      },
    });
    const view = mount();
    es = view.es;
    await openStream(view.es);
    await waitFor(() => expect(text("jobs")).toBe("job-1:running"));
    await act(async () => {
      await view.api().cancel("job-1");
    });
    expect(text("jobs")).toBe("job-1:cancelled");
  });

  it("clears the history", async () => {
    await recordJob(makeJob({ id: "gone" }));
    routeFetch({ "GET /api/jobs": () => jsonResponse(200, []) });
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("expired")).toBe("gone"));
    await act(async () => {
      await api().clearHistory();
    });
    expect(text("expired")).toBe("");
    expect(await listHistory()).toEqual([]);
  });

  it("toasts the job's URL when it is queued", async () => {
    const created = makeJob({ url: "https://example.com/queued-toast" });
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, []),
      "POST /api/jobs": () => jsonResponse(201, created),
    });
    const { es, api } = mount();
    await openStream(es);
    await act(async () => {
      await api().submit({ url: created.url });
    });
    expect(
      await screen.findByText("Queued example.com/queued-toast."),
    ).toBeVisible();
  });

  it("says Saved, not Downloaded, when the file only went to the server", async () => {
    const created = makeJob({
      options: { saveToServer: true, downloadToBrowser: false },
    });
    routeFetch({
      "GET /api/jobs": () => jsonResponse(200, []),
      "POST /api/jobs": () => jsonResponse(201, created),
    });
    const { es, api } = mount({ startDownload: vi.fn() });
    await openStream(es);
    await act(async () => {
      await api().submit({ url: created.url });
    });
    await emit(es, "job", {
      ...created,
      state: "completed",
      files: [{ id: "f1", name: "Kept.mp3", size: 1, savedPath: "Kept.mp3" }],
    });
    expect(await screen.findByText("Saved Kept.mp3.")).toBeVisible();
    expect(screen.queryByText("Downloaded Kept.mp3.")).not.toBeInTheDocument();
  });

  describe("a refetch in flight", () => {
    function deferredList() {
      let answer: (jobs: Job[]) => void = () => {};
      const pending = new Promise<Response>((resolve) => {
        answer = (jobs) => resolve(jsonResponse(200, jobs));
      });
      return { route: () => pending, answer };
    }

    it("keeps an event that arrives before the list answers", async () => {
      const list = deferredList();
      routeFetch({ "GET /api/jobs": list.route });
      const { es } = mount();
      await openStream(es);
      await emit(es, "job", makeJob({ state: "completed" }));
      expect(text("jobs")).toBe("job-1:completed");
      await act(async () => {
        list.answer([makeJob({ state: "running" }), makeJob({ id: "b" })]);
      });
      await waitFor(() => expect(text("jobs")).toContain("b:queued"));
      expect(text("jobs")).toContain("job-1:completed");
    });

    it("takes the list's state when it is newer than the page's", async () => {
      const list = deferredList();
      routeFetch({ "GET /api/jobs": list.route });
      const { es } = mount();
      await openStream(es);
      await emit(es, "job", makeJob({ state: "running" }));
      await act(async () => {
        list.answer([makeJob({ state: "failed" })]);
      });
      await waitFor(() => expect(text("jobs")).toBe("job-1:failed"));
    });

    it("skips a job removed before the list answers", async () => {
      const list = deferredList();
      routeFetch({ "GET /api/jobs": list.route });
      const { es } = mount();
      await openStream(es);
      await emit(es, "job-removed", { id: "job-1" });
      await act(async () => {
        list.answer([makeJob({}), makeJob({ id: "b" })]);
      });
      await waitFor(() => expect(text("jobs")).toBe("b:queued"));
    });

    it("never lets an older list overwrite a newer one", async () => {
      const first = deferredList();
      const second = deferredList();
      const lists = [first, second];
      routeFetch({
        "GET /api/jobs": () => (lists.shift() ?? second).route(),
      });
      const { es } = mount();
      await openStream(es);
      es.fail(false);
      await openStream(es);
      await act(async () => {
        second.answer([makeJob({ id: "new", state: "running" })]);
      });
      await waitFor(() => expect(text("jobs")).toBe("new:running"));
      await act(async () => {
        first.answer([makeJob({ id: "old" })]);
      });
      expect(text("jobs")).toBe("new:running");
    });

    it("changes nothing once the page has gone", async () => {
      const created = makeJob({ options: { downloadToBrowser: true } });
      const list = deferredList();
      routeFetch({
        "GET /api/jobs": list.route,
        "POST /api/jobs": () => jsonResponse(201, created),
      });
      const download = vi.fn();
      const { view, es, api } = mount({ startDownload: download });
      await act(async () => {
        await api().submit({ url: created.url });
      });
      await openStream(es);
      view.unmount();
      await act(async () => {
        list.answer([
          makeJob({
            ...created,
            state: "completed",
            files: [{ id: "f1", name: "a.mp3", size: 1, savedPath: null }],
          }),
        ]);
      });
      expect(download).not.toHaveBeenCalled();
      expect(await listHistory()).toMatchObject([{ state: "queued" }]);
    });
  });

  it("keeps the actions' identities while the jobs change", async () => {
    routeFetch({ "GET /api/jobs": () => jsonResponse(200, []) });
    const seen: Seen[] = [];
    render(
      <JobsProvider loadCookies={async () => undefined}>
        <Split seen={seen} />
      </JobsProvider>,
    );
    const es = FakeEventSource.instances.at(-1);
    if (!es) throw new Error("no EventSource");
    await openStream(es);
    await emit(es, "job", makeJob({ state: "running", phase: "downloading" }));
    const actions = new Set(seen.map((s) => s.actions));
    const states = new Set(seen.map((s) => s.state));
    expect(actions.size).toBe(1);
    expect(states.size).toBeGreaterThan(1);
    expect(seen.at(-1)?.state).toMatchObject({ activeCount: 1, expired: [] });
  });

  it("closes the stream on unmount", () => {
    routeFetch({});
    const { view, es } = mount();
    view.unmount();
    expect(es.closed).toBe(true);
  });
});
