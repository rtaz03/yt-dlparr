// The page's job state (design: Browser history, Events): the server's jobs,
// kept live by the event stream and refetched on every (re)connect; this
// browser's records the server no longer holds (Expired); and the actions
// the form and the Downloads panel call. Side effects of a job update
// (history record, toast, auto-download) run in observe(), once per update.
// Only the tab that created a job downloads its file to the browser; other
// tabs and other browsers just show it.

import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";
import { toast } from "sonner";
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
import { applyEvent, connectEvents, type JobEvent } from "@/lib/events.ts";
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

export type JobsContextValue = {
  /** The server's jobs, newest first. */
  jobs: Job[];
  /** This browser's records the server no longer holds, newest first. */
  expired: HistoryRecord[];
  /** Jobs queued or running. */
  activeCount: number;
  submit: (request: CreateJobRequest) => Promise<Job>;
  cancel: (id: string) => Promise<void>;
  remove: (id: string) => Promise<void>;
  retry: (record: RetrySource) => Promise<RetryResult>;
  clearHistory: () => Promise<void>;
  /** Goes up by one each time Retry needs the Sign-in tab opened. */
  signInRequest: number;
};

export type JobsProviderProps = {
  children: ReactNode;
  loadCookies?: () => Promise<{ text: string } | undefined>;
  /** Starts a browser download of the file URL. */
  startDownload?: (url: string) => void;
};

const JobsContext = createContext<JobsContextValue | undefined>(undefined);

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
  const title = jobTitle(job.url, job.files);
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
}: JobsProviderProps) {
  const [jobs, setJobs] = useState<Job[]>([]);
  const [records, setRecords] = useState<HistoryRecord[]>([]);
  const [listed, setListed] = useState(false);
  const [signInRequest, setSignInRequest] = useState(0);
  const jobsRef = useRef(jobs);
  jobsRef.current = jobs;
  const createdHere = useRef(new Set<string>());
  const seen = useRef(new Set<string>());
  const lastState = useRef(new Map<string, JobState>());
  // The newest version of each job seen, so a POST answering after the
  // job's own events doesn't roll it back.
  const latest = useRef(new Map<string, Job>());
  const inFlight = useRef<InFlight | undefined>(undefined);
  const downloadRef = useRef(startDownload);
  downloadRef.current = startDownload;

  const observe = useCallback((job: Job) => {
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
      downloadRef.current(fileUrl(job.id, file.id));
    }
  }, []);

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
    // A snapshot can be older than events that arrive while it is on its
    // way: for the jobs those events touched, the later state (by rank)
    // wins, and jobs removed meanwhile stay removed.
    const refetch = async () => {
      const flight: InFlight = { touched: new Set(), removed: new Set() };
      inFlight.current = flight;
      const res = await gen.listJobs().finally(() => {
        if (inFlight.current === flight) inFlight.current = undefined;
      });
      if (stopped || res.status !== 200 || !Array.isArray(res.data)) return;
      const list = res.data
        .filter((j) => !flight.removed.has(j.id))
        .map((j) =>
          flight.touched.has(j.id) ? newer(j, latest.current.get(j.id)) : j,
        )
        .sort(newestFirst);
      for (const j of list) observe(j);
      setJobs((current) =>
        list.map((j) => {
          const shown = current.find((c) => c.id === j.id);
          return flight.touched.has(j.id) && shown?.state === j.state
            ? shown
            : j;
        }),
      );
      setListed(true);
    };
    const stop = connectEvents({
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
    });
    return () => {
      stopped = true;
      stop();
    };
  }, [observe]);

  const submit = useCallback(
    async (request: CreateJobRequest) => {
      const job = await createJob(request);
      toast(`Queued ${jobTitle(job.url, job.files)}.`);
      createdHere.current.add(job.id);
      seen.current.add(job.id);
      // The job's events may have overtaken this answer: replay the newest
      // from the state it was created in, so this tab records, announces
      // and downloads it.
      const newest = newer(job, latest.current.get(job.id));
      lastState.current.set(job.id, job.state);
      observe(newest);
      setJobs((js) => applyEvent(js, { type: "job", job: newest }));
      return newest;
    },
    [observe],
  );

  const cancel = useCallback(
    async (id: string) => {
      const res = await gen.cancelJob(encodeURIComponent(id));
      if (res.status !== 200) throw new ProblemError(res.status, res.data);
      const job = newer(res.data, latest.current.get(id));
      observe(job);
      setJobs((js) => applyEvent(js, { type: "job", job }));
    },
    [observe],
  );

  const remove = useCallback(async (id: string) => {
    if (jobsRef.current.some((j) => j.id === id)) {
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
  }, []);

  const retry = useCallback(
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
    [loadCookies, submit],
  );

  const clearHistory = useCallback(async () => {
    await clearRecords();
    seen.current.clear();
    setRecords([]);
  }, []);

  const value: JobsContextValue = {
    jobs,
    expired: listed ? expiredRecords(jobs, records) : [],
    activeCount: jobs.filter(
      (j) => j.state === "queued" || j.state === "running",
    ).length,
    submit,
    cancel,
    remove,
    retry,
    clearHistory,
    signInRequest,
  };
  return <JobsContext.Provider value={value}>{children}</JobsContext.Provider>;
}

export function useJobs(): JobsContextValue {
  const v = useContext(JobsContext);
  if (!v) throw new Error("useJobs must be used inside a JobsProvider.");
  return v;
}
