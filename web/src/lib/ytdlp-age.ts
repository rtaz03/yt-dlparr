import { differenceInCalendarDays, isValid, parse } from "date-fns";

// yt-dlp's releases are named by date (2026.12.06); nightlies add the time
// (2026.12.06.232617), which the age ignores.
const dated = /^(\d{4}\.\d{2}\.\d{2})(?:\.\d+)?$/;

/** The age a yt-dlp version gets the hint at: sites change faster. */
export const oldAfterDays = 60;

/** Calendar days since `version` was released, or undefined if it isn't a date. */
export function ytDlpAgeDays(version: string, now: Date): number | undefined {
  const date = dated.exec(version)?.[1];
  if (!date) return undefined;
  const released = parse(date, "yyyy.MM.dd", now);
  if (!isValid(released)) return undefined;
  return differenceInCalendarDays(now, released);
}

/** The hint once yt-dlp is `oldAfterDays` old or more; undefined before. */
export function ytDlpAgeHint(version: string, now: Date): string | undefined {
  const days = ytDlpAgeDays(version, now);
  if (days === undefined || days < oldAfterDays) return undefined;
  return `yt-dlp is ${days} days old. If downloads fail, update the image.`;
}
