import { I18nProvider } from "@lingui/react";
import {
  type RenderHookOptions,
  type RenderOptions,
  render as rtlRender,
  renderHook as rtlRenderHook,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { i18n } from "@/i18n/i18n.ts";

export * from "@testing-library/react";

function Providers({ children }: { children: ReactNode }) {
  return <I18nProvider i18n={i18n}>{children}</I18nProvider>;
}

export function render(ui: ReactNode, options?: RenderOptions) {
  return rtlRender(ui, { wrapper: Providers, ...options });
}

export function renderHook<Result, Props>(
  hook: (props: Props) => Result,
  options?: RenderHookOptions<Props>,
) {
  return rtlRenderHook(hook, { wrapper: Providers, ...options });
}
