// The page's job state (design: Browser history, Events): the server's jobs,
// kept live by the event stream and refetched on every (re)connect; this
// browser's records the server no longer holds (Expired); and the actions
// the form and the Downloads panel call. State and actions are two contexts,
// so a progress event re-renders only what shows jobs, never the form.
// Side effects of a job update (history record, toast, auto-download) run
// in observe(), once per update. Only the tab that created a job downloads
// its file to the browser; other tabs and other browsers just show it.

import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { toast } from "sonner";
import { useEventCallback } from "usehooks-ts";
import {
  type CreateJobRequest,
  createJob,
  fileUrl,
  type Job,
  type JobState,
  type Options,
  ProblemError,
} from "@/api/client.ts";
import * as gen from "@/api/gen/jobs/jobs.ts";
import { jobTitle } from "@/components/downloads/format.ts";
import { loadCookies as loadSavedCookies } from "@/lib/cookies.ts";
import {
  applyEvent,
  connectEvents,
  defaultRetryMs,
  type JobEvent,
} from "@/lib/events.ts";
import {
  clearHistory as clearRecords,
  expiredRecords,
  type HistoryRecord,
  listHistory,
  newestFirst,
  recordJob,
  removeRecord,
  toRecord,
} from "@/lib/history.ts";

/** What Retry needs from a job or a history record. */
export type RetrySource = { url: string; options: Options };

/** "needs-cookies" when the job used cookies and none are saved. */
export type RetryResult = "submitted" | "needs-cookies";

export type JobsState = {
  /** The server's jobs, newest first. */
  jobs: Job[];
  /** This browser's records the server no longer holds, newest first. */
  expired: HistoryRecord[];
  /** Jobs queued or running. */
  activeCount: number;
};

/**
 * The action functions keep their identities for the provider's life;
 * signInRequest is a value, and the context changes only when it does.
 */
export type JobActions = {
  submit: (request: CreateJobRequest) => Promise<Job>;
  cancel: (id: string) => Promise<void>;
  remove: (id: string) => Promise<void>;
  retry: (record: RetrySource) => Promise<RetryResult>;
  clearHistory: () => Promise<void>;
  /** Goes up by one each time Retry needs the Sign-in tab opened. */
  signInRequest: number;
};

export type JobsContextValue = JobsState & JobActions;

export type JobsProviderProps = {
  children: ReactNode;
  loadCookies?: () => Promise<{ text: string } | undefined>;
  /** Starts a browser download of the file URL. */
  startDownload?: (url: string) => void;
  /** /api/info's `eventsRetryMs`, once it has answered. */
  eventsRetryMs?: number;
};

const JobsStateContext = createContext<JobsState | undefined>(undefined);
const JobActionsContext = createContext<JobActions | undefined>(undefined);

const terminal: readonly JobState[] = ["completed", "failed", "cancelled"];

function clickDownload(url: string) {
  const a = document.createElement("a");
  a.href = url;
  a.download = "";
  document.body.append(a);
  a.click();
  a.remove();
}

function announce(job: Job) {
  const title = jobTitle(job.url, job.files, job.meta);
  if (job.state === "completed") {
    const verb =
      job.options.downloadToBrowser === false ? "Saved" : "Downloaded";
    toast.success(`${verb} ${job.files[0]?.name ?? title}.`);
  } else if (job.state === "failed") {
    toast.error(`Couldn't download ${title}.`);
  } else if (job.state === "cancelled") {
    toast(`Cancelled ${title}.`);
  }
}

const stateRank: Record<JobState, number> = {
  queued: 0,
  running: 1,
  completed: 2,
  failed: 2,
  cancelled: 2,
};

/** A request's answer, unless the job's events have already overtaken it. */
function newer(answer: Job, known: Job | undefined): Job {
  return known && stateRank[known.state] >= stateRank[answer.state]
    ? known
    : answer;
}

/** What the page learnt while a job list was on its way. */
type InFlight = { touched: Set<string>; removed: Set<string> };

function eventJobId(event: JobEvent): string {
  if (event.type === "job") return event.job.id;
  if (event.type === "progress") return event.progress.jobId;
  return event.id;
}

function upsert(records: HistoryRecord[], r: HistoryRecord) {
  return [...records.filter((x) => x.id !== r.id), r].sort(newestFirst);
}

export function JobsProvider({
  children,
  loadCookies = loadSavedCookies,
  startDownload = clickDownload,
  eventsRetryMs,
}: JobsProviderProps) {
  const retryMs = useRef(eventsRetryMs);
  retryMs.current = eventsRetryMs;
  const [jobs, setJobs] = useState<Job[]>([]);
  const [records, setRecords] = useState<HistoryRecord[]>([]);
  const [listed, setListed] = useState(false);
  const [signInRequest, setSignInRequest] = useState(0);
  const createdHere = useRef(new Set<string>());
  const seen = useRef(new Set<string>());
  const lastState = useRef(new Map<string, JobState>());
  // The newest version of each job seen, so a POST answering after the
  // job's own events doesn't roll it back.
  const latest = useRef(new Map<string, Job>());
  const inFlight = useRef<InFlight | undefined>(undefined);

  const observe = useEventCallback((job: Job) => {
    const prev = lastState.current.get(job.id);
    lastState.current.set(job.id, job.state);
    latest.current.set(job.id, job);
    if (seen.current.has(job.id)) {
      setRecords((rs) => upsert(rs, toRecord(job)));
      recordJob(job).catch(() => {});
      if (
        prev !== undefined &&
        prev !== job.state &&
        terminal.includes(job.state)
      ) {
        announce(job);
      }
    }
    if (!createdHere.current.has(job.id) || !terminal.includes(job.state)) {
      return;
    }
    createdHere.current.delete(job.id);
    const file = job.files[0];
    if (
      job.state === "completed" &&
      file &&
      job.options.downloadToBrowser !== false
    ) {
      startDownload(fileUrl(job.id, file.id));
    }
  });

  useEffect(() => {
    let live = true;
    listHistory().then(
      (rs) => {
        if (!live) return;
        for (const r of rs) seen.current.add(r.id);
        setRecords((current) => rs.reduce(upsert, current));
      },
      () => {},
    );
    return () => {
      live = false;
    };
  }, []);

  useEffect(() => {
    // jsdom and very old browsers have no EventSource: the panel then shows
    // only what this tab submits.
    if (typeof EventSource === "undefined") return;
    let stopped = false;
    let lastRefetch = 0;
    // A snapshot can be older than events that arrive while it is on its
    // way: for the jobs those events or this tab's requests touched, the
    // later state (by rank) wins, a touched job the snapshot doesn't hold
    // yet stays, and jobs removed meanwhile stay removed. A snapshot
    // answering after a later refetch's is dropped.
    const refetch = async () => {
      const n = ++lastRefetch;
      const flight: InFlight = { touched: new Set(), removed: new Set() };
      inFlight.current = flight;
      const res = await gen.listJobs().finally(() => {
        if (inFlight.current === flight) inFlight.current = undefined;
      });
      if (stopped || n !== lastRefetch) return;
      if (res.status !== 200 || !Array.isArray(res.data)) return;
      const list = res.data
        .filter((j) => !flight.removed.has(j.id))
        .map((j) =>
          flight.touched.has(j.id) ? newer(j, latest.current.get(j.id)) : j,
        )
        .sort(newestFirst);
      for (const j of list) observe(j);
      setJobs((current) => {
        const merged = list.map((j) => {
          const shown = current.find((c) => c.id === j.id);
          return flight.touched.has(j.id) && shown?.state === j.state
            ? shown
            : j;
        });
        const later = current.filter(
          (c) =>
            flight.touched.has(c.id) &&
            !flight.removed.has(c.id) &&
            !list.some((j) => j.id === c.id),
        );
        return later.length ? [...merged, ...later].sort(newestFirst) : merged;
      });
      setListed(true);
    };
    const stop = connectEvents(
      {
        onOpen: () => {
          refetch().catch(() => {});
        },
        onEvent: (event: JobEvent) => {
          const flight = inFlight.current;
          if (flight) {
            const id = eventJobId(event);
            if (event.type === "removed") flight.removed.add(id);
            else flight.touched.add(id);
          }
          if (event.type === "job") observe(event.job);
          if (event.type === "removed") {
            lastState.current.delete(event.id);
            latest.current.delete(event.id);
          }
          setJobs((js) => applyEvent(js, event));
        },
      },
      { retryMs: () => retryMs.current ?? defaultRetryMs },
    );
    return () => {
      stopped = true;
      stop();
    };
  }, [observe]);

  const submit = useEventCallback(async (request: CreateJobRequest) => {
    const job = await createJob(request);
    toast(`Queued ${jobTitle(job.url, job.files, job.meta)}.`);
    createdHere.current.add(job.id);
    seen.current.add(job.id);
    inFlight.current?.touched.add(job.id);
    // The job's events may have overtaken this answer: replay the newest
    // from the state it was created in, so this tab records, announces
    // and downloads it.
    const newest = newer(job, latest.current.get(job.id));
    lastState.current.set(job.id, job.state);
    observe(newest);
    setJobs((js) => applyEvent(js, { type: "job", job: newest }));
    return newest;
  });

  const cancel = useEventCallback(async (id: string) => {
    const res = await gen.cancelJob(encodeURIComponent(id));
    if (res.status !== 200) throw new ProblemError(res.status, res.data);
    const job = newer(res.data, latest.current.get(id));
    inFlight.current?.touched.add(id);
    observe(job);
    setJobs((js) => applyEvent(js, { type: "job", job }));
  });

  const remove = useEventCallback(async (id: string) => {
    if (jobs.some((j) => j.id === id)) {
      const res = await gen.deleteJob(encodeURIComponent(id));
      if (res.status !== 204 && res.status !== 404) {
        throw new ProblemError(res.status, res.data);
      }
    }
    await removeRecord(id);
    inFlight.current?.removed.add(id);
    seen.current.delete(id);
    lastState.current.delete(id);
    latest.current.delete(id);
    setJobs((js) => js.filter((j) => j.id !== id));
    setRecords((rs) => rs.filter((r) => r.id !== id));
  });

  const retry = useEventCallback(
    async (record: RetrySource): Promise<RetryResult> => {
      const request: CreateJobRequest = {
        url: record.url,
        options: record.options,
      };
      if (record.options.useCookies) {
        const saved = await loadCookies();
        if (!saved) {
          setSignInRequest((n) => n + 1);
          return "needs-cookies";
        }
        request.cookies = saved.text;
      }
      await submit(request);
      return "submitted";
    },
  );

  const clearHistory = useEventCallback(async () => {
    await clearRecords();
    seen.current.clear();
    setRecords([]);
  });

  const expired = useMemo(
    () => (listed ? expiredRecords(jobs, records) : []),
    [listed, jobs, records],
  );
  const activeCount = jobs.filter(
    (j) => j.state === "queued" || j.state === "running",
  ).length;
  const state = useMemo<JobsState>(
    () => ({ jobs, expired, activeCount }),
    [jobs, expired, activeCount],
  );
  const actions = useMemo<JobActions>(
    () => ({ submit, cancel, remove, retry, clearHistory, signInRequest }),
    [submit, cancel, remove, retry, clearHistory, signInRequest],
  );
  return (
    <JobActionsContext.Provider value={actions}>
      <JobsStateContext.Provider value={state}>
        {children}
      </JobsStateContext.Provider>
    </JobActionsContext.Provider>
  );
}

export function useJobsState(): JobsState {
  const v = useContext(JobsStateContext);
  if (!v) throw new Error("useJobsState must be used inside a JobsProvider.");
  return v;
}

export function useJobActions(): JobActions {
  const v = useContext(JobActionsContext);
  if (!v) throw new Error("useJobActions must be used inside a JobsProvider.");
  return v;
}

/** Both contexts at once, for code that needs state and actions. */
export function useJobs(): JobsContextValue {
  return { ...useJobsState(), ...useJobActions() };
}
