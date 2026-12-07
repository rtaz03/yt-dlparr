import {
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { useDocumentTitle, useLocalStorage, useMediaQuery } from "usehooks-ts";
import { getInfo, type Info } from "@/api/client.ts";
import {
  DownloadsPanel,
  wideQuery,
} from "@/components/downloads/downloads-panel.tsx";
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
// narrow Sheet's dialog does that itself).
//
// The docked panel (1024 px and wider) starts open and remembers the user's
// open or closed choice in localStorage; it takes no focus. The Sheet below
// that starts closed, ignores the stored choice and closes when the screen
// turns narrow. On a narrow screen, the first download the server accepts in
// a page load opens the Sheet, once; its close then returns focus to the URL
// field, so the next link can be pasted.

const appName = "yt-dlparr";
const openKey = "yt-dlparr:panel-open";

const openStorage = {
  deserializer: (raw: string): boolean => {
    try {
      const value: unknown = JSON.parse(raw);
      return typeof value === "boolean" ? value : true;
    } catch {
      return true;
    }
  },
};

export default function App() {
  const [info] = useLoadOnce(getInfo);
  return (
    <JobsProvider eventsRetryMs={info?.eventsRetryMs}>
      <Shell info={info} />
    </JobsProvider>
  );
}

function Shell({ info }: { info: Info | undefined }) {
  const panelId = useId();
  const [today] = useState(() => new Date());
  const wide = useMediaQuery(wideQuery);
  const [dockedOpen, setDockedOpen] = useLocalStorage(
    openKey,
    true,
    openStorage,
  );
  const [sheetOpen, setSheetOpen] = useState(false);
  const [wasWide, setWasWide] = useState(wide);
  if (wide !== wasWide) {
    setWasWide(wide);
    if (!wide) setSheetOpen(false);
  }
  const panelOpen = wide ? dockedOpen : sheetOpen;
  const setPanelOpen = useCallback(
    (open: boolean) => (wide ? setDockedOpen(open) : setSheetOpen(open)),
    [wide, setDockedOpen],
  );
  const downloadsButton = useRef<HTMLButtonElement>(null);
  const wasOpen = useRef(false);
  const autoOpened = useRef(false);
  const focusOnClose = useRef<HTMLElement | null>(null);
  const togglePanel = useCallback(() => {
    focusOnClose.current = null;
    setPanelOpen(!panelOpen);
  }, [panelOpen, setPanelOpen]);
  const onQueued = useCallback(
    (urlField: HTMLInputElement | null) => {
      if (wide || autoOpened.current) return;
      autoOpened.current = true;
      if (sheetOpen) return;
      focusOnClose.current = urlField;
      setSheetOpen(true);
    },
    [wide, sheetOpen],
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
      <div className="flex min-h-svh">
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
