import "fake-indexeddb/auto";
import { faker } from "@faker-js/faker";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Job } from "@/api/client.ts";
import { getListJobsMockHandler } from "@/api/gen/jobs/jobs.msw.ts";
import { clearHistory, listHistory, recordJob } from "@/lib/history.ts";
import { JobsProvider } from "@/lib/jobs-context.tsx";
import { FakeEventSource, job, trackRequests } from "@/test-fakes.ts";
import { act, render, screen, waitFor, within } from "@/test-render.tsx";
import { server } from "@/test-server.ts";
import { DownloadsPanel } from "./downloads-panel.tsx";

const running = job({
  id: "run",
  url: "https://www.youtube.com/watch?v=aqz-KE-bpKQ",
  kind: "video",
  options: { videoQuality: "1080" },
  state: "running",
  phase: "downloading",
  progress: null,
  error: null,
  errorCode: null,
  errorMessage: null,
  createdAt: "2026-12-06T10:05:00Z",
  files: [],
});

const done = job({
  id: "done",
  url: "https://vimeo.com/1084537",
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
      id: "file-1",
      name: "Rainy Window [x7].mp3",
      size: 1000,
      savedPath: null,
      role: "main",
    },
  ],
});

async function mount(serverJobs: Job[]) {
  server.use(getListJobsMockHandler(serverJobs));
  const requests = trackRequests();
  render(
    <JobsProvider loadCookies={async () => undefined} startDownload={vi.fn()}>
      <DownloadsPanel
        id="downloads"
        open
        onOpenChange={vi.fn()}
        saveFolders={{ video: null, audio: null }}
      />
    </JobsProvider>,
  );
  const es = FakeEventSource.instances.at(-1);
  await act(async () => {
    es?.open();
  });
  await waitFor(() => expect(requests.to("GET", "/api/jobs")).toHaveLength(1));
  return es;
}

beforeEach(async () => {
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  vi.stubGlobal(
    "matchMedia",
    vi.fn((query: string) => ({
      matches: true,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    })),
  );
  await clearHistory();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("job card badges", () => {
  it.each([
    ["Done", "secondary", done],
    [
      "Failed",
      "destructive",
      { ...done, state: "failed", error: "x", files: [] },
    ],
    ["Cancelled", "secondary", { ...done, state: "cancelled", files: [] }],
  ] as const)("shows %s as a %s badge", async (label, variant, j) => {
    await mount([j as Job]);
    const badge = await screen.findByText(label);
    expect(badge).toHaveAttribute("data-slot", "badge");
    expect(badge).toHaveAttribute("data-variant", variant);
  });
});

describe("job card metadata", () => {
  it("shows the URL until meta arrives, then the title and source", async () => {
    const es = await mount([running]);
    const before = await screen.findByRole("article", {
      name: "www.youtube.com/watch?v=aqz-KE-bpKQ",
    });
    expect(within(before).getByText("Video · 1080p MP4")).toBeVisible();

    const title = faker.lorem.sentence();
    const uploader = faker.person.fullName();
    await act(async () => {
      es?.emit("job", {
        ...running,
        meta: { title, uploader, site: "YouTube", durationSeconds: 754 },
      });
    });
    const after = screen.getByRole("article", { name: title });
    expect(
      within(after).getByText(`YouTube · ${uploader} · 12:34`),
    ).toBeVisible();
    expect(within(after).getByText("Video · 1080p MP4")).toBeVisible();
  });

  it("isolates the source line from the surrounding text direction", async () => {
    await mount([
      {
        ...running,
        meta: { title: "Talk", uploader: "Someone", site: "Site" },
      },
    ]);
    const c = await screen.findByRole("article", { name: "Talk" });
    const line = within(c).getByText("Site · Someone");
    expect(line.tagName).toBe("BDI");
  });

  it("uses h:mm:ss past an hour and drops missing parts", async () => {
    await mount([
      { ...running, meta: { title: "Long talk", durationSeconds: 3723 } },
    ]);
    const c = await screen.findByRole("article", { name: "Long talk" });
    expect(within(c).getByText("1:02:03")).toBeVisible();
  });

  it("titles a finished job from meta, and still downloads the file", async () => {
    await mount([{ ...done, meta: { title: "Rain on a window" } }]);
    const c = await screen.findByRole("article", { name: "Rain on a window" });
    expect(
      within(c).getByRole("link", {
        name: /^Download Rainy Window \[x7\].mp3/,
      }),
    ).toBeVisible();
    expect(within(c).queryByText("Rainy Window [x7]")).not.toBeInTheDocument();
  });

  it("keeps the file name as the title without meta", async () => {
    await mount([done]);
    expect(
      await screen.findByRole("article", { name: "Rainy Window [x7]" }),
    ).toBeVisible();
  });

  it("shows the item's own title, from its playlist, without a count", async () => {
    const playlistTitle = faker.music.album();
    await mount([
      {
        ...running,
        meta: {
          title: "Track one",
          site: "Bandcamp",
          playlistTitle,
          playlistCount: 12,
        },
      },
    ]);
    const c = await screen.findByRole("article", { name: "Track one" });
    expect(
      within(c).getByText(`Bandcamp · from ${playlistTitle}`),
    ).toBeVisible();
    expect(within(c).queryByText(/items?\b/)).not.toBeInTheDocument();
  });

  it("clamps a long title to two lines but keeps all of it", async () => {
    const title = faker.string.alpha({ length: 300 });
    await mount([{ ...running, meta: { title } }]);
    const c = await screen.findByRole("article", { name: title });
    expect(within(c).getByText(title)).toHaveClass("line-clamp-2");
    expect(within(c).getByText(title).closest("[title]")).toHaveAttribute(
      "title",
      title,
    );
  });

  it("keeps the external-link icon outside the clamped title, so it is never cut off", async () => {
    const title = faker.string.alpha({ length: 300 });
    await mount([{ ...running, meta: { title, site: "YouTube" } }]);
    const c = await screen.findByRole("article", { name: title });
    const link = within(c).getByRole("link", {
      name: `${title}, opens on YouTube`,
    });
    const icon = link.querySelector("svg");
    expect(icon).not.toBeNull();
    expect(icon?.closest(".line-clamp-2")).toBeNull();
    expect(within(c).getByText(title)).toHaveClass("line-clamp-2");
  });

  it("links the meta title to its page, named after the site", async () => {
    await mount([{ ...running, meta: { title: "Clip", site: "YouTube" } }]);
    const c = await screen.findByRole("article", { name: "Clip" });
    expect(
      within(c).getByRole("link", { name: "Clip, opens on YouTube" }),
    ).toHaveAttribute("href", running.url);
  });

  it("keeps the title in history, so an expired job keeps it after a reload", async () => {
    const title = faker.lorem.sentence();
    await recordJob({ ...done, meta: { title, site: "Vimeo" } });
    await mount([]);
    const c = await screen.findByRole("article", { name: title });
    expect(within(c).getByText("Expired")).toBeVisible();
    expect(within(c).getByText("Vimeo")).toBeVisible();
  });

  it("records meta from a job event in this browser's history", async () => {
    await recordJob(running);
    const es = await mount([running]);
    await act(async () => {
      es?.emit("job", { ...running, meta: { title: "Now named" } });
    });
    await waitFor(async () => {
      const [r] = await listHistory();
      expect(r?.meta).toEqual({ title: "Now named" });
    });
  });
});
