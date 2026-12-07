import type { Page } from "@playwright/test";
import { expect, test } from "./csp.ts";

// The page's head as browsers, home screens and link-preview scrapers read
// it, and the files it points at as the built binary serves them.

const description =
  "Download videos and audio with yt-dlp from your browser. Self-hosted.";

async function attr(page: Page, selector: string, name: string) {
  return page.locator(`head ${selector}`).getAttribute(name);
}

async function expectServed(page: Page, href: string, type: string) {
  const response = await page.request.get(href);
  expect(response.status(), href).toBe(200);
  expect(response.headers()["content-type"], href).toBe(type);
  return response;
}

test("the head names the app and links its icons and manifest", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page).toHaveTitle("yt-dlparr");
  expect(await attr(page, 'meta[name="description"]', "content")).toBe(
    description,
  );
  expect(description.length).toBeLessThan(160);
  expect(await attr(page, 'meta[name="color-scheme"]', "content")).toBe("dark");
  const themes = page.locator('head meta[name="theme-color"]');
  await expect(themes).toHaveCount(2);
  for (const media of [
    "(prefers-color-scheme: dark)",
    "(prefers-color-scheme: light)",
  ]) {
    expect(
      await attr(page, `meta[name="theme-color"][media="${media}"]`, "content"),
    ).toBe("#0f0f0f");
  }

  const icons = await page
    .locator('head link[rel="icon"]')
    .evaluateAll((links) =>
      links.map((l) => [l.getAttribute("href"), l.getAttribute("type")]),
    );
  expect(icons).toEqual([
    ["/favicon.svg", "image/svg+xml"],
    ["/favicon.ico", null],
  ]);
  expect(await attr(page, 'link[rel="icon"][href$=".ico"]', "sizes")).toBe(
    "16x16 32x32 48x48",
  );
  expect(await attr(page, 'link[rel="apple-touch-icon"]', "href")).toBe(
    "/apple-touch-icon.png",
  );
  expect(await attr(page, 'link[rel="manifest"]', "href")).toBe(
    "/manifest.webmanifest",
  );

  await expectServed(page, "/favicon.svg", "image/svg+xml");
  await expectServed(page, "/favicon.ico", "image/x-icon");
  await expectServed(page, "/apple-touch-icon.png", "image/png");
});

test("the manifest parses with the fields an install needs", async ({
  page,
}) => {
  const response = await expectServed(
    page,
    "/manifest.webmanifest",
    "application/manifest+json",
  );
  const manifest = (await response.json()) as Record<string, unknown>;
  expect(manifest).toMatchObject({
    name: "yt-dlparr",
    short_name: "yt-dlparr",
    description,
    start_url: "/",
    display: "standalone",
    background_color: "#0f0f0f",
    theme_color: "#0f0f0f",
  });
  const icons = manifest.icons as {
    src: string;
    sizes: string;
    type: string;
    purpose?: string;
  }[];
  expect(icons.map((i) => [i.src, i.sizes, i.purpose ?? "any"])).toEqual([
    ["/icon-192.png", "192x192", "any"],
    ["/icon-512.png", "512x512", "any"],
    ["/icon-maskable-512.png", "512x512", "maskable"],
  ]);
  for (const icon of icons) {
    expect(icon.type).toBe("image/png");
    await expectServed(page, icon.src, "image/png");
  }
});

test("link previews get a title, a description and a 1200×630 image", async ({
  page,
}) => {
  await page.goto("/");
  const og = (property: string) =>
    attr(page, `meta[property="og:${property}"]`, "content");
  expect(await og("title")).toBe("yt-dlparr");
  expect(await og("description")).toBe(description);
  expect(await og("type")).toBe("website");
  expect(await og("site_name")).toBe("yt-dlparr");
  expect(await og("image")).toBe("/og-image.png");
  expect(await og("image:width")).toBe("1200");
  expect(await og("image:height")).toBe("630");
  expect(await og("image:alt")).toBeTruthy();
  expect(await attr(page, 'meta[name="twitter:card"]', "content")).toBe(
    "summary_large_image",
  );

  const image = await expectServed(page, "/og-image.png", "image/png");
  const png = await image.body();
  expect([png.readUInt32BE(16), png.readUInt32BE(20)]).toEqual([1200, 630]);
});
