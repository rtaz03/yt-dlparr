// This browser's job history (design: Browser history): one record per job
// it has seen, in the IndexedDB store `jobs` via idb-keyval, keyed by job ID.
// Records keep `useCookies` but never cookie text: toRecord copies only the
// design's fields, and Options are rebuilt from their known keys.

import {
  clear,
  createStore,
  del,
  entries,
  set,
  type UseStore,
} from "idb-keyval";
import type { Job, JobState, Options } from "@/api/client.ts";
import type { JobKind, JobMeta } from "@/api/gen/api.schemas.ts";

export type HistoryFile = {
  name: string;
  savedPath: string | null;
  size: number;
};

export type HistoryRecord = {
  id: string;
  url: string;
  kind: JobKind;
  options: Options;
  state: JobState;
  error: string | null;
  files: HistoryFile[];
  createdAt: string;
  finishedAt: string | null;
  meta?: JobMeta;
};

const optionKeys = [
  "audioOnly",
  "videoQuality",
  "videoContainer",
  "audioFormat",
  "audioQuality",
  "embedThumbnail",
  "embedMetadata",
  "embedChapters",
  "subtitles",
  "subtitleLangs",
  "sponsorblockMode",
  "sponsorblockCategories",
  "useCookies",
  "saveToServer",
  "downloadToBrowser",
] as const satisfies readonly (keyof Options)[];

const metaKeys = [
  "title",
  "uploader",
  "durationSeconds",
  "site",
  "playlistTitle",
  "playlistCount",
] as const satisfies readonly (keyof JobMeta)[];

function pickMeta(m: JobMeta): JobMeta {
  const out: Record<string, unknown> = {};
  for (const k of metaKeys) {
    if (m[k] !== undefined) out[k] = m[k];
  }
  return out as JobMeta;
}

function pickOptions(o: Options): Options {
  const out: Record<string, unknown> = {};
  for (const k of optionKeys) {
    if (o[k] !== undefined) out[k] = o[k];
  }
  return out as Options;
}

export function toRecord(job: Job): HistoryRecord {
  const record: HistoryRecord = {
    id: job.id,
    url: job.url,
    kind: job.kind,
    options: pickOptions(job.options),
    state: job.state,
    error: job.error,
    files: job.files.map((f) => ({
      name: f.name,
      savedPath: f.savedPath,
      size: f.size,
    })),
    createdAt: job.createdAt,
    finishedAt: job.finishedAt,
  };
  if (job.meta) record.meta = pickMeta(job.meta);
  return record;
}

export function newestFirst<T extends { id: string; createdAt: string }>(
  a: T,
  b: T,
): number {
  if (a.createdAt !== b.createdAt) return a.createdAt < b.createdAt ? 1 : -1;
  if (a.id === b.id) return 0;
  return a.id < b.id ? 1 : -1;
}

/** The records the server no longer holds, shown as Expired. */
export function expiredRecords(
  serverJobs: readonly Job[],
  records: readonly HistoryRecord[],
): HistoryRecord[] {
  const live = new Set(serverJobs.map((j) => j.id));
  return records.filter((r) => !live.has(r.id)).sort(newestFirst);
}

// Opened on first use, so importing this module where IndexedDB is missing
// (jsdom) is harmless; there every call is a no-op.
let store: UseStore | undefined;

function jobsStore(): UseStore | undefined {
  if (typeof indexedDB === "undefined") return undefined;
  store ??= createStore("yt-dlparr-history", "jobs");
  return store;
}

export async function recordJob(job: Job): Promise<HistoryRecord> {
  const record = toRecord(job);
  const s = jobsStore();
  if (s) await set(record.id, record, s);
  return record;
}

export async function listHistory(): Promise<HistoryRecord[]> {
  const s = jobsStore();
  if (!s) return [];
  const all = await entries<string, HistoryRecord>(s);
  return all.map(([, r]) => r).sort(newestFirst);
}

export async function removeRecord(id: string): Promise<void> {
  const s = jobsStore();
  if (s) await del(id, s);
}

export async function clearHistory(): Promise<void> {
  const s = jobsStore();
  if (s) await clear(s);
}
