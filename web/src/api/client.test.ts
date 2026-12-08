import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";
import { loadLocale } from "@/i18n/i18n.ts";
import { notReady, problem, trackRequests } from "@/test-fakes.ts";
import { server } from "@/test-server.ts";
import {
  createJob,
  fileUrl,
  getInfo,
  getReadiness,
  type Info,
  isSignInRequired,
  type Job,
  NetworkError,
  type Options,
  ProblemError,
} from "./client.ts";
import { apiFetch } from "./fetch.ts";
import {
  getGetInfoMockHandler,
  getGetInfoResponseMock,
} from "./gen/info/info.msw.ts";
import { getCreateJobMockHandler } from "./gen/jobs/jobs.msw.ts";
import { getReadyzMockHandler } from "./gen/probes/probes.msw.ts";

const designJob = {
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
  errorMessage: null,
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
      role: "main",
    },
  ],
} satisfies Job;

const runningJob = {
  ...designJob,
  state: "running",
  phase: "downloading",
  progress: {
    jobId: designJob.id,
    phase: "downloading",
    percent: 42.1,
    downloadedBytes: 1048576,
    totalBytes: 2490368,
    speed: 524288,
    eta: 3,
    pass: 1,
    retry: null,
    step: "download",
    stepPercent: null,
    doneSteps: [],
    doneBytes: 0,
  },
  finishedAt: null,
  expiresAt: null,
  files: [],
} satisfies Job;

describe("types", () => {
  it("round-trips a sample job from the design", () => {
    for (const job of [designJob, runningJob]) {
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
    server.use(getCreateJobMockHandler(runningJob));
    const requests = trackRequests();

    const created = await createJob({
      url: "https://example.com/v",
      options: { audioOnly: true },
    });

    expect(created).toEqual(runningJob);
    expect(requests.methods()).toEqual(["POST"]);
    const [post] = requests.to("POST", "/api/jobs");
    expect(post?.headers.get("Content-Type")).toBe("application/json");
    expect(await post?.json()).toEqual({
      url: "https://example.com/v",
      options: { audioOnly: true },
    });
  });

  it("throws a ProblemError carrying the detail and field errors on 400", async () => {
    server.use(
      http.post("*/api/jobs", () =>
        problem(400, {
          title: "Bad Request",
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

  it("translates the problem and its fields by code", async () => {
    server.use(
      http.post("*/api/jobs", () =>
        problem(400, {
          title: "Bad Request",
          code: "invalid_fields",
          params: {},
          detail: "Some fields are invalid.",
          fields: { url: "The URL is too long (at most 2048 bytes)." },
          fieldMessages: {
            url: {
              code: "url_too_long",
              params: { maxBytes: 2048 },
              detail: "The URL is too long (at most 2048 bytes).",
            },
          },
        }),
      ),
    );
    await loadLocale("en-XA");
    const err = await createJob({ url: "nope", options: {} }).catch(
      (e: unknown) => e,
    );
    await loadLocale("en");
    expect(err).toBeInstanceOf(ProblemError);
    const p = err as ProblemError;
    expect(p.code).toBe("invalid_fields");
    expect(p.detail).toBe("Some fields are invalid.");
    expect(p.message).not.toBe("Some fields are invalid.");
    expect(p.fields.url).toContain("2048");
    expect(p.fields.url).not.toBe("The URL is too long (at most 2048 bytes).");
  });

  it("shows the detail for a code it doesn't know", async () => {
    server.use(
      http.post("*/api/jobs", () =>
        problem(400, {
          title: "Bad Request",
          code: "from_a_newer_server",
          params: {},
          detail: "Something new went wrong.",
        }),
      ),
    );
    const err = await createJob({ url: "nope", options: {} }).catch(
      (e: unknown) => e,
    );
    expect(err).toMatchObject({ message: "Something new went wrong." });
  });

  it("falls back to the status when the body is not JSON", async () => {
    server.use(
      http.post(
        "*/api/jobs",
        () =>
          new HttpResponse("<html>oops</html>", {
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
    server.use(
      http.post(
        "*/api/jobs",
        () =>
          new HttpResponse("{not json", {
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
  const request = { url: "https://x.test", options: {} };

  it("turns a fetch TypeError into a plain message", async () => {
    server.use(http.post("*/api/jobs", () => HttpResponse.error()));
    const err = await createJob(request).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(NetworkError);
    expect((err as Error).message).toBe(
      "Can't reach the server. Check it's running.",
    );
  });

  it("turns a body read that fails mid-stream into the same message", async () => {
    const body = new ReadableStream({
      start(controller) {
        controller.enqueue(new TextEncoder().encode('{"id":'));
        controller.error(new TypeError("network error"));
      },
    });
    server.use(
      http.post(
        "*/api/jobs",
        () =>
          new HttpResponse(body, {
            status: 200,
            headers: { "Content-Type": "application/json" },
          }),
      ),
    );
    await expect(createJob(request)).rejects.toBeInstanceOf(NetworkError);
  });

  it("passes an abort through unchanged", async () => {
    server.use(http.post("*/api/jobs", () => new Promise<never>(() => {})));
    const abort = new DOMException("aborted", "AbortError");
    const controller = new AbortController();
    const pending = apiFetch("/api/jobs", {
      method: "POST",
      signal: controller.signal,
    });
    controller.abort(abort);
    await expect(pending).rejects.toBe(abort);
  });
});

describe("getInfo", () => {
  it("returns capabilities and versions", async () => {
    const info = getGetInfoResponseMock({
      version: "0.1.0",
      commit: "abc1234",
      goVersion: "go1.27.4",
      tools: { ytDlp: "2026.12.06", ffmpeg: "9.1", deno: "2.9.8" },
      saveFolders: { video: null, audio: "/audio" },
      limits: { maxFilesize: null, maxQueued: 100 },
    }) satisfies Info;
    server.use(getGetInfoMockHandler(info));
    const requests = trackRequests();
    expect(await getInfo()).toEqual(info);
    expect(requests.to("GET", "/api/info")).toHaveLength(1);
  });
});

describe("fileUrl", () => {
  it("builds the file endpoint path, encoding the ids", () => {
    expect(fileUrl("j1", "f1")).toBe("/api/jobs/j1/files/f1");
    expect(fileUrl("j 1", "f/1")).toBe("/api/jobs/j%201/files/f%2F1");
  });
});

describe("getReadiness", () => {
  it("asks /readyz for every check and reports ready on a 200", async () => {
    server.use(
      getReadyzMockHandler(
        "[+]startup ok\n[+]shutdown ok\n[+]folders ok\n[+]job-store ok\nreadyz check passed\n",
      ),
    );
    const requests = trackRequests();
    expect(await getReadiness()).toEqual({ ready: true, failing: [] });
    const [request] = requests.to("GET", "/readyz");
    expect(new URL(request?.url ?? "").searchParams.has("verbose")).toBe(true);
  });

  it("names the failing checks from a 503, in the server's order", async () => {
    server.use(
      notReady(
        "[+]startup ok\n[-]shutdown failed: shutting down\n[+]folders ok\n[-]job-store failed: disk full\nreadyz check failed\n",
      ),
    );
    expect(await getReadiness()).toEqual({
      ready: false,
      failing: ["shutdown", "job-store"],
    });
  });

  it("reports not ready without names when the body lists none", async () => {
    server.use(
      http.get("*/readyz", () =>
        HttpResponse.text("Bad Gateway", { status: 502 }),
      ),
    );
    expect(await getReadiness()).toEqual({ ready: false, failing: [] });
  });

  it("throws a NetworkError when the server can't be reached", async () => {
    server.use(http.get("*/readyz", () => HttpResponse.error()));
    await expect(getReadiness()).rejects.toBeInstanceOf(NetworkError);
  });
});

describe("isSignInRequired", () => {
  const body = { code: "sign_in_required", params: {}, detail: "Sign in." };

  it("is true for a ProblemError with the sign_in_required code", () => {
    expect(isSignInRequired(new ProblemError(403, body))).toBe(true);
  });

  it("is false for other problems and other values", () => {
    expect(
      isSignInRequired(
        new ProblemError(403, { ...body, code: "host_not_allowed" }),
      ),
    ).toBe(false);
    expect(isSignInRequired(new ProblemError(500, {}))).toBe(false);
    expect(isSignInRequired(new Error("x"))).toBe(false);
    expect(isSignInRequired(undefined)).toBe(false);
  });
});
