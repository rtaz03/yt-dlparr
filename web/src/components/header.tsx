import { DownloadIcon } from "lucide-react";
import { memo, type Ref } from "react";

export type Versions = {
  /** yt-dlparr's version, from /api/info. */
  app: string;
  /** yt-dlp's version, from /api/info. */
  ytDlp: string;
};

export type HeaderProps = {
  /** Undefined until /api/info answers (or when it fails). */
  versions?: Versions;
  /** Jobs queued or running. */
  activeCount: number;
  panelOpen: boolean;
  onTogglePanel: () => void;
  /** The Downloads panel's id, for aria-controls. */
  panelId?: string;
  /** The Downloads button, so focus can return to it. */
  buttonRef?: Ref<HTMLButtonElement>;
};

// "v0.1.0" for a release; a development build's "dev" stays as it is.
function versionLabel(version: string): string {
  return /^\d/.test(version) ? `v${version}` : version;
}

/**
 * The page header: the app name (the page's h1), both versions with a link
 * to the third-party notices, and the Downloads button, whose name reads
 * "Downloads 2 active" while jobs are.
 */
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
            {/* The versions are left out on phones, as in the mockup, so the
                header stays one row; the Licences link stays at every width. */}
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
