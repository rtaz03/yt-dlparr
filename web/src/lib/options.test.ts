import { describe, expect, it } from "vitest";
import { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
import {
  audioQualitySupported,
  buildRequest,
  defaultFormState,
  type FormState,
  tabNotes,
  thumbnailSupported,
  toOptions,
} from "./options.ts";

const bothFolders = { video: "/media/video", audio: "/media/music" };
const noFolders = { video: null, audio: null };

function state(patch: Partial<FormState> = {}): FormState {
  return { ...defaultFormState(), ...patch };
}

describe("form state", () => {
  it("has exactly the option keys of the spec's zod schema", () => {
    const schemaKeys = Object.keys(
      CreateJobBody.shape.options.unwrap().shape,
    ).sort();
    expect(Object.keys(defaultFormState()).sort()).toEqual(schemaKeys);
  });

  it("starts at the design's defaults", () => {
    expect(defaultFormState()).toEqual({
      audioOnly: false,
      videoQuality: "best",
      videoContainer: "mp4",
      audioFormat: "mp3",
      audioQuality: undefined,
      embedThumbnail: true,
      embedMetadata: true,
      embedChapters: true,
      subtitles: false,
      subtitleLangs: "en",
      sponsorblockMode: "off",
      sponsorblockCategories: ["sponsor", "selfpromo"],
      useCookies: false,
      saveToServer: true,
      downloadToBrowser: true,
    });
  });
});

describe("toOptions", () => {
  it("sends every field for a default video job with save folders", () => {
    expect(toOptions(state(), bothFolders)).toEqual({
      audioOnly: false,
      videoQuality: "best",
      videoContainer: "mp4",
      audioFormat: "mp3",
      embedThumbnail: true,
      embedMetadata: true,
      embedChapters: true,
      subtitles: false,
      sponsorblockMode: "off",
      sponsorblockCategories: ["sponsor", "selfpromo"],
      useCookies: false,
      saveToServer: true,
      downloadToBrowser: true,
    });
  });

  it("passes the zod schema for every choice", () => {
    const o = toOptions(
      state({
        videoQuality: "1080",
        videoContainer: "mkv",
        subtitles: true,
        subtitleLangs: "en,pt-BR",
        sponsorblockMode: "cut",
        sponsorblockCategories: ["sponsor", "music_offtopic", "hook"],
        embedChapters: false,
      }),
      bothFolders,
    );
    const result = CreateJobBody.safeParse({
      url: "https://a.test/v",
      options: o,
    });
    expect(result.error?.issues ?? []).toEqual([]);
  });

  it("sends the subtitle languages only with subtitles on", () => {
    expect(toOptions(state({ subtitles: true }), bothFolders)).toMatchObject({
      subtitles: true,
      subtitleLangs: "en",
    });
    expect(
      toOptions(state({ subtitleLangs: "fr" }), bothFolders),
    ).not.toHaveProperty("subtitleLangs");
  });

  it("never sends subtitles for an audio job", () => {
    const o = toOptions(
      state({ audioOnly: true, subtitles: true, subtitleLangs: "!!" }),
      bothFolders,
    );
    expect(o.subtitles).toBe(false);
    expect(o).not.toHaveProperty("subtitleLangs");
  });

  it.each([
    ["mp3", 3, 3],
    ["m4a", 0, 0],
    ["opus", 3, undefined],
    ["flac", 3, undefined],
    ["wav", 3, undefined],
    ["best", 3, undefined],
  ] as const)(
    "sends audioQuality with %s only when it applies",
    (format, q, want) => {
      const o = toOptions(
        state({ audioOnly: true, audioFormat: format, audioQuality: q }),
        bothFolders,
      );
      expect(o.audioQuality).toBe(want);
    },
  );

  it("leaves audioQuality out of video jobs and when unset", () => {
    expect(
      toOptions(state({ audioQuality: 2 }), bothFolders),
    ).not.toHaveProperty("audioQuality");
    expect(
      toOptions(state({ audioOnly: true }), bothFolders),
    ).not.toHaveProperty("audioQuality");
  });

  it.each([
    ["wav audio", { audioOnly: true, audioFormat: "wav" }],
    ["webm video", { videoContainer: "webm" }],
  ] as const)("turns the thumbnail off for %s", (_, patch) => {
    expect(toOptions(state(patch), bothFolders).embedThumbnail).toBe(false);
  });

  it("keeps the thumbnail for webm when the job is audio", () => {
    const o = toOptions(
      state({ audioOnly: true, videoContainer: "webm" }),
      bothFolders,
    );
    expect(o.embedThumbnail).toBe(true);
  });

  it("forces browser delivery and no save without the kind's folder", () => {
    const o = toOptions(
      state({ audioOnly: true, saveToServer: true, downloadToBrowser: false }),
      { video: "/media/video", audio: null },
    );
    expect(o.saveToServer).toBe(false);
    expect(o.downloadToBrowser).toBe(true);
    expect(
      toOptions(state({ downloadToBrowser: false }), noFolders),
    ).toMatchObject({ saveToServer: false, downloadToBrowser: true });
  });

  it("sends the delivery switches as set when the folder exists", () => {
    expect(
      toOptions(
        state({ saveToServer: false, downloadToBrowser: true }),
        bothFolders,
      ),
    ).toMatchObject({ saveToServer: false, downloadToBrowser: true });
  });

  it("leaves delivery to the server's defaults before /api/info answers", () => {
    const o = toOptions(state(), undefined);
    expect(o).not.toHaveProperty("saveToServer");
    expect(o).not.toHaveProperty("downloadToBrowser");
  });
});

describe("rules", () => {
  it.each([
    [{}, true],
    [{ videoContainer: "mkv" }, true],
    [{ videoContainer: "webm" }, false],
    [{ audioOnly: true, audioFormat: "wav" }, false],
    [{ audioOnly: true, audioFormat: "flac" }, true],
    [{ audioOnly: false, audioFormat: "wav" }, true],
  ] as const)("thumbnailSupported(%o) is %s", (patch, want) => {
    expect(thumbnailSupported(state(patch))).toBe(want);
  });

  it.each([
    ["mp3", true],
    ["m4a", true],
    ["opus", false],
    ["flac", false],
    ["wav", false],
    ["best", false],
  ] as const)("audioQualitySupported for %s is %s", (format, want) => {
    expect(
      audioQualitySupported(state({ audioOnly: true, audioFormat: format })),
    ).toBe(want);
  });
});

describe("tabNotes", () => {
  it("has no notes at the defaults", () => {
    expect(tabNotes(state())).toEqual({});
  });

  it("notes each tab whose settings differ", () => {
    expect(
      tabNotes(
        state({
          subtitles: true,
          embedChapters: false,
          sponsorblockMode: "cut",
          useCookies: true,
        }),
      ),
    ).toEqual({
      subtitles: "On",
      embed: "Changed",
      sponsorblock: "Cut",
      signin: "On",
    });
    expect(tabNotes(state({ sponsorblockMode: "mark" }))).toEqual({
      sponsorblock: "Mark",
    });
  });

  it("doesn't note a thumbnail the format rules out", () => {
    expect(tabNotes(state({ videoContainer: "webm" }))).toEqual({});
  });

  it("doesn't note subtitles on an audio job", () => {
    expect(tabNotes(state({ audioOnly: true, subtitles: true }))).toEqual({});
  });
});

describe("buildRequest", () => {
  const cookies =
    "# Netscape HTTP Cookie File\n.youtube.com\tTRUE\t/\tTRUE\t0\tSID\tx\n";

  it("sends cookies only with useCookies", () => {
    const req = buildRequest(
      "https://a.test/v",
      state({ useCookies: true }),
      bothFolders,
      cookies,
    );
    expect(req.cookies).toBe(cookies);
    expect(req.options?.useCookies).toBe(true);
  });

  it("leaves saved cookies out when useCookies is off", () => {
    const req = buildRequest("https://a.test/v", state(), bothFolders, cookies);
    expect(req).not.toHaveProperty("cookies");
    expect(req.options?.useCookies).toBe(false);
  });

  it("turns useCookies off when no cookies are saved", () => {
    const req = buildRequest(
      "https://a.test/v",
      state({ useCookies: true }),
      bothFolders,
      undefined,
    );
    expect(req).not.toHaveProperty("cookies");
    expect(req.options?.useCookies).toBe(false);
  });
});
