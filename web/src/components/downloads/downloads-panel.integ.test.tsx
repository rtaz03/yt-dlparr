import "fake-indexeddb/auto";
import { HttpResponse, http } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Job, Progress } from "@/api/client.ts";
import {
  getCancelJobMockHandler,
  getCreateJobMockHandler,
  getDeleteJobMockHandler,
  getListJobsMockHandler,
} from "@/api/gen/jobs/jobs.msw.ts";
import { Toaster } from "@/components/ui/sonner";
import { activate } from "@/i18n/i18n.ts";
import { clearHistory, listHistory, recordJob } from "@/lib/history.ts";
import { JobsProvider } from "@/lib/jobs-context.tsx";
import { FakeEventSource, job, trackRequests } from "@/test-fakes.ts";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@/test-render.tsx";
import { server } from "@/test-server.ts";
import { DownloadsPanel } from "./downloads-panel.tsx";

const cardRenders = vi.hoisted(() => new Map<string, number>());

vi.mock("./job-card.tsx", async (importOriginal) => {
  const real = await importOriginal<typeof import("./job-card.tsx")>();
  const { countRenders } = await import("@/test-fakes.ts");
  return {
    ...real,
    JobCard: countRenders<{ job: Job }>(real.JobCard, ({ job }) =>
      cardRenders.set(job.id, (cardRenders.get(job.id) ?? 0) + 1),
    ),
  };
});

const saveFolders = { video: "/media/video", audio: "/media/music" };

const running = job({
  id: "run",
  url: "https://example.com/big-buck-bunny",
  kind: "video",
  options: { videoQuality: "1080" },
  state: "running",
  phase: "downloading",
  error: null,
  errorCode: null,
  errorMessage: null,
  createdAt: "2026-12-06T10:05:00Z",
  files: [],
  progress: {
    jobId: "run",
    phase: "downloading",
    percent: 62,
    downloadedBytes: 62,
    totalBytes: 100,
    speed: 8_400_000,
    eta: 30,
    pass: 1,
    retry: null,
    step: "download",
    stepPercent: null,
    doneSteps: [],
    doneBytes: 0,
  },
});
const queued = job({
  id: "queue",
  url: "https://vimeo.com/76979871",
  kind: "audio",
  options: { audioOnly: true, audioFormat: "mp3" },
  state: "queued",
  phase: null,
  progress: null,
  error: null,
  errorCode: null,
  errorMessage: null,
  createdAt: "2026-12-06T10:04:00Z",
  files: [],
});
const done = job({
  id: "done",
  url: "https://example.com/rainy-window",
  kind: "audio",
  options: { audioOnly: true, audioFormat: "mp3" },
  state: "completed",
  phase: null,
  progress: null,
  error: null,
  errorCode: null,
  errorMessage: null,
  createdAt: "2026-12-06T10:03:00Z",
  files: [
    {
      id: "file-9",
      name: "Rainy Window [x7].mp3",
      size: 61_200_000,
      savedPath: "Rainy Window [x7].mp3",
      role: "main",
    },
  ],
});
const ytdlpError =
  "ERROR: [generic] Unable to download webpage: HTTP Error 403: Forbidden";
const failed = job({
  id: "fail",
  url: "https://example.com/watch/private-clip",
  kind: "audio",
  options: { audioOnly: true, audioFormat: "mp3", useCookies: false },
  state: "failed",
  phase: null,
  progress: null,
  error: ytdlpError,
  errorCode: "ytdlp",
  errorMessage: {
    code: "ytdlp_error",
    params: {},
    detail: "yt-dlp reported an error.",
  },
  createdAt: "2026-12-06T10:02:00Z",
  files: [],
});

function setWide(wide: boolean) {
  vi.stubGlobal(
    "matchMedia",
    vi.fn((query: string) => ({
      matches: wide,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    })),
  );
}

async function mount(
  serverJobs: Job[],
  opts: { onOpenChange?: (open: boolean) => void } = {},
) {
  server.use(
    getListJobsMockHandler(serverJobs),
    getCreateJobMockHandler(job({ id: "new", state: "queued" })),
    getCancelJobMockHandler({ ...running, state: "cancelled", progress: null }),
    getDeleteJobMockHandler(),
  );
  const requests = trackRequests();
  render(
    <JobsProvider loadCookies={async () => undefined} startDownload={vi.fn()}>
      <DownloadsPanel
        id="downloads"
        open
        onOpenChange={opts.onOpenChange ?? vi.fn()}
        saveFolders={saveFolders}
      />
      <Toaster />
    </JobsProvider>,
  );
  const es = FakeEventSource.instances.at(-1);
  await act(async () => {
    es?.open();
  });
  await waitFor(() => expect(requests.to("GET", "/api/jobs")).toHaveLength(1));
  return { requests, es };
}

function card(name: string | RegExp) {
  return screen.getByRole("article", { name });
}

beforeEach(async () => {
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  setWide(true);
  await clearHistory();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("DownloadsPanel", () => {
  it("shows the empty state", async () => {
    await mount([]);
    expect(
      screen.getByRole("heading", { level: 2, name: "Downloads" }),
    ).toBeInTheDocument();
    expect(screen.getByText("No downloads yet.")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Clear history" }),
    ).not.toBeInTheDocument();
  });

  it("shows an empty-state icon hidden from assistive tech above its text", async () => {
    await mount([]);
    const empty = screen.getByText("No downloads yet.").parentElement;
    expect(empty).toHaveTextContent(
      "No downloads yet.Paste a link and press Download. Jobs show up here.",
    );
    const icon = empty?.querySelector("svg");
    expect(icon).not.toBeNull();
    expect(icon).toHaveAttribute("aria-hidden", "true");
    expect(icon).toHaveClass("size-10", "text-muted-foreground");
  });

  it("counts running and queued jobs under the heading", async () => {
    await mount([running, queued]);
    expect(await screen.findByText("1 running · 1 queued")).toBeVisible();
  });

  it("shows a running job's progress with speed, time left and aria-valuetext", async () => {
    await mount([running]);
    const c = await screen.findByRole("article", { name: /big-buck-bunny/ });
    expect(within(c).getAllByText("Downloading")).toHaveLength(2);
    const bar = within(c).getByRole("progressbar", {
      name: "Download progress",
    });
    expect(bar).toHaveAttribute("aria-valuenow", "62");
    expect(bar).toHaveAttribute("aria-valuetext", "62%, about 30 seconds left");
    expect(within(c).getByText("62% · 8.4 MB/s · 30s left")).toBeVisible();
    expect(within(c).getByText("Video · 1080p MP4")).toBeVisible();
  });

  it("follows progress events", async () => {
    const { es } = await mount([running]);
    await act(async () => {
      es?.emit("progress", { ...running.progress, percent: 80, eta: 5 });
    });
    expect(screen.getByRole("progressbar")).toHaveAttribute(
      "aria-valuetext",
      "80%, about 5 seconds left",
    );
  });

  it("re-renders only the card whose job a progress event changed", async () => {
    const other = job({ ...running, id: "other", url: "https://a.test/b" });
    const { es } = await mount([running, other, queued]);
    await screen.findByRole("article", { name: /big-buck-bunny/ });
    cardRenders.clear();
    await act(async () => {
      es?.emit("progress", { ...running.progress, percent: 70 });
    });
    expect(Object.fromEntries(cardRenders)).toEqual({ run: 1 });
  });

  it("cancels a running job", async () => {
    const { requests } = await mount([running]);
    const c = await screen.findByRole("article", { name: /big-buck-bunny/ });
    await act(async () => {
      fireEvent.click(within(c).getByRole("button", { name: "Cancel" }));
    });
    expect(requests.to("POST", "/api/jobs/run/cancel")).toHaveLength(1);
    expect(requests.methods()).toEqual(["GET", "POST"]);
    expect(within(c).getByText("Cancelled")).toBeVisible();
  });

  it("shows a queued job waiting, with Cancel", async () => {
    await mount([queued]);
    const c = await screen.findByRole("article", { name: /vimeo/ });
    expect(within(c).getByText("Queued")).toBeVisible();
    expect(within(c).getByText(/waiting for a slot/)).toBeVisible();
    expect(within(c).getByRole("button", { name: "Cancel" })).toBeVisible();
  });

  it("shows a finished job's name, saved path and download link", async () => {
    await mount([done]);
    const c = await screen.findByRole("article", { name: "Rainy Window [x7]" });
    expect(within(c).getByText("Done")).toBeVisible();
    expect(
      within(c).getByText("/media/music/Rainy Window [x7].mp3"),
    ).toBeVisible();
    expect(within(c).getByText("Audio · MP3 · 61.2 MB")).toBeVisible();
    const link = within(c).getByRole("link", {
      name: /^Download Rainy Window \[x7\].mp3/,
    });
    expect(link).toHaveAttribute("href", "/api/jobs/done/files/file-9");
  });

  it("shows yt-dlp's error verbatim with Retry and Remove", async () => {
    const { requests } = await mount([failed]);
    const c = await screen.findByRole("article", { name: /private-clip/ });
    expect(within(c).getByText("Failed")).toBeVisible();
    expect(within(c).getByText(ytdlpError).tagName).toBe("PRE");

    await act(async () => {
      fireEvent.click(within(c).getByRole("button", { name: "Retry" }));
    });
    const [post] = requests.to("POST", "/api/jobs");
    expect(await post?.json()).toEqual({
      url: failed.url,
      options: failed.options,
    });

    await act(async () => {
      fireEvent.click(within(c).getByRole("button", { name: "Remove" }));
    });
    expect(requests.to("DELETE", "/api/jobs/fail")).toHaveLength(1);
    expect(requests.methods()).toEqual(["GET", "POST", "DELETE"]);
    await waitFor(() =>
      expect(
        screen.queryByRole("article", { name: /private-clip/ }),
      ).not.toBeInTheDocument(),
    );
  });

  it("translates a server failure by code, but keeps yt-dlp's own text", async () => {
    await act(() => activate("en-XA"));
    await mount([
      failed,
      {
        ...failed,
        id: "late",
        url: "https://example.com/watch/slow-clip",
        error: "The download timed out.",
        errorCode: "timeout",
        errorMessage: {
          code: "timed_out",
          params: {},
          detail: "The download timed out.",
        },
      },
    ]);
    const own = await screen.findByRole("article", { name: /private-clip/ });
    expect(within(own).getByText(ytdlpError).tagName).toBe("PRE");
    const late = screen.getByRole("article", { name: /slow-clip/ });
    const shown = late.querySelector("pre")?.textContent ?? "";
    expect(shown).not.toBe("");
    expect(shown).not.toBe("The download timed out.");
  });

  it("tells the user to load cookies when Retry needs them", async () => {
    const { requests } = await mount([
      { ...failed, options: { useCookies: true } },
    ]);
    const c = await screen.findByRole("article", { name: /private-clip/ });
    await act(async () => {
      fireEvent.click(within(c).getByRole("button", { name: "Retry" }));
    });
    expect(requests.methods()).toEqual(["GET"]);
    expect(
      await screen.findByText(
        "Load your cookies in Advanced options, Sign-in, then retry.",
      ),
    ).toBeVisible();
  });

  it("lists the server's jobs first, then local records as Expired", async () => {
    await recordJob(
      job({
        id: "old",
        url: "https://example.com/sintel",
        kind: "video",
        options: { videoQuality: "720", videoContainer: "webm" },
        state: "completed",
        createdAt: "2026-12-06T12:00:00Z",
        files: [
          {
            id: "f",
            name: "Sintel trailer.webm",
            size: 1,
            savedPath: "S.webm",
            role: "main",
          },
        ],
      }),
    );
    await mount([failed]);
    const expired = await screen.findByRole("article", {
      name: "Sintel trailer",
    });
    const articles = screen.getAllByRole("article");
    expect(articles.indexOf(expired)).toBe(1);
    expect(within(expired).getByText("Expired")).toBeVisible();
    expect(within(expired).getByText("/media/video/S.webm")).toBeVisible();
    expect(
      within(expired).getByText("Video · 720p WebM · expired"),
    ).toBeVisible();
  });

  it("links a failed job's heading to its original page in a new tab", async () => {
    await mount([failed]);
    const c = await screen.findByRole("article", {
      name: "example.com/watch/private-clip",
    });
    const link = within(c).getByRole("link", {
      name: "example.com/watch/private-clip, opens on example.com",
    });
    expect(link).toHaveAttribute("href", failed.url);
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
    expect(link).toHaveAttribute("referrerpolicy", "no-referrer");
    expect(link.querySelector("svg")).toHaveAttribute("aria-hidden", "true");
    expect(link.closest("button, [role=button]")).toBeNull();
  });

  it("shows a history record's heading as plain text when its URL isn't http", async () => {
    await recordJob(
      job({
        id: "odd",
        url: "javascript:alert(1)",
        state: "completed",
        createdAt: "2026-12-06T12:00:00Z",
        files: [],
      }),
    );
    await mount([]);
    const c = await screen.findByRole("article", {
      name: "javascript:alert(1)",
    });
    expect(within(c).queryByRole("link")).not.toBeInTheDocument();
    expect(within(c).getByText("javascript:alert(1)")).toBeVisible();
  });

  it("removes an expired card through the server", async () => {
    await recordJob(
      job({ id: "old", url: "https://example.com/gone", files: [] }),
    );
    const { requests } = await mount([]);
    const c = await screen.findByRole("article", { name: /gone/ });
    await act(async () => {
      fireEvent.click(within(c).getByRole("button", { name: "Remove" }));
    });
    expect(requests.to("DELETE", "/api/jobs/old")).toHaveLength(1);
    await waitFor(() =>
      expect(
        screen.queryByRole("article", { name: /gone/ }),
      ).not.toBeInTheDocument(),
    );
  });

  it("keeps an expired card and toasts when the server refuses", async () => {
    await recordJob(
      job({ id: "old", url: "https://example.com/gone", files: [] }),
    );
    await mount([]);
    server.use(
      http.delete("*/api/jobs/:jobId", () =>
        HttpResponse.json(
          {
            type: "about:blank",
            title: "Conflict",
            status: 409,
            detail: "Only a finished job can be deleted. Cancel it first.",
          },
          { status: 409 },
        ),
      ),
    );
    const c = await screen.findByRole("article", { name: /gone/ });
    await act(async () => {
      fireEvent.click(within(c).getByRole("button", { name: "Remove" }));
    });
    expect(
      await screen.findByText(
        "Only a finished job can be deleted. Cancel it first.",
      ),
    ).toBeVisible();
    expect(screen.getByRole("article", { name: /gone/ })).toBeVisible();
    expect(await listHistory()).toHaveLength(1);
  });

  it("clears the history", async () => {
    await recordJob(
      job({ id: "old", url: "https://example.com/gone", files: [] }),
    );
    await mount([]);
    await screen.findByRole("article", { name: /gone/ });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Clear history" }));
    });
    await waitFor(() =>
      expect(screen.queryByRole("article")).not.toBeInTheDocument(),
    );
    expect(await listHistory()).toEqual([]);
  });

  it("brings the history back from the toast's Undo", async () => {
    await recordJob(
      job({ id: "old", url: "https://example.com/gone", files: [] }),
    );
    await mount([]);
    await screen.findByRole("article", { name: /gone/ });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Clear history" }));
    });
    await waitFor(() =>
      expect(screen.queryByRole("article")).not.toBeInTheDocument(),
    );
    const toasts = await screen.findAllByText("Cleared the history.");
    const newest = toasts[0]?.closest("[data-sonner-toast]");
    if (!(newest instanceof HTMLElement)) throw new Error("no toast");
    await act(async () => {
      fireEvent.click(within(newest).getByRole("button", { name: "Undo" }));
    });
    expect(await screen.findByRole("article", { name: /gone/ })).toBeVisible();
    expect((await listHistory()).map((r) => r.id)).toEqual(["old"]);
  });

  it("closes from its close button", async () => {
    const onOpenChange = vi.fn();
    await mount([], { onOpenChange });
    fireEvent.click(screen.getByRole("button", { name: "Close downloads" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("is a sheet dialog on narrow screens", async () => {
    setWide(false);
    await mount([done]);
    const dialog = screen.getByRole("dialog", { name: "Downloads" });
    expect(
      within(dialog).getByRole("heading", { level: 2, name: "Downloads" }),
    ).toBeInTheDocument();
    expect(await within(dialog).findByRole("article")).toBeInTheDocument();
  });

  it("announces state changes in a status line, not the whole list", async () => {
    const { es } = await mount([running]);
    const list = screen.getByRole("list", { name: "Downloads" });
    expect(list).not.toHaveAttribute("aria-live");
    await waitFor(() =>
      expect(within(list).getAllByRole("listitem")).toHaveLength(1),
    );
    expect(card(/big-buck-bunny/)).toBeInTheDocument();
    const status = screen.getByRole("status");
    expect(status).toHaveTextContent("");

    await act(async () => {
      es?.emit("progress", { ...running.progress, percent: 80 });
    });
    expect(status).toHaveTextContent("");

    await act(async () => {
      es?.emit("job", { ...running, state: "failed", error: ytdlpError });
    });
    expect(status).toHaveTextContent("example.com/big-buck-bunny: Failed.");
  });

  it("says the cookies may have expired when a job that used them fails", async () => {
    await mount([
      failed,
      {
        ...failed,
        id: "c",
        url: "https://example.com/members-only",
        options: { useCookies: true },
      },
    ]);
    const hint =
      "Your cookies may have expired. Export them again in Advanced options, Sign-in.";
    const withCookies = await screen.findByRole("article", {
      name: /members-only/,
    });
    expect(within(withCookies).getByText(hint)).toBeVisible();
    expect(within(card(/private-clip/)).queryByText(hint)).toBeNull();
  });
});

describe("DownloadsPanel width", () => {
  const widthKey = "yt-dlparr:panel-width";
  const defaultWidth = 380;

  function setViewportWidth(width: number) {
    vi.stubGlobal("innerWidth", width);
    window.dispatchEvent(new Event("resize"));
  }

  function handle() {
    return screen.getByRole("separator", { name: "Resize downloads panel" });
  }

  function panelWidth() {
    return screen.getByRole("complementary", { name: "Downloads" }).style.width;
  }

  function press(key: string, shiftKey = false) {
    fireEvent.keyDown(handle(), { key, shiftKey });
  }

  beforeEach(() => {
    localStorage.clear();
    setViewportWidth(1280);
  });

  it("starts at the default width, with a labelled vertical separator", async () => {
    await mount([]);
    const h = handle();
    expect(h).toHaveAttribute("aria-orientation", "vertical");
    expect(h).toHaveAttribute("aria-valuemin", "320");
    expect(h).toHaveAttribute("aria-valuemax", "720");
    expect(h).toHaveAttribute("aria-valuenow", String(defaultWidth));
    expect(h).toHaveAttribute("tabindex", "0");
    expect(panelWidth()).toBe(`${defaultWidth}px`);
  });

  it("resizes from the keyboard by 16 px, 64 px with Shift, and clamps", async () => {
    await mount([]);
    press("ArrowLeft");
    expect(handle()).toHaveAttribute("aria-valuenow", "396");
    press("ArrowLeft", true);
    expect(handle()).toHaveAttribute("aria-valuenow", "460");
    press("ArrowRight");
    expect(handle()).toHaveAttribute("aria-valuenow", "444");
    expect(panelWidth()).toBe("444px");
    press("Home");
    expect(handle()).toHaveAttribute("aria-valuenow", "720");
    press("ArrowLeft", true);
    expect(handle()).toHaveAttribute("aria-valuenow", "720");
    press("End");
    expect(handle()).toHaveAttribute("aria-valuenow", "320");
    press("ArrowRight");
    expect(handle()).toHaveAttribute("aria-valuenow", "320");
  });

  it("mirrors the arrow keys and the drag right to left", async () => {
    await act(() => activate("ar-XB"));
    await mount([]);
    const h = screen.getByRole("separator");
    const key = (k: string, shiftKey = false) =>
      fireEvent.keyDown(h, { key: k, shiftKey });
    key("ArrowRight");
    expect(h).toHaveAttribute("aria-valuenow", "396");
    key("ArrowLeft", true);
    expect(h).toHaveAttribute("aria-valuenow", "332");
    fireEvent.pointerDown(h, { pointerId: 1, clientX: 300, button: 0 });
    fireEvent.pointerMove(h, { pointerId: 1, clientX: 400 });
    fireEvent.pointerUp(h, { pointerId: 1, clientX: 400 });
    expect(h).toHaveAttribute("aria-valuenow", "432");
  });

  it("caps the width at 60% of a narrower window", async () => {
    setViewportWidth(1024);
    await mount([]);
    expect(handle()).toHaveAttribute("aria-valuemax", "614");
    press("Home");
    expect(panelWidth()).toBe("614px");
  });

  it("keeps the width across remounts", async () => {
    await mount([]);
    press("ArrowLeft", true);
    expect(localStorage.getItem(widthKey)).toBe("444");
    cleanup();
    await mount([]);
    expect(handle()).toHaveAttribute("aria-valuenow", "444");
  });

  it.each(["not a number", "100", "9999", '"500"', "null"])(
    "falls back to the default for the stored value %s",
    async (stored) => {
      localStorage.setItem(widthKey, stored);
      await mount([]);
      expect(handle()).toHaveAttribute("aria-valuenow", String(defaultWidth));
    },
  );

  it("re-clamps the stored width when the window shrinks", async () => {
    localStorage.setItem(widthKey, "700");
    await mount([]);
    expect(handle()).toHaveAttribute("aria-valuenow", "700");
    await act(async () => {
      setViewportWidth(1100);
    });
    expect(handle()).toHaveAttribute("aria-valuemax", "660");
    expect(handle()).toHaveAttribute("aria-valuenow", "660");
    expect(panelWidth()).toBe("660px");
    await act(async () => {
      setViewportWidth(1280);
    });
    expect(handle()).toHaveAttribute("aria-valuenow", "700");
  });

  it("resets to the default on double-click", async () => {
    localStorage.setItem(widthKey, "600");
    await mount([]);
    fireEvent.doubleClick(handle());
    expect(handle()).toHaveAttribute("aria-valuenow", String(defaultWidth));
    expect(localStorage.getItem(widthKey)).toBe(String(defaultWidth));
  });

  it("drags with pointer capture, saves on release, and re-renders no card", async () => {
    await mount([running, queued]);
    await screen.findAllByRole("article");
    cardRenders.clear();
    const h = handle();
    const capture = vi.spyOn(h, "setPointerCapture");
    fireEvent.pointerDown(h, { pointerId: 1, clientX: 900, button: 0 });
    expect(capture).toHaveBeenCalledWith(1);
    expect(document.body.style.cursor).toBe("col-resize");
    expect(document.body.style.userSelect).toBe("none");
    for (let x = 899; x >= 800; x--) {
      fireEvent.pointerMove(h, { pointerId: 1, clientX: x });
    }
    expect(panelWidth()).toBe("480px");
    expect(h).toHaveAttribute("aria-valuenow", "480");
    expect(localStorage.getItem(widthKey)).toBeNull();
    fireEvent.pointerUp(h, { pointerId: 1, clientX: 800 });
    expect(localStorage.getItem(widthKey)).toBe("480");
    expect(document.body.style.cursor).toBe("");
    expect(document.body.style.userSelect).toBe("");
    expect(Object.fromEntries(cardRenders)).toEqual({});
  });

  it("leaves the narrow Sheet at full width, whatever is stored", async () => {
    localStorage.setItem(widthKey, "600");
    setWide(false);
    await mount([]);
    const dialog = screen.getByRole("dialog", { name: "Downloads" });
    expect(dialog.style.width).toBe("");
    expect(screen.queryByRole("separator")).not.toBeInTheDocument();
  });
});

describe("download steps", () => {
  const at = (patch: Partial<Progress>): Job => ({
    ...running,
    phase: patch.phase ?? "postprocessing",
    progress: {
      ...(running.progress as Progress),
      phase: "postprocessing",
      ...patch,
    },
  });

  it("shows a measured step with a determinate bar and the finished steps", async () => {
    await mount([
      at({
        step: "merge",
        stepPercent: 37.4,
        doneSteps: ["download-video", "download-audio"],
        doneBytes: 7_000_000_000,
      }),
    ]);
    const c = card(/big-buck-bunny/);
    expect(within(c).getByText("Processing")).toBeVisible();
    expect(within(c).getByText("Merging video and audio")).toBeVisible();
    const bar = within(c).getByRole("progressbar", {
      name: "Merging video and audio",
    });
    expect(bar).toHaveAttribute("aria-valuenow", "37.4");
    expect(bar).toHaveAttribute("aria-valuetext", "37%");
    expect(within(c).getByText("37%")).toBeVisible();
    expect(within(c).getByText("Downloaded 7 GB")).toBeVisible();
  });

  it("shows a step it can't measure with an indeterminate bar that stops for reduced motion", async () => {
    await mount([
      at({
        step: "extract-audio",
        stepPercent: null,
        doneSteps: ["download-audio"],
        doneBytes: 3_100_000,
      }),
    ]);
    const c = card(/big-buck-bunny/);
    expect(within(c).getByText("Extracting audio")).toBeVisible();
    const bar = within(c).getByRole("progressbar", {
      name: "Extracting audio",
    });
    expect(bar).toHaveAttribute("data-state", "indeterminate");
    expect(bar).not.toHaveAttribute("aria-valuenow");
    expect(bar).not.toHaveAttribute("aria-valuetext");
    const indicator = bar.firstElementChild;
    expect(indicator).toHaveClass("animate-indeterminate");
    expect(indicator).toHaveClass("motion-reduce:animate-none");
    expect(within(c).getByText("Downloaded 3.1 MB")).toBeVisible();
  });

  it("collapses every finished step into one muted line", async () => {
    await mount([
      at({
        phase: "saving",
        step: "save",
        stepPercent: null,
        doneSteps: [
          "download-video",
          "download-audio",
          "merge",
          "embed-metadata",
          "embed-thumbnail",
        ],
        doneBytes: 7_000_000_000,
      }),
    ]);
    const c = card(/big-buck-bunny/);
    expect(within(c).getByText("Saving")).toBeVisible();
    expect(within(c).getByText("Saving to server")).toBeVisible();
    expect(
      within(c).getByText(
        "Downloaded 7 GB · merged · metadata embedded · thumbnail embedded",
      ),
    ).toHaveClass("text-muted-foreground");
  });

  it("shows yt-dlp's retry in the step line until the next progress line", async () => {
    const { es } = await mount([
      at({
        phase: "downloading",
        step: "download-video",
        stepPercent: 62,
        retry: { attempt: 2, max: 3 },
      }),
    ]);
    const c = card(/big-buck-bunny/);
    expect(
      within(c).getByText("Downloading video · Retrying (2/3)"),
    ).toBeVisible();
    expect(
      within(c).getByRole("progressbar", { name: "Download progress" }),
    ).toBeVisible();

    await act(async () => {
      es?.emit("progress", {
        ...running.progress,
        step: "download-video",
        retry: null,
      });
    });
    expect(within(c).getByText("Downloading video")).toBeVisible();
    expect(within(c).queryByText(/Retrying/)).not.toBeInTheDocument();
  });

  it("announces step changes politely, never percentages", async () => {
    const { es } = await mount([running]);
    const status = await screen.findByRole("status");
    await waitFor(() => expect(card(/big-buck-bunny/)).toBeInTheDocument());

    await act(async () => {
      es?.emit("progress", {
        ...running.progress,
        step: "download",
        percent: 90,
      });
    });
    expect(status).toHaveTextContent("");

    await act(async () => {
      es?.emit("progress", {
        ...running.progress,
        phase: "postprocessing",
        step: "merge",
        stepPercent: 10,
      });
    });
    expect(status).toHaveTextContent(
      "example.com/big-buck-bunny: Merging video and audio.",
    );

    await act(async () => {
      es?.emit("progress", {
        ...running.progress,
        phase: "postprocessing",
        step: "merge",
        stepPercent: 60,
      });
    });
    expect(status).toHaveTextContent(
      "example.com/big-buck-bunny: Merging video and audio.",
    );
    expect(status.textContent).not.toMatch(/\d+%/);
  });
});
