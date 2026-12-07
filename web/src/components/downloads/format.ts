// Text for the Downloads panel's cards: titles, option summaries, sizes and
// progress, including the progress bar's aria-valuetext.

import { formatDistanceStrict } from "date-fns";
import type { Options, Progress } from "@/api/client.ts";
import type { JobKind } from "@/api/gen/api.schemas.ts";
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

export function formatEta(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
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
  return formatDistanceStrict(0, Math.max(0, seconds) * 1000, {
    roundingMethod: "round",
  });
}

function percentText(percent: number): string {
  return `${Math.round(percent)}%`;
}

/** The progress bar's aria-valuetext: "62%, about 30 seconds left". */
export function progressValueText(p: Progress): string {
  const head = p.percent === null ? "Size unknown" : percentText(p.percent);
  return p.eta === null ? head : `${head}, about ${etaWords(p.eta)} left`;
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

/** The file's name without its extension, else the URL without its scheme. */
export function jobTitle(url: string, files: readonly { name: string }[]) {
  const name = files[0]?.name;
  if (name) return name.replace(/\.[A-Za-z0-9]{1,5}$/, "");
  return url.replace(/^https?:\/\//i, "");
}

export function savedLocation(folder: string | null, savedPath: string) {
  if (!folder) return savedPath;
  return `${folder.replace(/\/+$/, "")}/${savedPath}`;
}
