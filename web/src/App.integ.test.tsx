import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "./App.tsx";
import type { Info, Job } from "./api/client.ts";
import { jsonResponse, sampleJob } from "./test-fakes.ts";

const info: Info = {
  version: "0.1.0",
  commit: "abc1234",
  goVersion: "go1.26.0",
  tools: { ytDlp: "2026.12.06", ffmpeg: "8.0", deno: "2.6.0" },
  saveFolders: { video: "/media/video", audio: "/media/music" },
  limits: { maxFilesize: null, maxQueued: 100 },
};

function isInfo(path: string): boolean {
  return path === "/api/info";
}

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

// Mocks fetch: /api/info answers with `info`, the POST answers with
// `created`, then each job GET answers with the next entry of `polls` (the
// last one repeats).
function mockApi(created: Response, polls: Job[] = []) {
  let i = 0;
  const fetchMock = vi.fn((path: string, init?: RequestInit) => {
    if (isInfo(path)) {
      return Promise.resolve(jsonResponse(200, info));
    }
    if (init?.method === "POST") {
      return Promise.resolve(created);
    }
    const next = polls[Math.min(i, polls.length - 1)];
    i++;
    return Promise.resolve(jsonResponse(200, next));
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function postCalls(fetchMock: ReturnType<typeof mockApi>) {
  return fetchMock.mock.calls.filter(([, init]) => init?.method === "POST");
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

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("App shell", () => {
  it("shows the yt-dlparr and yt-dlp versions from /api/info", async () => {
    mockApi(jsonResponse(201, sampleJob));
    render(<App />);
    const header = screen.getByRole("banner");
    await tick(0);
    expect(header).toHaveTextContent("v0.1.0 · yt-dlp 2026.12.06");
  });

  it("names the Downloads button with no count when nothing is active", async () => {
    mockApi(jsonResponse(201, sampleJob));
    render(<App />);
    await tick(0);
    expect(screen.getByRole("button", { name: "Downloads" })).toHaveAttribute(
      "aria-expanded",
      "false",
    );
  });

  it("opens the Downloads panel with its level-2 heading", async () => {
    mockApi(jsonResponse(201, sampleJob));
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
    mockApi(jsonResponse(201, sampleJob));
    render(<App />);
    await tick(0);
    const button = screen.getByRole("button", { name: "Downloads" });
    await act(async () => {
      fireEvent.click(button);
    });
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
    vi.stubGlobal(
      "fetch",
      vi.fn(() => Promise.reject(new TypeError("Failed to fetch"))),
    );
    render(<App />);
    await tick(0);
    expect(
      screen.getByRole("heading", { level: 1, name: "yt-dlparr" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("banner")).not.toHaveTextContent("yt-dlp ");
  });
});

// The form's own behaviour is tested in
// components/form/download-form.integ.test.tsx, and the jobs it creates in the
// Downloads panel's tests; these check the form is wired to the API.
describe("App", () => {
  it("renders the app name as the level-1 heading", () => {
    render(<App />);
    expect(
      screen.getByRole("heading", { level: 1, name: "yt-dlparr" }),
    ).toBeInTheDocument();
  });

  it("posts the form's request as JSON, with the save folders from /api/info", async () => {
    const fetchMock = mockApi(jsonResponse(201, sampleJob), [sampleJob]);
    render(<App />);
    await tick(0);
    await submit("https://example.com/watch?v=1");

    const post = postCalls(fetchMock)[0];
    expect(post).toBeDefined();
    const [path, init] = post as [string, RequestInit];
    expect(path).toBe("/api/jobs");
    expect(new Headers(init.headers).get("Content-Type")).toBe(
      "application/json",
    );
    expect(JSON.parse(init.body as string)).toMatchObject({
      url: "https://example.com/watch?v=1",
      options: {
        audioOnly: false,
        saveToServer: true,
        downloadToBrowser: true,
      },
    });
  });

  it("shows the server's url field error with aria-invalid and aria-describedby", async () => {
    const fetchMock = mockApi(
      jsonResponse(400, {
        type: "about:blank",
        title: "Bad Request",
        status: 400,
        detail: "Some fields are invalid.",
        fields: { url: playlistError },
      }),
    );
    render(<App />);
    await submit(playlistURL);

    expect(postCalls(fetchMock)).toHaveLength(1);
    expectURLError(playlistError);
    expect(document.activeElement).toBe(screen.getByLabelText("Video URL"));
  });
});
