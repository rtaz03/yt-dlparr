import { msg } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import { TriangleAlertIcon, XIcon } from "lucide-react";
import { useState } from "react";
import { useMediaQuery } from "usehooks-ts";
import { i18n } from "@/i18n/i18n.ts";
import { roomyScreen } from "@/lib/screen.ts";
import { type Health, useHealth } from "@/lib/use-health.ts";

function checkMessage(name: string): string {
  switch (name) {
    case "startup":
      return i18n._(msg`The server is still starting.`);
    case "shutdown":
      return i18n._(msg`The server is shutting down.`);
    case "folders":
      return i18n._(
        msg`A data or save folder can't be written to. Check its permissions and free space.`,
      );
    case "job-store":
      return i18n._(
        msg`The server can't save the download list. Check the data folder.`,
      );
    default:
      return i18n._(msg`The server's ${name} check is failing.`);
  }
}

export function healthMessages(health: Health): string[] {
  switch (health.state) {
    case "ok":
      return [];
    case "unreachable":
      return [i18n._(msg`Can't reach the server. Check it's running.`)];
    case "not-ready":
      return health.failing.length > 0
        ? health.failing.map(checkMessage)
        : [i18n._(msg`The server isn't ready.`)];
  }
}

export function HealthBanner() {
  const { t } = useLingui();
  const messages = healthMessages(useHealth());
  const floating = useMediaQuery(roomyScreen);
  const shown = messages.join("\n");
  const [dismissed, setDismissed] = useState<string | null>(null);
  if (shown === "" && dismissed !== null) setDismissed(null);
  const open = shown !== "" && shown !== dismissed;
  const banner = open && (
    <div className="pointer-events-auto flex gap-2.5 rounded-lg border border-destructive/60 bg-popover py-3 pe-2 ps-3.5 text-sm text-popover-foreground shadow-lg">
      <TriangleAlertIcon
        className="mt-0.5 size-4 shrink-0 text-destructive"
        aria-hidden="true"
      />
      <div className="flex-1">
        <p className="font-medium">{t`Downloads may fail.`}</p>
        <ul className="text-muted-foreground">
          {messages.map((m) => (
            <li key={m}>{m}</li>
          ))}
        </ul>
      </div>
      <button
        type="button"
        aria-label={t`Hide`}
        onClick={() => setDismissed(shown)}
        className="-mt-1 inline-flex size-7 shrink-0 items-center justify-center rounded-md text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
      >
        <XIcon className="size-4" aria-hidden="true" />
      </button>
    </div>
  );
  if (!floating) {
    return (
      <div role="status" aria-label={t`Server health`} className="px-4 md:px-6">
        {banner && <div className="mx-auto mt-2 max-w-[680px]">{banner}</div>}
      </div>
    );
  }
  return (
    <div className="pointer-events-none sticky top-0 z-20 h-0">
      <div
        role="status"
        aria-label={t`Server health`}
        className="absolute inset-x-4 top-2 mx-auto max-w-[680px] md:inset-x-6"
      >
        {banner}
      </div>
    </div>
  );
}
