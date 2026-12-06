import { type FormEvent, useEffect, useId, useState } from "react";
import {
  createJob,
  fileUrl,
  getJob,
  type Job,
  ProblemError,
} from "@/api/client.ts";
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

function isTerminal(job: Job): boolean {
  return (
    job.state === "completed" ||
    job.state === "failed" ||
    job.state === "cancelled"
  );
}

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : "Something went wrong.";
}

export default function App() {
  const inputId = useId();
  const urlErrorId = useId();
  const [url, setUrl] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [urlError, setUrlError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [job, setJob] = useState<Job | null>(null);

  const jobId = job?.id;
  const polling = job !== null && !isTerminal(job);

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
    setSubmitting(true);
    setUrlError(null);
    setFormError(null);
    setJob(null);
    try {
      setJob(await createJob({ url, options: { audioOnly: true } }));
    } catch (err) {
      if (err instanceof ProblemError && err.fields.url) {
        setUrlError(err.fields.url);
      }
      setFormError(errorMessage(err));
    } finally {
      setSubmitting(false);
    }
  }

  const file = job?.state === "completed" ? job.files[0] : undefined;

  return (
    <main className="mx-auto flex min-h-svh max-w-2xl flex-col justify-center gap-6 p-6">
      <h1 className="text-center text-3xl font-semibold tracking-tight">
        yt-dlparr
      </h1>
      <form noValidate onSubmit={onSubmit} className="flex flex-col gap-2">
        <label htmlFor={inputId} className="text-sm font-medium">
          Video URL
        </label>
        <div className="flex gap-2">
          <Input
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
          <Button type="submit" disabled={submitting || polling}>
            Download
          </Button>
        </div>
        {urlError && (
          <p id={urlErrorId} className="text-sm text-destructive">
            {urlError}
          </p>
        )}
      </form>
      <div role="status" aria-live="polite" className="flex flex-col gap-2">
        {formError && <p>{formError}</p>}
        {job && (
          <p>
            {stateLabels[job.state]}
            {job.state === "running" && job.phase ? ` (${job.phase})` : ""}
          </p>
        )}
        {job?.state === "failed" && job.error && (
          <pre className="font-mono text-sm whitespace-pre-wrap">
            {job.error}
          </pre>
        )}
        {job && file && (
          <a className="underline" href={fileUrl(job.id, file.id)} download>
            Download file
          </a>
        )}
      </div>
    </main>
  );
}
