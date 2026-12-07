// Where the download form shows each error (design brief: Form): the
// messages for the fields the spec's zod schema checks, worded as the server
// words them, and, for a set of invalid fields, the Advanced tab to open,
// what takes focus and whether the form-level message shows. Pure, so the
// form only applies the answer. lazyResolver checks the form's values with
// that schema for react-hook-form, loading it on the first validation.

import type { FieldErrors, FieldPath, Resolver } from "react-hook-form";
import type { CreateJobRequest } from "@/api/gen/api.schemas.ts";
import type { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
import {
  type AdvancedTab,
  buildRequest,
  defaultFormState,
  type FormState,
  type SaveFolders,
  visibleTabs,
} from "./options.ts";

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

/** The download form's values: the URL and one field per Options field. */
export type FormValues = FormState & { url: string };

/** What the request needs beyond the form's values. */
export type ResolverContext = {
  saveFolders: SaveFolders | undefined;
  /** The saved cookies' text; it never becomes a form value. */
  cookies: string | undefined;
};

type ErrorPath = FieldPath<FormValues> | `root.${string}`;

const valueNames: ReadonlySet<string> = new Set([
  "url",
  ...Object.keys(defaultFormState()),
]);

function isValueName(name: string): name is FieldPath<FormValues> {
  return valueNames.has(name);
}

/**
 * Where a request field's error lives in react-hook-form: on the field, or
 * under root for a field that isn't a form value (cookies, or a server
 * field the form doesn't know).
 */
export function errorPath(name: string): ErrorPath {
  return isValueName(name) ? name : `root.${name}`;
}

/** The messages of react-hook-form's errors, keyed by JSON name. */
export function fieldMessages(
  errors: FieldErrors<FormValues>,
): Record<string, string> {
  const fields: Record<string, string> = {};
  for (const [name, error] of Object.entries(errors)) {
    if (name === "root") continue;
    if (typeof error?.message === "string") fields[name] = error.message;
  }
  for (const [name, error] of Object.entries(errors.root ?? {})) {
    if (typeof error === "object" && typeof error.message === "string") {
      fields[name] = error.message;
    }
  }
  return fields;
}

function formState({ url: _, ...state }: FormValues): FormState {
  return state;
}

/**
 * A react-hook-form resolver that checks the request the values make with
 * the spec's zod schema, loaded on the first validation so zod stays out of
 * the main bundle.
 */
export function lazyResolver(
  load: () => Promise<RequestSchema>,
): Resolver<FormValues, ResolverContext> {
  return async (values, context) => {
    const req = buildRequest(
      values.url,
      formState(values),
      context?.saveFolders,
      context?.cookies,
    );
    const fields = localFieldErrors(req, await load());
    const names = Object.keys(fields);
    if (names.length === 0) return { values, errors: {} };
    const errors: FieldErrors<FormValues> = {};
    const root: Record<string, { type: string; message: string }> = {};
    for (const [name, message] of Object.entries(fields)) {
      const error = { type: "validate", message };
      if (isValueName(name)) Object.assign(errors, { [name]: error });
      else root[name] = error;
    }
    if (Object.keys(root).length > 0) errors.root = root;
    return { values: {}, errors };
  };
}
