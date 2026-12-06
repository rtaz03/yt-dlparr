import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createJob,
  fileUrl,
  getInfo,
  getJob,
  type Info,
  type Job,
  NetworkError,
  type Options,
  ProblemError,
} from "./client.ts";

// A completed audio job shaped like the design's Job example, with every
// Options field present.
const sampleJob = {
  id: "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3b",
  url: "https://www.youtube.com/watch?v=almHxrDJeuE",
  kind: "audio",
  options: {
    audioOnly: true,
    videoQuality: "best",
    videoContainer: "mp4",
    audioFormat: "mp3",
    embedThumbnail: true,
    embedMetadata: true,
    embedChapters: true,
    subtitles: false,
    subtitleLangs: "en",
    sponsorblockMode: "off",
    sponsorblockCategories: ["sponsor", "selfpromo"],
    useCookies: false,
    saveToServer: true,
    downloadToBrowser: true,
  },
  state: "completed",
  phase: null,
  progress: null,
  error: null,
  errorCode: null,
  createdAt: "2026-12-06T10:00:00Z",
  startedAt: "2026-12-06T10:00:01Z",
  finishedAt: "2026-12-06T10:00:09Z",
  expiresAt: "2026-12-07T10:00:09Z",
  files: [
    {
      id: "f1",
      name: "Title [id].mp3",
      size: 5242880,
      savedPath: "Artist/Title [id].mp3",
    },
  ],
} satisfies Job;

const runningJob = {
  ...sampleJob,
  state: "running",
  phase: "downloading",
  progress: {
    jobId: sampleJob.id,
    phase: "downloading",
    percent: 42.1,
    downloadedBytes: 1048576,
    totalBytes: 2490368,
    speed: 524288,
    eta: 3,
    pass: 1,
  },
  finishedAt: null,
  expiresAt: null,
  files: [],
} satisfies Job;

function jsonResponse(
  status: number,
  body: unknown,
  contentType = "application/json",
): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": contentType },
  });
}

function problemResponse(status: number, body: object): Response {
  return jsonResponse(status, body, "application/problem+json");
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("types", () => {
  it("round-trips a sample job from the design", () => {
    for (const job of [sampleJob, runningJob]) {
      const parsed: Job = JSON.parse(JSON.stringify(job));
      expect(parsed).toEqual(job);
    }
  });

  it("allows every option to be omitted", () => {
    const empty: Options = {};
    const minimal: Options = { audioOnly: true };
    expect(JSON.parse(JSON.stringify(minimal))).toEqual({ audioOnly: true });
    expect(empty).toEqual({});
  });
});

describe("createJob", () => {
  it("posts the url and options as JSON and returns the job", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(201, runningJob));
    vi.stubGlobal("fetch", fetchMock);

    const job = await createJob({
      url: "https://example.com/v",
      options: { audioOnly: true },
    });

    expect(job).toEqual(runningJob);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(path).toBe("/api/jobs");
    expect(init.method).toBe("POST");
    expect(new Headers(init.headers).get("Content-Type")).toBe(
      "application/json",
    );
    expect(JSON.parse(init.body as string)).toEqual({
      url: "https://example.com/v",
      options: { audioOnly: true },
    });
  });

  it("throws a ProblemError carrying the detail and field errors on 400", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        problemResponse(400, {
          type: "about:blank",
          title: "Bad Request",
          status: 400,
          detail: "Some fields are invalid.",
          fields: { url: "Enter an http or https URL." },
        }),
      ),
    );

    const err = await createJob({ url: "nope", options: {} }).catch(
      (e: unknown) => e,
    );
    expect(err).toBeInstanceOf(ProblemError);
    expect(err).toMatchObject({
      status: 400,
      title: "Bad Request",
      detail: "Some fields are invalid.",
      message: "Some fields are invalid.",
      fields: { url: "Enter an http or https URL." },
    });
  });

  it("falls back to the status when the body is not JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("<html>oops</html>", {
          status: 502,
          statusText: "Bad Gateway",
          headers: { "Content-Type": "text/html" },
        }),
      ),
    );
    const err = await createJob({ url: "https://x.test", options: {} }).catch(
      (e: unknown) => e,
    );
    expect(err).toBeInstanceOf(ProblemError);
    expect(err).toMatchObject({ status: 502, fields: {} });
    expect((err as ProblemError).message).toContain("502");
    expect((err as ProblemError).message).not.toContain("oops");
  });

  it("falls back to the status when a JSON body is malformed", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("{not json", {
          status: 500,
          headers: { "Content-Type": "application/problem+json" },
        }),
      ),
    );
    await expect(
      createJob({ url: "https://x.test", options: {} }),
    ).rejects.toMatchObject({ status: 500, fields: {} });
  });
});

describe("network failures", () => {
  it("turns a fetch TypeError into a plain message", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockRejectedValue(new TypeError("Failed to fetch")),
    );
    const err = await getJob("x").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(NetworkError);
    expect((err as Error).message).toBe(
      "Can't reach the server. Check it's running.",
    );
  });

  it("turns a body read that fails mid-stream into the same message", async () => {
    const res = jsonResponse(200, sampleJob);
    vi.spyOn(res, "text").mockRejectedValue(new TypeError("network error"));
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(res));
    await expect(getJob("x")).rejects.toBeInstanceOf(NetworkError);
  });

  it("passes an abort through unchanged", async () => {
    const abort = new DOMException("aborted", "AbortError");
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(abort));
    await expect(getJob("x")).rejects.toBe(abort);
  });
});

describe("getJob", () => {
  it("fetches one job by id, encoding it", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(200, sampleJob));
    vi.stubGlobal("fetch", fetchMock);

    expect(await getJob("a b")).toEqual(sampleJob);
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/jobs/a%20b");
  });

  it("throws a ProblemError on 404", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        problemResponse(404, {
          type: "about:blank",
          title: "Not Found",
          status: 404,
          detail: "Job not found.",
        }),
      ),
    );
    await expect(getJob("x")).rejects.toMatchObject({
      status: 404,
      message: "Job not found.",
      fields: {},
    });
  });
});

describe("getInfo", () => {
  it("returns capabilities and versions", async () => {
    const info = {
      version: "0.1.0",
      commit: "abc1234",
      goVersion: "go1.27.4",
      tools: { ytDlp: "2026.12.06", ffmpeg: "9.1", deno: "2.9.8" },
      saveFolders: { video: null, audio: "/audio" },
      limits: { maxFilesize: null, maxQueued: 100 },
    } satisfies Info;
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(200, info));
    vi.stubGlobal("fetch", fetchMock);
    expect(await getInfo()).toEqual(info);
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/info");
  });
});

describe("fileUrl", () => {
  it("builds the file endpoint path, encoding the ids", () => {
    expect(fileUrl("j1", "f1")).toBe("/api/jobs/j1/files/f1");
    expect(fileUrl("j 1", "f/1")).toBe("/api/jobs/j%201/files/f%2F1");
  });
});
