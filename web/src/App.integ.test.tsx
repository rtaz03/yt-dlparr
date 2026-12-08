import { faker } from "@faker-js/faker";
import { HttpResponse, http } from "msw";
import { toast } from "sonner";
import {
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest";
import { act, fireEvent, render, screen, within } from "@/test-render.tsx";
import App from "./App.tsx";
import type { Job } from "./api/client.ts";
import {
  getGetInfoMockHandler,
  getGetInfoResponseMock,
} from "./api/gen/info/info.msw.ts";
import {
  getCreateJobMockHandler,
  getListJobsMockHandler,
} from "./api/gen/jobs/jobs.msw.ts";
import { getReadyzMockHandler } from "./api/gen/probes/probes.msw.ts";
import {
  FakeEventSource,
  job,
  notReady,
  problem,
  trackRequests,
} from "./test-fakes.ts";
import { server } from "./test-server.ts";

const renders = vi.hoisted(() => new Map<string, number>());

function counted(name: string) {
  renders.set(name, (renders.get(name) ?? 0) + 1);
}

vi.mock("@/components/form/download-form.tsx", async (importOriginal) => {
  const real =
    await importOriginal<
      typeof import("@/components/form/download-form.tsx")
    >();
  const { countRenders } = await import("./test-fakes.ts");
  return {
    ...real,
    DownloadForm: countRenders(real.DownloadForm, () => counted("form")),
  };
});

vi.mock("@/components/header.tsx", async (importOriginal) => {
  const real = await importOriginal<typeof import("@/components/header.tsx")>();
  const { countRenders } = await import("./test-fakes.ts");
  return {
    ...real,
    Header: countRenders(real.Header, () => counted("header")),
  };
});

vi.mock(
  "@/components/downloads/downloads-panel.tsx",
  async (importOriginal) => {
    const real =
      await importOriginal<
        typeof import("@/components/downloads/downloads-panel.tsx")
      >();
    const { countRenders } = await import("./test-fakes.ts");
    return {
      ...real,
      DownloadsPanel: countRenders(real.DownloadsPanel, () => counted("panel")),
    };
  },
);

vi.mock("@/components/downloads/job-card.tsx", async (importOriginal) => {
  const real =
    await importOriginal<
      typeof import("@/components/downloads/job-card.tsx")
    >();
  const { countRenders } = await import("./test-fakes.ts");
  return {
    ...real,
    JobCard: countRenders<{ job: Job }>(real.JobCard, ({ job }) =>
      counted(`card ${job.id}`),
    ),
  };
});

const info = getGetInfoResponseMock({
  version: "0.1.0",
  tools: { ytDlp: "2026.12.06", ffmpeg: "8.0", deno: "2.6.0" },
  saveFolders: { video: "/media/video", audio: "/media/music" },
  limits: { maxFilesize: null, maxQueued: 100 },
  eventsRetryMs: 3000,
});

const playlistURL = "https://www.youtube.com/playlist?list=PL0123456789";
const playlistError =
  "Playlists and channels aren't supported yet. Paste a single video's URL.";

function expectURLError(message: string) {
  const input = screen.getByLabelText("Video URL");
  expect(input).toHaveAttribute("aria-invalid", "true");
  const shown = screen.getByText(message);
  expect(input.getAttribute("aria-describedby")).toContain(shown.id);
  expect(input).toHaveAccessibleDescription(message);
}

async function submit(url: string) {
  fireEvent.change(screen.getByLabelText("Video URL"), {
    target: { value: url },
  });
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Download" }));
  });
}

async function tick(ms = 1000) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

async function openStream(es: FakeEventSource | undefined) {
  const requests = trackRequests();
  await act(async () => {
    es?.open();
  });
  await act(() =>
    vi.waitFor(() => expect(requests.to("GET", "/api/jobs")).toHaveLength(1)),
  );
  await tick(0);
}

beforeAll(async () => {
  await import("@/lib/request-schema.ts");
});

const today = new Date(2026, 11, 7, 12, 0);

beforeEach(() => {
  localStorage.clear();
  vi.useFakeTimers();
  vi.setSystemTime(today);
  server.use(getGetInfoMockHandler(info), getReadyzMockHandler("ok"));
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("App shell", () => {
  it("shows the yt-dlparr and yt-dlp versions from /api/info", async () => {
    render(<App />);
    const header = screen.getByRole("banner");
    await tick(0);
    expect(header).toHaveTextContent("v0.1.0 · yt-dlp 2026.12.06");
  });

  it("names the Downloads button with no count when nothing is active", async () => {
    localStorage.setItem("yt-dlparr:panel-open", "false");
    render(<App />);
    await tick(0);
    expect(screen.getByRole("button", { name: "Downloads" })).toHaveAttribute(
      "aria-expanded",
      "false",
    );
  });

  it("opens the Downloads panel with its level-2 heading", async () => {
    localStorage.setItem("yt-dlparr:panel-open", "false");
    render(<App />);
    await tick(0);
    const button = screen.getByRole("button", { name: "Downloads" });
    await act(async () => {
      fireEvent.click(button);
    });
    expect(button).toHaveAttribute("aria-expanded", "true");
    expect(
      screen.getByRole("heading", { level: 2, name: "Downloads" }),
    ).toBeInTheDocument();
  });

  it("returns focus to the Downloads button when the docked panel closes", async () => {
    render(<App />);
    await tick(0);
    const button = screen.getByRole("button", { name: "Downloads" });
    const close = screen.getByRole("button", { name: "Close downloads" });
    close.focus();
    await act(async () => {
      fireEvent.click(close);
    });
    expect(
      screen.queryByRole("heading", { level: 2, name: "Downloads" }),
    ).not.toBeInTheDocument();
    expect(button).toHaveFocus();
  });

  it("keeps the shell when /api/info fails", async () => {
    server.use(http.get("*/api/info", () => HttpResponse.error()));
    render(<App />);
    await tick(0);
    expect(
      screen.getByRole("heading", { level: 1, name: "yt-dlparr" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("banner")).not.toHaveTextContent("yt-dlp ");
  });

  it("shows the server's health problems", async () => {
    server.use(
      notReady("[-]job-store failed: disk full\nreadyz check failed\n"),
    );
    render(<App />);
    await tick(0);
    expect(
      screen.getByRole("status", { name: "Server health" }),
    ).toHaveTextContent("The server can't save the download list.");
  });
});

describe("yt-dlp age hint", () => {
  const ageHint = /^yt-dlp is \d+ days old\./;

  async function renderWithYtDlp(ytDlp: string) {
    server.use(
      getGetInfoMockHandler({ ...info, tools: { ...info.tools, ytDlp } }),
    );
    render(<App />);
    await tick(0);
  }

  it("stays hidden while yt-dlp is 59 days old", async () => {
    await renderWithYtDlp("2026.10.09");
    expect(screen.queryByText(ageHint)).not.toBeInTheDocument();
  });

  it("shows at 60 days", async () => {
    await renderWithYtDlp("2026.10.08");
    expect(
      screen.getByText(
        "yt-dlp is 60 days old. If downloads fail, update the image.",
      ),
    ).toBeInTheDocument();
  });

  it("stays hidden when the version isn't a date", async () => {
    await renderWithYtDlp(faker.system.semver());
    expect(screen.queryByText(ageHint)).not.toBeInTheDocument();
  });
});

describe("App", () => {
  it("renders the app name as the level-1 heading", () => {
    render(<App />);
    expect(
      screen.getByRole("heading", { level: 1, name: "yt-dlparr" }),
    ).toBeInTheDocument();
  });

  it("posts the form's request as JSON, with the save folders from /api/info", async () => {
    server.use(getCreateJobMockHandler(job({ state: "queued" })));
    const requests = trackRequests();
    render(<App />);
    await tick(0);
    await submit("https://example.com/watch?v=1");

    expect(requests.methods()).toEqual(["GET", "GET", "POST"]);
    expect(requests.to("GET", "/api/info")).toHaveLength(1);
    expect(requests.to("GET", "/readyz")).toHaveLength(1);
    const [post] = requests.to("POST", "/api/jobs");
    expect(post?.headers.get("Content-Type")).toBe("application/json");
    expect(await post?.json()).toMatchObject({
      url: "https://example.com/watch?v=1",
      options: {
        audioOnly: false,
        saveToServer: true,
        downloadToBrowser: true,
      },
    });
  });

  it("shows the server's url field error with aria-invalid and aria-describedby", async () => {
    server.use(
      http.post("*/api/jobs", () =>
        problem(400, {
          title: "Bad Request",
          detail: "Some fields are invalid.",
          fields: { url: playlistError },
        }),
      ),
    );
    const requests = trackRequests();
    render(<App />);
    await submit(playlistURL);

    expect(requests.to("POST", "/api/jobs")).toHaveLength(1);
    expectURLError(playlistError);
    expect(document.activeElement).toBe(screen.getByLabelText("Video URL"));
  });
});

describe("App event stream", () => {
  async function dropAndCount(ms: number) {
    FakeEventSource.instances.at(-1)?.fail(true);
    await tick(ms - 1);
    const before = FakeEventSource.instances.length;
    await tick(1);
    return [before, FakeEventSource.instances.length];
  }

  it("reopens a dropped stream after /api/info's delay", async () => {
    vi.stubGlobal("EventSource", FakeEventSource);
    FakeEventSource.instances = [];
    server.use(getGetInfoMockHandler({ ...info, eventsRetryMs: 7000 }));
    render(<App />);
    await tick(0);
    expect(await dropAndCount(7000)).toEqual([1, 2]);
  });

  it("reopens a dropped stream after 3 s without /api/info", async () => {
    vi.stubGlobal("EventSource", FakeEventSource);
    FakeEventSource.instances = [];
    server.use(http.get("*/api/info", () => HttpResponse.error()));
    render(<App />);
    await tick(0);
    expect(await dropAndCount(3000)).toEqual([1, 2]);
  });
});

describe("App signed-out screen", () => {
  const refusal = {
    code: "sign_in_required",
    params: {},
    detail: "Sign in through your proxy to use yt-dlparr.",
  };
  const message = "Sign in through your proxy to use yt-dlparr.";
  const heading = { level: 1, name: "yt-dlparr" } as const;

  beforeEach(() => {
    vi.stubGlobal("EventSource", FakeEventSource);
    FakeEventSource.instances = [];
  });

  function expectSignedOut() {
    expect(screen.getByText(message)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reload" })).toBeInTheDocument();
    expect(screen.queryByLabelText("Video URL")).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  }

  it("replaces the app when /api/info answers 403 and opens no stream", async () => {
    server.use(http.get("*/api/info", () => problem(403, refusal)));
    render(<App />);
    await tick(0);
    expectSignedOut();
    await tick(10000);
    expect(FakeEventSource.instances).toHaveLength(0);
  });

  it("moves focus to the heading and keeps the app's tab title", async () => {
    document.title = "elsewhere";
    server.use(http.get("*/api/info", () => problem(403, refusal)));
    render(<App />);
    await tick(0);
    expect(screen.getByRole("heading", heading)).toHaveFocus();
    expect(document.title).toBe("yt-dlparr");
  });

  it("opens the stream only once /api/info has answered", async () => {
    let answer: () => void = () => {};
    const answered = new Promise<void>((resolve) => {
      answer = resolve;
    });
    server.use(
      http.get("*/api/info", async () => {
        await answered;
        return HttpResponse.json(info);
      }),
    );
    render(<App />);
    await tick(0);
    expect(FakeEventSource.instances).toHaveLength(0);
    answer();
    await tick(0);
    expect(FakeEventSource.instances).toHaveLength(1);
  });

  it("shows the screen and stops reconnecting when the browser gives up on the stream and /api/info answers 403", async () => {
    render(<App />);
    await tick(0);
    const es = FakeEventSource.instances.at(-1);
    server.use(http.get("*/api/info", () => problem(403, refusal)));
    await act(async () => {
      es?.fail(true);
    });
    await tick(0);
    expectSignedOut();
    await tick(10000);
    expect(FakeEventSource.instances).toHaveLength(1);
    expect(es?.closed).toBe(true);
  });

  it("reconnects as before when the browser gives up and /api/info still answers", async () => {
    render(<App />);
    await tick(0);
    const requests = trackRequests();
    FakeEventSource.instances.at(-1)?.fail(true);
    await tick(3000);
    expect(requests.to("GET", "/api/info")).toHaveLength(1);
    expect(FakeEventSource.instances).toHaveLength(2);
    expect(screen.getByLabelText("Video URL")).toBeInTheDocument();
  });

  it("closes the stream and shows the screen when a list refetch after an open answers 403", async () => {
    render(<App />);
    await tick(0);
    const es = FakeEventSource.instances.at(-1);
    server.use(http.get("*/api/jobs", () => problem(403, refusal)));
    await act(async () => {
      es?.open();
    });
    await tick(0);
    expectSignedOut();
    expect(es?.closed).toBe(true);
    await tick(10000);
    expect(FakeEventSource.instances).toHaveLength(1);
  });

  describe("when an action is refused", () => {
    const running = job({
      id: "run-1",
      state: "running",
      phase: "downloading",
      progress: null,
      meta: { title: "Running clip" },
    });
    const done = job({
      id: "done-1",
      state: "completed",
      meta: { title: "Finished clip" },
    });

    async function renderWithJobs() {
      server.use(getListJobsMockHandler([running, done]));
      render(<App />);
      await tick(0);
      const es = FakeEventSource.instances.at(-1);
      await openStream(es);
      return es;
    }

    async function clickIn(card: string, name: string) {
      const article = screen.getByRole("article", { name: card });
      await act(async () => {
        fireEvent.click(within(article).getByRole("button", { name }));
      });
    }

    const cases = [
      {
        action: "create",
        handler: http.post("*/api/jobs", () => problem(403, refusal)),
        act: () => submit("https://example.com/watch?v=1"),
      },
      {
        action: "cancel",
        handler: http.post("*/api/jobs/:id/cancel", () =>
          problem(403, refusal),
        ),
        act: () => clickIn("Running clip", "Cancel"),
      },
      {
        action: "delete",
        handler: http.delete("*/api/jobs/:id", () => problem(403, refusal)),
        act: () => clickIn("Finished clip", "Remove"),
      },
    ];

    it.each(cases)(
      "shows the screen with no error when $action answers 403 sign_in_required",
      async ({ handler, act: run }) => {
        const errors = vi.spyOn(toast, "error");
        const notes = vi.spyOn(toast, "info");
        const es = await renderWithJobs();
        server.use(handler);
        await run();
        await tick(0);
        expectSignedOut();
        expect(es?.closed).toBe(true);
        expect(errors).not.toHaveBeenCalled();
        expect(notes).not.toHaveBeenCalled();
        await tick(10000);
        expect(FakeEventSource.instances).toHaveLength(1);
        expect(errors).not.toHaveBeenCalled();
      },
    );

    it("keeps the app and shows the error when an action answers another 403", async () => {
      const es = await renderWithJobs();
      server.use(
        http.post("*/api/jobs/:id/cancel", () =>
          problem(403, { code: "host_not_allowed", params: {}, detail: "No." }),
        ),
      );
      const errors = vi.spyOn(toast, "error");
      await clickIn("Running clip", "Cancel");
      await tick(0);
      expect(screen.queryByText(message)).not.toBeInTheDocument();
      expect(screen.getByLabelText("Video URL")).toBeInTheDocument();
      expect(errors).toHaveBeenCalledOnce();
      expect(es?.closed).toBe(false);
    });
  });

  it("renders as usual when the answers are not refusals", async () => {
    render(<App />);
    await tick(0);
    expect(screen.getByLabelText("Video URL")).toBeInTheDocument();
    expect(screen.queryByText(message)).not.toBeInTheDocument();
    expect(FakeEventSource.instances).toHaveLength(1);
  });

  it("does not treat another 403 as a refusal", async () => {
    server.use(
      http.get("*/api/info", () =>
        problem(403, { code: "host_not_allowed", params: {}, detail: "No." }),
      ),
    );
    render(<App />);
    await tick(0);
    expect(screen.getByLabelText("Video URL")).toBeInTheDocument();
    expect(FakeEventSource.instances).toHaveLength(1);
  });
});

describe("App renders", () => {
  it("re-renders only the moving job's card on progress events", async () => {
    vi.stubGlobal("EventSource", FakeEventSource);
    FakeEventSource.instances = [];
    const running = ["a", "b", "c"].map((id) =>
      job({ id, state: "running", phase: "downloading", progress: null }),
    );
    server.use(getListJobsMockHandler(running));
    render(<App />);
    await tick(0);
    const es = FakeEventSource.instances.at(-1);
    await openStream(es);
    await act(() =>
      vi.waitFor(() => expect(screen.getAllByRole("article")).toHaveLength(3)),
    );
    renders.clear();
    for (let percent = 1; percent <= 10; percent++) {
      await act(async () => {
        es?.emit("progress", {
          jobId: "a",
          phase: "downloading",
          percent,
          downloadedBytes: percent,
          totalBytes: 100,
          speed: 1,
          eta: 5,
          pass: 1,
          retry: null,
          step: "download",
          stepPercent: null,
          doneSteps: [],
          doneBytes: 0,
        });
      });
    }
    expect(Object.fromEntries(renders)).toEqual({ "card a": 10 });
  });
});

describe("App title", () => {
  it("counts active downloads in the tab title, and restores it on unmount", async () => {
    document.title = "yt-dlparr";
    vi.stubGlobal("EventSource", FakeEventSource);
    FakeEventSource.instances = [];
    const queued = job({
      url: "https://example.com/watch?v=1",
      state: "queued",
      options: { downloadToBrowser: false },
    });
    server.use(getListJobsMockHandler([]), getCreateJobMockHandler(queued));
    const view = render(<App />);
    await tick(0);
    const es = FakeEventSource.instances.at(-1);
    await openStream(es);
    expect(document.title).toBe("yt-dlparr");

    await submit(queued.url);
    await tick(0);
    expect(document.title).toBe("(1) yt-dlparr");
    await act(async () => {
      es?.emit("job", { ...queued, state: "running", phase: "downloading" });
      es?.emit("job", job({ id: "job-2", state: "queued" }));
    });
    expect(document.title).toBe("(2) yt-dlparr");
    await act(async () => {
      es?.emit("progress", {
        jobId: queued.id,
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
    });
    expect(document.title).toBe("(2) yt-dlparr");
    await act(async () => {
      es?.emit("job", { ...queued, state: "completed" });
    });
    expect(document.title).toBe("(1) yt-dlparr");
    await act(async () => {
      es?.emit("job-removed", { id: "job-2" });
    });
    expect(document.title).toBe("yt-dlparr");

    await act(async () => {
      es?.emit("job", job({ id: "job-3", state: "queued" }));
    });
    expect(document.title).toBe("(1) yt-dlparr");
    view.unmount();
    expect(document.title).toBe("yt-dlparr");
  });
});

describe("Downloads panel open state", () => {
  const panelHeading = { level: 2, name: "Downloads" } as const;
  const openKey = "yt-dlparr:panel-open";

  function screenWidth(initiallyWide: boolean) {
    let wide = initiallyWide;
    const listeners = new Set<() => void>();
    vi.stubGlobal(
      "matchMedia",
      vi.fn((query: string) => ({
        get matches() {
          return query.includes("1024px") ? wide : true;
        },
        media: query,
        addEventListener: (_: string, l: () => void) => listeners.add(l),
        removeEventListener: (_: string, l: () => void) => listeners.delete(l),
      })),
    );
    return async (next: boolean) => {
      wide = next;
      await act(async () => {
        for (const l of listeners) l();
      });
    };
  }

  function docked() {
    return screen.queryByRole("complementary", { name: "Downloads" });
  }

  function sheet() {
    return screen.queryByRole("dialog", { name: "Downloads" });
  }

  async function pasteAndPress(url: string) {
    const input = screen.getByLabelText("Video URL");
    input.focus();
    fireEvent.change(input, { target: { value: url } });
    await act(async () => {
      fireEvent.submit(input.closest("form") as HTMLFormElement);
    });
    await tick(0);
  }

  async function clickDownloads() {
    await act(async () => {
      fireEvent.click(
        screen.getByRole("button", { name: /^Downloads/, hidden: true }),
      );
    });
    await tick(0);
  }

  async function closePanel() {
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Close downloads" }));
    });
    await tick(0);
  }

  beforeEach(() => {
    server.use(
      getListJobsMockHandler([]),
      getCreateJobMockHandler(job({ state: "queued" })),
    );
  });

  describe("on a wide screen", () => {
    beforeEach(() => {
      screenWidth(true);
    });

    it("starts open with nothing stored, and takes no focus", async () => {
      render(<App />);
      await tick(0);
      expect(docked()).toBeInTheDocument();
      expect(screen.getByRole("heading", panelHeading)).toBeInTheDocument();
      expect(document.activeElement).toBe(document.body);
    });

    it("starts closed when the user closed it before", async () => {
      localStorage.setItem(openKey, "false");
      render(<App />);
      await tick(0);
      expect(docked()).not.toBeInTheDocument();
    });

    it("remembers the user's choice across reloads", async () => {
      const first = render(<App />);
      await tick(0);
      await closePanel();
      expect(localStorage.getItem(openKey)).toBe("false");
      first.unmount();
      const second = render(<App />);
      await tick(0);
      expect(docked()).not.toBeInTheDocument();
      await clickDownloads();
      expect(localStorage.getItem(openKey)).toBe("true");
      second.unmount();
      render(<App />);
      await tick(0);
      expect(docked()).toBeInTheDocument();
    });

    it("starts open when the stored choice isn't a boolean", async () => {
      localStorage.setItem(openKey, '"no"');
      render(<App />);
      await tick(0);
      expect(docked()).toBeInTheDocument();
    });

    it("a stored closed choice on a wide screen survives the first submit", async () => {
      localStorage.setItem(openKey, "false");
      render(<App />);
      await tick(0);
      await pasteAndPress(faker.internet.url());
      expect(docked()).not.toBeInTheDocument();
      expect(localStorage.getItem(openKey)).toBe("false");
    });

    it("keeps an open panel open on submit, with focus in the URL field", async () => {
      render(<App />);
      await tick(0);
      await pasteAndPress(faker.internet.url());
      expect(docked()).toBeInTheDocument();
      expect(screen.getByLabelText("Video URL")).toHaveFocus();
    });
  });

  describe("on a narrow screen", () => {
    beforeEach(() => {
      screenWidth(false);
    });

    it("starts closed, whatever the wide-screen choice", async () => {
      localStorage.setItem(openKey, "true");
      render(<App />);
      await tick(0);
      expect(sheet()).not.toBeInTheDocument();
    });

    it("on a narrow screen, the first submit opens the Sheet once", async () => {
      render(<App />);
      await tick(0);
      await pasteAndPress(faker.internet.url());
      expect(sheet()).toBeInTheDocument();
      expect(localStorage.getItem(openKey)).toBeNull();

      await closePanel();
      expect(sheet()).not.toBeInTheDocument();
      expect(screen.getByLabelText("Video URL")).toHaveFocus();

      await pasteAndPress(faker.internet.url());
      expect(sheet()).not.toBeInTheDocument();
    });

    it("returns focus to the URL field when the Sheet opened by a click submit closes", async () => {
      render(<App />);
      await tick(0);
      await submit(faker.internet.url());
      await tick(0);
      expect(sheet()).toBeInTheDocument();

      await closePanel();

      expect(sheet()).not.toBeInTheDocument();
      expect(screen.getByLabelText("Video URL")).toHaveFocus();
    });

    it.each([400, 429, 507, 503])(
      "doesn't open it when the server answers %i",
      async (status) => {
        server.use(
          http.post("*/api/jobs", () =>
            problem(status, { detail: faker.lorem.sentence() }),
          ),
        );
        render(<App />);
        await tick(0);

        await pasteAndPress(faker.internet.url());

        expect(sheet()).not.toBeInTheDocument();
      },
    );
  });

  describe("crossing the breakpoint", () => {
    it("closes the Sheet going narrow and applies the stored choice going wide", async () => {
      const setWide = screenWidth(false);
      render(<App />);
      await tick(0);
      await clickDownloads();
      expect(sheet()).toBeInTheDocument();

      await setWide(true);
      expect(sheet()).not.toBeInTheDocument();
      expect(docked()).toBeInTheDocument();

      await closePanel();
      await setWide(false);
      expect(sheet()).not.toBeInTheDocument();
      await clickDownloads();
      expect(sheet()).toBeInTheDocument();

      await setWide(true);
      expect(docked()).not.toBeInTheDocument();

      await setWide(false);
      expect(sheet()).not.toBeInTheDocument();
    });
  });
});
