import {
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { useDocumentTitle } from "usehooks-ts";
import { getInfo } from "@/api/client.ts";
import { DownloadsPanel } from "@/components/downloads/downloads-panel.tsx";
import { DownloadForm } from "@/components/form/download-form.tsx";
import { Header, type Versions } from "@/components/header.tsx";
import { HealthBanner } from "@/components/health-banner.tsx";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { YtDlpAge } from "@/components/ytdlp-age.tsx";
import { JobsProvider, useJobsState } from "@/lib/jobs-context.tsx";
import { useLoadOnce } from "@/lib/use-load-once.ts";

// The page shell: header, the health banner under it, the form
// centred in the glow, the yt-dlp age hint below it, the Downloads panel and
// the toasts. The hint's "today" is the page's load time. JobsProvider holds the jobs the form submits and the panel
// shows. Shell reads no job state, so a progress event never re-renders it
// or the form: ShellHeader reads the active count for the header's button
// and the tab title ("(2) yt-dlparr"). When the docked panel closes with
// focus inside it, focus returns to the header's Downloads button (the
// narrow Sheet's dialog does that itself). The first download the server
// accepts in a page load opens a closed panel, once, so a user who then
// closes it keeps it closed. The docked panel takes no focus, so the next
// URL can be pasted; the narrow Sheet takes focus as a dialog does, and when
// it was opened this way its close returns focus to the URL field.

const appName = "yt-dlparr";

export default function App() {
  return (
    <JobsProvider>
      <Shell />
    </JobsProvider>
  );
}

function Shell() {
  const panelId = useId();
  const [info] = useLoadOnce(getInfo);
  const [today] = useState(() => new Date());
  const [panelOpen, setPanelOpen] = useState(false);
  const downloadsButton = useRef<HTMLButtonElement>(null);
  const wasOpen = useRef(false);
  const autoOpened = useRef(false);
  const focusOnClose = useRef<HTMLElement | null>(null);
  const togglePanel = useCallback(() => {
    focusOnClose.current = null;
    setPanelOpen((o) => !o);
  }, []);
  const onQueued = useCallback(
    (urlField: HTMLInputElement | null) => {
      if (autoOpened.current) return;
      autoOpened.current = true;
      if (panelOpen) return;
      focusOnClose.current = urlField;
      setPanelOpen(true);
    },
    [panelOpen],
  );
  const onCloseAutoFocus = useCallback((e: Event) => {
    const target = focusOnClose.current;
    focusOnClose.current = null;
    if (!target) return;
    e.preventDefault();
    target.focus();
  }, []);
  // The header leaves the versions out until /api/info answers, or when it
  // fails.
  const versions = useMemo<Versions | undefined>(
    () => info && { app: info.version, ytDlp: info.tools.ytDlp },
    [info],
  );
  const saveFolders = info?.saveFolders;

  useEffect(() => {
    const focusLost =
      document.activeElement === null ||
      document.activeElement === document.body;
    if (wasOpen.current && !panelOpen && focusLost) {
      downloadsButton.current?.focus();
    }
    wasOpen.current = panelOpen;
  }, [panelOpen]);

  return (
    <TooltipProvider>
      <div className="flex min-h-svh flex-wrap">
        <div className="relative flex min-w-0 flex-[999_1_560px] flex-col bg-glow">
          <ShellHeader
            versions={versions}
            panelOpen={panelOpen}
            onTogglePanel={togglePanel}
            panelId={panelId}
            buttonRef={downloadsButton}
          />
          <HealthBanner />
          <main className="flex flex-1 flex-col items-center justify-center px-4 pt-6 pb-20 md:px-6 md:pt-10">
            <div className="w-full max-w-[680px]">
              <DownloadForm saveFolders={saveFolders} onQueued={onQueued} />
            </div>
          </main>
          <YtDlpAge version={info?.tools.ytDlp} now={today} />
        </div>
        <DownloadsPanel
          id={panelId}
          open={panelOpen}
          onOpenChange={setPanelOpen}
          saveFolders={saveFolders}
          onCloseAutoFocus={onCloseAutoFocus}
        />
      </div>
      <Toaster />
    </TooltipProvider>
  );
}

type ShellHeaderProps = {
  versions?: Versions;
  panelOpen: boolean;
  onTogglePanel: () => void;
  panelId: string;
  buttonRef: RefObject<HTMLButtonElement | null>;
};

/** The header with the active count, which also goes in the tab title. */
function ShellHeader(props: ShellHeaderProps) {
  const { activeCount } = useJobsState();
  useDocumentTitle(activeCount > 0 ? `(${activeCount}) ${appName}` : appName, {
    preserveTitleOnUnmount: false,
  });
  return <Header activeCount={activeCount} {...props} />;
}
