import { describe, expect, it } from "vitest";
import { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
import { localFieldErrors, routeErrors } from "./form-errors.ts";
import { buildRequest, defaultFormState, type FormState } from "./options.ts";

const folders = { video: "/media/video", audio: "/media/music" };

function state(patch: Partial<FormState> = {}): FormState {
  return { ...defaultFormState(), ...patch };
}

function errorsFor(url: string, patch: Partial<FormState> = {}) {
  return localFieldErrors(
    buildRequest(url, state(patch), folders, undefined),
    CreateJobBody,
  );
}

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
    expect(
      routeErrors(
        { url: "Enter a video URL.", subtitleLangs: "Bad." },
        state(),
      ),
    ).toEqual({ focus: "url" });
  });

  it("opens the first visible tab holding an invalid field", () => {
    expect(
      routeErrors({ cookies: "Bad.", sponsorblockCategories: "Bad." }, state()),
    ).toEqual({ tab: "sponsorblock", focus: "advanced" });
  });

  it("skips the Subtitles tab for audio jobs", () => {
    expect(
      routeErrors({ subtitles: "Bad." }, state({ audioOnly: true })),
    ).toEqual({});
  });

  it("adds the form-level message when a local error has no place of its own", () => {
    expect(routeErrors({ audioFormat: "Bad." }, state())).toEqual({
      formError: "Some fields are invalid.",
    });
  });

  it("keeps the server's message unless every field takes focus", () => {
    expect(
      routeErrors(
        { embedMetadata: "Bad." },
        state(),
        "Some fields are invalid.",
      ),
    ).toEqual({
      tab: "embed",
      focus: "advanced",
      formError: "Some fields are invalid.",
    });
    expect(
      routeErrors(
        { subtitleLangs: "Bad." },
        state(),
        "Some fields are invalid.",
      ),
    ).toEqual({ tab: "subtitles", focus: "advanced" });
    expect(routeErrors({}, state(), "The queue is full.")).toEqual({
      formError: "The queue is full.",
    });
  });
});
