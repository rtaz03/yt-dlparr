import {
  clear,
  createStore,
  del,
  entries,
  set,
  setMany,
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

export function expiredRecords(
  serverJobs: readonly Job[],
  records: readonly HistoryRecord[],
): HistoryRecord[] {
  const live = new Set(serverJobs.map((j) => j.id));
  return records.filter((r) => !live.has(r.id)).sort(newestFirst);
}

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
  const [{ parseHistoryRecord }, all] = await Promise.all([
    import("./record-schemas.ts"),
    entries<string, unknown>(s),
  ]);
  return all
    .map(([, r]) => parseHistoryRecord(r))
    .filter((r) => r !== undefined)
    .sort(newestFirst);
}

export async function removeRecord(id: string): Promise<void> {
  const s = jobsStore();
  if (s) await del(id, s);
}

export async function restoreRecords(
  records: readonly HistoryRecord[],
): Promise<void> {
  const s = jobsStore();
  if (s)
    await setMany(
      records.map((r) => [r.id, r]),
      s,
    );
}

export async function clearHistory(): Promise<void> {
  const s = jobsStore();
  if (s) await clear(s);
}
