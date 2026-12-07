import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { toast } from "sonner";
import { afterEach } from "vitest";

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.hasPointerCapture ??= () => false;
Element.prototype.releasePointerCapture ??= () => {};
Element.prototype.setPointerCapture ??= () => {};
Element.prototype.scrollIntoView ??= () => {};
Element.prototype.checkVisibility ??= function (this: Element) {
  if (getComputedStyle(this).visibility === "hidden") return false;
  for (let el: Element | null = this; el; el = el.parentElement) {
    if (el.hasAttribute("hidden")) return false;
    if (getComputedStyle(el).display === "none") return false;
  }
  return true;
};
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
  toast.dismiss();
});
