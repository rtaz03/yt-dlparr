import { msg } from "@lingui/core/macro";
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
  getInfo,
  isSignInRequired,
  type Job,
  type JobState,
  type Options,
  ProblemError,
} from "@/api/client.ts";
import * as gen from "@/api/gen/jobs/jobs.ts";
import { jobTitle } from "@/components/downloads/format.ts";
import { i18n } from "@/i18n/i18n.ts";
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
  restoreRecords,
  toRecord,
} from "@/lib/history.ts";
import { mainFile, mainFirst } from "@/lib/job-files.ts";

export type RetrySource = { url: string; options: Options };

export type RetryResult = "submitted" | "needs-cookies";

export type JobsState = {
  jobs: Job[];
  expired: HistoryRecord[];
  activeCount: number;
};

export type JobActions = {
  submit: (request: CreateJobRequest) => Promise<Job>;
  cancel: (id: string) => Promise<void>;
  remove: (id: string) => Promise<void>;
  retry: (record: RetrySource) => Promise<RetryResult>;
  clearHistory: () => Promise<void>;
  signInRequest: number;
};

export type JobsContextValue = JobsState & JobActions;

export type JobsProviderProps = {
  children: ReactNode;
  loadCookies?: () => Promise<{ text: string } | undefined>;
  startDownload?: (url: string) => void;
  eventsRetryMs?: number;
  eventsHeld?: boolean;
  refused?: boolean;
};

const JobsStateContext = createContext<JobsState | undefined>(undefined);
const RefusedContext = createContext(false);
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
  const title = jobTitle(job.url, mainFirst(job.files), job.meta);
  if (job.state === "completed") {
    const name = mainFile(job.files)?.name ?? title;
    toast.success(
      job.options.downloadToBrowser === false
        ? i18n._(msg`Saved ${name}.`)
        : i18n._(msg`Downloaded ${name}.`),
    );
  } else if (job.state === "failed") {
    toast.error(i18n._(msg`Couldn't download ${title}.`));
  } else if (job.state === "cancelled") {
    toast(i18n._(msg`Cancelled ${title}.`));
  }
}

const stateRank: Record<JobState, number> = {
  queued: 0,
  running: 1,
  completed: 2,
  failed: 2,
  cancelled: 2,
};

function never(): Promise<never> {
  return new Promise<never>(() => {});
}

function newer(answer: Job, known: Job | undefined): Job {
  return known && stateRank[known.state] >= stateRank[answer.state]
    ? known
    : answer;
}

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
  eventsHeld = false,
  refused: refusedByInfo = false,
}: JobsProviderProps) {
  const retryMs = useRef(eventsRetryMs);
  retryMs.current = eventsRetryMs;
  const [jobs, setJobs] = useState<Job[]>([]);
  const [records, setRecords] = useState<HistoryRecord[]>([]);
  const [listed, setListed] = useState(false);
  const [signInRequest, setSignInRequest] = useState(0);
  const [refusedLater, setRefusedLater] = useState(false);
  const refused = refusedByInfo || refusedLater;
  const refuse = useEventCallback((error: unknown): boolean => {
    if (!isSignInRequired(error)) return false;
    setRefusedLater(true);
    return true;
  });
  const fail = useEventCallback((error: unknown): Promise<never> => {
    if (refuse(error)) return never();
    throw error;
  });
  const createdHere = useRef(new Set<string>());
  const seen = useRef(new Set<string>());
  const lastState = useRef(new Map<string, JobState>());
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
    const file = mainFile(job.files);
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
        const caughtUp: HistoryRecord[] = [];
        for (const r of rs) {
          seen.current.add(r.id);
          const known = latest.current.get(r.id);
          if (!known) continue;
          caughtUp.push(toRecord(known));
          recordJob(known).catch(() => {});
        }
        setRecords((current) => [...rs, ...caughtUp].reduce(upsert, current));
      },
      () => {},
    );
    return () => {
      live = false;
    };
  }, []);

  useEffect(() => {
    if (typeof EventSource === "undefined" || refused || eventsHeld) return;
    let stopped = false;
    let lastRefetch = 0;
    const refetch = async () => {
      const n = ++lastRefetch;
      const flight: InFlight = { touched: new Set(), removed: new Set() };
      inFlight.current = flight;
      const res = await gen.listJobs().finally(() => {
        if (inFlight.current === flight) inFlight.current = undefined;
      });
      if (stopped || n !== lastRefetch) return;
      if (res.status === 403) {
        refuse(new ProblemError(res.status, res.data));
        return;
      }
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
        onGiveUp: () =>
          getInfo().then(
            () => true,
            (error: unknown) => !refuse(error),
          ),
      },
      { retryMs: () => retryMs.current ?? defaultRetryMs },
    );
    return () => {
      stopped = true;
      stop();
    };
  }, [observe, refuse, refused, eventsHeld]);

  const submit = useEventCallback(async (request: CreateJobRequest) => {
    const job = await createJob(request).catch(fail);
    const title = jobTitle(job.url, mainFirst(job.files), job.meta);
    toast(i18n._(msg`Queued ${title}.`));
    createdHere.current.add(job.id);
    seen.current.add(job.id);
    inFlight.current?.touched.add(job.id);
    const newest = newer(job, latest.current.get(job.id));
    lastState.current.set(job.id, job.state);
    observe(newest);
    setJobs((js) => applyEvent(js, { type: "job", job: newest }));
    return newest;
  });

  const cancel = useEventCallback(async (id: string) => {
    const res = await gen.cancelJob(encodeURIComponent(id));
    if (res.status !== 200) {
      return fail(new ProblemError(res.status, res.data));
    }
    const job = newer(res.data, latest.current.get(id));
    inFlight.current?.touched.add(id);
    observe(job);
    setJobs((js) => applyEvent(js, { type: "job", job }));
  });

  const remove = useEventCallback(async (id: string) => {
    const res = await gen.deleteJob(encodeURIComponent(id));
    if (res.status !== 204) {
      return fail(new ProblemError(res.status, res.data));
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
    const before = await listHistory();
    await clearRecords();
    seen.current.clear();
    setRecords([]);
    const undo = async () => {
      await restoreRecords(before);
      for (const r of before) seen.current.add(r.id);
      setRecords((current) => before.reduce(upsert, current));
    };
    toast(i18n._(msg`Cleared the history.`), {
      action: { label: i18n._(msg`Undo`), onClick: () => void undo() },
    });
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
        <RefusedContext.Provider value={refused}>
          {children}
        </RefusedContext.Provider>
      </JobsStateContext.Provider>
    </JobActionsContext.Provider>
  );
}

export function useJobsState(): JobsState {
  const v = useContext(JobsStateContext);
  if (!v) throw new Error("useJobsState must be used inside a JobsProvider.");
  return v;
}

export function useRefused(): boolean {
  return useContext(RefusedContext);
}

export function useJobActions(): JobActions {
  const v = useContext(JobActionsContext);
  if (!v) throw new Error("useJobActions must be used inside a JobsProvider.");
  return v;
}

export function useJobs(): JobsContextValue {
  return { ...useJobsState(), ...useJobActions() };
}
