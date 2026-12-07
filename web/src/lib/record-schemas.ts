import "./zod-jitless.ts";

import { z } from "zod";
import type { Job, Progress } from "@/api/client.ts";
import { GetJobResponse } from "@/api/gen/zod/jobs/jobs.ts";
import type { SavedCookies } from "./cookies.ts";
import type { HistoryRecord } from "./history.ts";

const id = z.string().min(1);
const fileSchema = GetJobResponse.shape.files.element.extend({ id });
const progressSchema = GetJobResponse.shape.progress.options[0].extend({
  jobId: id,
});
const jobSchema = GetJobResponse.extend({
  id,
  progress: progressSchema.nullable(),
  files: z.array(fileSchema).max(1),
});

const historyRecordSchema = z.object({
  id: z.string().min(1),
  url: z.string().min(1),
  kind: GetJobResponse.shape.kind,
  options: GetJobResponse.shape.options,
  state: GetJobResponse.shape.state,
  error: z.string().nullable(),
  files: z.array(
    z.object({
      name: z.string(),
      savedPath: z.string().nullable(),
      size: z.number(),
    }),
  ),
  createdAt: z.string().min(1),
  finishedAt: z.string().nullable(),
  meta: GetJobResponse.shape.meta,
});

const savedCookiesSchema = z.object({
  text: z.string(),
  savedAt: z.string(),
  entryCount: z.number().int().nonnegative(),
  domains: z.array(z.string()),
});

function parser<T>(schema: z.ZodType) {
  return (value: unknown): T | undefined => {
    return schema.safeParse(value).success ? (value as T) : undefined;
  };
}

export const parseJob = parser<Job>(jobSchema);
export const parseProgress = parser<Progress>(progressSchema);
export const parseHistoryRecord = parser<HistoryRecord>(historyRecordSchema);
export const parseSavedCookies = parser<SavedCookies>(savedCookiesSchema);
