import { msg } from "@lingui/core/macro";
import { i18n } from "@/i18n/i18n.ts";

export function errorMessage(err: unknown): string {
  return err instanceof Error && err.message
    ? err.message
    : i18n._(msg`Something went wrong. Try again.`);
}
