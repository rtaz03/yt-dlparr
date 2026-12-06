// Text for the Downloads panel's cards: titles, option summaries, sizes and
// progress, including the progress bar's aria-valuetext.

import type { Options, Progress } from "@/api/client.ts";
import type { JobKind } from "@/api/gen/api.schemas.ts";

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

function plural(n: number, word: string): string {
  return `${n} ${word}${n === 1 ? "" : "s"}`;
}

function etaWords(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  if (s < 60) return plural(s, "second");
  if (s < 3600) return plural(Math.round(s / 60), "minute");
  return plural(Math.round(s / 3600), "hour");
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

const audioNames: Record<string, string> = {
  mp3: "MP3",
  m4a: "M4A",
  opus: "Opus",
  flac: "FLAC",
  wav: "WAV",
  best: "Best format",
};

const containerNames: Record<string, string> = {
  mp4: "MP4",
  mkv: "MKV",
  webm: "WebM",
};

/** "Video · 1080p MP4" or "Audio · MP3", from the options and defaults. */
export function optionsSummary(kind: JobKind, o: Options): string {
  if (kind === "audio") {
    return `Audio · ${audioNames[o.audioFormat ?? "mp3"]}`;
  }
  const q = o.videoQuality ?? "best";
  const quality = q === "best" ? "Best" : `${q}p`;
  return `Video · ${quality} ${containerNames[o.videoContainer ?? "mp4"]}`;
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
