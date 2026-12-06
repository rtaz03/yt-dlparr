import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Page, test } from "@playwright/test";

// The fake yt-dlp replays the fixture named by the URL's last path segment
// (internal/ytdlp/testdata/fixtures) and writes "fake media for <name>\n".
const audioName = "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp3";
const audioBytes = `fake media for ${audioName}\n`;

function audioDir(): string {
  const root = process.env.YTDLPARR_E2E_DIR;
  if (!root) throw new Error("YTDLPARR_E2E_DIR is not set");
  return path.join(root, "audio");
}

async function submit(page: Page, url: string) {
  await page.goto("/");
  await page.getByLabel("Video URL").fill(url);
  await page.getByRole("button", { name: "Download", exact: true }).click();
}

test("a download completes, reaches the browser and the save folder", async ({
  page,
}) => {
  await submit(page, "https://fixtures.invalid/audio");
  // The busy button keeps focus (aria-disabled, not disabled).
  await expect(page.getByRole("button", { name: /^Download/ })).toBeFocused();
  const status = page.getByRole("status");
  await expect(status).toContainText("Completed", { timeout: 30_000 });

  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: `Save ${audioName}` }).click();
  const file = await download;
  expect(file.suggestedFilename()).toBe(audioName);
  expect(await readFile(await file.path(), "utf8")).toBe(audioBytes);

  const saved = path.join(audioDir(), "Music", audioName);
  expect(await readFile(saved, "utf8")).toBe(audioBytes);
});

test("an invalid URL shows the field error and sends no request", async ({
  page,
}) => {
  const posts: string[] = [];
  page.on("request", (req) => {
    if (req.url().includes("/api/jobs")) posts.push(req.url());
  });
  await submit(page, "not a url");

  const input = page.getByLabel("Video URL");
  await expect(input).toHaveAttribute("aria-invalid", "true");
  await expect(input).toBeFocused();
  await expect(input).toHaveAccessibleDescription(
    "Enter a full http:// or https:// URL.",
  );
  expect(posts).toEqual([]);
});

test("a failed download shows yt-dlp's error", async ({ page }) => {
  await submit(page, "https://fixtures.invalid/failure");
  const status = page.getByRole("status");
  await expect(status).toContainText("Failed", { timeout: 30_000 });
  await expect(status).toContainText(
    "ERROR: [youtube] yTdLpArR000: This video is unavailable",
  );
});
