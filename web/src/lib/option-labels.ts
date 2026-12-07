import { msg } from "@lingui/core/macro";
import type {
  AudioFormat,
  VideoContainer,
  VideoQuality,
} from "@/api/gen/api.schemas.ts";
import { i18n } from "@/i18n/i18n.ts";

export type Choice<T extends string> = { value: T; label: () => string };

const named = (name: string) => () => name;

export const videoQualities: Choice<VideoQuality>[] = [
  { value: "best", label: () => i18n._(msg`Best quality`) },
  { value: "2160", label: named("2160p") },
  { value: "1440", label: named("1440p") },
  { value: "1080", label: named("1080p") },
  { value: "720", label: named("720p") },
  { value: "480", label: named("480p") },
];

export const videoContainers: Choice<VideoContainer>[] = [
  { value: "mp4", label: named("MP4") },
  { value: "mkv", label: named("MKV") },
  { value: "webm", label: named("WebM") },
];

export const audioFormats: Choice<AudioFormat>[] = [
  { value: "mp3", label: named("MP3") },
  { value: "m4a", label: named("M4A") },
  { value: "opus", label: named("Opus") },
  { value: "flac", label: named("FLAC") },
  { value: "wav", label: named("WAV") },
  { value: "best", label: () => i18n._(msg`Best available`) },
];

export function labelOf<T extends string>(
  choices: readonly Choice<T>[],
  value: T,
): string {
  return choices.find((c) => c.value === value)?.label() ?? value;
}
