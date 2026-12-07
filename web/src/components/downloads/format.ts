// Text for the Downloads panel's cards: titles, option summaries, sizes and
// progress, including the progress bar's aria-valuetext.

import { formatDistanceStrict } from "date-fns";
import type { Options, Progress } from "@/api/client.ts";
import type { JobKind, JobMeta } from "@/api/gen/api.schemas.ts";
import {
  audioFormats,
  labelOf,
  videoContainers,
  videoQualities,
} from "@/lib/option-labels.ts";

const units = ["B", "kB", "MB", "GB", "TB"];

/** Decimal units, one decimal place: 61.2 MB. */
export function formatBytes(n: number): string {
  let v = n;
  let u = 0;
  while (v >= 1000 && u < units.length - 1) {
    v /= 1000;
    u++;
  }
  const shown = u === 0 ? String(v) : String(Math.round(v * 10) / 10);
  return `${shown} ${units[u]}`;
}

/** The longest time left shown exactly; anything longer reads "99+ h". */
const maxEtaSeconds = 99 * 3600;

function etaSeconds(seconds: number): number | null {
  const s = Math.max(0, Math.round(seconds));
  return s > maxEtaSeconds || !Number.isFinite(s) ? null : s;
}

export function formatEta(seconds: number): string {
  const s = etaSeconds(seconds);
  if (s === null) return "99+ h";
  if (s < 60) return `${s} s`;
  if (s < 3600) {
    const rest = s % 60;
    return rest ? `${Math.floor(s / 60)} min ${rest} s` : `${s / 60} min`;
  }
  const min = Math.floor((s % 3600) / 60);
  const h = `${Math.floor(s / 3600)} h`;
  return min ? `${h} ${min} min` : h;
}

function etaWords(seconds: number): string {
  const s = etaSeconds(seconds);
  if (s === null) return "more than 99 hours left";
  const words = formatDistanceStrict(0, s * 1000, {
    roundingMethod: "round",
    unit: s < 60 ? "second" : s < 3600 ? "minute" : "hour",
  });
  return `about ${words} left`;
}

function percentText(percent: number): string {
  return `${Math.round(percent)}%`;
}

/** The progress bar's aria-valuetext: "62%, about 30 seconds left". */
export function progressValueText(p: Progress): string {
  const head = p.percent === null ? "Size unknown" : percentText(p.percent);
  return p.eta === null ? head : `${head}, ${etaWords(p.eta)}`;
}

/** The line under the bar: "62% · 8.4 MB/s · 30 s left". */
export function progressLine(p: Progress): string {
  const parts: string[] = [];
  if (p.percent !== null) parts.push(percentText(p.percent));
  if (p.speed !== null) parts.push(`${formatBytes(p.speed)}/s`);
  if (p.eta !== null) parts.push(`${formatEta(p.eta)} left`);
  return parts.join(" · ");
}

/** "Video · 1080p MP4" or "Audio · MP3", from the options and defaults. */
export function optionsSummary(kind: JobKind, o: Options): string {
  if (kind === "audio") {
    return `Audio · ${labelOf(audioFormats, o.audioFormat ?? "mp3")}`;
  }
  const quality = labelOf(videoQualities, o.videoQuality ?? "best");
  const container = labelOf(videoContainers, o.videoContainer ?? "mp4");
  return `Video · ${quality} ${container}`;
}

/**
 * The title yt-dlp reported, else the file's name without its extension,
 * else the URL without its scheme.
 */
export function jobTitle(
  url: string,
  files: readonly { name: string }[],
  meta?: JobMeta,
) {
  if (meta?.title) return meta.title;
  const name = files[0]?.name;
  if (name) return name.replace(/\.[A-Za-z0-9]{1,5}$/, "");
  return url.replace(/^https?:\/\//i, "");
}

const pad2 = (n: number) => String(n).padStart(2, "0");

/** "12:34", or "1:02:03" from an hour. */
export function formatDuration(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const rest = pad2(s % 60);
  return h > 0 ? `${h}:${pad2(m)}:${rest}` : `${m}:${rest}`;
}

/**
 * "YouTube · Blender · 12:34 · from Open Movies", without the parts yt-dlp
 * didn't report. A job downloads one item, so a playlist is only context.
 */
export function sourceLine(meta: JobMeta | undefined): string | null {
  if (!meta) return null;
  const parts = [meta.site, meta.uploader];
  if (meta.durationSeconds !== undefined) {
    parts.push(formatDuration(meta.durationSeconds));
  }
  if (meta.playlistTitle) parts.push(`from ${meta.playlistTitle}`);
  const shown = parts.filter((p): p is string => Boolean(p));
  return shown.length > 0 ? shown.join(" · ") : null;
}

/**
 * Where a card's heading links: the job's own URL, and what it says to a
 * screen reader after the heading ("opens on YouTube", or the host when
 * yt-dlp named no site). Null unless the URL is http or https, since history
 * records are local data.
 */
export function originalPage(
  url: string,
  site?: string,
): { href: string; label: string } | null {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return null;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
  return {
    href: url,
    label: `opens on ${site || parsed.hostname.replace(/^www\./, "")}`,
  };
}

export function savedLocation(folder: string | null, savedPath: string) {
  if (!folder) return savedPath;
  return `${folder.replace(/\/+$/, "")}/${savedPath}`;
}

type Step = Progress["step"];

const stepLabels: Record<Step, string> = {
  "download-video": "Downloading video",
  "download-audio": "Downloading audio",
  download: "Downloading",
  merge: "Merging video and audio",
  "extract-audio": "Extracting audio",
  "embed-thumbnail": "Embedding thumbnail",
  "embed-metadata": "Embedding metadata",
  sponsorblock: "Applying SponsorBlock",
  "embed-subtitles": "Embedding subtitles",
  convert: "Converting",
  save: "Saving to server",
  other: "Processing",
};

const doneLabels: Partial<Record<Step, string>> = {
  merge: "merged",
  "extract-audio": "audio extracted",
  "embed-thumbnail": "thumbnail embedded",
  "embed-metadata": "metadata embedded",
  sponsorblock: "SponsorBlock applied",
  "embed-subtitles": "subtitles embedded",
  convert: "converted",
};

export function isDownloadStep(step: Step): boolean {
  return step === "download" || step.startsWith("download-");
}

/** What the job is doing now, in words: "Merging video and audio". */
export function stepLabel(step: Step): string {
  return stepLabels[step];
}

/** The step, plus yt-dlp's retry: "Downloading video · Retrying (2/3)". */
export function stepHeadline(p: Progress): string {
  const label = stepLabel(p.step);
  return p.retry
    ? `${label} · Retrying (${p.retry.attempt}/${p.retry.max})`
    : label;
}

/** The line under the bar: speed and time left while downloading, else the step's percent. */
export function stepDetail(p: Progress): string {
  if (isDownloadStep(p.step)) return progressLine(p);
  return p.stepPercent === null ? "" : percentText(p.stepPercent);
}

/** Finished steps, collapsed: "Downloaded 7 GB · merged". */
export function doneSummary(p: Progress): string | null {
  const parts: string[] = [];
  if (p.doneSteps.some(isDownloadStep)) {
    parts.push(
      p.doneBytes > 0 ? `Downloaded ${formatBytes(p.doneBytes)}` : "Downloaded",
    );
  }
  for (const step of p.doneSteps) {
    const label = doneLabels[step];
    if (label) parts.push(label);
  }
  const line = parts.join(" · ");
  return line ? line.charAt(0).toUpperCase() + line.slice(1) : null;
}
