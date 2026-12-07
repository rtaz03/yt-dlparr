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

function container(s: FormState): string {
  return s.audioOnly ? s.audioFormat : s.videoContainer;
}

export function thumbnailSupported(s: FormState): boolean {
  const c = container(s);
  return c !== "wav" && c !== "webm";
}

export function audioQualitySupported(s: FormState): boolean {
  return s.audioOnly && (s.audioFormat === "mp3" || s.audioFormat === "m4a");
}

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

export type TabNote = "on" | "changed" | "cut" | "mark";

export type TabNotes = {
  subtitles?: TabNote;
  embed?: TabNote;
  sponsorblock?: TabNote;
  signin?: TabNote;
};

export type AdvancedTab = keyof TabNotes;

export function visibleTabs(s: FormState): AdvancedTab[] {
  const all: AdvancedTab[] = ["subtitles", "embed", "sponsorblock", "signin"];
  return s.audioOnly ? all.filter((t) => t !== "subtitles") : all;
}

export function tabNotes(s: FormState): TabNotes {
  const notes: TabNotes = {};
  if (!s.audioOnly && s.subtitles) notes.subtitles = "on";
  const thumbnailChanged = thumbnailSupported(s) && !s.embedThumbnail;
  if (thumbnailChanged || !s.embedMetadata || !s.embedChapters) {
    notes.embed = "changed";
  }
  if (s.sponsorblockMode === "cut") notes.sponsorblock = "cut";
  if (s.sponsorblockMode === "mark") notes.sponsorblock = "mark";
  if (s.useCookies) notes.signin = "on";
  return notes;
}
