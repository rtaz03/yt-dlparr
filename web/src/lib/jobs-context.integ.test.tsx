import "fake-indexeddb/auto";
import { HttpResponse, http } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Job } from "@/api/client.ts";
import {
  getCancelJobMockHandler,
  getCreateJobMockHandler,
  getDeleteJobMockHandler,
  getListJobsMockHandler,
} from "@/api/gen/jobs/jobs.msw.ts";
import { Toaster } from "@/components/ui/sonner";
import { FakeEventSource, job, trackRequests } from "@/test-fakes.ts";
import { act, render, screen, waitFor } from "@/test-render.tsx";
import { server } from "@/test-server.ts";
import { clearHistory, listHistory, recordJob } from "./history.ts";
import {
  JobsProvider,
  type JobsProviderProps,
  useJobActions,
  useJobs,
  useJobsState,
} from "./jobs-context.tsx";

type Api = ReturnType<typeof useJobs>;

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
  const requests = trackRequests();
  await act(async () => {
    es.open();
  });
  await waitFor(() => expect(requests.to("GET", "/api/jobs")).toHaveLength(1));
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
    let list: Job[] = [job({ id: "a", state: "queued" })];
    server.use(getListJobsMockHandler(() => list));
    const requests = trackRequests();
    const { es } = mount();
    expect(requests.to("GET", "/api/jobs")).toHaveLength(0);

    await openStream(es);
    await waitFor(() => expect(text("jobs")).toBe("a:queued"));

    list = [job({ id: "b", state: "running" })];
    es.fail(false);
    await openStream(es);
    await waitFor(() => expect(text("jobs")).toBe("b:running"));
    expect(requests.to("GET", "/api/jobs")).toHaveLength(2);
    expect(text("active")).toBe("1");
  });

  it("applies job, progress and job-removed events", async () => {
    server.use(getListJobsMockHandler([]));
    const { es, api } = mount();
    await openStream(es);

    await emit(
      es,
      "job",
      job({ id: "job-1", state: "running", phase: "downloading" }),
    );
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
      retry: null,
      step: "download",
      stepPercent: null,
      doneSteps: [],
      doneBytes: 0,
    });
    expect(api().jobs[0]?.progress?.percent).toBe(50);
    await emit(es, "job-removed", { id: "job-1" });
    expect(text("jobs")).toBe("");
  });

  it("shows records the server no longer holds as expired, after the server's list", async () => {
    await recordJob(job({ id: "gone", state: "completed" }));
    await recordJob(job({ id: "live" }));
    server.use(getListJobsMockHandler([job({ id: "live", state: "queued" })]));
    const { es } = mount();
    expect(text("expired")).toBe("");
    await openStream(es);
    await waitFor(() => expect(text("expired")).toBe("gone"));
    expect(text("jobs")).toBe("live:queued");
  });

  it("records submitted jobs and their later events, never the cookies", async () => {
    server.use(
      getListJobsMockHandler([]),
      getCreateJobMockHandler(
        job({ id: "job-1", state: "queued", options: { useCookies: true } }),
      ),
    );
    const { es, api } = mount();
    await openStream(es);
    await act(async () => {
      await api().submit({
        url: "https://example.com/watch?v=1",
        options: { useCookies: true },
        cookies: "# Netscape HTTP Cookie File\nsecret-cookie-value",
      });
    });
    expect(text("jobs")).toBe("job-1:queued");
    await emit(
      es,
      "job",
      job({
        id: "job-1",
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
    server.use(getListJobsMockHandler([]));
    const { es } = mount();
    await openStream(es);
    await emit(es, "job", job({ id: "someone-else", state: "queued" }));
    expect(text("jobs")).toBe("someone-else:queued");
    expect(await listHistory()).toEqual([]);
  });

  it("downloads the file only in the tab that created the job", async () => {
    const created = job({
      id: "job-1",
      state: "queued",
      options: { downloadToBrowser: true },
    });
    server.use(getListJobsMockHandler([]), getCreateJobMockHandler(created));
    const downloadA = vi.fn();
    const downloadB = vi.fn();
    const a = mount({ startDownload: downloadA });
    const b = mount({ startDownload: downloadB });
    await openStream(a.es);
    await openStream(b.es);
    await act(async () => {
      await a.api().submit({ url: created.url });
    });

    const done = job({
      ...created,
      state: "completed",
      files: [
        { id: "f1", name: "Song.mp3", size: 1, savedPath: null, role: "main" },
      ],
    });
    await emit(a.es, "job", done);
    await emit(b.es, "job", done);
    await emit(a.es, "job", done);

    expect(downloadA).toHaveBeenCalledTimes(1);
    expect(downloadA).toHaveBeenCalledWith("/api/jobs/job-1/files/f1");
    expect(downloadB).not.toHaveBeenCalled();
  });

  it("downloads only the main file of a job with a sidecar", async () => {
    const created = job({
      id: "job-1",
      state: "queued",
      options: { downloadToBrowser: true },
    });
    server.use(getListJobsMockHandler([]), getCreateJobMockHandler(created));
    const download = vi.fn();
    const { es, api } = mount({ startDownload: download });
    await openStream(es);
    await act(async () => {
      await api().submit({ url: created.url });
    });
    await emit(es, "job", {
      ...created,
      state: "completed",
      files: [
        { id: "n1", name: "a.nfo", size: 1, savedPath: null, role: "nfo" },
        { id: "m1", name: "a.mkv", size: 1, savedPath: null, role: "main" },
      ],
    });
    expect(download).toHaveBeenCalledTimes(1);
    expect(download).toHaveBeenCalledWith("/api/jobs/job-1/files/m1");
  });

  it("doesn't download when the job was only saved to the server", async () => {
    const created = job({
      state: "queued",
      options: { saveToServer: true, downloadToBrowser: false },
    });
    server.use(getListJobsMockHandler([]), getCreateJobMockHandler(created));
    const download = vi.fn();
    const { es, api } = mount({ startDownload: download });
    await openStream(es);
    await act(async () => {
      await api().submit({ url: created.url });
    });
    await emit(es, "job", {
      ...created,
      state: "completed",
      files: [
        { id: "f1", name: "a.mp3", size: 1, savedPath: "a.mp3", role: "main" },
      ],
    });
    expect(download).not.toHaveBeenCalled();
  });

  it("keeps events that arrive before the job's POST answers", async () => {
    const queued = job({ id: "job-1", state: "queued" });
    const done = job({
      ...queued,
      state: "completed",
      options: { downloadToBrowser: true },
      files: [
        { id: "f1", name: "Fast.mp3", size: 1, savedPath: null, role: "main" },
      ],
    });
    let es: FakeEventSource | undefined;
    server.use(
      getListJobsMockHandler([]),
      getCreateJobMockHandler(() => {
        es?.emit("job", { ...queued, state: "running", phase: "downloading" });
        es?.emit("job", done);
        return queued;
      }),
    );
    const download = vi.fn();
    const view = mount({ startDownload: download });
    es = view.es;
    await openStream(view.es);
    await act(async () => {
      await view.api().submit({ url: queued.url });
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
    const queued = job({ state: "queued" });
    server.use(getListJobsMockHandler([]), getCreateJobMockHandler(queued));
    const { es, api } = mount({ startDownload: vi.fn() });
    await openStream(es);
    await act(async () => {
      await api().submit({ url: queued.url });
    });
    await emit(
      es,
      "job",
      job({
        ...queued,
        state: "completed",
        options: { downloadToBrowser: true },
        files: [
          {
            id: "f1",
            name: "Toast.mp3",
            size: 1,
            savedPath: null,
            role: "main",
          },
        ],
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
      server.use(getCreateJobMockHandler(job({ state: "queued" })));
      const requests = trackRequests();
      const { api } = mount({
        loadCookies: async () => ({ text: "cookie-text" }),
      });
      let result: string | undefined;
      await act(async () => {
        result = await api().retry(record);
      });
      expect(result).toBe("submitted");
      const [post] = requests.to("POST", "/api/jobs");
      expect(await post?.json()).toEqual({
        url: record.url,
        options: record.options,
        cookies: "cookie-text",
      });
    });

    it("asks for the Sign-in tab instead of posting when no cookies are saved", async () => {
      const requests = trackRequests();
      const { api } = mount();
      let result: string | undefined;
      await act(async () => {
        result = await api().retry(record);
      });
      expect(result).toBe("needs-cookies");
      expect(requests.methods()).toEqual([]);
      expect(text("sign-in")).toBe("1");
    });

    it("posts without cookies when the record didn't use them", async () => {
      server.use(getCreateJobMockHandler(job({ state: "queued" })));
      const requests = trackRequests();
      const loadCookies = vi.fn(async () => ({ text: "cookie-text" }));
      const { api } = mount({ loadCookies });
      await act(async () => {
        await api().retry({ url: record.url, options: { audioOnly: true } });
      });
      const [post] = requests.to("POST", "/api/jobs");
      expect(await post?.json()).toEqual({
        url: record.url,
        options: { audioOnly: true },
      });
      expect(loadCookies).not.toHaveBeenCalled();
    });
  });

  it("removes a job from the server and the history", async () => {
    const failed = job({ id: "job-1", state: "failed" });
    await recordJob(failed);
    server.use(getListJobsMockHandler([failed]), getDeleteJobMockHandler());
    const requests = trackRequests();
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("jobs")).toBe("job-1:failed"));
    await act(async () => {
      await api().remove("job-1");
    });
    expect(requests.to("DELETE", "/api/jobs/job-1")).toHaveLength(1);
    expect(requests.methods()).toEqual(["GET", "DELETE"]);
    expect(text("jobs")).toBe("");
    expect(await listHistory()).toEqual([]);
  });

  it("removes an expired record through the server", async () => {
    await recordJob(job({ id: "gone" }));
    server.use(getListJobsMockHandler([]), getDeleteJobMockHandler());
    const requests = trackRequests();
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("expired")).toBe("gone"));
    await act(async () => {
      await api().remove("gone");
    });
    expect(requests.methods()).toEqual(["GET", "DELETE"]);
    expect(requests.to("DELETE", "/api/jobs/gone")).toHaveLength(1);
    expect(text("expired")).toBe("");
    expect(await listHistory()).toEqual([]);
  });

  it("removes twice without an error, asking the server both times", async () => {
    await recordJob(job({ id: "gone" }));
    server.use(getListJobsMockHandler([]), getDeleteJobMockHandler());
    const requests = trackRequests();
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("expired")).toBe("gone"));
    await act(async () => {
      await Promise.all([api().remove("gone"), api().remove("gone")]);
    });
    expect(requests.to("DELETE", "/api/jobs/gone")).toHaveLength(2);
    expect(text("expired")).toBe("");
    expect(await listHistory()).toEqual([]);
  });

  it.each([
    [
      "a 409",
      () =>
        HttpResponse.json(
          {
            type: "about:blank",
            title: "Conflict",
            status: 409,
            detail: "Only a finished job can be deleted. Cancel it first.",
          },
          { status: 409 },
        ),
    ],
    ["a network error", () => HttpResponse.error()],
  ])("keeps the record after %s", async (_, reply) => {
    await recordJob(job({ id: "gone" }));
    server.use(
      getListJobsMockHandler([]),
      http.delete("*/api/jobs/:jobId", reply),
    );
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("expired")).toBe("gone"));
    await act(async () => {
      await expect(api().remove("gone")).rejects.toThrow();
    });
    expect(text("expired")).toBe("gone");
    expect(await listHistory()).toHaveLength(1);
  });

  it("cancels a job and shows the server's answer", async () => {
    const running = job({ id: "job-1", state: "running" });
    server.use(
      getListJobsMockHandler([running]),
      getCancelJobMockHandler({ ...running, state: "cancelled" }),
    );
    const requests = trackRequests();
    const { es, api } = mount();
    await openStream(es);
    await waitFor(() => expect(text("jobs")).toBe("job-1:running"));
    await act(async () => {
      await api().cancel("job-1");
    });
    expect(text("jobs")).toBe("job-1:cancelled");
    expect(requests.to("POST", "/api/jobs/job-1/cancel")).toHaveLength(1);
  });

  it("keeps a cancelled event that arrives before the cancel answers", async () => {
    const running = job({ id: "job-1", state: "running" });
    let es: FakeEventSource | undefined;
    server.use(
      getListJobsMockHandler([running]),
      getCancelJobMockHandler(() => {
        es?.emit("job", { ...running, state: "cancelled" });
        return running;
      }),
    );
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
    await recordJob(job({ id: "gone" }));
    server.use(getListJobsMockHandler([]));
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
    const created = job({
      url: "https://example.com/queued-toast",
      state: "queued",
      files: [],
    });
    server.use(getListJobsMockHandler([]), getCreateJobMockHandler(created));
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
    const created = job({
      state: "queued",
      options: { saveToServer: true, downloadToBrowser: false },
    });
    server.use(getListJobsMockHandler([]), getCreateJobMockHandler(created));
    const { es, api } = mount({ startDownload: vi.fn() });
    await openStream(es);
    await act(async () => {
      await api().submit({ url: created.url });
    });
    await emit(es, "job", {
      ...created,
      state: "completed",
      files: [
        {
          id: "f1",
          name: "Kept.mp3",
          size: 1,
          savedPath: "Kept.mp3",
          role: "main",
        },
      ],
    });
    expect(await screen.findByText("Saved Kept.mp3.")).toBeVisible();
    expect(screen.queryByText("Downloaded Kept.mp3.")).not.toBeInTheDocument();
  });

  describe("a refetch in flight", () => {
    function deferredList() {
      let answer: (jobs: Job[]) => void = () => {};
      const pending = new Promise<Job[]>((resolve) => {
        answer = resolve;
      });
      return { route: () => pending, answer };
    }

    it("keeps an event that arrives before the list answers", async () => {
      const list = deferredList();
      server.use(getListJobsMockHandler(list.route));
      const { es } = mount();
      await openStream(es);
      await emit(es, "job", job({ id: "job-1", state: "completed" }));
      expect(text("jobs")).toBe("job-1:completed");
      await act(async () => {
        list.answer([
          job({ id: "job-1", state: "running" }),
          job({ id: "b", state: "queued" }),
        ]);
      });
      await waitFor(() => expect(text("jobs")).toContain("b:queued"));
      expect(text("jobs")).toContain("job-1:completed");
    });

    it("keeps a job whose POST answers before the list does", async () => {
      const created = job({ id: "new", state: "queued" });
      const list = deferredList();
      server.use(
        getListJobsMockHandler(list.route),
        getCreateJobMockHandler(created),
      );
      const { es, api } = mount();
      await openStream(es);
      await act(async () => {
        await api().submit({ url: created.url });
      });
      expect(text("jobs")).toBe("new:queued");
      await act(async () => {
        list.answer([job({ id: "older", state: "completed" })]);
      });
      await waitFor(() => expect(text("jobs")).toContain("older:completed"));
      expect(text("jobs")).toContain("new:queued");
    });

    it("keeps a job whose first event arrives before the list does", async () => {
      const list = deferredList();
      server.use(getListJobsMockHandler(list.route));
      const { es } = mount();
      await openStream(es);
      await emit(es, "job", job({ id: "new", state: "running" }));
      await act(async () => {
        list.answer([job({ id: "older", state: "completed" })]);
      });
      await waitFor(() => expect(text("jobs")).toContain("older:completed"));
      expect(text("jobs")).toContain("new:running");
    });

    it("takes the list's state when it is newer than the page's", async () => {
      const list = deferredList();
      server.use(getListJobsMockHandler(list.route));
      const { es } = mount();
      await openStream(es);
      await emit(es, "job", job({ id: "job-1", state: "running" }));
      await act(async () => {
        list.answer([job({ id: "job-1", state: "failed" })]);
      });
      await waitFor(() => expect(text("jobs")).toBe("job-1:failed"));
    });

    it("skips a job removed before the list answers", async () => {
      const list = deferredList();
      server.use(getListJobsMockHandler(list.route));
      const { es } = mount();
      await openStream(es);
      await emit(es, "job-removed", { id: "job-1" });
      await act(async () => {
        list.answer([job({ id: "job-1" }), job({ id: "b", state: "queued" })]);
      });
      await waitFor(() => expect(text("jobs")).toBe("b:queued"));
    });

    it("never lets an older list overwrite a newer one", async () => {
      const first = deferredList();
      const second = deferredList();
      const lists = [first, second];
      server.use(
        getListJobsMockHandler(() => (lists.shift() ?? second).route()),
      );
      const { es } = mount();
      await openStream(es);
      es.fail(false);
      await openStream(es);
      await act(async () => {
        second.answer([job({ id: "new", state: "running" })]);
      });
      await waitFor(() => expect(text("jobs")).toBe("new:running"));
      await act(async () => {
        first.answer([job({ id: "old" })]);
      });
      expect(text("jobs")).toBe("new:running");
    });

    it("changes nothing once the page has gone", async () => {
      const created = job({
        state: "queued",
        options: { downloadToBrowser: true },
      });
      const list = deferredList();
      server.use(
        getListJobsMockHandler(list.route),
        getCreateJobMockHandler(created),
      );
      const download = vi.fn();
      const { view, es, api } = mount({ startDownload: download });
      await act(async () => {
        await api().submit({ url: created.url });
      });
      await openStream(es);
      view.unmount();
      await act(async () => {
        list.answer([
          job({
            ...created,
            state: "completed",
            files: [
              {
                id: "f1",
                name: "a.mp3",
                size: 1,
                savedPath: null,
                role: "main",
              },
            ],
          }),
        ]);
      });
      expect(download).not.toHaveBeenCalled();
      expect(await listHistory()).toMatchObject([{ state: "queued" }]);
    });
  });

  it("keeps the actions' identities while the jobs change", async () => {
    server.use(getListJobsMockHandler([]));
    const seen: Seen[] = [];
    render(
      <JobsProvider loadCookies={async () => undefined}>
        <Split seen={seen} />
      </JobsProvider>,
    );
    const es = FakeEventSource.instances.at(-1);
    if (!es) throw new Error("no EventSource");
    await openStream(es);
    await emit(es, "job", job({ state: "running", phase: "downloading" }));
    const actions = new Set(seen.map((s) => s.actions));
    const states = new Set(seen.map((s) => s.state));
    expect(actions.size).toBe(1);
    expect(states.size).toBeGreaterThan(1);
    expect(seen.at(-1)?.state).toMatchObject({ activeCount: 1, expired: [] });
  });

  it("closes the stream on unmount", () => {
    const { view, es } = mount();
    view.unmount();
    expect(es.closed).toBe(true);
  });
});
