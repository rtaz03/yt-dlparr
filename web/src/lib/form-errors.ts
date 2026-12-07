// Where the download form shows each error (design brief: Form): the
// messages for the fields the spec's zod schema checks, worded as the server
// words them, and, for a set of invalid fields, the Advanced tab to open,
// what takes focus and whether the form-level message shows. Pure, so the
// form only applies the answer.

import type { CreateJobRequest } from "@/api/gen/api.schemas.ts";
import type { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
import { type AdvancedTab, type FormState, visibleTabs } from "./options.ts";

/** The spec's request schema, loaded on demand so zod stays out of the main bundle. */
export type RequestSchema = Pick<typeof CreateJobBody, "safeParse">;

export type ErrorRoute = {
  /** The Advanced tab to open. */
  tab?: AdvancedTab;
  /** What takes focus once the errors show. */
  focus?: "url" | "advanced";
  /** The form-level message, for errors that need more than their field. */
  formError?: string;
};

const langsMessage =
  "Use all, or up to 10 comma-separated language codes such as en or pt-BR.";

const invalidMessage = "Some fields are invalid.";

// Fields with a place of their own in the form; any other field's error
// goes in the form-level message.
const inlineFields = new Set([
  "url",
  "audioQuality",
  "saveToServer",
  "downloadToBrowser",
  "subtitles",
  "subtitleLangs",
  "embedThumbnail",
  "embedMetadata",
  "embedChapters",
  "sponsorblockMode",
  "sponsorblockCategories",
  "useCookies",
  "cookies",
]);

// Fields whose server error takes focus, so it is read with the field. Any
// other Advanced options field's error takes focus too, but also gets the
// form-level message.
const focusedFields = new Set(["url", "subtitleLangs"]);

const fieldTabs: Record<string, AdvancedTab> = {
  subtitles: "subtitles",
  subtitleLangs: "subtitles",
  embedThumbnail: "embed",
  embedMetadata: "embed",
  embedChapters: "embed",
  sponsorblockMode: "sponsorblock",
  sponsorblockCategories: "sponsorblock",
  useCookies: "signin",
  cookies: "signin",
};

function urlMessage(url: string, tooLong: boolean): string {
  if (url === "") return "Enter a video URL.";
  if (tooLong) return "The URL is too long (at most 2048 bytes).";
  return "Enter a full http:// or https:// URL.";
}

/** The request's invalid fields per the spec's zod schema, keyed by JSON name. */
export function localFieldErrors(
  req: CreateJobRequest,
  schema: RequestSchema,
): Record<string, string> {
  const issues = schema.safeParse(req).error?.issues ?? [];
  const fields: Record<string, string> = {};
  for (const issue of issues) {
    const name = issue.path.filter((p) => typeof p === "string").at(-1);
    if (typeof name !== "string" || name in fields) continue;
    fields[name] = issue.message;
  }
  if (fields.url !== undefined) {
    const tooLong = issues.some(
      (i) => i.code === "too_big" && i.path.at(-1) === "url",
    );
    fields.url = urlMessage(req.url, tooLong);
  }
  if (fields.subtitleLangs !== undefined) fields.subtitleLangs = langsMessage;
  return fields;
}

/**
 * Where the errors go. A URL error comes first: focus moves to the URL and
 * the Advanced options stay closed. serverMessage is the server's message
 * for its own answer; without one, the fields come from localFieldErrors.
 */
export function routeErrors(
  fields: Record<string, string>,
  state: FormState,
  serverMessage?: string,
): ErrorRoute {
  const names = Object.keys(fields);
  const route: ErrorRoute = {};
  const tab = fields.url
    ? undefined
    : visibleTabs(state).find((t) => names.some((n) => fieldTabs[n] === t));
  if (tab) route.tab = tab;
  if (fields.url) route.focus = "url";
  else if (tab) route.focus = "advanced";
  if (serverMessage === undefined) {
    if (names.some((n) => !inlineFields.has(n))) {
      route.formError = invalidMessage;
    }
  } else if (names.length === 0 || names.some((n) => !focusedFields.has(n))) {
    route.formError = serverMessage;
  }
  return route;
}
