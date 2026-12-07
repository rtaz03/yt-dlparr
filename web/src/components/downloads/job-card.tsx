import { msg } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import { ChevronRightIcon, DownloadIcon, ExternalLinkIcon } from "lucide-react";
import { Progress as ProgressPrimitive } from "radix-ui";
import { memo, type ReactNode, useId } from "react";
import { fileUrl, type Job, type Progress } from "@/api/client.ts";
import type { JobMeta } from "@/api/gen/api.schemas.ts";
import { Badge } from "@/components/ui/badge.tsx";
import { i18n } from "@/i18n/i18n.ts";
import { messageFor } from "@/i18n/messages.ts";
import { useLocale } from "@/i18n/use-locale.ts";
import { withValue } from "@/i18n/with-value.tsx";
import type { HistoryRecord } from "@/lib/history.ts";
import { mainFile, mainFirst } from "@/lib/job-files.ts";
import {
  doneSummary,
  formatBytes,
  formatPercent,
  isDownloadStep,
  jobTitle,
  optionsSummary,
  originalPage,
  progressValueText,
  savedLocation,
  sourceLine,
  stepDetail,
  stepHeadline,
  stepLabel,
} from "./format.ts";

export type SaveFolders = { video: string | null; audio: string | null };

type Tone = "neutral" | "failed";

function StateBadge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <Badge
      variant={tone === "failed" ? "destructive" : "secondary"}
      className={`h-auto self-start px-2.5 py-0.5 ${tone === "failed" ? "bg-destructive-subtle text-destructive-subtle-foreground" : ""}`}
    >
      {children}
    </Badge>
  );
}

const actionClass =
  "inline-flex h-11 items-center gap-1.5 rounded-full border border-input px-3 text-[13px] text-foreground transition-colors outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-surface md:h-8";

function Action({
  onClick,
  label,
  children,
}: {
  onClick: () => void;
  label?: string;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      className={actionClass}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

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
  useLocale();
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
    <div title={title} className="flex min-w-0">
      <a
        href={page.href}
        target="_blank"
        rel="noopener noreferrer"
        referrerPolicy="no-referrer"
        className="group inline-flex min-w-0 items-start gap-1 rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-surface"
      >
        <span
          id={id}
          className={`${clamp} underline-offset-2 group-hover:underline group-focus-visible:underline`}
        >
          {title}
        </span>
        <ExternalLinkIcon
          className="mt-[3px] size-3.5 shrink-0 text-muted-foreground rtl:-scale-x-100"
          aria-hidden="true"
        />
        <span className="sr-only">{`, ${page.label}`}</span>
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
          <div className="text-xs text-muted-foreground">{meta}</div>
        </div>
        {badge}
      </div>
      {children}
    </article>
  );
}

function SavedTo({ folder, path }: { folder: string | null; path: string }) {
  const { t } = useLingui();
  const location = savedLocation(folder, path);
  return (
    <div className="text-xs text-muted-foreground [overflow-wrap:anywhere]">
      {withValue(t`Saved to ${location}`, location, (v) => (
        <span
          dir="ltr"
          className="font-mono text-soft-foreground [overflow-wrap:anywhere]"
        >
          {v}
        </span>
      ))}
    </div>
  );
}

function roleLabel(file: Job["files"][number], kind: Job["kind"]): string {
  if (file.role === "nfo") return i18n._(msg`Metadata for Jellyfin`);
  return kind === "audio" ? i18n._(msg`Audio`) : i18n._(msg`Video`);
}

function startFile(url: string, name: string) {
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.append(a);
  a.click();
  a.remove();
}

function FileList({ job }: { job: Job }) {
  const { t } = useLingui();
  const files = mainFirst(job.files);
  const count = files.length;
  return (
    <details className="group text-xs">
      <summary className="flex h-11 w-fit cursor-pointer items-center rounded-full px-1 text-[13px] text-foreground outline-none select-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-surface md:h-8">
        <ChevronRightIcon
          className="me-1 size-3.5 transition-transform group-open:rotate-90 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-open:-rotate-90"
          aria-hidden="true"
        />
        {t`Files (${count})`}
      </summary>
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {files.map((f) => (
          <li key={f.id} className="flex flex-col">
            <span className="text-muted-foreground">
              {`${roleLabel(f, job.kind)} · ${formatBytes(f.size)}`}
            </span>
            <a
              href={fileUrl(job.id, f.id)}
              download={f.name}
              aria-label={
                f.role === "nfo"
                  ? t`${f.name}, metadata for Jellyfin`
                  : undefined
              }
              className="inline-flex min-h-11 min-w-0 items-center rounded-sm text-soft-foreground underline underline-offset-2 outline-none [overflow-wrap:anywhere] focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-surface md:min-h-8"
            >
              {f.name}
            </a>
          </li>
        ))}
      </ul>
      <p className="text-muted-foreground">
        {t`Keep the files together with the same names so Jellyfin can pair them. Your browser may ask to allow several downloads.`}
      </p>
    </details>
  );
}

function ProgressBar({ progress }: { progress: Progress }) {
  const { t } = useLingui();
  const download = isDownloadStep(progress.step);
  const value = download ? progress.percent : progress.stepPercent;
  const label = download ? t`Download progress` : stepLabel(progress.step);
  const valueText =
    value === null
      ? undefined
      : download
        ? progressValueText(progress)
        : formatPercent(value);
  return (
    <ProgressPrimitive.Root
      value={value}
      max={100}
      aria-label={label}
      aria-valuetext={valueText}
      className="relative h-1.5 w-full overflow-hidden rounded-full bg-muted"
    >
      {value === null ? (
        <ProgressPrimitive.Indicator className="h-full w-2/5 animate-indeterminate rounded-full bg-primary motion-reduce:w-full motion-reduce:animate-none motion-reduce:opacity-50" />
      ) : (
        <ProgressPrimitive.Indicator
          className="h-full bg-primary transition-[width] motion-reduce:transition-none"
          style={{ width: `${value}%` }}
        />
      )}
    </ProgressPrimitive.Root>
  );
}

function StepLines({ progress }: { progress: Progress }) {
  const done = doneSummary(progress);
  const detail = stepDetail(progress);
  return (
    <div className="flex min-w-0 flex-col text-xs">
      {detail && (
        <span className="text-muted-foreground tabular-nums">{detail}</span>
      )}
      {done && (
        <span className="text-muted-foreground [overflow-wrap:anywhere]">
          {done}
        </span>
      )}
    </div>
  );
}

function phaseLabel(phase: NonNullable<Job["phase"]>): string {
  switch (phase) {
    case "downloading":
      return i18n._(msg`Downloading`);
    case "postprocessing":
      return i18n._(msg`Processing`);
    case "saving":
      return i18n._(msg`Saving`);
  }
}

function failureText(job: Job): string | null {
  const m = job.errorMessage;
  if (m && m.code !== "ytdlp_error") return messageFor(m);
  return job.error;
}

export type JobCardProps = {
  job: Job;
  saveFolders?: SaveFolders;
  onCancel: (id: string) => void;
  onRetry: (job: Job) => void;
  onRemove: (id: string) => void;
};

export const JobCard = memo(function JobCard({
  job,
  saveFolders,
  onCancel,
  onRetry,
  onRemove,
}: JobCardProps) {
  const { t } = useLingui();
  const title = jobTitle(job.url, mainFirst(job.files), job.meta);
  const summary = optionsSummary(job.kind, job.options);
  const folder = saveFolders?.[job.kind] ?? null;

  if (job.state === "queued") {
    return (
      <CardShell
        title={title}
        url={job.url}
        source={job.meta}
        meta={t`${summary} · waiting for a slot`}
        badge={<StateBadge tone="neutral">{t`Queued`}</StateBadge>}
      >
        <div>
          <Action onClick={() => onCancel(job.id)}>{t`Cancel`}</Action>
        </div>
      </CardShell>
    );
  }

  if (job.state === "running") {
    const phase = job.phase ?? "downloading";
    const p = job.progress;
    return (
      <CardShell
        title={title}
        url={job.url}
        source={job.meta}
        meta={summary}
        badge={<StateBadge tone="neutral">{phaseLabel(phase)}</StateBadge>}
      >
        {p && (
          <>
            <div className="text-xs font-medium">{stepHeadline(p)}</div>
            <ProgressBar progress={p} />
          </>
        )}
        <div className="flex items-center justify-between gap-2">
          {p ? (
            <StepLines progress={p} />
          ) : (
            <span className="text-xs text-muted-foreground">
              {t`${phaseLabel(phase)}…`}
            </span>
          )}
          <Action onClick={() => onCancel(job.id)}>{t`Cancel`}</Action>
        </div>
      </CardShell>
    );
  }

  if (job.state === "completed") {
    const file = mainFile(job.files);
    return (
      <CardShell
        title={title}
        url={job.url}
        source={job.meta}
        meta={file ? `${summary} · ${formatBytes(file.size)}` : summary}
        badge={<StateBadge tone="neutral">{t`Done`}</StateBadge>}
      >
        {file?.savedPath && <SavedTo folder={folder} path={file.savedPath} />}
        <div className="flex flex-wrap gap-2">
          {file && (
            <a
              href={fileUrl(job.id, file.id)}
              download={file.name}
              aria-label={t`Download ${file.name} from ${title}`}
              className={actionClass}
            >
              <DownloadIcon className="size-3.5" aria-hidden="true" />
              {t`Download`}
            </a>
          )}
          {job.files.length > 1 && (
            <Action
              label={t`Download all ${job.files.length} files of ${title}`}
              onClick={() => {
                for (const f of mainFirst(job.files)) {
                  startFile(fileUrl(job.id, f.id), f.name);
                }
              }}
            >
              <DownloadIcon className="size-3.5" aria-hidden="true" />
              {t`Download all`}
            </Action>
          )}
          <Action onClick={() => onRemove(job.id)}>{t`Remove`}</Action>
        </div>
        {job.files.length > 1 && <FileList job={job} />}
      </CardShell>
    );
  }

  const failed = job.state === "failed";
  const error = failureText(job);
  return (
    <CardShell
      title={title}
      url={job.url}
      source={job.meta}
      meta={summary}
      badge={
        <StateBadge tone={failed ? "failed" : "neutral"}>
          {failed ? t`Failed` : t`Cancelled`}
        </StateBadge>
      }
    >
      {failed && error && (
        <pre className="m-0 rounded-[10px] border border-divider bg-background px-2.5 py-2 font-mono text-xs whitespace-pre-wrap text-soft-foreground [overflow-wrap:anywhere]">
          {error}
        </pre>
      )}
      {failed && job.options.useCookies && (
        <p className="text-xs text-muted-foreground">
          {t`Your cookies may have expired. Export them again in Advanced options, Sign-in.`}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Action onClick={() => onRetry(job)}>{t`Retry`}</Action>
        <Action onClick={() => onRemove(job.id)}>{t`Remove`}</Action>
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

export const ExpiredCard = memo(function ExpiredCard({
  record,
  saveFolders,
  onRetry,
  onRemove,
}: ExpiredCardProps) {
  const { t } = useLingui();
  const summary = optionsSummary(record.kind, record.options);
  const folder = saveFolders?.[record.kind] ?? null;
  const saved = record.files.find((f) => f.savedPath)?.savedPath;
  return (
    <CardShell
      title={jobTitle(record.url, record.files, record.meta)}
      url={record.url}
      source={record.meta}
      meta={t`${summary} · expired`}
      badge={<StateBadge tone="neutral">{t`Expired`}</StateBadge>}
    >
      {saved && <SavedTo folder={folder} path={saved} />}
      <div className="flex flex-wrap gap-2">
        <Action onClick={() => onRetry(record)}>{t`Retry`}</Action>
        <Action onClick={() => onRemove(record.id)}>{t`Remove`}</Action>
      </div>
    </CardShell>
  );
});
