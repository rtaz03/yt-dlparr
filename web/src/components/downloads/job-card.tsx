import { DownloadIcon, ExternalLinkIcon } from "lucide-react";
import { Progress as ProgressPrimitive } from "radix-ui";
import { memo, type ReactNode, useId } from "react";
import { fileUrl, type Job, type Progress } from "@/api/client.ts";
import type { JobMeta } from "@/api/gen/api.schemas.ts";
import type { HistoryRecord } from "@/lib/history.ts";
import {
  formatBytes,
  jobTitle,
  optionsSummary,
  originalPage,
  playlistLine,
  progressLine,
  progressValueText,
  savedLocation,
  sourceLine,
} from "./format.ts";

export type SaveFolders = { video: string | null; audio: string | null };

type Tone = "neutral" | "done" | "failed";

const toneClass: Record<Tone, string> = {
  neutral: "bg-muted text-foreground",
  done: "bg-green-500/15 text-green-300",
  failed: "bg-red-500/15 text-red-300",
};

function StateBadge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <span
      className={`shrink-0 self-start rounded-full px-2.5 py-0.5 text-xs font-medium whitespace-nowrap ${toneClass[tone]}`}
    >
      {children}
    </span>
  );
}

const actionClass =
  "inline-flex h-11 items-center gap-1.5 rounded-full border border-input px-3 text-[13px] text-foreground transition-colors outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-surface md:h-8";

function Action({
  onClick,
  children,
}: {
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button type="button" className={actionClass} onClick={onClick}>
      {children}
    </button>
  );
}

// The heading links to the job's original page in a new tab, with no
// referrer; the card's name stays the heading's text alone.
function CardTitle({
  id,
  title,
  url,
  site,
}: {
  id: string;
  title: string;
  url: string;
  site?: string;
}) {
  const page = originalPage(url, site);
  const clamp = "line-clamp-2 font-medium [overflow-wrap:anywhere]";
  if (!page) {
    return (
      <div id={id} title={title} className={clamp}>
        {title}
      </div>
    );
  }
  return (
    <div title={title} className={clamp}>
      <a
        href={page.href}
        target="_blank"
        rel="noopener noreferrer"
        referrerPolicy="no-referrer"
        className="rounded-sm underline-offset-2 outline-none hover:underline focus-visible:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-surface"
      >
        <span id={id}>{title}</span>
        <ExternalLinkIcon
          className="ml-1 inline-block size-3.5 align-[-2px] text-muted-foreground"
          aria-hidden="true"
        />
        <span className="sr-only">, {page.label}</span>
      </a>
    </div>
  );
}

function CardShell({
  title,
  url,
  source,
  meta,
  badge,
  children,
}: {
  title: string;
  url: string;
  source?: JobMeta;
  meta: string;
  badge: ReactNode;
  children?: ReactNode;
}) {
  const titleId = useId();
  const from = sourceLine(source);
  const playlist = playlistLine(source);
  return (
    <article
      aria-labelledby={titleId}
      className="flex flex-col gap-2 rounded-[14px] border border-divider bg-surface p-3.5 text-sm"
    >
      <div className="flex justify-between gap-2">
        <div className="min-w-0">
          <CardTitle id={titleId} title={title} url={url} site={source?.site} />
          {from && (
            <div className="text-xs text-muted-foreground [overflow-wrap:anywhere]">
              {from}
            </div>
          )}
          {playlist && (
            <div className="text-xs text-muted-foreground [overflow-wrap:anywhere]">
              {playlist}
            </div>
          )}
          <div className="text-xs text-muted-foreground">{meta}</div>
        </div>
        {badge}
      </div>
      {children}
    </article>
  );
}

function SavedTo({ folder, path }: { folder: string | null; path: string }) {
  return (
    <div className="text-xs text-muted-foreground [overflow-wrap:anywhere]">
      Saved to{" "}
      <span className="font-mono text-soft-foreground">
        {savedLocation(folder, path)}
      </span>
    </div>
  );
}

function ProgressBar({ progress }: { progress: Progress }) {
  const value = progress.percent;
  return (
    <ProgressPrimitive.Root
      value={value}
      max={100}
      aria-label="Download progress"
      aria-valuetext={progressValueText(progress)}
      className="relative h-1.5 w-full overflow-hidden rounded-full bg-muted"
    >
      <ProgressPrimitive.Indicator
        className="h-full bg-primary transition-[width] motion-reduce:transition-none"
        style={{ width: `${value ?? 0}%` }}
      />
    </ProgressPrimitive.Root>
  );
}

const phaseLabel = {
  downloading: "Downloading",
  postprocessing: "Converting",
  saving: "Saving",
} as const;

export type JobCardProps = {
  job: Job;
  saveFolders?: SaveFolders;
  onCancel: (id: string) => void;
  onRetry: (job: Job) => void;
  onRemove: (id: string) => void;
};

/** A server job's card; memoised, so it re-renders only when its job does. */
export const JobCard = memo(function JobCard({
  job,
  saveFolders,
  onCancel,
  onRetry,
  onRemove,
}: JobCardProps) {
  const title = jobTitle(job.url, job.files, job.meta);
  const summary = optionsSummary(job.kind, job.options);
  const folder = saveFolders?.[job.kind] ?? null;

  if (job.state === "queued") {
    return (
      <CardShell
        title={title}
        url={job.url}
        source={job.meta}
        meta={`${summary} · waiting for a slot`}
        badge={<StateBadge tone="neutral">Queued</StateBadge>}
      >
        <div>
          <Action onClick={() => onCancel(job.id)}>Cancel</Action>
        </div>
      </CardShell>
    );
  }

  if (job.state === "running") {
    const phase = job.phase ?? "downloading";
    const p = job.progress;
    const showBar = phase === "downloading" && p !== null;
    const line = showBar ? progressLine(p) : `${phaseLabel[phase]}…`;
    return (
      <CardShell
        title={title}
        url={job.url}
        source={job.meta}
        meta={summary}
        badge={<StateBadge tone="neutral">{phaseLabel[phase]}</StateBadge>}
      >
        {showBar && <ProgressBar progress={p} />}
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs text-muted-foreground tabular-nums">
            {line}
          </span>
          <Action onClick={() => onCancel(job.id)}>Cancel</Action>
        </div>
      </CardShell>
    );
  }

  if (job.state === "completed") {
    const file = job.files[0];
    return (
      <CardShell
        title={title}
        url={job.url}
        source={job.meta}
        meta={file ? `${summary} · ${formatBytes(file.size)}` : summary}
        badge={<StateBadge tone="done">Done</StateBadge>}
      >
        {file?.savedPath && <SavedTo folder={folder} path={file.savedPath} />}
        <div className="flex flex-wrap gap-2">
          {file && (
            <a
              href={fileUrl(job.id, file.id)}
              download={file.name}
              aria-label={`Download ${file.name}`}
              className={actionClass}
            >
              <DownloadIcon className="size-3.5" aria-hidden="true" />
              Download
            </a>
          )}
          <Action onClick={() => onRemove(job.id)}>Remove</Action>
        </div>
      </CardShell>
    );
  }

  const failed = job.state === "failed";
  return (
    <CardShell
      title={title}
      url={job.url}
      source={job.meta}
      meta={summary}
      badge={
        <StateBadge tone={failed ? "failed" : "neutral"}>
          {failed ? "Failed" : "Cancelled"}
        </StateBadge>
      }
    >
      {failed && job.error && (
        <pre className="m-0 rounded-[10px] border border-divider bg-background px-2.5 py-2 font-mono text-xs whitespace-pre-wrap text-soft-foreground [overflow-wrap:anywhere]">
          {job.error}
        </pre>
      )}
      {failed && job.options.useCookies && (
        <p className="text-xs text-muted-foreground">
          Your cookies may have expired. Export them again in Advanced options,
          Sign-in.
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Action onClick={() => onRetry(job)}>Retry</Action>
        <Action onClick={() => onRemove(job.id)}>Remove</Action>
      </div>
    </CardShell>
  );
});

export type ExpiredCardProps = {
  record: HistoryRecord;
  saveFolders?: SaveFolders;
  onRetry: (record: HistoryRecord) => void;
  onRemove: (id: string) => void;
};

/** A job the server no longer holds, from this browser's history. */
export const ExpiredCard = memo(function ExpiredCard({
  record,
  saveFolders,
  onRetry,
  onRemove,
}: ExpiredCardProps) {
  const folder = saveFolders?.[record.kind] ?? null;
  const saved = record.files.find((f) => f.savedPath)?.savedPath;
  return (
    <CardShell
      title={jobTitle(record.url, record.files, record.meta)}
      url={record.url}
      source={record.meta}
      meta={`${optionsSummary(record.kind, record.options)} · expired`}
      badge={<StateBadge tone="neutral">Expired</StateBadge>}
    >
      {saved && <SavedTo folder={folder} path={saved} />}
      <div className="flex flex-wrap gap-2">
        <Action onClick={() => onRetry(record)}>Retry</Action>
        <Action onClick={() => onRemove(record.id)}>Remove</Action>
      </div>
    </CardShell>
  );
});
