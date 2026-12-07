import { describe, expect, it } from "vitest";
import type { Progress } from "@/api/client.ts";
import {
  formatBytes,
  formatDuration,
  formatEta,
  jobTitle,
  optionsSummary,
  originalPage,
  playlistLine,
  progressLine,
  progressValueText,
  savedLocation,
  sourceLine,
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
    expect(progressLine(p)).toBe("62% · 8.4 MB/s · 30 s left");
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
    [0, "0 B"],
    [999, "999 B"],
    [61_200_000, "61.2 MB"],
    [1_500, "1.5 kB"],
    [2_000_000_000, "2 GB"],
  ])("formats %d bytes as %s", (n, want) => {
    expect(formatBytes(n)).toBe(want);
  });

  it.each([
    [30, "30 s"],
    [150, "2 min 30 s"],
    [3900, "1 h 5 min"],
    [0, "0 s"],
    [99 * 3600, "99 h"],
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
});

describe("playlistLine", () => {
  it("names the playlist and counts its items", () => {
    expect(
      playlistLine({ playlistTitle: "Open Movies", playlistCount: 12 }),
    ).toBe("Open Movies · 12 items");
    expect(playlistLine({ playlistTitle: "Solo", playlistCount: 1 })).toBe(
      "Solo · 1 item",
    );
  });

  it("is null outside a playlist", () => {
    expect(playlistLine({ title: "a" })).toBeNull();
    expect(playlistLine(undefined)).toBeNull();
  });

  it("shows what it has", () => {
    expect(playlistLine({ playlistCount: 3 })).toBe("Playlist · 3 items");
    expect(playlistLine({ playlistTitle: "Mix" })).toBe("Mix");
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
