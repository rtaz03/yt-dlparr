import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "./csp.ts";

// The user journeys against the built binary and the fake yt-dlp
// (scripts/e2e-server.sh). The fake picks its scenario from the URL's last
// path segment and replays internal/ytdlp/ytdlptest/testdata/fixtures; each file it
// writes holds "fake media for <name>\n".
//
// All tests share one server, so the panel also lists other tests' jobs:
// URLs carry a per-test folder (the scenario is only the last segment) and
// cards are found by title. The tests in this file run in order in one
// worker, so a completed card (titled by the fixture's metadata) is the
// newest one.
test.describe.configure({ mode: "default" });

const fixtureTitle = "Short Test Video 7 At 15 Seconds";
const stem = `${fixtureTitle} [almHxrDJeuE]`;
const videoName = `${stem}.mp4`;
const audioName = `${stem}.mp3`;
const media = (name: string) => `fake media for ${name}\n`;

function e2eDir(...parts: string[]): string {
  const root = process.env.YTDLPARR_E2E_DIR;
  if (!root) throw new Error("YTDLPARR_E2E_DIR is not set");
  return path.join(root, ...parts);
}

async function open(page: Page) {
  await page.goto("/");
  await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
}

async function submit(page: Page, url: string) {
  await page.getByLabel("Video URL").fill(url);
  await page.getByRole("button", { name: "Download", exact: true }).click();
}

async function openPanel(page: Page) {
  const button = page.getByRole("button", { name: /^Downloads/ });
  if ((await button.getAttribute("aria-expanded")) !== "true") {
    await button.click();
  }
  await expect(
    page.getByRole("heading", { level: 2, name: "Downloads" }),
  ).toBeVisible();
}

function card(page: Page, title: string): Locator {
  return page.getByRole("article", { name: title, exact: true });
}

async function choose(page: Page, select: string, option: string) {
  await page.getByRole("combobox", { name: select }).click();
  await page.getByRole("option", { name: option, exact: true }).click();
}

async function openTab(page: Page, tab: RegExp) {
  const advanced = page.getByRole("button", { name: "Advanced options" });
  if ((await advanced.getAttribute("aria-expanded")) !== "true") {
    await advanced.click();
  }
  await page.getByRole("tab", { name: tab }).click();
}

const secret = "e2e-secret-cookie-value-4b7d1c";
const cookiesTxt = [
  "# Netscape HTTP Cookie File",
  `.youtube.com\tTRUE\t/\tTRUE\t1798761600\tSID\t${secret}`,
  `.google.com\tTRUE\t/\tTRUE\t1798761600\tSSID\t${secret}-2`,
  "",
].join("\n");

async function loadCookies(page: Page) {
  await openTab(page, /^Sign-in/);
  await page.getByRole("button", { name: "Load cookies.txt" }).click();
  const dialog = page.getByRole("dialog", { name: "Load cookies" });
  await dialog.getByLabel("Or paste it here").fill(cookiesTxt);
  await dialog.getByRole("button", { name: "Save cookies" }).click();
  await expect(dialog).toBeHidden();
  await expect(
    page.getByText(/2 cookies for google\.com, youtube\.com/),
  ).toBeVisible();
  await expect(page.getByRole("switch", { name: "Use cookies" })).toBeChecked();
}

/** The body of the next POST /api/jobs and the job it created. */
async function nextJob(page: Page) {
  const response = await page.waitForResponse(
    (r) => r.url().endsWith("/api/jobs") && r.request().method() === "POST",
  );
  expect(response.status()).toBe(201);
  return {
    body: response.request().postDataJSON() as Record<string, unknown>,
    job: (await response.json()) as { id: string; options: unknown },
  };
}

/** Every file under dir, recursively, as text. */
async function allText(dir: string): Promise<string[]> {
  const out: string[] = [];
  for (const entry of await readdir(dir, {
    recursive: true,
    withFileTypes: true,
  })) {
    if (entry.isFile()) {
      out.push(await readFile(path.join(entry.parentPath, entry.name), "utf8"));
    }
  }
  return out;
}

// This browser's job history, as JSON, read in the page (as text: this file
// has no DOM types).
const historyJSON = `new Promise((resolve, reject) => {
  const open = indexedDB.open("yt-dlparr-history");
  open.onerror = () => reject(open.error);
  open.onsuccess = () => {
    const all = open.result.transaction("jobs").objectStore("jobs").getAll();
    all.onerror = () => reject(all.error);
    all.onsuccess = () => resolve(JSON.stringify(all.result));
  };
})`;

// Puts a record the server doesn't hold into this browser's history once,
// before the app first loads.
async function seedHistory(page: Page, record: Record<string, unknown>) {
  await page.addInitScript({
    content: `if (!sessionStorage.getItem("seeded")) {
      sessionStorage.setItem("seeded", "1");
      const record = ${JSON.stringify(record)};
      const open = indexedDB.open("yt-dlparr-history");
      open.onupgradeneeded = () => open.result.createObjectStore("jobs");
      open.onsuccess = () =>
        open.result
          .transaction("jobs", "readwrite")
          .objectStore("jobs")
          .put(record, record.id);
    }`,
  });
}

test("a download with the default options reaches the browser and the save folder", async ({
  page,
}) => {
  await open(page);
  const created = nextJob(page);
  const download = page.waitForEvent("download", { timeout: 30_000 });
  await submit(page, "https://fixtures.invalid/e2e-default/video");
  // The busy button keeps focus (aria-disabled, not disabled).
  await expect(
    page.getByRole("button", { name: "Download", exact: true }),
  ).toBeFocused();
  const { body } = await created;
  expect(body).toEqual({
    url: "https://fixtures.invalid/e2e-default/video",
    options: {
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
    },
  });
  await expect(page.getByLabel("Video URL")).toHaveValue("");

  const file = await download;
  expect(file.suggestedFilename()).toBe(videoName);
  expect(await readFile(await file.path(), "utf8")).toBe(media(videoName));
  expect(await readFile(e2eDir("video", videoName), "utf8")).toBe(
    media(videoName),
  );

  await expect(page.getByText(`Downloaded ${videoName}.`)).toBeVisible();
  await openPanel(page);
  const done = card(page, fixtureTitle).first();
  await expect(done).toContainText("Done");
  await expect(done).toContainText("YouTube · Test Uploader · 0:15");
  await expect(done).toContainText("Video · Best quality MP4");
  await expect(done).toContainText(`Saved to ${e2eDir("video", videoName)}`);
  await expect(
    done.getByRole("link", { name: `Download ${videoName}` }),
  ).toHaveAttribute("download", videoName);
});

test("a video download with options from every Advanced tab", async ({
  page,
}) => {
  await open(page);
  await choose(page, "Quality", "1080p");
  await choose(page, "Format", "MKV");
  await page.getByRole("switch", { name: "Save to server" }).click();

  await openTab(page, /^Subtitles/);
  await page
    .getByRole("switch", { name: "Embed subtitles in the video" })
    .click();
  await page.getByLabel("Languages").fill("en,pt-BR");

  await openTab(page, /^Embed/);
  await page.getByRole("switch", { name: "Chapters" }).click();

  await openTab(page, /^SponsorBlock/);
  await page.getByRole("radio", { name: "Mark as chapters" }).click();
  await page.getByRole("button", { name: "Intro" }).click();

  await loadCookies(page);
  for (const [tab, note] of [
    [/^Subtitles/, "On"],
    [/^Embed/, "Changed"],
    [/^SponsorBlock/, "Mark"],
    [/^Sign-in/, "On"],
  ] as const) {
    await expect(page.getByRole("tab", { name: tab })).toContainText(note);
  }

  const created = nextJob(page);
  const download = page.waitForEvent("download", { timeout: 30_000 });
  await submit(page, "https://fixtures.invalid/e2e-advanced/cookies-check");
  const { body, job } = await created;
  const options = {
    audioOnly: false,
    videoQuality: "1080",
    videoContainer: "mkv",
    audioFormat: "mp3",
    embedThumbnail: true,
    embedMetadata: true,
    embedChapters: false,
    subtitles: true,
    subtitleLangs: "en,pt-BR",
    sponsorblockMode: "mark",
    sponsorblockCategories: ["sponsor", "selfpromo", "intro"],
    useCookies: true,
    saveToServer: false,
    downloadToBrowser: true,
  };
  expect(body).toEqual({
    url: "https://fixtures.invalid/e2e-advanced/cookies-check",
    options,
    cookies: cookiesTxt,
  });
  expect(job.options).toEqual(options);

  // cookies-check fails unless yt-dlp got a cookies file.
  const file = await download;
  expect(await readFile(await file.path(), "utf8")).toBe(media(videoName));
  await openPanel(page);
  const done = card(page, fixtureTitle).first();
  await expect(done).toContainText("Done");
  await expect(done).toContainText("Video · 1080p MKV");
  await expect(done).not.toContainText("Saved to");
});

test("cancelling a running download", async ({ page }) => {
  await open(page);
  await submit(page, "https://fixtures.invalid/e2e-cancel/slow");
  await openPanel(page);
  const running = card(page, "Slow Download");
  await expect(running).toContainText("Downloading");
  await expect(
    running.getByRole("progressbar", { name: "Download progress" }),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: /^Downloads/ })).toContainText(
    "1",
  );

  await running.getByRole("button", { name: "Cancel" }).click();
  await expect(running).toContainText("Cancelled");
  await expect(running.getByRole("button", { name: "Retry" })).toBeVisible();
  await expect(page.getByText("Cancelled Slow Download.")).toBeVisible();
});

test("a failed download shows yt-dlp's error and retries", async ({ page }) => {
  const url = "https://fixtures.invalid/e2e-retry/failure";
  const title = "fixtures.invalid/e2e-retry/failure";
  await open(page);
  const first = nextJob(page);
  await submit(page, url);
  const { job } = await first;
  await openPanel(page);
  const failed = card(page, title);
  await expect(failed).toContainText("Failed", { timeout: 30_000 });
  await expect(failed).toContainText(
    "ERROR: [youtube] yTdLpArR000: This video is unavailable",
  );
  await expect(page.getByText(`Couldn't download ${title}.`)).toBeVisible();

  const second = nextJob(page);
  await failed.getByRole("button", { name: "Retry" }).click();
  const retried = await second;
  // Retry sends the options the server kept, defaults filled in.
  expect(retried.body).toEqual({ url, options: job.options });
  await expect(card(page, title)).toHaveCount(2);
  await expect(card(page, title).filter({ hasText: "Failed" })).toHaveCount(2, {
    timeout: 30_000,
  });
});

const expiredRecord = {
  id: "00000000-0000-4000-8000-00000000e2e1",
  url: "https://fixtures.invalid/e2e-history/audio",
  kind: "audio",
  options: {
    audioOnly: true,
    audioFormat: "mp3",
    saveToServer: false,
    downloadToBrowser: true,
  },
  state: "failed",
  error: "ERROR: an earlier failure",
  files: [],
  createdAt: "2026-12-05T10:00:00Z",
  finishedAt: "2026-12-05T10:01:00Z",
};
const expiredTitle = "fixtures.invalid/e2e-history/audio";

test("retrying an expired job from this browser's history", async ({
  page,
}) => {
  await seedHistory(page, expiredRecord);
  await open(page);
  await openPanel(page);
  const expired = card(page, expiredTitle);
  await expect(expired).toContainText("Expired");

  const created = nextJob(page);
  const download = page.waitForEvent("download", { timeout: 30_000 });
  await expired.getByRole("button", { name: "Retry" }).click();
  const { body } = await created;
  expect(body).toEqual({
    url: expiredRecord.url,
    options: expiredRecord.options,
  });
  const file = await download;
  expect(await readFile(await file.path(), "utf8")).toBe(media(audioName));
  await expect(card(page, fixtureTitle).first()).toContainText("Done");
});

test("Clear history forgets the jobs the server no longer holds", async ({
  page,
}) => {
  await seedHistory(page, expiredRecord);
  await open(page);
  await openPanel(page);
  await expect(card(page, expiredTitle)).toContainText("Expired");

  await page.getByRole("button", { name: "Clear history" }).click();
  await expect(card(page, expiredTitle)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Clear history" })).toHaveCount(
    0,
  );

  await page.reload();
  await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
  await openPanel(page);
  await expect(page.getByRole("list", { name: "Downloads" })).toBeVisible();
  await expect(card(page, expiredTitle)).toHaveCount(0);
  expect(JSON.parse((await page.evaluate(historyJSON)) as string)).toEqual([]);
});

test("cookies are sent with a job and never shown or kept", async ({
  page,
}) => {
  await open(page);
  await page.getByRole("radio", { name: "Audio only" }).click();
  await loadCookies(page);

  const created = nextJob(page);
  const download = page.waitForEvent("download", { timeout: 30_000 });
  await submit(page, "https://fixtures.invalid/e2e-cookies/cookies-check");
  const { body, job } = await created;
  expect(body.cookies).toBe(cookiesTxt);
  expect(JSON.stringify(job)).not.toContain(secret);

  // cookies-check fails unless yt-dlp got a cookies file.
  const file = await download;
  expect(await readFile(await file.path(), "utf8")).toBe(media(audioName));
  await openPanel(page);
  const done = card(page, fixtureTitle).first();
  await expect(done).toContainText("Done");
  await expect(done).toContainText("Audio · MP3");

  const jobs = await page.request.get(`/api/jobs/${job.id}`);
  expect(jobs.ok()).toBe(true);
  expect(await jobs.text()).not.toContain(secret);
  expect(await (await page.request.get("/api/jobs")).text()).not.toContain(
    secret,
  );
  expect(await page.content()).not.toContain(secret);
  const history = (await page.evaluate(historyJSON)) as string;
  expect(history).toContain(job.id);
  expect(history).not.toContain(secret);
  for (const text of await allText(e2eDir("data"))) {
    expect(text).not.toContain(secret);
  }
  for (const text of await allText(e2eDir("audio"))) {
    expect(text).not.toContain(secret);
  }
});

test("an invalid URL shows the field error and sends no request", async ({
  page,
}) => {
  const posts: string[] = [];
  page.on("request", (req) => {
    if (req.method() === "POST") posts.push(req.url());
  });
  await open(page);
  await submit(page, "not a url");

  const input = page.getByLabel("Video URL");
  await expect(input).toHaveAttribute("aria-invalid", "true");
  await expect(input).toBeFocused();
  await expect(input).toHaveAccessibleDescription(
    "Enter a full http:// or https:// URL.",
  );
  expect(posts).toEqual([]);
});

test("the Licences link opens the web app's third-party notices", async ({
  page,
}) => {
  await open(page);
  await page.getByRole("link", { name: "Licences" }).click();
  await expect(page).toHaveURL(/\/third-party-notices\.txt$/);
  await expect(page.locator("body")).toContainText("Name: react");
});
