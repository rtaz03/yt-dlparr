import { msg } from "@lingui/core/macro";
import { ProblemError } from "@/api/client.ts";
import { i18n } from "@/i18n/i18n.ts";
import type { MessageLike } from "@/i18n/messages.ts";

export function errorMessage(err: unknown): string {
  return err instanceof Error && err.message
    ? err.message
    : i18n._(msg`Something went wrong. Try again.`);
}

export function errorProblem(err: unknown): MessageLike {
  if (err instanceof ProblemError && err.problem) return err.problem;
  return { code: "", detail: errorMessage(err) };
}
