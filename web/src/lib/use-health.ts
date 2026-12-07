import {
  useCallback,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { useInterval } from "usehooks-ts";
import { getReadiness, NetworkError } from "@/api/client.ts";

export type Health =
  | { state: "ok" }
  | { state: "not-ready"; failing: string[] }
  | { state: "unreachable" };

/** How often the page asks /readyz, while the tab is visible. */
export const healthPollMs = 30_000;

const ok: Health = { state: "ok" };

function onVisibilityChange(notify: () => void) {
  document.addEventListener("visibilitychange", notify);
  return () => document.removeEventListener("visibilitychange", notify);
}

function tabVisible() {
  return document.visibilityState === "visible";
}

/**
 * The server's health from /readyz, asked on mount, every 30 s, and again
 * when the tab comes back; a hidden tab doesn't ask. A newer poll aborts
 * the one before, so a slow answer never overwrites a newer one. Until the
 * first answer the server counts as healthy, so nothing flashes on load.
 */
export function useHealth(): Health {
  const visible = useSyncExternalStore(onVisibilityChange, tabVisible);
  const [health, setHealth] = useState<Health>(ok);
  const inFlight = useRef<AbortController | null>(null);

  const poll = useCallback(() => {
    inFlight.current?.abort();
    const controller = new AbortController();
    inFlight.current = controller;
    getReadiness(controller.signal).then(
      (r) => {
        if (controller.signal.aborted) return;
        setHealth(r.ready ? ok : { state: "not-ready", failing: r.failing });
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        if (err instanceof NetworkError) setHealth({ state: "unreachable" });
      },
    );
  }, []);

  useEffect(() => {
    if (visible) poll();
  }, [visible, poll]);
  useEffect(() => () => inFlight.current?.abort(), []);
  useInterval(poll, visible ? healthPollMs : null);

  return health;
}
