import { msg, plural } from "@lingui/core/macro";
import { differenceInCalendarDays, isValid, parse } from "date-fns";
import { i18n } from "@/i18n/i18n.ts";

const dated = /^(\d{4}\.\d{2}\.\d{2})(?:\.\d+)?$/;

export const oldAfterDays = 60;

export function ytDlpAgeDays(version: string, now: Date): number | undefined {
  const date = dated.exec(version)?.[1];
  if (!date) return undefined;
  const released = parse(date, "yyyy.MM.dd", now);
  if (!isValid(released)) return undefined;
  return differenceInCalendarDays(now, released);
}

export function ytDlpAgeHint(version: string, now: Date): string | undefined {
  const days = ytDlpAgeDays(version, now);
  if (days === undefined || days < oldAfterDays) return undefined;
  return i18n._(
    msg`yt-dlp is ${plural(days, { one: "# day", other: "# days" })} old. If downloads fail, update the image.`,
  );
}
