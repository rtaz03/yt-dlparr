import { ytDlpAgeHint } from "@/lib/ytdlp-age.ts";

export type YtDlpAgeProps = {
  version?: string;
  now: Date;
};

export function YtDlpAge({ version, now }: YtDlpAgeProps) {
  const hint = version === undefined ? undefined : ytDlpAgeHint(version, now);
  if (!hint) return null;
  return (
    <p className="absolute inset-x-4 bottom-6 text-center text-xs text-muted-foreground md:inset-x-6">
      {hint}
    </p>
  );
}
