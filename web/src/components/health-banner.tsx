import { TriangleAlertIcon, XIcon } from "lucide-react";
import { useState } from "react";
import { useMediaQuery } from "usehooks-ts";
import { roomyScreen } from "@/lib/screen.ts";
import { type Health, useHealth } from "@/lib/use-health.ts";

// One plain sentence per /readyz check (internal/app wires the names).
const checkMessages: Record<string, string> = {
  startup: "The server is still starting.",
  shutdown: "The server is shutting down.",
  folders:
    "A data or save folder can't be written to. Check its permissions and free space.",
  "job-store":
    "The server can't save the download list. Check the data folder.",
};

function checkMessage(name: string): string {
  return checkMessages[name] ?? `The server's ${name} check is failing.`;
}

/** The banner's sentences; none while the server is healthy. */
export function healthMessages(health: Health): string[] {
  switch (health.state) {
    case "ok":
      return [];
    case "unreachable":
      return ["Can't reach the server. Check it's running."];
    case "not-ready":
      return health.failing.length > 0
        ? health.failing.map(checkMessage)
        : ["The server isn't ready."];
  }
}

/**
 * A banner naming each failing /readyz check, cleared when the server
 * recovers. On wide, tall screens it floats under the header (a zero-height
 * sticky anchor), so it never moves the form, and stays in view on a
 * scrolled page; Hide puts it away where it covers the form. On phones and
 * short screens, where it would cover the URL field, it sits in the page and
 * pushes the form down.
 *
 * The region is role="status" and always in the page, so a screen reader
 * hears the problem when it appears without being interrupted: the server's
 * health changes on a 30 s poll, not in answer to anything the user did,
 * and an alert would also re-announce on each poll that changes the list.
 */
export function HealthBanner() {
  const messages = healthMessages(useHealth());
  const floating = useMediaQuery(roomyScreen);
  // Hide dismisses these problems only: a new list, or the same one after a
  // recovery, shows again.
  const shown = messages.join("\n");
  const [dismissed, setDismissed] = useState<string | null>(null);
  if (shown === "" && dismissed !== null) setDismissed(null);
  const open = shown !== "" && shown !== dismissed;
  const banner = open && (
    <div className="pointer-events-auto flex gap-2.5 rounded-lg border border-destructive/60 bg-popover py-3 pr-2 pl-3.5 text-sm text-popover-foreground shadow-lg">
      <TriangleAlertIcon
        className="mt-0.5 size-4 shrink-0 text-destructive"
        aria-hidden="true"
      />
      <div className="flex-1">
        <p className="font-medium">Downloads may fail.</p>
        <ul className="text-muted-foreground">
          {messages.map((m) => (
            <li key={m}>{m}</li>
          ))}
        </ul>
      </div>
      <button
        type="button"
        aria-label="Hide"
        onClick={() => setDismissed(shown)}
        className="-mt-1 inline-flex size-7 shrink-0 items-center justify-center rounded-md text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
      >
        <XIcon className="size-4" aria-hidden="true" />
      </button>
    </div>
  );
  if (!floating) {
    return (
      <div role="status" aria-label="Server health" className="px-4 md:px-6">
        {banner && <div className="mx-auto mt-2 max-w-[680px]">{banner}</div>}
      </div>
    );
  }
  return (
    <div className="pointer-events-none sticky top-0 z-20 h-0">
      <div
        role="status"
        aria-label="Server health"
        className="absolute inset-x-4 top-2 mx-auto max-w-[680px] md:inset-x-6"
      >
        {banner}
      </div>
    </div>
  );
}
