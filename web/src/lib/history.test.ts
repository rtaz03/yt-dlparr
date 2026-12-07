import "fake-indexeddb/auto";
import { createStore, set } from "idb-keyval";
import { beforeEach, describe, expect, it } from "vitest";
import type { Job } from "@/api/client.ts";
import { job as fakeJob } from "@/test-fakes.ts";
import {
  clearHistory,
  expiredRecords,
  listHistory,
  recordJob,
  removeRecord,
  toRecord,
} from "./history.ts";

const base = fakeJob({
  id: "job-1",
  url: "https://example.com/watch?v=1",
  kind: "audio",
  error: null,
  createdAt: "2026-12-06T10:00:00Z",
  options: { audioOnly: true, audioFormat: "mp3", useCookies: true },
  state: "completed",
  startedAt: "2026-12-06T10:00:01Z",
  finishedAt: "2026-12-06T10:01:00Z",
  expiresAt: "2026-12-07T10:01:00Z",
  files: [
    {
      id: "f1",
      name: "Song.mp3",
      size: 10,
      savedPath: "Song.mp3",
      role: "main",
    },
  ],
});

function job(patch: Partial<Job>): Job {
  return { ...base, ...patch };
}

beforeEach(async () => {
  await clearHistory();
});

describe("toRecord", () => {
  it("keeps the design's fields and nothing else", () => {
    const withExtra = { ...base, cookies: "secret" } as Job;
    expect(toRecord(withExtra)).toEqual({
      id: "job-1",
      url: "https://example.com/watch?v=1",
      kind: "audio",
      options: { audioOnly: true, audioFormat: "mp3", useCookies: true },
      state: "completed",
      error: null,
      files: [{ name: "Song.mp3", savedPath: "Song.mp3", size: 10 }],
      createdAt: "2026-12-06T10:00:00Z",
      finishedAt: "2026-12-06T10:01:00Z",
    });
  });

  it("keeps the job's meta, so a reload keeps the title", () => {
    const meta = {
      title: "Song",
      uploader: "Band",
      durationSeconds: 754,
      site: "YouTube",
      playlistTitle: "Mix",
      playlistCount: 3,
    };
    expect(toRecord(job({ meta })).meta).toEqual(meta);
  });

  it("copies only the meta fields it knows", () => {
    const meta = { title: "Song", extra: "x" } as Job["meta"];
    expect(toRecord(job({ meta })).meta).toEqual({ title: "Song" });
  });

  it("has no meta before yt-dlp reports it", () => {
    expect(toRecord(job({ meta: undefined }))).not.toHaveProperty("meta");
  });

  it("never keeps cookie text, even if it reaches the options", () => {
    const leaky = job({
      options: { useCookies: true, cookies: "secret" } as Job["options"],
    });
    expect(JSON.stringify(toRecord(leaky))).not.toContain("secret");
  });
});

describe("history store", () => {
  it("records, lists newest first, removes and clears", async () => {
    await recordJob(job({ id: "a", createdAt: "2026-12-06T09:00:00Z" }));
    await recordJob(job({ id: "b", createdAt: "2026-12-06T11:00:00Z" }));
    expect((await listHistory()).map((r) => r.id)).toEqual(["b", "a"]);

    await removeRecord("b");
    expect((await listHistory()).map((r) => r.id)).toEqual(["a"]);

    await clearHistory();
    expect(await listHistory()).toEqual([]);
  });

  it("overwrites a record with the job's latest state", async () => {
    await recordJob(job({ state: "queued", finishedAt: null, files: [] }));
    await recordJob(job({}));
    const [r] = await listHistory();
    expect(r?.state).toBe("completed");
    expect(r?.files).toHaveLength(1);
  });

  it("skips a stored record that doesn't have the record's shape", async () => {
    await recordJob(base);
    const raw = createStore("yt-dlparr-history", "jobs");
    const { files: _, ...noFiles } = toRecord(job({ id: "job-2" }));
    await set("job-2", noFiles, raw);
    await set("job-3", { ...toRecord(job({ id: "job-3" })), state: 7 }, raw);
    await set("job-4", "not a record", raw);
    expect((await listHistory()).map((r) => r.id)).toEqual(["job-1"]);
  });

  it("stores the meta with the record", async () => {
    await recordJob(job({ meta: { title: "Song", site: "Vimeo" } }));
    const [r] = await listHistory();
    expect(r?.meta).toEqual({ title: "Song", site: "Vimeo" });
  });
});

describe("expiredRecords", () => {
  it("returns the records the server no longer holds, newest first", async () => {
    const records = [
      toRecord(job({ id: "old", createdAt: "2026-12-05T10:00:00Z" })),
      toRecord(job({ id: "live" })),
      toRecord(job({ id: "new", createdAt: "2026-12-06T12:00:00Z" })),
    ];
    const server = [job({ id: "live" })];
    expect(expiredRecords(server, records).map((r) => r.id)).toEqual([
      "new",
      "old",
    ]);
  });
});
