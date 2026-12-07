import type { FieldErrors, FieldPath, Resolver } from "react-hook-form";
import type { CreateJobRequest, MessageCode } from "@/api/gen/api.schemas.ts";
import type { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
import { type MessageLike, messageFor, type Params } from "@/i18n/messages.ts";
import {
  type AdvancedTab,
  buildRequest,
  defaultFormState,
  type FormState,
  type SaveFolders,
  visibleTabs,
} from "./options.ts";

export type RequestSchema = Pick<typeof CreateJobBody, "safeParse">;

export type ErrorRoute = {
  tab?: AdvancedTab;
  focus?: "url" | "advanced";
  formError?: MessageLike;
};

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

const maxUrlBytes = 2048;

function problem(code: MessageCode, params: Params = {}): MessageLike {
  return { code, params, detail: "" };
}

function urlMessage(url: string, tooLong: boolean): MessageLike {
  if (url === "") return problem("url_empty");
  if (tooLong) return problem("url_too_long", { maxBytes: maxUrlBytes });
  return problem("url_not_http");
}

export function localFieldErrors(
  req: CreateJobRequest,
  schema: RequestSchema,
): Record<string, MessageLike> {
  const issues = schema.safeParse(req).error?.issues ?? [];
  const fields: Record<string, MessageLike> = {};
  for (const issue of issues) {
    const name = issue.path.filter((p) => typeof p === "string").at(-1);
    if (typeof name !== "string" || name in fields) continue;
    fields[name] = { code: "", detail: issue.message };
  }
  if (fields.url !== undefined) {
    const tooLong = issues.some(
      (i) => i.code === "too_big" && i.path.at(-1) === "url",
    );
    fields.url = urlMessage(req.url, tooLong);
  }
  if (fields.subtitleLangs !== undefined) {
    fields.subtitleLangs = problem("subtitle_langs_invalid");
  }
  return fields;
}

export function routeErrors(
  fields: Record<string, unknown>,
  state: FormState,
  serverMessage?: MessageLike,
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
      route.formError = problem("invalid_fields");
    }
  } else if (names.length === 0 || names.some((n) => !focusedFields.has(n))) {
    route.formError = serverMessage;
  }
  return route;
}

export type FormValues = FormState & { url: string };

export type ResolverContext = {
  saveFolders: SaveFolders | undefined;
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

export function errorPath(name: string): ErrorPath {
  return isValueName(name) ? name : `root.${name}`;
}

export function errorOption(
  type: string,
  m: MessageLike,
): { type: string; message: string; types: Record<string, string> } {
  return {
    type,
    message: messageFor(m),
    types: {
      code: m.code,
      params: JSON.stringify(m.params ?? {}),
      detail: m.detail,
    },
  };
}

function storedProblem(error: {
  message?: unknown;
  types?: unknown;
}): MessageLike | undefined {
  const types = error.types;
  if (typeof types === "object" && types !== null) {
    const t = types as Record<string, unknown>;
    if (
      typeof t.code === "string" &&
      typeof t.params === "string" &&
      typeof t.detail === "string"
    ) {
      try {
        return {
          code: t.code,
          params: JSON.parse(t.params) as Params,
          detail: t.detail,
        };
      } catch {}
    }
  }
  return typeof error.message === "string"
    ? { code: "", detail: error.message }
    : undefined;
}

export function fieldProblems(
  errors: FieldErrors<FormValues>,
): Record<string, MessageLike> {
  const fields: Record<string, MessageLike> = {};
  for (const [name, error] of Object.entries(errors)) {
    if (name === "root" || !error) continue;
    const m = storedProblem(error);
    if (m) fields[name] = m;
  }
  for (const [name, error] of Object.entries(errors.root ?? {})) {
    if (typeof error !== "object") continue;
    const m = storedProblem(error);
    if (m) fields[name] = m;
  }
  return fields;
}

export function fieldMessages(
  errors: FieldErrors<FormValues>,
): Record<string, string> {
  return Object.fromEntries(
    Object.entries(fieldProblems(errors)).map(([name, m]) => [
      name,
      messageFor(m),
    ]),
  );
}

function formState({ url: _, ...state }: FormValues): FormState {
  return state;
}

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
    const root: Record<string, ReturnType<typeof errorOption>> = {};
    for (const [name, m] of Object.entries(fields)) {
      const error = errorOption("validate", m);
      if (isValueName(name)) Object.assign(errors, { [name]: error });
      else root[name] = error;
    }
    if (Object.keys(root).length > 0) errors.root = root;
    return { values: {}, errors };
  };
}
