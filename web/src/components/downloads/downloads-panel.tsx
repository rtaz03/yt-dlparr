import { msg, plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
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
import { i18n } from "@/i18n/i18n.ts";
import { localeDir } from "@/i18n/locales.ts";
import { useLocale } from "@/i18n/use-locale.ts";
import { useJobsState } from "@/lib/jobs-context.tsx";
import { useCardActions } from "./card-actions.ts";
import { jobTitle, stepLabel } from "./format.ts";
import { ExpiredCard, JobCard, type SaveFolders } from "./job-card.tsx";
import { ResizeHandle, usePanelWidth } from "./resize-handle.tsx";

export const wideQuery = "(min-width: 1024px)";

export type DownloadsPanelProps = {
  id: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  saveFolders?: SaveFolders;
  onCloseAutoFocus?: (event: Event) => void;
};

function noop() {}

function summary(running: number, queued: number): string {
  if (running === 0 && queued === 0) return i18n._(msg`Nothing running`);
  return i18n._(
    msg`${plural(running, { other: "# running" })} · ${plural(queued, { other: "# queued" })}`,
  );
}

function stateLabel(state: JobState): string {
  switch (state) {
    case "queued":
      return i18n._(msg`Queued`);
    case "running":
      return i18n._(msg`Downloading`);
    case "completed":
      return i18n._(msg`Done`);
    case "failed":
      return i18n._(msg`Failed`);
    case "cancelled":
      return i18n._(msg`Cancelled`);
  }
}

type Seen = { state: JobState; step: string | undefined };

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
        const state = stateLabel(j.state);
        changed.push(i18n._(msg`${title}: ${state}.`));
      } else if (step !== undefined && prev.step !== step) {
        const label = stepLabel(step);
        changed.push(i18n._(msg`${title}: ${label}.`));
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
  const { t } = useLingui();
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
        aria-label={t`Downloads`}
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
          <p className="font-medium">{t`No downloads yet.`}</p>
          <p className="text-muted-foreground">
            {t`Paste a link and press Download. Jobs show up here.`}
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
            {t`Clear history`}
          </button>
        </div>
      )}
    </div>
  );
});

function Summary() {
  useLocale();
  const { jobs } = useJobsState();
  const running = jobs.filter((j) => j.state === "running").length;
  const queued = jobs.filter((j) => j.state === "queued").length;
  return <>{summary(running, queued)}</>;
}

const closeClass =
  "grid size-11 place-items-center rounded-full border border-input bg-surface transition-colors outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background md:size-9";

function CloseButton({ onClick }: { onClick: () => void }) {
  const { t } = useLingui();
  return (
    <button
      type="button"
      aria-label={t`Close downloads`}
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
  const { t, i18n: active } = useLingui();
  const wide = useMediaQuery(wideQuery);
  const rtl = localeDir(active.locale) === "rtl";
  const headingId = useId();
  const close = useEventCallback(() => onOpenChange(false));

  if (!wide) {
    return (
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent
          id={id}
          side={rtl ? "left" : "right"}
          showCloseButton={false}
          onCloseAutoFocus={onCloseAutoFocus}
          className="gap-0 border-s bg-card p-0 data-[side=left]:w-full data-[side=right]:w-full data-[side=left]:sm:max-w-[420px] data-[side=right]:sm:max-w-[420px]"
        >
          <PanelHeader
            title={
              <SheetTitle className="text-base font-medium">
                {t`Downloads`}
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
  const { t } = useLingui();
  const panel = useRef<HTMLElement>(null);
  const { width, max, setWidth } = usePanelWidth();
  return (
    <aside
      ref={panel}
      id={id}
      aria-labelledby={headingId}
      style={{ width }}
      className="relative flex max-h-svh flex-none flex-col border-s bg-card md:sticky md:top-0"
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
            {t`Downloads`}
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
