import { useEffect, useId, useRef, useState } from "react";
import { getInfo, type Info } from "@/api/client.ts";
import { DownloadsPanel } from "@/components/downloads/downloads-panel.tsx";
import { DownloadForm } from "@/components/form/download-form.tsx";
import { Header, type Versions } from "@/components/header.tsx";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { JobsProvider, useJobs } from "@/lib/jobs-context.tsx";

// The page shell: header, the form centred in the glow, the Downloads panel
// and the toasts. JobsProvider holds the jobs the form submits and the panel
// shows; the header's count is its activeCount. When the docked panel
// closes with focus inside it, focus returns to the header's Downloads
// button (the narrow Sheet's dialog does that itself).

export default function App() {
  return (
    <JobsProvider>
      <Shell />
    </JobsProvider>
  );
}

function Shell() {
  const panelId = useId();
  const [versions, setVersions] = useState<Versions>();
  const [saveFolders, setSaveFolders] = useState<Info["saveFolders"]>();
  const [panelOpen, setPanelOpen] = useState(false);
  const { activeCount } = useJobs();
  const downloadsButton = useRef<HTMLButtonElement>(null);
  const wasOpen = useRef(false);

  useEffect(() => {
    const focusLost =
      document.activeElement === null ||
      document.activeElement === document.body;
    if (wasOpen.current && !panelOpen && focusLost) {
      downloadsButton.current?.focus();
    }
    wasOpen.current = panelOpen;
  }, [panelOpen]);

  useEffect(() => {
    let cancelled = false;
    getInfo().then(
      (info) => {
        if (cancelled) return;
        setVersions({ app: info.version, ytDlp: info.tools.ytDlp });
        setSaveFolders(info.saveFolders);
      },
      // The header leaves the versions out when /api/info fails.
      () => {},
    );
    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <TooltipProvider>
      <div className="flex min-h-svh flex-wrap">
        <div className="flex min-w-0 flex-[999_1_560px] flex-col bg-glow">
          <Header
            versions={versions}
            activeCount={activeCount}
            panelOpen={panelOpen}
            onTogglePanel={() => setPanelOpen((o) => !o)}
            panelId={panelId}
            buttonRef={downloadsButton}
          />
          <main className="flex flex-1 flex-col items-center justify-center px-4 pt-6 pb-20 md:px-6 md:pt-10">
            <div className="w-full max-w-[680px]">
              <DownloadForm saveFolders={saveFolders} />
            </div>
          </main>
        </div>
        <DownloadsPanel
          id={panelId}
          open={panelOpen}
          onOpenChange={setPanelOpen}
          saveFolders={saveFolders}
        />
      </div>
      <Toaster />
    </TooltipProvider>
  );
}
