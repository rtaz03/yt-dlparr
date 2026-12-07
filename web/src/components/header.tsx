import { DownloadIcon } from "lucide-react";
import { memo, type Ref } from "react";

export type Versions = {
  app: string;
  ytDlp: string;
};

export type HeaderProps = {
  versions?: Versions;
  activeCount: number;
  panelOpen: boolean;
  onTogglePanel: () => void;
  panelId?: string;
  buttonRef?: Ref<HTMLButtonElement>;
};

function versionLabel(version: string): string {
  return /^\d/.test(version) ? `v${version}` : version;
}

export const Header = memo(function Header({
  versions,
  activeCount,
  panelOpen,
  onTogglePanel,
  panelId,
  buttonRef,
}: HeaderProps) {
  return (
    <header className="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 md:px-6 md:py-4">
      <div className="flex flex-wrap items-baseline gap-x-2.5">
        <h1 className="text-base font-semibold">yt-dlparr</h1>
        {versions && (
          <span className="text-xs text-muted-foreground">
            <span className="hidden sm:inline">
              {versionLabel(versions.app)} · yt-dlp {versions.ytDlp} ·{" "}
            </span>
            <a
              href="/third-party-notices.txt"
              className="rounded-sm underline underline-offset-2 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background"
            >
              Licences
            </a>
          </span>
        )}
      </div>
      <button
        ref={buttonRef}
        type="button"
        aria-expanded={panelOpen}
        aria-controls={panelId}
        onClick={onTogglePanel}
        className="inline-flex h-11 items-center gap-2 rounded-full border border-input bg-surface px-3.5 font-medium transition-colors outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background md:h-9.5"
      >
        <DownloadIcon className="size-4" aria-hidden="true" />
        Downloads
        {activeCount > 0 && (
          <>
            {" "}
            <span className="rounded-full bg-primary px-1.5 text-xs font-semibold text-primary-foreground tabular-nums">
              {activeCount} <span className="sr-only">active</span>
            </span>
          </>
        )}
      </button>
    </header>
  );
});
