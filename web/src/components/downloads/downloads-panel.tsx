import { InboxIcon, XIcon } from "lucide-react";
import {
  memo,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { useEventCallback, useMediaQuery } from "usehooks-ts";
import type { Job, JobState } from "@/api/client.ts";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";
import { useJobsState } from "@/lib/jobs-context.tsx";
import { useCardActions } from "./card-actions.ts";
import { jobTitle, stepLabel } from "./format.ts";
import { ExpiredCard, JobCard, type SaveFolders } from "./job-card.tsx";
import { ResizeHandle, usePanelWidth } from "./resize-handle.tsx";

// The Downloads panel (design brief: Downloads panel): docked on the right
// on wide screens, a Sheet on narrow ones. The server's jobs come first, then
// this browser's records the server no longer holds, as Expired. A visually
// hidden status line announces state changes; the list itself is not live,
// so progress doesn't flood a screen reader. The docked panel's left edge
// is a handle that resizes it (resize-handle.tsx); the Sheet is full width.

/** Where the panel docks; below it, the panel is a Sheet. */
export const wideQuery = "(min-width: 1024px)";

export type DownloadsPanelProps = {
  id: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** From /api/info, to show where a file was saved. */
  saveFolders?: SaveFolders;
  /** Where the narrow Sheet sends focus as it closes; Radix's default otherwise. */
  onCloseAutoFocus?: (event: Event) => void;
};

function noop() {}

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

type Seen = { state: JobState; step: string | undefined };

/**
 * The jobs whose state or step changed since the last render, as one
 * sentence each. Percentages are never announced.
 */
function useStateChanges(jobs: Job[]): string {
  const last = useRef(new Map<string, Seen>());
  const [line, setLine] = useState("");
  useEffect(() => {
    const changed: string[] = [];
    for (const j of jobs) {
      const prev = last.current.get(j.id);
      const step = j.progress?.step;
      const title = jobTitle(j.url, j.files, j.meta);
      if (prev === undefined) continue;
      if (prev.state !== j.state) {
        changed.push(`${title}: ${stateLabel[j.state]}.`);
      } else if (step !== undefined && prev.step !== step) {
        changed.push(`${title}: ${stepLabel(step)}.`);
      }
    }
    last.current = new Map(
      jobs.map((j) => [j.id, { state: j.state, step: j.progress?.step }]),
    );
    if (changed.length > 0) setLine(changed.join(" "));
  }, [jobs]);
  return line;
}

const PanelBody = memo(function PanelBody({
  saveFolders,
  onNeedCookies,
}: {
  saveFolders?: SaveFolders;
  onNeedCookies: () => void;
}) {
  const { jobs, expired } = useJobsState();
  const { onCancel, onRetry, onRemove, onClear } =
    useCardActions(onNeedCookies);
  const changes = useStateChanges(jobs);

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
        <div className="flex flex-col items-center px-5 pt-6 pb-5 text-center text-sm">
          <InboxIcon
            className="mb-3 size-10 text-muted-foreground"
            aria-hidden="true"
          />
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
            onClick={onClear}
            className="inline-flex h-11 items-center rounded-full px-3 text-[13px] text-muted-foreground transition-colors outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring md:h-8"
          >
            Clear history
          </button>
        </div>
      )}
    </div>
  );
});

function Summary() {
  const { jobs } = useJobsState();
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
  onClose,
}: {
  title: ReactNode;
  subtitle: ReactNode;
  onClose: () => void;
}) {
  return (
    <div className="flex items-center justify-between gap-3 border-b px-5 py-4">
      <div>
        {title}
        {subtitle}
      </div>
      <CloseButton onClick={onClose} />
    </div>
  );
}

export function DownloadsPanel({
  id,
  open,
  onOpenChange,
  saveFolders,
  onCloseAutoFocus,
}: DownloadsPanelProps) {
  const wide = useMediaQuery(wideQuery);
  const headingId = useId();
  const close = useEventCallback(() => onOpenChange(false));

  if (!wide) {
    return (
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent
          id={id}
          side="right"
          showCloseButton={false}
          onCloseAutoFocus={onCloseAutoFocus}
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
            onClose={close}
          />
          <PanelBody saveFolders={saveFolders} onNeedCookies={close} />
        </SheetContent>
      </Sheet>
    );
  }

  if (!open) return null;
  return (
    <DockedPanel
      id={id}
      headingId={headingId}
      saveFolders={saveFolders}
      onClose={close}
    />
  );
}

function DockedPanel({
  id,
  headingId,
  saveFolders,
  onClose,
}: {
  id: string;
  headingId: string;
  saveFolders?: SaveFolders;
  onClose: () => void;
}) {
  const panel = useRef<HTMLElement>(null);
  const { width, max, setWidth } = usePanelWidth();
  return (
    <aside
      ref={panel}
      id={id}
      aria-labelledby={headingId}
      style={{ width }}
      className="relative flex max-h-svh flex-none flex-col border-l bg-card md:sticky md:top-0"
    >
      <ResizeHandle
        controls={id}
        panel={panel}
        width={width}
        max={max}
        onResize={setWidth}
      />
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
        onClose={onClose}
      />
      <PanelBody saveFolders={saveFolders} onNeedCookies={noop} />
    </aside>
  );
}
