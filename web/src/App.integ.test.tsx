import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "./App.tsx";
import type { Job } from "./api/client.ts";

const baseJob: Job = {
  id: "job-1",
  url: "https://example.com/watch?v=1",
  kind: "audio",
  options: { audioOnly: true, audioFormat: "mp3" },
  state: "queued",
  phase: null,
  progress: null,
  error: null,
  errorCode: null,
  createdAt: "2026-12-06T10:00:00Z",
  startedAt: null,
  finishedAt: null,
  expiresAt: null,
  files: [],
};

const notHTTPError = "Enter a full http:// or https:// URL.";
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

// The rendered markup without what differs between renders: the typed
// value and React's generated ids.
function markup(el: HTMLElement): string {
  return el.innerHTML
    .replace(/ value="[^"]*"/g, "")
    .replace(/_r_[0-9a-z]+_/g, "id");
}

function job(patch: Partial<Job>): Job {
  return { ...baseJob, ...patch };
}

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// Mocks fetch: the POST answers with `created`, then each GET answers with
// the next entry of `polls` (the last one repeats).
function mockApi(created: Response, polls: Job[] = []) {
  let i = 0;
  const fetchMock = vi.fn((_path: string, init?: RequestInit) => {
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

function getCalls(fetchMock: ReturnType<typeof mockApi>) {
  return fetchMock.mock.calls.filter(([, init]) => init?.method !== "POST");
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

describe("App", () => {
  it("renders the app name as the level-1 heading", () => {
    render(<App />);
    expect(
      screen.getByRole("heading", { level: 1, name: "yt-dlparr" }),
    ).toBeInTheDocument();
  });

  it("has a visible Video URL label tied to the input", () => {
    render(<App />);
    const input = screen.getByLabelText("Video URL");
    expect(input.tagName).toBe("INPUT");
    expect(screen.getByText("Video URL")).toBeVisible();
  });

  it("posts the url with audio-only options as JSON", async () => {
    const fetchMock = mockApi(jsonResponse(201, baseJob), [baseJob]);
    render(<App />);
    await submit("https://example.com/watch?v=1");

    const post = fetchMock.mock.calls.find(
      ([, init]) => init?.method === "POST",
    );
    expect(post).toBeDefined();
    const [path, init] = post as [string, RequestInit];
    expect(path).toBe("/api/jobs");
    expect(new Headers(init.headers).get("Content-Type")).toBe(
      "application/json",
    );
    expect(JSON.parse(init.body as string)).toEqual({
      url: "https://example.com/watch?v=1",
      options: { audioOnly: true },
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

    expect(fetchMock).toHaveBeenCalledOnce();
    expectURLError(playlistError);
  });

  it("focuses the url input when the server rejects the url", async () => {
    mockApi(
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
    expect(document.activeElement).toBe(screen.getByLabelText("Video URL"));
  });

  it("renders a server url error the same way as a local one", async () => {
    mockApi(
      jsonResponse(400, {
        type: "about:blank",
        title: "Bad Request",
        status: 400,
        detail: "Some fields are invalid.",
        fields: { url: notHTTPError },
      }),
    );
    const server = render(<App />);
    // Bypasses the local check: a URL zod accepts, refused by the server.
    await submit("https://example.com/watch?v=1");
    expectURLError(notHTTPError);
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
    const serverHTML = markup(server.container);
    server.unmount();

    const local = render(<App />);
    await submit("ftp://example.com/a.mp3");
    expect(markup(local.container)).toBe(serverHTML);
  });

  it("keeps the form-level message when a field isn't shown inline", async () => {
    mockApi(
      jsonResponse(400, {
        type: "about:blank",
        title: "Bad Request",
        status: 400,
        detail: "Some fields are invalid.",
        fields: { audioFormat: "Not supported yet." },
      }),
    );
    render(<App />);
    await submit("https://example.com/watch?v=1");
    expect(screen.getByRole("status")).toHaveTextContent(
      "Some fields are invalid.",
    );
  });

  it("keeps focus on the button and marks it busy while a job runs", async () => {
    mockApi(jsonResponse(201, baseJob), [baseJob]);
    render(<App />);
    fireEvent.change(screen.getByLabelText("Video URL"), {
      target: { value: "https://example.com/watch?v=1" },
    });
    const button = screen.getByRole("button", { name: "Download" });
    button.focus();
    await act(async () => {
      fireEvent.click(button);
    });

    expect(document.activeElement).toBe(button);
    expect(button).not.toBeDisabled();
    expect(button).toHaveAttribute("aria-disabled", "true");
    expect(button).toHaveTextContent("Downloading…");
  });

  it("ignores submits while a job runs", async () => {
    const fetchMock = mockApi(jsonResponse(201, baseJob), [baseJob]);
    render(<App />);
    await submit("https://example.com/watch?v=1");
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Downloading…" }));
    });
    const posts = fetchMock.mock.calls.filter(
      ([, init]) => init?.method === "POST",
    );
    expect(posts).toHaveLength(1);
  });

  it("says the server can't be reached when fetch fails", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => Promise.reject(new TypeError("Failed to fetch"))),
    );
    render(<App />);
    await submit("https://example.com/watch?v=1");
    const status = screen.getByRole("status");
    expect(status).toHaveTextContent(
      "Can't reach the server. Check it's running.",
    );
    expect(status).not.toHaveTextContent("Failed to fetch");
    expect(screen.getByText(/Can't reach the server/)).toHaveClass(
      "text-destructive",
    );
  });

  it.each([
    ["an ftp url", "ftp://example.com/a.mp3", notHTTPError],
    ["a url without a scheme", "www.youtube.com/watch?v=1", notHTTPError],
    ["an empty url", "", "Enter a video URL."],
    [
      "a url over 2048 characters",
      `https://example.com/${"a".repeat(2029)}`,
      "The URL is too long (at most 2048 bytes).",
    ],
  ])("refuses %s before making a request", async (_, url, message) => {
    const fetchMock = mockApi(jsonResponse(201, baseJob));
    render(<App />);
    await submit(url);

    expect(fetchMock).not.toHaveBeenCalled();
    expectURLError(message);
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
    expect(document.activeElement).toBe(screen.getByLabelText("Video URL"));
  });

  it("clears the field error on a later successful submit", async () => {
    let calls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn((_path: string, init?: RequestInit) => {
        if (init?.method === "POST" && calls++ === 0) {
          return Promise.resolve(
            jsonResponse(400, {
              type: "about:blank",
              title: "Bad Request",
              status: 400,
              detail: "Some fields are invalid.",
              fields: { url: playlistError },
            }),
          );
        }
        return Promise.resolve(jsonResponse(201, baseJob));
      }),
    );
    render(<App />);
    await submit(playlistURL);
    await submit("https://example.com/watch?v=1");
    const input = screen.getByLabelText("Video URL");
    expect(input).not.toHaveAttribute("aria-invalid", "true");
    expect(screen.queryByText(playlistError)).not.toBeInTheDocument();
  });

  it("shows the error message for other failures", async () => {
    mockApi(
      jsonResponse(429, {
        type: "about:blank",
        title: "Too Many Requests",
        status: 429,
        detail: "The queue is full.",
      }),
    );
    render(<App />);
    await submit("https://example.com/watch?v=1");
    expect(screen.getByRole("status")).toHaveTextContent("The queue is full.");
  });

  it("polls every second, shows state and phase, and stops when terminal", async () => {
    const fetchMock = mockApi(jsonResponse(201, baseJob), [
      job({ state: "running", phase: "downloading" }),
      job({ state: "running", phase: "postprocessing" }),
      job({
        state: "completed",
        files: [{ id: "f1", name: "a.mp3", size: 3, savedPath: "a.mp3" }],
      }),
    ]);
    render(<App />);
    await submit("https://example.com/watch?v=1");

    const status = screen.getByRole("status");
    expect(status).toHaveAttribute("aria-live", "polite");
    expect(status).toHaveTextContent(/queued/i);
    expect(getCalls(fetchMock)).toHaveLength(0);

    await tick();
    expect(getCalls(fetchMock)).toHaveLength(1);
    expect(getCalls(fetchMock)[0]?.[0]).toBe("/api/jobs/job-1");
    expect(status).toHaveTextContent("Running (Downloading)");

    await tick();
    expect(status).toHaveTextContent("Running (Converting)");

    await tick();
    expect(status).toHaveTextContent(/completed/i);
    expect(getCalls(fetchMock)).toHaveLength(3);

    await tick(10_000);
    expect(getCalls(fetchMock)).toHaveLength(3);
  });

  it("shows yt-dlp's error verbatim when the job fails", async () => {
    const ytdlpError =
      "ERROR: [youtube] abc: Private video. Sign in if you've been granted access";
    mockApi(jsonResponse(201, baseJob), [
      job({ state: "failed", error: ytdlpError }),
    ]);
    render(<App />);
    await submit("https://example.com/watch?v=1");
    await tick();

    expect(screen.getByRole("status")).toHaveTextContent(/failed/i);
    expect(screen.getByText("Failed")).toHaveClass("text-destructive");
    expect(screen.getByText(ytdlpError)).toHaveClass("text-destructive");
  });

  it("links to the file endpoint when the job completes", async () => {
    mockApi(jsonResponse(201, baseJob), [
      job({
        state: "completed",
        files: [
          { id: "file-9", name: "Song.mp3", size: 10, savedPath: "Song.mp3" },
        ],
      }),
    ]);
    render(<App />);
    await submit("https://example.com/watch?v=1");
    await tick();

    const link = screen.getByRole("link", { name: "Save Song.mp3" });
    expect(link).toHaveAttribute("href", "/api/jobs/job-1/files/file-9");
  });

  it("labels the saving phase", async () => {
    mockApi(jsonResponse(201, baseJob), [
      job({ state: "running", phase: "saving" }),
    ]);
    render(<App />);
    await submit("https://example.com/watch?v=1");
    await tick();
    expect(screen.getByRole("status")).toHaveTextContent("Running (Saving)");
  });

  it("stops polling on unmount", async () => {
    const fetchMock = mockApi(jsonResponse(201, baseJob), [
      job({ state: "running", phase: "downloading" }),
    ]);
    const { unmount } = render(<App />);
    await submit("https://example.com/watch?v=1");
    await tick();
    expect(getCalls(fetchMock)).toHaveLength(1);

    unmount();
    await tick(5000);
    expect(getCalls(fetchMock)).toHaveLength(1);
  });
});
