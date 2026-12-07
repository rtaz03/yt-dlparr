import type { ResolverOptions } from "react-hook-form";
import { describe, expect, it, vi } from "vitest";
import { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
import { activate, i18n } from "@/i18n/i18n.ts";
import { messageFor } from "@/i18n/messages.ts";
import {
  type FormValues,
  fieldMessages,
  fieldProblems,
  lazyResolver,
  localFieldErrors,
  routeErrors,
} from "./form-errors.ts";
import { buildRequest, defaultFormState, type FormState } from "./options.ts";

const folders = { video: "/media/video", audio: "/media/music" };

function state(patch: Partial<FormState> = {}): FormState {
  return { ...defaultFormState(), ...patch };
}

function errorsFor(url: string, patch: Partial<FormState> = {}) {
  return Object.fromEntries(
    Object.entries(
      localFieldErrors(
        buildRequest(url, state(patch), folders, undefined),
        CreateJobBody,
      ),
    ).map(([name, m]) => [name, messageFor(m)]),
  );
}

const bad = { code: "", detail: "Bad." };
const invalid = { code: "invalid_fields", detail: "" };
const full = { code: "", detail: "The queue is full." };

describe("localFieldErrors", () => {
  it("finds nothing wrong with a valid request", () => {
    expect(errorsFor("https://example.com/watch?v=1")).toEqual({});
  });

  it.each([
    ["", "Enter a video URL."],
    ["ftp://example.com/a.mp3", "Enter a full http:// or https:// URL."],
    [
      `https://example.com/${"a".repeat(2048)}`,
      "The URL is too long (at most 2048 bytes).",
    ],
  ])("words the URL error for %j as the server does", (url, message) => {
    expect(errorsFor(url)).toEqual({ url: message });
  });

  it("words the subtitle languages error as the server does", () => {
    expect(
      errorsFor("https://example.com/watch?v=1", {
        subtitles: true,
        subtitleLangs: "English",
      }),
    ).toEqual({
      subtitleLangs:
        "Use all, or up to 10 comma-separated language codes such as en or pt-BR.",
    });
  });
});

describe("routeErrors", () => {
  it("focuses the URL first, leaving the Advanced options closed", () => {
    expect(routeErrors({ url: bad, subtitleLangs: bad }, state())).toEqual({
      focus: "url",
    });
  });

  it("opens the first visible tab holding an invalid field", () => {
    expect(
      routeErrors({ cookies: bad, sponsorblockCategories: bad }, state()),
    ).toEqual({ tab: "sponsorblock", focus: "advanced" });
  });

  it("skips the Subtitles tab for audio jobs", () => {
    expect(routeErrors({ subtitles: bad }, state({ audioOnly: true }))).toEqual(
      {},
    );
  });

  it("adds the form-level message when a local error has no place of its own", () => {
    const route = routeErrors({ audioFormat: bad }, state());
    expect(route.formError && messageFor(route.formError)).toBe(
      "Some fields are invalid.",
    );
  });

  it("keeps the server's message unless every field takes focus", () => {
    expect(routeErrors({ embedMetadata: bad }, state(), invalid)).toEqual({
      tab: "embed",
      focus: "advanced",
      formError: invalid,
    });
    expect(routeErrors({ subtitleLangs: bad }, state(), invalid)).toEqual({
      tab: "subtitles",
      focus: "advanced",
    });
    expect(routeErrors({}, state(), full)).toEqual({ formError: full });
  });
});

describe("lazyResolver", () => {
  const options: ResolverOptions<FormValues> = {
    fields: {},
    shouldUseNativeValidation: false,
  };
  const context = { saveFolders: folders, cookies: undefined };

  function values(url: string, patch: Partial<FormState> = {}): FormValues {
    return { ...state(patch), url };
  }

  it("loads the schema on the first validation, not before", async () => {
    const load = vi.fn(async () => CreateJobBody);
    const resolve = lazyResolver(load);
    expect(load).not.toHaveBeenCalled();
    await resolve(values("https://example.com/watch?v=1"), context, options);
    expect(load).toHaveBeenCalledOnce();
  });

  it("passes valid values through", async () => {
    const resolve = lazyResolver(async () => CreateJobBody);
    const valid = values("https://example.com/watch?v=1");
    expect(await resolve(valid, context, options)).toEqual({
      values: valid,
      errors: {},
    });
  });

  it("keys errors by field, worded as the server words them", async () => {
    const resolve = lazyResolver(async () => CreateJobBody);
    const result = await resolve(
      values("", { subtitles: true, subtitleLangs: "English" }),
      context,
      options,
    );
    expect(result.values).toEqual({});
    expect(fieldMessages(result.errors)).toEqual({
      url: "Enter a video URL.",
      subtitleLangs:
        "Use all, or up to 10 comma-separated language codes such as en or pt-BR.",
    });
  });

  it("puts errors for fields outside the form's values under root", async () => {
    const resolve = lazyResolver(async () => CreateJobBody);
    const result = await resolve(
      values("https://example.com/watch?v=1", { useCookies: true }),
      { saveFolders: folders, cookies: "a\0b" },
      options,
    );
    expect(result.errors.root?.cookies?.message).toEqual(expect.any(String));
    expect(Object.keys(fieldMessages(result.errors))).toEqual(["cookies"]);
  });
});

describe("errors in the language shown", () => {
  const options: ResolverOptions<FormValues> = {
    fields: {},
    shouldUseNativeValidation: false,
  };

  it("render again in the language chosen after they were set", async () => {
    await activate("en");
    const resolve = lazyResolver(async () => CreateJobBody);
    const { errors } = await resolve(
      { ...state(), url: "" },
      { saveFolders: folders, cookies: undefined },
      options,
    );
    const before = fieldMessages(errors).url;
    await activate("ja");
    expect(fieldMessages(errors).url).not.toBe(before);
    expect(fieldMessages(errors).url).toBe(
      messageFor({ code: "url_empty", detail: "" }),
    );
    expect(fieldProblems(errors).url).toMatchObject({ code: "url_empty" });
    await activate("en");
    expect(i18n.locale).toBe("en");
  });
});

describe("fieldMessages", () => {
  it("flattens field and root errors into messages by JSON name", () => {
    expect(
      fieldMessages({
        url: { type: "server", message: "Bad URL." },
        root: { cookies: { type: "server", message: "Bad cookies." } },
      }),
    ).toEqual({ url: "Bad URL.", cookies: "Bad cookies." });
  });
});
