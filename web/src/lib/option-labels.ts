// The one label table per option, in the order the form lists them. The
// form's selects, the cards' summaries and the Embed tab's reasons all read
// them, so an option reads the same everywhere.

import type {
  AudioFormat,
  VideoContainer,
  VideoQuality,
} from "@/api/gen/api.schemas.ts";

export type Choice<T extends string> = { value: T; label: string };

export const videoQualities: Choice<VideoQuality>[] = [
  { value: "best", label: "Best quality" },
  { value: "2160", label: "2160p" },
  { value: "1440", label: "1440p" },
  { value: "1080", label: "1080p" },
  { value: "720", label: "720p" },
  { value: "480", label: "480p" },
];

export const videoContainers: Choice<VideoContainer>[] = [
  { value: "mp4", label: "MP4" },
  { value: "mkv", label: "MKV" },
  { value: "webm", label: "WebM" },
];

export const audioFormats: Choice<AudioFormat>[] = [
  { value: "mp3", label: "MP3" },
  { value: "m4a", label: "M4A" },
  { value: "opus", label: "Opus" },
  { value: "flac", label: "FLAC" },
  { value: "wav", label: "WAV" },
  { value: "best", label: "Best available" },
];

/** The choice's label; the value itself for one the table lacks. */
export function labelOf<T extends string>(
  choices: readonly Choice<T>[],
  value: T,
): string {
  return choices.find((c) => c.value === value)?.label ?? value;
}
