import "fake-indexeddb/auto";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Job } from "@/api/client.ts";
import { getListJobsMockHandler } from "@/api/gen/jobs/jobs.msw.ts";
import { clearHistory } from "@/lib/history.ts";
import { JobsProvider } from "@/lib/jobs-context.tsx";
import { FakeEventSource, job, trackRequests } from "@/test-fakes.ts";
import { server } from "@/test-server.ts";
import { DownloadsPanel } from "./downloads-panel.tsx";

const mainFile = {
  id: "file-main",
  name: "Clip [abc].mkv",
  size: 2_500_000,
  savedPath: null,
  role: "main",
} as const;
const nfoFile = {
  id: "file-nfo",
  name: "Clip [abc].nfo",
  size: 1200,
  savedPath: null,
  role: "nfo",
} as const;

function doneJob(patch: Partial<Job> = {}): Job {
  return job({
    id: "j1",
    url: "https://vimeo.com/1084537",
    kind: "video",
    options: { downloadToBrowser: true },
    state: "completed",
    phase: null,
    progress: null,
    error: null,
    errorCode: null,
    errorMessage: null,
    createdAt: "2026-12-06T10:03:00Z",
    files: [mainFile, nfoFile],
    ...patch,
  });
}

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
}

let clicks: { href: string; download: string }[];

beforeEach(async () => {
  FakeEventSource.instances = [];
  clicks = [];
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
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    clicks.push({
      href: this.getAttribute("href") ?? "",
      download: this.getAttribute("download") ?? "",
    });
  });
  await clearHistory();
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("Download all", () => {
  it("is hidden for a job with one file", async () => {
    await mount([doneJob({ files: [mainFile] })]);
    const card = await screen.findByRole("article");
    expect(
      within(card).queryByRole("button", { name: /^Download all/ }),
    ).not.toBeInTheDocument();
    expect(within(card).queryByText(/^Files/)).not.toBeInTheDocument();
  });

  it("names the job and file count, and warns about the browser prompt", async () => {
    await mount([doneJob()]);
    const card = await screen.findByRole("article");
    expect(
      within(card).getByRole("button", {
        name: "Download all 2 files of Clip [abc]",
      }),
    ).toBeInTheDocument();
    expect(
      within(card).getByRole("link", {
        name: "Download Clip [abc].mkv from Clip [abc]",
      }),
    ).toBeInTheDocument();
    await userEvent.click(within(card).getByText("Files (2)"));
    expect(
      within(card).getByText(
        "Your browser may ask to allow several downloads.",
        { exact: false },
      ),
    ).toBeVisible();
  });

  it("starts every file from one click, main first", async () => {
    await mount([doneJob({ files: [nfoFile, mainFile] })]);
    const card = await screen.findByRole("article");
    await userEvent.click(
      within(card).getByRole("button", { name: /^Download all/ }),
    );
    expect(clicks).toEqual([
      { href: "/api/jobs/j1/files/file-main", download: "Clip [abc].mkv" },
      { href: "/api/jobs/j1/files/file-nfo", download: "Clip [abc].nfo" },
    ]);
  });
});

describe("per-file list", () => {
  it("is collapsed until opened, then links each file with role and size", async () => {
    await mount([doneJob()]);
    const card = await screen.findByRole("article");
    const toggle = within(card).getByText("Files (2)");
    const details = toggle.closest("details");
    expect(details).not.toHaveAttribute("open");

    await userEvent.click(toggle);
    expect(details).toHaveAttribute("open");

    const video = within(card).getByRole("link", {
      name: "Clip [abc].mkv",
    });
    expect(video).toHaveAttribute("href", "/api/jobs/j1/files/file-main");
    expect(video).toHaveAttribute("download", "Clip [abc].mkv");
    const nfo = within(card).getByRole("link", {
      name: "Clip [abc].nfo, metadata for Jellyfin",
    });
    expect(nfo).toHaveAttribute("href", "/api/jobs/j1/files/file-nfo");
    expect(nfo).toHaveAttribute("download", "Clip [abc].nfo");

    const items = within(card).getAllByRole("listitem");
    expect(items[0]).toHaveTextContent("Video");
    expect(items[0]).toHaveTextContent("2.5 MB");
    expect(items[1]).toHaveTextContent("Metadata for Jellyfin");
    expect(items[1]).toHaveTextContent("1.2 kB");
  });

  it("calls the main file Audio for an audio job", async () => {
    await mount([doneJob({ kind: "audio" })]);
    const card = await screen.findByRole("article");
    await userEvent.click(within(card).getByText("Files (2)"));
    expect(within(card).getAllByRole("listitem")[0]).toHaveTextContent("Audio");
  });

  it("explains how to keep the files together", async () => {
    await mount([doneJob()]);
    const card = await screen.findByRole("article");
    await userEvent.click(within(card).getByText("Files (2)"));
    const help =
      "Keep the files together with the same names so Jellyfin can pair them. Your browser may ask to allow several downloads.";
    expect(within(card).getByText(help)).toBeVisible();
    expect(help.split(" ").length).toBeLessThanOrEqual(25);
  });

  it("tabs from Download all through Remove to the disclosure, then to each link", async () => {
    await mount([doneJob()]);
    const card = await screen.findByRole("article");
    const user = userEvent.setup();
    await user.click(within(card).getByText("Files (2)"));
    within(card).getByRole("link", { name: "Clip [abc].mkv" });
    const first = within(card).getByRole("button", { name: /^Download all/ });
    first.focus();
    await user.tab();
    expect(within(card).getByRole("button", { name: "Remove" })).toHaveFocus();
    await user.tab();
    expect(within(card).getByText("Files (2)")).toHaveFocus();
    await user.tab();
    expect(
      within(card).getByRole("link", { name: "Clip [abc].mkv" }),
    ).toHaveFocus();
    await user.tab();
    expect(
      within(card).getByRole("link", {
        name: "Clip [abc].nfo, metadata for Jellyfin",
      }),
    ).toHaveFocus();
  });
});
