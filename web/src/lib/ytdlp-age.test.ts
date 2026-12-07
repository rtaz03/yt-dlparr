import { describe, expect, it } from "vitest";
import { ytDlpAgeDays, ytDlpAgeHint } from "./ytdlp-age.ts";

// Late in the day, local time, so a parse at midnight still counts whole
// calendar days.
const now = new Date(2026, 11, 6, 23, 30);

describe("ytDlpAgeDays", () => {
  it.each([
    ["2026.12.06", 0],
    ["2026.12.05", 1],
    ["2026.10.08", 59],
    ["2026.10.07", 60],
    ["2025.12.06", 365],
    ["2026.12.06.232617", 0],
  ])("%s is %i days old", (version, days) => {
    expect(ytDlpAgeDays(version, now)).toBe(days);
  });

  it.each([
    "",
    "dev",
    "unknown",
    "2026-12-06",
    "2026.13.01",
    "2026.02.30",
    "v2026.12.06",
  ])("can't date %j", (version) => {
    expect(ytDlpAgeDays(version, now)).toBeUndefined();
  });
});

describe("ytDlpAgeHint", () => {
  it("stays quiet at 59 days", () => {
    expect(ytDlpAgeHint("2026.10.08", now)).toBeUndefined();
  });

  it("speaks up at 60 days", () => {
    expect(ytDlpAgeHint("2026.10.07", now)).toBe(
      "yt-dlp is 60 days old. If downloads fail, update the image.",
    );
  });

  it("stays quiet when the version isn't a date", () => {
    expect(ytDlpAgeHint("dev", now)).toBeUndefined();
  });

  it("stays quiet for a version dated after now", () => {
    expect(ytDlpAgeHint("2027.03.01", now)).toBeUndefined();
  });
});
