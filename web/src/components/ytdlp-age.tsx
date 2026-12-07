import { ytDlpAgeHint } from "@/lib/ytdlp-age.ts";

export type YtDlpAgeProps = {
  /** yt-dlp's version from /api/info; undefined until it answers. */
  version?: string;
  /** Today, injected so tests can pin the clock. */
  now: Date;
};

/**
 * A muted line once the bundled yt-dlp is 60 or more days old, since sites
 * break old releases. It sits in the bottom padding the page keeps below
 * the form, so it moves nothing; versions that aren't dates show nothing.
 */
export function YtDlpAge({ version, now }: YtDlpAgeProps) {
  const hint = version === undefined ? undefined : ytDlpAgeHint(version, now);
  if (!hint) return null;
  return (
    <p className="absolute inset-x-4 bottom-6 text-center text-xs text-muted-foreground md:inset-x-6">
      {hint}
    </p>
  );
}
