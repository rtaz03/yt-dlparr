import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

// Radix's Switch, Select and Tooltip, and the panel's resize handle, call
// these, which jsdom lacks.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.hasPointerCapture ??= () => false;
Element.prototype.releasePointerCapture ??= () => {};
Element.prototype.setPointerCapture ??= () => {};
Element.prototype.scrollIntoView ??= () => {};
// jsdom has no checkVisibility and no layout: an element counts as visible
// unless it or an ancestor is hidden or display: none, or it is
// visibility: hidden.
Element.prototype.checkVisibility ??= function (this: Element) {
  if (getComputedStyle(this).visibility === "hidden") return false;
  for (let el: Element | null = this; el; el = el.parentElement) {
    if (el.hasAttribute("hidden")) return false;
    if (getComputedStyle(el).display === "none") return false;
  }
  return true;
};
// jsdom has no matchMedia: every query matches (a wide, tall screen) unless
// a test stubs it. A plain assignment, so vi.unstubAllGlobals() keeps it.
window.matchMedia ??= (query: string) =>
  ({
    matches: true,
    media: query,
    onchange: null,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: undefined,
    removeListener: undefined,
    dispatchEvent: () => false,
  }) as unknown as MediaQueryList;

afterEach(() => {
  cleanup();
});
