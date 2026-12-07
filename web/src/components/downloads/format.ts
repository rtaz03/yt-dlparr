import { msg } from "@lingui/core/macro";
import type { Options, Progress } from "@/api/client.ts";
import type { JobKind, JobMeta } from "@/api/gen/api.schemas.ts";
import { i18n } from "@/i18n/i18n.ts";
import {
  audioFormats,
  labelOf,
  videoContainers,
  videoQualities,
} from "@/lib/option-labels.ts";

const byteUnits = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte"];

function scaled(n: number): { value: number; unit: string } {
  let value = n;
  let u = 0;
  while (value >= 1000 && u < byteUnits.length - 1) {
    value /= 1000;
    u++;
  }
  return { value, unit: byteUnits[u] ?? "byte" };
}

const numberFormats = new Map<string, Intl.NumberFormat>();

function cached(key: string, make: () => Intl.NumberFormat) {
  let format = numberFormats.get(key);
  if (!format) {
    format = make();
    numberFormats.set(key, format);
  }
  return format;
}

function unitFormat(unit: string, unitDisplay: "narrow" | "short" | "long") {
  const locale = i18n.locale;
  return cached(
    `${locale}|${unit}|${unitDisplay}`,
    () =>
      new Intl.NumberFormat(locale, {
        style: "unit",
        unit,
        unitDisplay,
        maximumFractionDigits: 1,
      }),
  );
}

export function formatBytes(n: number): string {
  const { value, unit } = scaled(n);
  return unitFormat(unit, unit === "byte" ? "long" : "short").format(value);
}

function formatSpeed(bytesPerSecond: number): string {
  const { value, unit } = scaled(bytesPerSecond);
  return unitFormat(`${unit}-per-second`, "short").format(value);
}

const maxEtaSeconds = 99 * 3600;

function etaSeconds(seconds: number): number | null {
  const s = Math.max(0, Math.round(seconds));
  return s > maxEtaSeconds || !Number.isFinite(s) ? null : s;
}

const listFormats = new Map<string, Intl.ListFormat>();

function unitListFormat(locale: string): Intl.ListFormat {
  let format = listFormats.get(locale);
  if (!format) {
    format = new Intl.ListFormat(locale, { type: "unit", style: "narrow" });
    listFormats.set(locale, format);
  }
  return format;
}

function unitList(parts: [string, number][]): string {
  const shown = parts.filter(([, v], i) => v > 0 || i === 0);
  return unitListFormat(i18n.locale).format(
    shown.map(([unit, v]) => unitFormat(unit, "narrow").format(v)),
  );
}

export function formatEta(seconds: number): string {
  const s = etaSeconds(seconds);
  if (s === null) return i18n._(msg`99+ h`);
  if (s < 60) return unitList([["second", s]]);
  if (s < 3600) {
    return unitList([
      ["minute", Math.floor(s / 60)],
      ["second", s % 60],
    ]);
  }
  return unitList([
    ["hour", Math.floor(s / 3600)],
    ["minute", Math.floor((s % 3600) / 60)],
  ]);
}

function etaWords(seconds: number): string {
  const s = etaSeconds(seconds);
  if (s === null) return i18n._(msg`more than 99 hours left`);
  const [unit, value] =
    s < 60
      ? ["second", s]
      : s < 3600
        ? ["minute", Math.round(s / 60)]
        : ["hour", Math.round(s / 3600)];
  const amount = unitFormat(unit, "long").format(value);
  return i18n._(msg`about ${amount} left`);
}

export function formatPercent(percent: number): string {
  const locale = i18n.locale;
  return cached(
    `${locale}|percent`,
    () =>
      new Intl.NumberFormat(locale, {
        style: "percent",
        maximumFractionDigits: 0,
      }),
  ).format(Math.round(percent) / 100);
}

export function progressValueText(p: Progress): string {
  const head =
    p.percent === null ? i18n._(msg`Size unknown`) : formatPercent(p.percent);
  if (p.eta === null) return head;
  const left = etaWords(p.eta);
  return i18n._(msg`${head}, ${left}`);
}

export function progressLine(p: Progress): string {
  const parts: string[] = [];
  if (p.percent !== null) parts.push(formatPercent(p.percent));
  if (p.speed !== null) parts.push(formatSpeed(p.speed));
  if (p.eta !== null) {
    const eta = formatEta(p.eta);
    parts.push(i18n._(msg`${eta} left`));
  }
  return parts.join(" · ");
}

export function optionsSummary(kind: JobKind, o: Options): string {
  if (kind === "audio") {
    const format = labelOf(audioFormats, o.audioFormat ?? "mp3");
    return i18n._(msg`Audio · ${format}`);
  }
  const quality = labelOf(videoQualities, o.videoQuality ?? "best");
  const container = labelOf(videoContainers, o.videoContainer ?? "mp4");
  return i18n._(msg`Video · ${quality} ${container}`);
}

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

export function formatDuration(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const locale = i18n.locale;
  const one = cached(
    `${locale}|plain`,
    () => new Intl.NumberFormat(locale, { useGrouping: false }),
  );
  const two = cached(
    `${locale}|two`,
    () =>
      new Intl.NumberFormat(locale, {
        minimumIntegerDigits: 2,
        useGrouping: false,
      }),
  );
  const rest = two.format(s % 60);
  return h > 0
    ? `${one.format(h)}:${two.format(m)}:${rest}`
    : `${one.format(m)}:${rest}`;
}

export function sourceLine(meta: JobMeta | undefined): string | null {
  if (!meta) return null;
  const parts = [meta.site, meta.uploader];
  if (meta.durationSeconds !== undefined) {
    parts.push(formatDuration(meta.durationSeconds));
  }
  if (meta.playlistTitle) {
    const playlist = meta.playlistTitle;
    parts.push(i18n._(msg`from\u00a0${playlist}`));
  }
  const shown = parts.filter((p): p is string => Boolean(p));
  return shown.length > 0 ? shown.join(" · ") : null;
}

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
  const where = site || parsed.hostname.replace(/^www\./, "");
  return { href: url, label: i18n._(msg`opens on ${where}`) };
}

export function savedLocation(folder: string | null, savedPath: string) {
  if (!folder) return savedPath;
  return `${folder.replace(/\/+$/, "")}/${savedPath}`;
}

type Step = Progress["step"];

export function stepLabel(step: Step): string {
  switch (step) {
    case "download-video":
      return i18n._(msg`Downloading video`);
    case "download-audio":
      return i18n._(msg`Downloading audio`);
    case "download":
      return i18n._(msg`Downloading`);
    case "merge":
      return i18n._(msg`Merging video and audio`);
    case "extract-audio":
      return i18n._(msg`Extracting audio`);
    case "embed-thumbnail":
      return i18n._(msg`Embedding thumbnail`);
    case "embed-metadata":
      return i18n._(msg`Embedding metadata`);
    case "sponsorblock":
      return i18n._(msg`Applying SponsorBlock`);
    case "embed-subtitles":
      return i18n._(msg`Embedding subtitles`);
    case "convert":
      return i18n._(msg`Converting`);
    case "save":
      return i18n._(msg`Saving to server`);
    case "other":
      return i18n._(msg`Processing`);
  }
}

function doneLabel(step: Step): string | undefined {
  switch (step) {
    case "merge":
      return i18n._(msg`merged`);
    case "extract-audio":
      return i18n._(msg`audio extracted`);
    case "embed-thumbnail":
      return i18n._(msg`thumbnail embedded`);
    case "embed-metadata":
      return i18n._(msg`metadata embedded`);
    case "sponsorblock":
      return i18n._(msg`SponsorBlock applied`);
    case "embed-subtitles":
      return i18n._(msg`subtitles embedded`);
    case "convert":
      return i18n._(msg`converted`);
    default:
      return undefined;
  }
}

export function isDownloadStep(step: Step): boolean {
  return step === "download" || step.startsWith("download-");
}

export function stepHeadline(p: Progress): string {
  const label = stepLabel(p.step);
  if (!p.retry) return label;
  const { attempt, max } = p.retry;
  return i18n._(msg`${label} · Retrying (${attempt}/${max})`);
}

export function stepDetail(p: Progress): string {
  if (isDownloadStep(p.step)) return progressLine(p);
  return p.stepPercent === null ? "" : formatPercent(p.stepPercent);
}

export function doneSummary(p: Progress): string | null {
  const parts: string[] = [];
  if (p.doneSteps.some(isDownloadStep)) {
    const size = formatBytes(p.doneBytes);
    parts.push(
      p.doneBytes > 0
        ? i18n._(msg`Downloaded ${size}`)
        : i18n._(msg`Downloaded`),
    );
  }
  for (const step of p.doneSteps) {
    const label = doneLabel(step);
    if (label) parts.push(label);
  }
  const line = parts.join(" · ");
  return line
    ? line.charAt(0).toLocaleUpperCase(i18n.locale) + line.slice(1)
    : null;
}
