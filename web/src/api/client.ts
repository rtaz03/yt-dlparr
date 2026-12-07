// The UI's API layer: the generated client (src/api/gen, from
// api/openapi.yaml) with non-2xx responses turned into a ProblemError and
// network failures into a NetworkError (from fetch.ts).

import type { CreateJobRequest, Info, Job } from "@/api/gen/api.schemas.ts";
import * as info from "@/api/gen/info/info.ts";
import * as jobs from "@/api/gen/jobs/jobs.ts";
import * as probes from "@/api/gen/probes/probes.ts";

export { NetworkError } from "@/api/fetch.ts";

export type {
  CreateJobRequest,
  Info,
  Job,
  JobFile,
  JobPhase,
  JobState,
  Options,
  Progress,
} from "@/api/gen/api.schemas.ts";

/** A non-2xx response, from its RFC 9457 problem details when it has them. */
export class ProblemError extends Error {
  readonly status: number;
  readonly type: string;
  readonly title: string;
  readonly detail: string;
  /** Invalid fields keyed by JSON name (400 only); empty otherwise. */
  readonly fields: Record<string, string>;

  constructor(status: number, body: unknown) {
    const p = isObject(body) ? body : {};
    const title = str(p.title) ?? "";
    const detail = str(p.detail) ?? "";
    super(detail || title || `Request failed with status ${status}.`);
    this.name = "ProblemError";
    this.status = status;
    this.type = str(p.type) ?? "about:blank";
    this.title = title;
    this.detail = detail;
    this.fields = isObject(p.fields) ? stringValues(p.fields) : {};
  }
}

function isObject(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function str(v: unknown): string | undefined {
  return typeof v === "string" ? v : undefined;
}

function stringValues(o: Record<string, unknown>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(o)) {
    if (typeof v === "string") out[k] = v;
  }
  return out;
}

// unwrap returns a 2xx response's body and throws any other as a ProblemError.
async function unwrap<T>(
  call: Promise<{ status: number; data: unknown }>,
): Promise<T> {
  const r = await call;
  if (r.status >= 200 && r.status < 300) return r.data as T;
  throw new ProblemError(r.status, r.data);
}

export function createJob(req: CreateJobRequest): Promise<Job> {
  return unwrap<Job>(jobs.createJob(req));
}

export function getInfo(): Promise<Info> {
  return unwrap<Info>(info.getInfo());
}

/** /readyz's answer: `failing` names each failed check, in the server's order. */
export type Readiness = { ready: boolean; failing: string[] };

const failedCheck = /^\[-\]([a-z0-9-]+) failed/;

/**
 * Asks /readyz for every check. Any status but 2xx counts as not ready
 * (a proxy's 502 too); a network failure throws a NetworkError.
 */
export async function getReadiness(signal?: AbortSignal): Promise<Readiness> {
  const r = await probes.readyz({ verbose: "" }, { signal });
  const ready = r.status >= 200 && r.status < 300;
  const body = typeof r.data === "string" ? r.data : "";
  const failing = ready
    ? []
    : body.split("\n").flatMap((line) => {
        const name = failedCheck.exec(line)?.[1];
        return name ? [name] : [];
      });
  return { ready, failing };
}

/** The file endpoint's URL, for a download link. */
export function fileUrl(jobId: string, fileId: string): string {
  return jobs.getGetJobFileUrl(
    encodeURIComponent(jobId),
    encodeURIComponent(fileId),
  );
}
