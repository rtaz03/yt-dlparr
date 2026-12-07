import {
  type KeyboardEvent,
  type PointerEvent,
  type RefObject,
  useEffect,
  useRef,
} from "react";
import { useLocalStorage, useWindowSize } from "usehooks-ts";

// The docked panel's width and the handle on its left edge that changes it
// (design brief: Downloads panel). The stored width is the user's choice;
// the shown width is that clamped to the window, so a narrower window
// shrinks the panel and a wider one gives the choice back. A drag moves the
// panel's width in the DOM only, so no card re-renders, and stores the
// width on release.

const widthKey = "yt-dlparr:panel-width";
export const minWidth = 320;
const maxWidth = 720;
export const defaultWidth = 380;
const step = 16;
const bigStep = 64;

function storedWidth(raw: string): number {
  try {
    const value: unknown = JSON.parse(raw);
    return typeof value === "number" && value >= minWidth && value <= maxWidth
      ? Math.round(value)
      : defaultWidth;
  } catch {
    return defaultWidth;
  }
}

const storageOptions = { deserializer: storedWidth };

function clamp(width: number, max: number): number {
  return Math.min(Math.max(width, minWidth), max);
}

/** The widest the panel may be in a window this wide: 720 px or 60vw. */
function maxFor(viewport: number): number {
  return Math.max(minWidth, Math.min(maxWidth, Math.floor(viewport * 0.6)));
}

export function usePanelWidth() {
  const [stored, setStored] = useLocalStorage(
    widthKey,
    defaultWidth,
    storageOptions,
  );
  const { width: viewport = window.innerWidth } = useWindowSize();
  const max = maxFor(viewport);
  return {
    width: clamp(stored, max),
    max,
    setWidth: (width: number) => setStored(clamp(width, max)),
  };
}

type Drag = { startX: number; startWidth: number; width: number };

function setDragging(on: boolean) {
  document.body.style.cursor = on ? "col-resize" : "";
  document.body.style.userSelect = on ? "none" : "";
}

export type ResizeHandleProps = {
  /** The panel's id, for aria-controls. */
  controls: string;
  /** The panel, whose width a drag sets directly. */
  panel: RefObject<HTMLElement | null>;
  width: number;
  max: number;
  onResize: (width: number) => void;
};

export function ResizeHandle({
  controls,
  panel,
  width,
  max,
  onResize,
}: ResizeHandleProps) {
  const drag = useRef<Drag | null>(null);

  useEffect(
    () => () => {
      if (drag.current) setDragging(false);
    },
    [],
  );

  function onPointerDown(e: PointerEvent<HTMLHRElement>) {
    if (e.button !== 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    drag.current = { startX: e.clientX, startWidth: width, width };
    setDragging(true);
  }

  function onPointerMove(e: PointerEvent<HTMLHRElement>) {
    const d = drag.current;
    if (!d) return;
    d.width = clamp(d.startWidth + d.startX - e.clientX, max);
    panel.current?.style.setProperty("width", `${d.width}px`);
    e.currentTarget.setAttribute("aria-valuenow", String(d.width));
  }

  function onDragEnd() {
    const d = drag.current;
    if (!d) return;
    drag.current = null;
    setDragging(false);
    onResize(d.width);
  }

  function onKeyDown(e: KeyboardEvent<HTMLHRElement>) {
    const by = e.shiftKey ? bigStep : step;
    const next: Record<string, number> = {
      ArrowLeft: width + by,
      ArrowRight: width - by,
      Home: max,
      End: minWidth,
    };
    const target = next[e.key];
    if (target === undefined) return;
    e.preventDefault();
    onResize(clamp(target, max));
  }

  return (
    <hr
      tabIndex={0}
      aria-label="Resize downloads panel"
      aria-controls={controls}
      aria-orientation="vertical"
      aria-valuemin={minWidth}
      aria-valuemax={max}
      aria-valuenow={width}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onDragEnd}
      onPointerCancel={onDragEnd}
      onLostPointerCapture={onDragEnd}
      onKeyDown={onKeyDown}
      onDoubleClick={() => onResize(defaultWidth)}
      className="absolute inset-y-0 -left-2 z-10 m-0 h-full w-4 cursor-col-resize touch-none rounded-full border-0 bg-clip-content px-[7px] outline-none transition-colors hover:bg-ring focus-visible:bg-ring focus-visible:ring-2 focus-visible:ring-ring"
    />
  );
}
