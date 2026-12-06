import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import {
  type CreateJobRequest,
  createJob,
  fileUrl,
  getJob,
  type Job,
  ProblemError,
} from "@/api/client.ts";
import { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

// Phase 1 bare form: one URL, audio-only MP3, polled once a second until the
// job is terminal. Phase 2 replaces polling with SSE and builds the brief.

const POLL_MS = 1000;

const stateLabels: Record<Job["state"], string> = {
  queued: "Queued",
  running: "Running",
  completed: "Completed",
  failed: "Failed",
  cancelled: "Cancelled",
};

const phaseLabels: Record<NonNullable<Job["phase"]>, string> = {
  downloading: "Downloading",
  postprocessing: "Converting",
  saving: "Saving",
};

// The fields the form shows inline, under their own input. A 400 naming only
// these needs no form-level message, so it reads the same as the local check.
const inlineFields = new Set(["url"]);

function isTerminal(job: Job): boolean {
  return (
    job.state === "completed" ||
    job.state === "failed" ||
    job.state === "cancelled"
  );
}

// The server's messages for the url field, so an error reads the same whether
// the form or the server catches it. The server stays the authority.
function urlMessage(url: string, tooLong: boolean): string {
  if (url === "") return "Enter a video URL.";
  if (tooLong) return "The URL is too long (at most 2048 bytes).";
  return "Enter a full http:// or https:// URL.";
}

// localFieldErrors checks the request against the spec's zod schema and
// returns the invalid fields keyed by JSON name, as a server 400 would.
function localFieldErrors(req: CreateJobRequest): Record<string, string> {
  const issues = CreateJobBody.safeParse(req).error?.issues ?? [];
  const fields: Record<string, string> = {};
  for (const issue of issues) {
    const name = issue.path.filter((p) => typeof p === "string").at(-1);
    if (typeof name !== "string" || name in fields) continue;
    fields[name] = issue.message;
  }
  if (fields.url !== undefined) {
    const tooLong = issues.some(
      (i) => i.code === "too_big" && i.path.at(-1) === "url",
    );
    fields.url = urlMessage(req.url, tooLong);
  }
  return fields;
}

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : "Something went wrong.";
}

export default function App() {
  const inputId = useId();
  const urlErrorId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [url, setUrl] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [urlError, setUrlError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [job, setJob] = useState<Job | null>(null);
  // Bumped on every URL error, so the input takes focus (and its error,
  // tied by aria-describedby, is read) once the error has rendered.
  const [urlErrorCount, setUrlErrorCount] = useState(0);

  useEffect(() => {
    if (urlErrorCount > 0) inputRef.current?.focus();
  }, [urlErrorCount]);

  const jobId = job?.id;
  const polling = job !== null && !isTerminal(job);
  const busy = submitting || polling;

  // One polling loop per job: a timeout chain, so requests never overlap.
  // It ends when the job is terminal, the job changes, or on unmount.
  useEffect(() => {
    if (!polling || jobId === undefined) {
      return;
    }
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;
    const schedule = () => {
      timer = setTimeout(() => {
        getJob(jobId).then(
          (next) => {
            if (cancelled) return;
            setJob(next);
            if (!isTerminal(next)) schedule();
          },
          (err: unknown) => {
            if (cancelled) return;
            setFormError(errorMessage(err));
            setJob(null);
          },
        );
      }, POLL_MS);
    };
    schedule();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [polling, jobId]);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    // The button is aria-disabled, not disabled, so it keeps focus while
    // busy; submits (click or Enter) are ignored here instead.
    if (busy) return;
    setUrlError(null);
    setFormError(null);
    setJob(null);
    const req: CreateJobRequest = { url, options: { audioOnly: true } };
    const invalid = localFieldErrors(req);
    if (invalid.url) {
      setUrlError(invalid.url);
      setUrlErrorCount((n) => n + 1);
      return;
    }
    setSubmitting(true);
    try {
      setJob(await createJob(req));
    } catch (err) {
      const fields = err instanceof ProblemError ? err.fields : {};
      const names = Object.keys(fields);
      if (fields.url) {
        setUrlError(fields.url);
        setUrlErrorCount((n) => n + 1);
      }
      if (names.length === 0 || !names.every((n) => inlineFields.has(n))) {
        setFormError(errorMessage(err));
      }
    } finally {
      setSubmitting(false);
    }
  }

  const file = job?.state === "completed" ? job.files[0] : undefined;

  return (
    <main className="mx-auto flex min-h-svh max-w-2xl flex-col gap-6 p-6 pt-16">
      <h1 className="text-center text-3xl font-semibold tracking-tight">
        yt-dlparr
      </h1>
      <form noValidate onSubmit={onSubmit} className="flex flex-col gap-2">
        <label htmlFor={inputId} className="text-sm font-medium">
          Video URL
        </label>
        <div className="flex gap-2">
          <Input
            ref={inputRef}
            id={inputId}
            name="url"
            type="url"
            inputMode="url"
            autoComplete="off"
            placeholder="https://www.youtube.com/watch?v=…"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            aria-invalid={urlError ? true : undefined}
            aria-describedby={urlError ? urlErrorId : undefined}
          />
          <Button type="submit" aria-disabled={busy ? true : undefined}>
            {busy ? "Downloading…" : "Download"}
          </Button>
        </div>
        {urlError && (
          <p id={urlErrorId} className="text-sm text-destructive">
            {urlError}
          </p>
        )}
      </form>
      <div role="status" aria-live="polite" className="flex flex-col gap-2">
        {formError && <p className="text-destructive">{formError}</p>}
        {job && (
          <p
            className={job.state === "failed" ? "text-destructive" : undefined}
          >
            {stateLabels[job.state]}
            {job.state === "running" && job.phase
              ? ` (${phaseLabels[job.phase]})`
              : ""}
          </p>
        )}
        {job?.state === "failed" && job.error && (
          <pre className="font-mono text-sm whitespace-pre-wrap text-destructive">
            {job.error}
          </pre>
        )}
        {job && file && (
          <a className="underline" href={fileUrl(job.id, file.id)} download>
            Save {file.name}
          </a>
        )}
      </div>
    </main>
  );
}
