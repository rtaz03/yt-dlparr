import { XIcon } from "lucide-react";
import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { toast } from "sonner";
import type { Job, JobState } from "@/api/client.ts";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";
import { type RetrySource, useJobs } from "@/lib/jobs-context.tsx";
import { jobTitle } from "./format.ts";
import { ExpiredCard, JobCard, type SaveFolders } from "./job-card.tsx";

// The Downloads panel (design brief: Downloads panel): docked on the right
// on wide screens, a Sheet on narrow ones. The server's jobs come first, then
// this browser's records the server no longer holds, as Expired. A visually
// hidden status line announces state changes; the list itself is not live,
// so progress doesn't flood a screen reader.

const wideQuery = "(min-width: 1024px)";

function wideMedia(): MediaQueryList | undefined {
  return typeof window.matchMedia === "function"
    ? window.matchMedia(wideQuery)
    : undefined;
}

function useWide(): boolean {
  const [wide, setWide] = useState(() => wideMedia()?.matches ?? true);
  useEffect(() => {
    const m = wideMedia();
    if (!m) return;
    const onChange = () => setWide(m.matches);
    onChange();
    m.addEventListener("change", onChange);
    return () => m.removeEventListener("change", onChange);
  }, []);
  return wide;
}

export type DownloadsPanelProps = {
  id: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** From /api/info, to show where a file was saved. */
  saveFolders?: SaveFolders;
};

const needsCookies =
  "Load your cookies in Advanced options, Sign-in, then retry.";

function errorText(err: unknown): string {
  return err instanceof Error && err.message
    ? err.message
    : "Something went wrong. Try again.";
}

function summary(running: number, queued: number): string {
  if (running === 0 && queued === 0) return "Nothing running";
  return `${running} running · ${queued} queued`;
}

const stateLabel: Record<JobState, string> = {
  queued: "Queued",
  running: "Downloading",
  completed: "Done",
  failed: "Failed",
  cancelled: "Cancelled",
};

/** The jobs whose state changed since the last render, as one sentence each. */
function useStateChanges(jobs: Job[]): string {
  const last = useRef(new Map<string, JobState>());
  const [line, setLine] = useState("");
  useEffect(() => {
    const changed: string[] = [];
    for (const j of jobs) {
      const prev = last.current.get(j.id);
      if (prev !== undefined && prev !== j.state) {
        changed.push(`${jobTitle(j.url, j.files)}: ${stateLabel[j.state]}.`);
      }
    }
    last.current = new Map(jobs.map((j) => [j.id, j.state]));
    if (changed.length > 0) setLine(changed.join(" "));
  }, [jobs]);
  return line;
}

function PanelBody({
  saveFolders,
  onNeedCookies,
}: {
  saveFolders?: SaveFolders;
  onNeedCookies: () => void;
}) {
  const { jobs, expired, cancel, remove, retry, clearHistory } = useJobs();
  const changes = useStateChanges(jobs);

  const run = (action: Promise<unknown>) => {
    action.catch((err: unknown) => toast.error(errorText(err)));
  };
  const onRetry = (source: RetrySource) =>
    run(
      retry(source).then((result) => {
        if (result === "needs-cookies") {
          toast.info(needsCookies);
          onNeedCookies();
        }
      }),
    );
  const onCancel = (id: string) => run(cancel(id));
  const onRemove = (id: string) => run(remove(id));

  const empty = jobs.length === 0 && expired.length === 0;
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <p role="status" className="sr-only">
        {changes}
      </p>
      <ul
        aria-label="Downloads"
        className="flex min-h-0 flex-col gap-2.5 overflow-y-auto p-4"
      >
        {jobs.map((job) => (
          <li key={job.id}>
            <JobCard
              job={job}
              saveFolders={saveFolders}
              onCancel={onCancel}
              onRetry={onRetry}
              onRemove={onRemove}
            />
          </li>
        ))}
        {expired.map((record) => (
          <li key={record.id}>
            <ExpiredCard
              record={record}
              saveFolders={saveFolders}
              onRetry={onRetry}
              onRemove={onRemove}
            />
          </li>
        ))}
      </ul>
      {empty && (
        <div className="px-5 pb-5 text-sm">
          <p className="font-medium">No downloads yet.</p>
          <p className="text-muted-foreground">
            Paste a link and press Download. Jobs show up here.
          </p>
        </div>
      )}
      {expired.length > 0 && (
        <div className="mt-auto border-t px-4 py-3">
          <button
            type="button"
            onClick={() => run(clearHistory())}
            className="inline-flex h-11 items-center rounded-full px-3 text-[13px] text-muted-foreground transition-colors outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring md:h-8"
          >
            Clear history
          </button>
        </div>
      )}
    </div>
  );
}

function Summary() {
  const { jobs } = useJobs();
  const running = jobs.filter((j) => j.state === "running").length;
  const queued = jobs.filter((j) => j.state === "queued").length;
  return <>{summary(running, queued)}</>;
}

const closeClass =
  "grid size-11 place-items-center rounded-full border border-input bg-surface transition-colors outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background md:size-9";

function CloseButton({ onClick }: { onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label="Close downloads"
      onClick={onClick}
      className={closeClass}
    >
      <XIcon className="size-4" aria-hidden="true" />
    </button>
  );
}

function PanelHeader({
  title,
  subtitle,
  close,
}: {
  title: ReactNode;
  subtitle: ReactNode;
  close: ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-3 border-b px-5 py-4">
      <div>
        {title}
        {subtitle}
      </div>
      {close}
    </div>
  );
}

export function DownloadsPanel({
  id,
  open,
  onOpenChange,
  saveFolders,
}: DownloadsPanelProps) {
  const wide = useWide();
  const headingId = useId();
  const close = () => onOpenChange(false);

  if (!wide) {
    return (
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent
          id={id}
          side="right"
          showCloseButton={false}
          className="gap-0 border-l bg-card p-0 data-[side=right]:w-full data-[side=right]:sm:max-w-[420px]"
        >
          <PanelHeader
            title={
              <SheetTitle className="text-base font-medium">
                Downloads
              </SheetTitle>
            }
            subtitle={
              <SheetDescription className="text-xs">
                <Summary />
              </SheetDescription>
            }
            close={<CloseButton onClick={close} />}
          />
          <PanelBody saveFolders={saveFolders} onNeedCookies={close} />
        </SheetContent>
      </Sheet>
    );
  }

  if (!open) return null;
  return (
    <aside
      id={id}
      aria-labelledby={headingId}
      className="flex max-h-svh min-w-0 flex-[1_1_380px] flex-col border-l bg-card md:sticky md:top-0 md:max-w-[420px]"
    >
      <PanelHeader
        title={
          <h2 id={headingId} className="text-base font-medium">
            Downloads
          </h2>
        }
        subtitle={
          <p className="text-xs text-muted-foreground">
            <Summary />
          </p>
        }
        close={<CloseButton onClick={close} />}
      />
      <PanelBody saveFolders={saveFolders} onNeedCookies={() => {}} />
    </aside>
  );
}
