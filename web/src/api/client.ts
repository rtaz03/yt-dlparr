import type { CreateJobRequest, Info, Job } from "@/api/gen/api.schemas.ts";
import * as info from "@/api/gen/info/info.ts";
import * as jobs from "@/api/gen/jobs/jobs.ts";
import * as probes from "@/api/gen/probes/probes.ts";
import { type MessageLike, messageFor } from "@/i18n/messages.ts";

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

export class ProblemError extends Error {
  readonly status: number;
  readonly type: string;
  readonly title: string;
  readonly detail: string;
  readonly code: string | undefined;
  readonly fields: Record<string, string>;
  readonly problem: MessageLike | undefined;
  readonly fieldProblems: Record<string, MessageLike>;

  constructor(status: number, body: unknown) {
    const p = isObject(body) ? body : {};
    const title = str(p.title) ?? "";
    const detail = str(p.detail) ?? "";
    const own = userMessage(p);
    super(
      (own && messageFor(own)) ||
        detail ||
        title ||
        `Request failed with status ${status}.`,
    );
    this.name = "ProblemError";
    this.status = status;
    this.type = str(p.type) ?? "about:blank";
    this.title = title;
    this.detail = detail;
    this.code = own?.code;
    this.problem = own;
    this.fieldProblems = {
      ...(isObject(p.fields) ? plainProblems(p.fields) : {}),
      ...(isObject(p.fieldMessages) ? userMessages(p.fieldMessages) : {}),
    };
    this.fields = Object.fromEntries(
      Object.entries(this.fieldProblems).map(([k, m]) => [k, messageFor(m)]),
    );
  }
}

export function isSignInRequired(e: unknown): boolean {
  return e instanceof ProblemError && e.code === "sign_in_required";
}

function userMessage(v: unknown): MessageLike | undefined {
  if (!isObject(v)) return undefined;
  const code = str(v.code);
  const detail = str(v.detail);
  if (code === undefined || detail === undefined) return undefined;
  const params: MessageLike["params"] = {};
  if (isObject(v.params)) {
    for (const [k, x] of Object.entries(v.params)) {
      if (typeof x === "string" || typeof x === "number") params[k] = x;
    }
  }
  return { code, params, detail };
}

function userMessages(o: Record<string, unknown>): Record<string, MessageLike> {
  const out: Record<string, MessageLike> = {};
  for (const [k, v] of Object.entries(o)) {
    const m = userMessage(v);
    if (m) out[k] = m;
  }
  return out;
}

function isObject(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function str(v: unknown): string | undefined {
  return typeof v === "string" ? v : undefined;
}

function plainProblems(
  o: Record<string, unknown>,
): Record<string, MessageLike> {
  const out: Record<string, MessageLike> = {};
  for (const [k, v] of Object.entries(o)) {
    if (typeof v === "string") out[k] = { code: "", detail: v };
  }
  return out;
}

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

export type Readiness = { ready: boolean; failing: string[] };

const failedCheck = /^\[-\]([a-z0-9-]+) failed/;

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

export function fileUrl(jobId: string, fileId: string): string {
  return jobs.getGetJobFileUrl(
    encodeURIComponent(jobId),
    encodeURIComponent(fileId),
  );
}
