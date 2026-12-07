import { useLingui } from "@lingui/react";

export function useLocale(): string {
  return useLingui().i18n.locale;
}
