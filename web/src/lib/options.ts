// The download form's state and its mapping to the request's Options. The
// form state has one field per Options field (options.test.ts compares the
// keys with the spec's zod schema), so the form and the Go type stay in sync.
// The mapping applies the design's rules, so the form never sends a value
// the kind rules out: a hidden or disabled control sends its safe value.

import type {
  AudioFormat,
  CreateJobRequest,
  Info,
  Options,
  SponsorblockCategory,
  SponsorblockMode,
  VideoContainer,
  VideoQuality,
} from "@/api/gen/api.schemas.ts";

export type SaveFolders = Info["saveFolders"];

export type FormState = {
  audioOnly: boolean;
  videoQuality: VideoQuality;
  videoContainer: VideoContainer;
  audioFormat: AudioFormat;
  /** Undefined leaves yt-dlp's default. */
  audioQuality: number | undefined;
  embedThumbnail: boolean;
  embedMetadata: boolean;
  embedChapters: boolean;
  subtitles: boolean;
  subtitleLangs: string;
  sponsorblockMode: SponsorblockMode;
  sponsorblockCategories: SponsorblockCategory[];
  useCookies: boolean;
  saveToServer: boolean;
  downloadToBrowser: boolean;
};

// A compile-time check that FormState has every Options field and no other.
type SameKeys<A, B> = [keyof A] extends [keyof B]
  ? [keyof B] extends [keyof A]
    ? true
    : never
  : never;
const formStateMirrorsOptions: SameKeys<FormState, Required<Options>> = true;
void formStateMirrorsOptions;

export const defaultCategories: SponsorblockCategory[] = [
  "sponsor",
  "selfpromo",
];

export function defaultFormState(): FormState {
  return {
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
    sponsorblockCategories: [...defaultCategories],
    useCookies: false,
    saveToServer: true,
    downloadToBrowser: true,
  };
}

/** The file's container: the audio format or the video container. */
function container(s: FormState): string {
  return s.audioOnly ? s.audioFormat : s.videoContainer;
}

/** WAV and WebM can't hold a thumbnail (yt-dlp fails the job). */
export function thumbnailSupported(s: FormState): boolean {
  const c = container(s);
  return c !== "wav" && c !== "webm";
}

/** yt-dlp applies --audio-quality only to mp3 and m4a. */
export function audioQualitySupported(s: FormState): boolean {
  return s.audioOnly && (s.audioFormat === "mp3" || s.audioFormat === "m4a");
}

/** Whether the job's kind has a save folder; undefined before /api/info. */
export function hasSaveFolder(
  s: FormState,
  folders: SaveFolders | undefined,
): boolean | undefined {
  if (folders === undefined) return undefined;
  return (s.audioOnly ? folders.audio : folders.video) !== null;
}

export function toOptions(
  s: FormState,
  folders: SaveFolders | undefined,
): Options {
  const subtitles = !s.audioOnly && s.subtitles;
  const o: Options = {
    audioOnly: s.audioOnly,
    videoQuality: s.videoQuality,
    videoContainer: s.videoContainer,
    audioFormat: s.audioFormat,
    embedThumbnail: s.embedThumbnail && thumbnailSupported(s),
    embedMetadata: s.embedMetadata,
    embedChapters: s.embedChapters,
    subtitles,
    sponsorblockMode: s.sponsorblockMode,
    sponsorblockCategories: [...s.sponsorblockCategories],
    useCookies: s.useCookies,
  };
  if (s.audioQuality !== undefined && audioQualitySupported(s)) {
    o.audioQuality = s.audioQuality;
  }
  if (subtitles) o.subtitleLangs = s.subtitleLangs;
  const folder = hasSaveFolder(s, folders);
  if (folder !== undefined) {
    o.saveToServer = folder && s.saveToServer;
    o.downloadToBrowser = !folder || s.downloadToBrowser;
  }
  return o;
}

/**
 * The request for a job. The saved cookies go in only when useCookies is on;
 * without saved cookies, useCookies is sent off.
 */
export function buildRequest(
  url: string,
  s: FormState,
  folders: SaveFolders | undefined,
  cookies: string | undefined,
): CreateJobRequest {
  const useCookies = s.useCookies && cookies !== undefined;
  const options = toOptions({ ...s, useCookies }, folders);
  return useCookies ? { url, options, cookies } : { url, options };
}

export type TabNotes = {
  subtitles?: string;
  embed?: string;
  sponsorblock?: string;
  signin?: string;
};

/** An Advanced options tab. */
export type AdvancedTab = keyof TabNotes;

/** The tabs a job of this kind shows, in order. */
export function visibleTabs(s: FormState): AdvancedTab[] {
  const all: AdvancedTab[] = ["subtitles", "embed", "sponsorblock", "signin"];
  return s.audioOnly ? all.filter((t) => t !== "subtitles") : all;
}

/** A short note for each Advanced tab whose settings aren't the defaults. */
export function tabNotes(s: FormState): TabNotes {
  const notes: TabNotes = {};
  if (!s.audioOnly && s.subtitles) notes.subtitles = "On";
  const thumbnailChanged = thumbnailSupported(s) && !s.embedThumbnail;
  if (thumbnailChanged || !s.embedMetadata || !s.embedChapters) {
    notes.embed = "Changed";
  }
  if (s.sponsorblockMode === "cut") notes.sponsorblock = "Cut";
  if (s.sponsorblockMode === "mark") notes.sponsorblock = "Mark";
  if (s.useCookies) notes.signin = "On";
  return notes;
}
