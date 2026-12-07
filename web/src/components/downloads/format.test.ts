import { afterEach, describe, expect, it } from "vitest";
import type { Progress } from "@/api/client.ts";
import { loadLocale } from "@/i18n/i18n.ts";
import {
  doneSummary,
  formatBytes,
  formatDuration,
  formatEta,
  formatPercent,
  jobTitle,
  optionsSummary,
  originalPage,
  progressLine,
  progressValueText,
  savedLocation,
  sourceLine,
  stepDetail,
  stepHeadline,
  stepLabel,
} from "./format.ts";

const p: Progress = {
  jobId: "j",
  phase: "downloading",
  percent: 62,
  downloadedBytes: 6_200_000,
  totalBytes: 10_000_000,
  speed: 8_400_000,
  eta: 30,
  pass: 1,
  retry: null,
  step: "download",
  stepPercent: null,
  doneSteps: [],
  doneBytes: 0,
};

describe("progressValueText", () => {
  it.each<[string, Partial<Progress>, string]>([
    ["percent and seconds", {}, "62%, about 30 seconds left"],
    ["one second", { eta: 1 }, "62%, about 1 second left"],
    ["minutes", { eta: 150 }, "62%, about 3 minutes left"],
    ["one minute", { eta: 60 }, "62%, about 1 minute left"],
    ["hours", { eta: 7200 }, "62%, about 2 hours left"],
    ["no time left", { eta: 0 }, "62%, about 0 seconds left"],
    ["the clamp in hours", { eta: 99 * 3600 }, "62%, about 99 hours left"],
    ["past the clamp", { eta: 99 * 3600 + 1 }, "62%, more than 99 hours left"],
    [
      "the largest safe integer",
      { eta: Number.MAX_SAFE_INTEGER },
      "62%, more than 99 hours left",
    ],
    ["no eta", { eta: null }, "62%"],
    ["no percent", { percent: null }, "Size unknown, about 30 seconds left"],
    ["nothing known", { percent: null, eta: null }, "Size unknown"],
  ])("reads %s", (_, patch, want) => {
    expect(progressValueText({ ...p, ...patch })).toBe(want);
  });
});

describe("progressLine", () => {
  it("shows percent, speed and time left", () => {
    expect(progressLine(p)).toBe("62% · 8.4 MB/s · 30s left");
  });

  it("clamps a long time left", () => {
    expect(progressLine({ ...p, eta: Number.MAX_SAFE_INTEGER })).toBe(
      "62% · 8.4 MB/s · 99+ h left",
    );
  });

  it("leaves out what is unknown", () => {
    expect(progressLine({ ...p, speed: null, eta: null })).toBe("62%");
    expect(progressLine({ ...p, percent: null, speed: null, eta: null })).toBe(
      "",
    );
  });
});

describe("formatters", () => {
  it.each([
    [0, "0 bytes"],
    [1, "1 byte"],
    [999, "999 bytes"],
    [61_200_000, "61.2 MB"],
    [1_500, "1.5 kB"],
    [2_000_000_000, "2 GB"],
  ])("formats %d bytes as %s", (n, want) => {
    expect(formatBytes(n)).toBe(want);
  });

  it.each([
    [30, "30s"],
    [150, "2m 30s"],
    [3900, "1h 5m"],
    [0, "0s"],
    [99 * 3600, "99h"],
    [99 * 3600 + 1, "99+ h"],
    [Number.MAX_SAFE_INTEGER, "99+ h"],
  ])("formats an eta of %d s as %s", (s, want) => {
    expect(formatEta(s)).toBe(want);
  });
});

describe("optionsSummary", () => {
  it("names audio jobs by format", () => {
    expect(optionsSummary("audio", { audioOnly: true })).toBe("Audio · MP3");
    expect(
      optionsSummary("audio", { audioOnly: true, audioFormat: "best" }),
    ).toBe("Audio · Best available");
  });

  it("names video jobs by quality and container", () => {
    expect(optionsSummary("video", {})).toBe("Video · Best quality MP4");
    expect(
      optionsSummary("video", { videoQuality: "1080", videoContainer: "mkv" }),
    ).toBe("Video · 1080p MKV");
  });
});

describe("jobTitle", () => {
  it("uses the file name without its extension once there is one", () => {
    expect(
      jobTitle("https://example.com/a", [{ name: "Rainy Window [x].mp3" }]),
    ).toBe("Rainy Window [x]");
  });

  it("uses the URL without its scheme before", () => {
    expect(jobTitle("https://vimeo.com/76979871", [])).toBe(
      "vimeo.com/76979871",
    );
  });

  it("prefers the title from the job's meta", () => {
    expect(
      jobTitle("https://vimeo.com/1", [{ name: "a [x].mp3" }], {
        title: "Big Buck Bunny",
      }),
    ).toBe("Big Buck Bunny");
  });

  it("falls back when the meta has no title", () => {
    expect(jobTitle("https://vimeo.com/1", [], { site: "Vimeo" })).toBe(
      "vimeo.com/1",
    );
  });
});

describe("formatDuration", () => {
  it.each<[number, string]>([
    [0, "0:00"],
    [5, "0:05"],
    [754, "12:34"],
    [3599, "59:59"],
    [3600, "1:00:00"],
    [3723, "1:02:03"],
    [36_000, "10:00:00"],
  ])("%d s reads %s", (s, want) => {
    expect(formatDuration(s)).toBe(want);
  });
});

describe("sourceLine", () => {
  it("joins the site, channel and duration", () => {
    expect(
      sourceLine({
        site: "YouTube",
        uploader: "Blender",
        durationSeconds: 754,
      }),
    ).toBe("YouTube · Blender · 12:34");
  });

  it("drops the parts that are missing", () => {
    expect(sourceLine({ site: "Vimeo", durationSeconds: 3723 })).toBe(
      "Vimeo · 1:02:03",
    );
    expect(sourceLine({ uploader: "Blender" })).toBe("Blender");
    expect(sourceLine({ title: "Only a title" })).toBeNull();
    expect(sourceLine(undefined)).toBeNull();
  });

  it("ends with the playlist the item came from, never a count", () => {
    expect(
      sourceLine({
        site: "Bandcamp",
        durationSeconds: 754,
        playlistTitle: "Open Movies",
        playlistCount: 12,
      }),
    ).toBe("Bandcamp · 12:34 · from\u00a0Open Movies");
    expect(sourceLine({ playlistTitle: "Mix" })).toBe("from\u00a0Mix");
    expect(sourceLine({ playlistCount: 3 })).toBeNull();
  });
});

describe("originalPage", () => {
  it("names the host without its www.", () => {
    expect(originalPage("https://www.youtube.com/watch?v=x7Qp2LmA9Zc")).toEqual(
      {
        href: "https://www.youtube.com/watch?v=x7Qp2LmA9Zc",
        label: "opens on youtube.com",
      },
    );
  });

  it("names the site when yt-dlp reported one", () => {
    expect(
      originalPage("https://www.youtube.com/watch?v=x7Qp2LmA9Zc", "YouTube")
        ?.label,
    ).toBe("opens on YouTube");
  });

  it("falls back to the host for an empty site", () => {
    expect(originalPage("https://vimeo.com/1", "")?.label).toBe(
      "opens on vimeo.com",
    );
  });

  it("keeps other subdomains", () => {
    expect(originalPage("http://m.example.org/a")?.label).toBe(
      "opens on m.example.org",
    );
  });

  it.each([
    "ftp://example.com/a.mp3",
    "javascript:alert(1)",
    "data:text/html,hi",
    "not a url",
    "",
  ])("refuses %s", (url) => {
    expect(originalPage(url)).toBeNull();
  });
});

describe("savedLocation", () => {
  it("joins the save folder and the relative path", () => {
    expect(savedLocation("/media/music", "Artist/Song.mp3")).toBe(
      "/media/music/Artist/Song.mp3",
    );
    expect(savedLocation("/media/music/", "Song.mp3")).toBe(
      "/media/music/Song.mp3",
    );
  });

  it("shows the relative path when the folder isn't known", () => {
    expect(savedLocation(null, "Song.mp3")).toBe("Song.mp3");
  });
});

describe("stepLabel", () => {
  it.each<[Progress["step"], string]>([
    ["download-video", "Downloading video"],
    ["download-audio", "Downloading audio"],
    ["download", "Downloading"],
    ["merge", "Merging video and audio"],
    ["extract-audio", "Extracting audio"],
    ["embed-thumbnail", "Embedding thumbnail"],
    ["embed-metadata", "Embedding metadata"],
    ["sponsorblock", "Applying SponsorBlock"],
    ["embed-subtitles", "Embedding subtitles"],
    ["convert", "Converting"],
    ["save", "Saving to server"],
    ["other", "Processing"],
  ])("%s reads %s", (step, want) => {
    expect(stepLabel(step)).toBe(want);
  });
});

describe("stepHeadline", () => {
  it("names the step", () => {
    expect(stepHeadline({ ...p, step: "merge" })).toBe(
      "Merging video and audio",
    );
  });

  it("adds yt-dlp's retry", () => {
    expect(
      stepHeadline({
        ...p,
        step: "download-video",
        retry: { attempt: 2, max: 3 },
      }),
    ).toBe("Downloading video · Retrying (2/3)");
  });
});

describe("stepDetail", () => {
  it("shows speed and time left while downloading", () => {
    expect(stepDetail(p)).toBe("62% · 8.4 MB/s · 30s left");
  });

  it("shows only the step's percent for a measured step", () => {
    expect(stepDetail({ ...p, step: "merge", stepPercent: 41.6 })).toBe("42%");
  });

  it("is empty for a step that can't be measured", () => {
    expect(stepDetail({ ...p, step: "extract-audio", stepPercent: null })).toBe(
      "",
    );
  });
});

describe("doneSummary", () => {
  it("is null before any step finished", () => {
    expect(doneSummary(p)).toBeNull();
  });

  it("collapses the downloads into their bytes, then lists the other steps", () => {
    expect(
      doneSummary({
        ...p,
        doneSteps: [
          "download-video",
          "download-audio",
          "merge",
          "embed-metadata",
          "embed-thumbnail",
        ],
        doneBytes: 7_000_000_000,
      }),
    ).toBe("Downloaded 7 GB · merged · metadata embedded · thumbnail embedded");
  });

  it("names each kind of finished step", () => {
    expect(
      doneSummary({
        ...p,
        doneSteps: [
          "extract-audio",
          "sponsorblock",
          "embed-subtitles",
          "convert",
        ],
      }),
    ).toBe(
      "Audio extracted · SponsorBlock applied · subtitles embedded · converted",
    );
  });

  it("says Downloaded without a size when none is known", () => {
    expect(doneSummary({ ...p, doneSteps: ["download"], doneBytes: 0 })).toBe(
      "Downloaded",
    );
  });
});

describe("in another locale", () => {
  afterEach(async () => {
    await loadLocale("en");
  });

  it("formats numbers, sizes and durations with Intl", async () => {
    await loadLocale("de");
    expect(formatBytes(1_500)).toBe("1,5 kB");
    expect(formatPercent(62)).toBe("62\u00a0%");
    expect(formatDuration(3723)).toBe("1:02:03");
    expect(formatEta(150)).toBe("2 Min., 30 Sek.");
  });
});
