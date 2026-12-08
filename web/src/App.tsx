import { I18nProvider } from "@lingui/react";
import { Direction } from "radix-ui";
import {
  type ReactNode,
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { useDocumentTitle, useLocalStorage, useMediaQuery } from "usehooks-ts";
import { getInfo, type Info, isSignInRequired } from "@/api/client.ts";
import {
  DownloadsPanel,
  wideQuery,
} from "@/components/downloads/downloads-panel.tsx";
import { DownloadForm } from "@/components/form/download-form.tsx";
import { appName, Header, type Versions } from "@/components/header.tsx";
import { HealthBanner } from "@/components/health-banner.tsx";
import { SignedOut } from "@/components/signed-out.tsx";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { YtDlpAge } from "@/components/ytdlp-age.tsx";
import { i18n } from "@/i18n/i18n.ts";
import { localeDir } from "@/i18n/locales.ts";
import { useLocale } from "@/i18n/use-locale.ts";
import { JobsProvider, useJobsState, useRefused } from "@/lib/jobs-context.tsx";
import { useLoadOnce } from "@/lib/use-load-once.ts";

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
  const [infoRefused, setInfoRefused] = useState(false);
  const [infoFailed, setInfoFailed] = useState(false);
  const onInfoError = useCallback((error: unknown) => {
    setInfoFailed(true);
    if (isSignInRequired(error)) setInfoRefused(true);
  }, []);
  const [info] = useLoadOnce(getInfo, onInfoError);
  const infoPending = info === undefined && !infoFailed;
  return (
    <I18nProvider i18n={i18n}>
      <LocaleDirection>
        <JobsProvider
          eventsRetryMs={info?.eventsRetryMs}
          eventsHeld={infoPending}
          refused={infoRefused}
        >
          <Shell info={info} />
        </JobsProvider>
      </LocaleDirection>
    </I18nProvider>
  );
}

function LocaleDirection({ children }: { children: ReactNode }) {
  const dir = localeDir(useLocale());
  return <Direction.Provider dir={dir}>{children}</Direction.Provider>;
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

  const refused = useRefused();
  if (refused) return <SignedOut />;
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

function ShellHeader(props: ShellHeaderProps) {
  const { activeCount } = useJobsState();
  const count = i18n.number(activeCount, undefined);
  useLocale();
  useDocumentTitle(activeCount > 0 ? `(${count}) ${appName}` : appName, {
    preserveTitleOnUnmount: false,
  });
  return <Header activeCount={activeCount} {...props} />;
}
