import path from "node:path";
import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { expect, test } from "./csp.ts";

// The ui-check skill's states: each is screenshotted at a phone, a landscape
// phone and a desktop width into test-results/ui-check/<state>-<width>.png
// and checked with axe for WCAG 2.2 AA. Serious and critical violations fail
// the check. Add a state by calling check() with the steps that reach it.
// The landscape phone's shot is the viewport only: a full-page shot of a
// short screen stretches the page and shows a layout no one sees.

const outDir = path.join(import.meta.dirname, "..", "test-results", "ui-check");
type Viewport = { width: number; height: number; fullPage: boolean };
const viewports: Viewport[] = [
  { width: 390, height: 844, fullPage: true },
  { width: 844, height: 390, fullPage: false },
  { width: 1280, height: 900, fullPage: true },
];
const wcagTags = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

type Steps = (page: Page) => Promise<void>;

async function check(
  page: Page,
  state: string,
  steps: Steps,
  sizes: Viewport[] = viewports,
) {
  for (const { fullPage, ...viewport } of sizes) {
    await page.setViewportSize(viewport);
    await page.goto("/");
    // The header's versions arrive from /api/info: wait so the shot is whole.
    await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
    await steps(page);
    await page.screenshot({
      path: path.join(outDir, `${state}-${viewport.width}.png`),
      fullPage,
    });
    const { violations } = await new AxeBuilder({ page })
      .withTags(wcagTags)
      .analyze();
    const blocking = violations
      .filter((v) => v.impact === "serious" || v.impact === "critical")
      .map(
        (v) =>
          `${v.id} (${v.impact}): ${v.help} at ${v.nodes
            .map((n) => n.target.join(" "))
            .join(", ")}`,
      );
    expect(blocking, `${state} at ${viewport.width} px`).toEqual([]);
  }
}

test("empty form", async ({ page }) => {
  await mockJobs(page, []);
  await check(page, "empty", async (p) => {
    await expect(p.getByLabel("Video URL")).toBeVisible();
  });
});

// Wide screens start with the panel docked open; the closed state is the
// user's choice, kept across reloads.
test("Downloads panel closed by the user at 1280", async ({ page }) => {
  await mockJobs(page, []);
  await check(
    page,
    "panel-closed",
    async (p) => {
      const button = p.getByRole("button", { name: /^Downloads/ });
      await expect(button).toHaveAttribute("aria-expanded", "true");
      await p.getByRole("button", { name: "Close downloads" }).click();
      await expect(button).toHaveAttribute("aria-expanded", "false");
      await p.reload();
      await expect(p.getByRole("banner")).toContainText(/yt-dlp \d/);
      await expect(button).toHaveAttribute("aria-expanded", "false");
      await expect(
        p.getByRole("complementary", { name: "Downloads" }),
      ).toHaveCount(0);
      await settled(p);
    },
    [{ width: 1280, height: 900, fullPage: true }],
  );
});

test("Downloads panel open and empty", async ({ page }) => {
  await mockJobs(page, []);
  await check(page, "panel-empty", async (p) => {
    await openPanel(p);
    await expect(p.getByText("No downloads yet.")).toBeVisible();
  });
});

// Panel states run on mocked /api/jobs and /api/events, so they need no
// real jobs: the stream opens empty (asking the browser not to reconnect for
// a while) and the list answers with the state's job.
const baseJob = {
  id: "00000000-0000-4000-8000-000000000001",
  url: "https://vimeo.com/76979871",
  kind: "audio",
  options: { audioOnly: true, audioFormat: "mp3" },
  state: "queued",
  phase: null,
  progress: null,
  error: null,
  errorCode: null,
  createdAt: "2026-12-06T10:00:00Z",
  startedAt: null,
  finishedAt: null,
  expiresAt: null,
  files: [],
};

const panelJobs: Record<string, Record<string, unknown>> = {
  queued: {},
  downloading: {
    url: "https://example.com/big-buck-bunny-60fps-4k",
    kind: "video",
    options: { videoQuality: "1080", videoContainer: "mp4" },
    state: "running",
    phase: "downloading",
    progress: {
      jobId: baseJob.id,
      phase: "downloading",
      percent: 62,
      downloadedBytes: 62_000_000,
      totalBytes: 100_000_000,
      speed: 8_400_000,
      eta: 30,
      pass: 1,
    },
  },
  done: {
    state: "completed",
    finishedAt: "2026-12-06T10:04:00Z",
    files: [
      {
        id: "00000000-0000-4000-8000-000000000002",
        name: "Rainy Window (lo-fi mix) [x7Qp2LmA9Zc].mp3",
        size: 61_200_000,
        savedPath: "Rainy Window (lo-fi mix) [x7Qp2LmA9Zc].mp3",
      },
    ],
  },
  "downloading-meta": {
    url: "https://www.youtube.com/watch?v=aqz-KE-bpKQ",
    kind: "video",
    options: { videoQuality: "1080", videoContainer: "mp4" },
    state: "running",
    phase: "downloading",
    progress: {
      jobId: baseJob.id,
      phase: "downloading",
      percent: 37.5,
      downloadedBytes: 375_000_000,
      totalBytes: 1_000_000_000,
      speed: 12_400_000,
      eta: 50,
      pass: 1,
    },
    meta: {
      title:
        "Big Buck Bunny 60fps 4K: the official Blender Foundation open movie, remastered with a new score and extended credits for its anniversary",
      uploader: "Blender",
      durationSeconds: 634,
      site: "YouTube",
    },
  },
  "done-playlist": {
    state: "completed",
    finishedAt: "2026-12-06T10:04:00Z",
    files: [
      {
        id: "00000000-0000-4000-8000-000000000002",
        name: "Rainy Window [x7Qp2LmA9Zc].mp3",
        size: 61_200_000,
        savedPath: "Rainy Window [x7Qp2LmA9Zc].mp3",
      },
    ],
    meta: {
      title: "Rainy Window (lo-fi mix)",
      uploader: "Open Sound Archive",
      durationSeconds: 4321,
      site: "Bandcamp",
      playlistTitle: "Late Night Rain",
      playlistCount: 12,
    },
  },
  failed: {
    url: "https://example.com/watch/private-clip",
    kind: "video",
    options: { useCookies: true },
    state: "failed",
    error:
      "ERROR: [generic] Unable to download webpage: HTTP Error 403: Forbidden",
    errorCode: "ytdlp",
  },
};

async function mockJobs(page: Page, jobs: unknown[]) {
  await page.route("/api/jobs", (route) => route.fulfill({ json: jobs }));
  await page.route("/api/events", (route) =>
    route.fulfill({
      contentType: "text/event-stream",
      body: "retry: 600000\n\n",
    }),
  );
}

// At 1024 px and wider the panel docks and starts open. Below that it is a
// modal Sheet, which hides the page (and the header's button) from
// assistive tech while open. Waits for the Sheet's slide-in to end, so the
// shot and axe see its final colours.
async function openPanel(page: Page) {
  const button = page.getByRole("button", {
    name: /^Downloads/,
    includeHidden: true,
  });
  if ((await button.getAttribute("aria-expanded")) !== "true") {
    await button.click();
  }
  await expect(button).toHaveAttribute("aria-expanded", "true");
  await expect(
    page.getByRole("heading", { level: 2, name: "Downloads" }),
  ).toBeVisible();
  // page.evaluate, not waitForFunction: a string predicate runs through eval,
  // which the page's Content-Security-Policy blocks.
  await expect
    .poll(() => page.evaluate("document.getAnimations().length"))
    .toBe(0);
}

for (const [state, patch] of Object.entries(panelJobs)) {
  test(`Downloads panel: ${state} card`, async ({ page }) => {
    await mockJobs(page, [{ ...baseJob, ...patch }]);
    await check(page, `panel-${state}`, async (p) => {
      await openPanel(p);
      await expect(p.getByRole("article")).toHaveCount(1);
    });
  });
}

test("Downloads panel: expired card", async ({ page }) => {
  await mockJobs(page, []);
  // This browser's history holds a job the server has forgotten.
  const record = {
    id: baseJob.id,
    url: "https://example.com/sintel-trailer",
    kind: "video",
    options: { videoQuality: "720", videoContainer: "webm" },
    state: "completed",
    error: null,
    files: [
      {
        name: "Sintel trailer.webm",
        savedPath: "Sintel trailer.webm",
        size: 1,
      },
    ],
    createdAt: "2026-12-05T10:00:00Z",
    finishedAt: "2026-12-05T10:01:00Z",
  };
  // Runs in the page (as text: this file has no DOM types), before the app.
  await page.addInitScript({
    content: `{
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
  await check(page, "panel-expired", async (p) => {
    await openPanel(p);
    await expect(p.getByText("Expired", { exact: true })).toBeVisible();
  });
});

// Form states. Advanced options open on each tab; SponsorBlock with Cut
// out, so its chips show. Each waits for colour transitions to end, so the
// shot and axe see the final state.
async function settled(page: Page) {
  // A spinner turns forever; only animations that end are waited for.
  await expect
    .poll(() =>
      page.evaluate(
        "document.getAnimations().every((a) => a.effect?.getTiming().iterations === Infinity)",
      ),
    )
    .toBe(true);
}

async function openAdvancedTab(page: Page, tab: RegExp) {
  await page.getByRole("button", { name: "Advanced options" }).click();
  await page.getByRole("tab", { name: tab }).click();
  await expect(page.getByRole("tab", { name: tab })).toHaveAttribute(
    "aria-selected",
    "true",
  );
}

const advancedTabs: [string, RegExp][] = [
  ["subtitles", /^Subtitles/],
  ["embed", /^Embed/],
  ["sponsorblock", /^SponsorBlock/],
  ["signin", /^Sign-in/],
];

for (const [name, tab] of advancedTabs) {
  test(`form: Advanced open on ${name}`, async ({ page }) => {
    await check(page, `form-advanced-${name}`, async (p) => {
      await openAdvancedTab(p, tab);
      if (name === "sponsorblock") {
        await p.getByRole("radio", { name: "Cut out" }).click();
        await expect(p.getByRole("group", { name: "Segments" })).toBeVisible();
      }
      await settled(p);
    });
  });
}

// Advanced options float over the page (a popover, or a bottom Sheet on
// phones and short screens), so opening them moves none of the main
// controls. The popover
// stays below its button even on a short window, so it covers none either.
for (const { width, height } of [...viewports, { width: 1280, height: 720 }]) {
  const viewport = { width, height };
  test(`opening Advanced moves no main control at ${width}×${height}`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await page.goto("/");
    await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
    // The phone Sheet is modal: it hides the page from assistive tech.
    const includeHidden = true;
    const controls = [
      page.getByRole("textbox", { name: "Video URL", includeHidden }),
      page.getByRole("button", {
        name: "Download",
        exact: true,
        includeHidden,
      }),
      page.getByRole("radio", { name: "Audio only", includeHidden }),
      page.getByRole("button", { name: "Advanced options", includeHidden }),
    ];
    const before = await Promise.all(controls.map((c) => c.boundingBox()));
    for (const tab of [/^Subtitles/, /^SponsorBlock/]) {
      await openAdvancedTab(page, tab);
      await settled(page);
      const after = await Promise.all(controls.map((c) => c.boundingBox()));
      expect(after).toEqual(before);
      if (viewport.width >= 640 && viewport.height >= 600) {
        const panel = await page.getByRole("dialog").boundingBox();
        const button = before[3];
        expect(panel?.y).toBeGreaterThanOrEqual(
          (button?.y ?? 0) + (button?.height ?? 0),
        );
      }
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toBeHidden();
    }
  });
}

test("form: Advanced reopened on an invalid field", async ({ page }) => {
  await check(page, "form-advanced-reopened-error", async (p) => {
    await openAdvancedTab(p, /^Subtitles/);
    await p
      .getByRole("switch", { name: "Embed subtitles in the video" })
      .click();
    await p.getByLabel("Languages").fill("English");
    await p.keyboard.press("Escape");
    await expect(p.getByRole("dialog")).toBeHidden();
    await p.getByLabel("Video URL").fill("https://fixtures.invalid/video");
    await p.getByLabel("Video URL").press("Enter");
    const langs = p.getByRole("dialog").getByLabel("Languages");
    await expect(langs).toBeFocused();
    await expect(langs).toHaveAttribute("aria-invalid", "true");
    await settled(p);
  });
});

test("form: info tooltip opened from the keyboard", async ({ page }) => {
  await check(page, "form-info-tooltip", async (p) => {
    await openAdvancedTab(p, /^Embed/);
    await p.getByRole("button", { name: "About Thumbnail" }).focus();
    await expect(p.getByRole("tooltip")).toContainText("cover art");
    await settled(p);
  });
});

const cookiesTxt = [
  "# Netscape HTTP Cookie File",
  ".youtube.com\tTRUE\t/\tTRUE\t1798761600\tSID\tvalue",
  ".google.com\tTRUE\t/\tTRUE\t1798761600\tSSID\tvalue",
  "",
].join("\n");

test("form: cookies dialog", async ({ page }) => {
  await check(page, "form-cookies-dialog", async (p) => {
    await openAdvancedTab(p, /^Sign-in/);
    await p.getByRole("button", { name: "Load cookies.txt" }).click();
    await expect(p.getByRole("dialog", { name: "Load cookies" })).toBeVisible();
    await settled(p);
  });
});

test("form: cookies loaded", async ({ page }) => {
  await check(page, "form-cookies-loaded", async (p) => {
    await openAdvancedTab(p, /^Sign-in/);
    await p
      .getByRole("button", { name: /^(Load cookies\.txt|Replace)$/ })
      .click();
    await p.getByLabel("Or paste it here").fill(cookiesTxt);
    await p.getByRole("button", { name: "Save cookies" }).click();
    await expect(
      p.getByText(/2 cookies for google\.com, youtube\.com/),
    ).toBeVisible();
    await expect(p.getByRole("switch", { name: "Use cookies" })).toBeChecked();
    await settled(p);
  });
});

test("form: thumbnail disabled with a reason (WAV)", async ({ page }) => {
  await check(page, "form-disabled-thumbnail", async (p) => {
    await p.getByRole("radio", { name: "Audio only" }).click();
    await p.getByRole("combobox", { name: "Format" }).click();
    await p.getByRole("option", { name: "WAV" }).click();
    await openAdvancedTab(p, /^Embed/);
    const thumbnail = p.getByRole("switch", { name: /Thumbnail/ });
    await expect(thumbnail).toBeDisabled();
    await expect(
      p.getByText("WAV files can't hold a thumbnail."),
    ).toBeVisible();
    await settled(p);
  });
});

test("form: no save folders", async ({ page }) => {
  await page.route("/api/info", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.saveFolders = { video: null, audio: null };
    await route.fulfill({ response, json });
  });
  await check(page, "form-no-save-folders", async (p) => {
    await p.getByRole("radio", { name: "Audio only" }).click();
    await expect(p.getByRole("switch")).toHaveCount(0);
    await settled(p);
  });
});

// The health banner on a failing /readyz, as the server answers while the
// save folders and the job store fail.
async function failReadyz(page: Page) {
  await page.route(/\/readyz(\?|$)/, (route) =>
    route.fulfill({
      status: 503,
      contentType: "text/plain",
      headers: { "Retry-After": "5" },
      body: [
        "[+]startup ok",
        "[+]shutdown ok",
        "[-]folders failed: not writable: YTDLPARR_VIDEO_DIR",
        "[-]job-store failed: disk full",
        "readyz check failed",
        "",
      ].join("\n"),
    }),
  );
}

test("health banner", async ({ page }) => {
  await failReadyz(page);
  await check(page, "health-banner", async (p) => {
    await expect(
      p.getByRole("status", { name: "Server health" }),
    ).toContainText("Downloads may fail.");
    await settled(p);
  });
});

// On wide, tall screens (where Advanced options open in a popover) the
// banner floats and moves nothing; on the others it pushes the form down.
for (const { width, height } of viewports) {
  const roomy = width >= 640 && height >= 600;
  const what = roomy ? "moves no main control" : "covers no main control";
  test(`the health banner ${what} at ${width}×${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    const controls = [
      page.getByRole("textbox", { name: "Video URL" }),
      page.getByRole("button", { name: "Download", exact: true }),
    ];
    await page.goto("/");
    await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
    const before = await Promise.all(controls.map((c) => c.boundingBox()));
    await failReadyz(page);
    await page.reload();
    await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
    const health = page.getByRole("status", { name: "Server health" });
    await expect(health).toContainText("Downloads may fail.");
    const after = await Promise.all(controls.map((c) => c.boundingBox()));
    if (roomy) {
      expect(after).toEqual(before);
      return;
    }
    const banner = await health.boundingBox();
    expect(banner).not.toBeNull();
    for (const box of after) {
      expect(box).not.toBeNull();
      if (banner && box)
        expect(box.y).toBeGreaterThanOrEqual(banner.y + banner.height);
    }
  });
}

test("yt-dlp age hint", async ({ page }) => {
  // A fixed day, so the shot reads the same every run; timers still run.
  await page.clock.setFixedTime(new Date(2026, 11, 6, 12, 0));
  await page.route("/api/info", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.tools.ytDlp = "2026.09.01";
    await route.fulfill({ response, json });
  });
  await check(page, "ytdlp-old", async (p) => {
    await expect(
      p.getByText(
        "yt-dlp is 96 days old. If downloads fail, update the image.",
      ),
    ).toBeVisible();
    await settled(p);
  });
});

// Where an element's text starts, so a label and its error can be compared
// whatever their padding.
function textLeft(locator: ReturnType<Page["getByText"]>) {
  return locator.evaluate((el) => {
    const range = el.ownerDocument.createRange();
    range.selectNodeContents(el);
    return range.getBoundingClientRect().left;
  });
}

test("form: validation error", async ({ page }) => {
  await check(page, "form-validation-error", async (p) => {
    await p.getByLabel("Video URL").fill("ftp://example.com/a.mp3");
    await p.getByRole("button", { name: "Download", exact: true }).click();
    await expect(p.getByLabel("Video URL")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    const label = await textLeft(p.getByText("Video URL", { exact: true }));
    const error = await textLeft(
      p.getByText("Enter a full http:// or https:// URL."),
    );
    expect(error).toBeCloseTo(label, 0);
    await settled(p);
  });
});

test("form: submitting", async ({ page }) => {
  // The create request is held, so the button stays busy for the shot.
  await page.route("/api/jobs", (route) =>
    route.request().method() === "POST" ? undefined : route.fallback(),
  );
  await check(page, "form-submitting", async (p) => {
    const button = p.getByRole("button", { name: "Download", exact: true });
    const before = await button.boundingBox();
    await p.getByLabel("Video URL").fill("https://fixtures.invalid/audio");
    await button.click();
    await expect(button).toHaveAttribute("aria-busy", "true");
    await expect(button).toBeFocused();
    await expect(button).toHaveCSS("opacity", "1");
    await expect(button).toHaveCSS("cursor", "progress");
    const during = await button.boundingBox();
    expect(during?.width).toBe(before?.width);
    await settled(p);
  });
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

// The first download the server accepts opens the closed panel. Docked, it
// leaves focus in the URL field for the next link; as a Sheet, it takes
// focus as a dialog does.
test("after first submit", async ({ page }) => {
  await mockJobs(page, []);
  await page.route("/api/jobs", (route) =>
    route.request().method() === "POST"
      ? route.fulfill({ status: 201, json: baseJob })
      : route.fallback(),
  );
  await check(page, "after-first-submit", async (p) => {
    const url = p.getByLabel("Video URL");
    await url.fill(baseJob.url);
    await url.press("Enter");
    await expect(
      p.getByRole("heading", { level: 2, name: "Downloads" }),
    ).toBeVisible();
    await expect(p.getByRole("article")).toHaveCount(1);
    if ((p.viewportSize()?.width ?? 0) >= 1024) {
      await expect(url).toBeFocused();
    } else {
      await expect(p.getByRole("dialog", { name: "Downloads" })).toBeVisible();
    }
    await settled(p);
  });
});

test("form: empty submit lines the URL error up with its label", async ({
  page,
}) => {
  await check(page, "form-empty-submit", async (p) => {
    await p.getByRole("button", { name: "Download", exact: true }).click();
    const error = p.getByText("Enter a video URL.");
    await expect(error).toBeVisible();
    const label = await textLeft(p.getByText("Video URL", { exact: true }));
    expect(await textLeft(error)).toBeCloseTo(label, 0);
    await settled(p);
  });
});

async function openAdvancedFromKeyboard(page: Page) {
  const button = page.getByRole("button", { name: "Advanced options" });
  // From the keyboard only: Radix's tab list skips its focus hand-off to
  // the selected tab after a click on an already focused tab.
  await button.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("tab", { name: /^Subtitles/ })).toBeFocused();
}

test("Advanced popover: Tab order follows its button", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");
  await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
  await page.getByRole("button", { name: "Close downloads" }).click();
  const button = page.getByRole("button", { name: "Advanced options" });
  const first = page.getByRole("tab", { name: /^Subtitles/ });
  await openAdvancedFromKeyboard(page);
  await page.keyboard.press("Shift+Tab");
  await expect(button).toBeFocused();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Tab");
  await expect(first).toBeFocused();
  await page.getByLabel("Languages").focus();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  // Nothing follows the form with the panel closed: Tab wraps to the page's
  // first control.
  await expect(page.getByRole("link", { name: "Licences" })).toBeFocused();
});

test("Advanced popover: Tab from its last control reaches the docked panel", async ({
  page,
}) => {
  await mockJobs(page, []);
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");
  await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
  await openPanel(page);
  await openAdvancedFromKeyboard(page);
  await page.getByLabel("Languages").focus();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  // The panel's resize handle, on its left edge, comes first.
  await expect(
    page.getByRole("separator", { name: "Resize downloads panel" }),
  ).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(
    page.getByRole("button", { name: "Close downloads" }),
  ).toBeFocused();
});

test("Advanced popover beside the docked panel at 1024", async ({ page }) => {
  await mockJobs(page, []);
  await check(
    page,
    "form-advanced-with-panel",
    async (p) => {
      await openPanel(p);
      await openAdvancedTab(p, /^SponsorBlock/);
      await p.getByRole("radio", { name: "Cut out" }).click();
      await settled(p);
      const popover = await p.getByRole("dialog").boundingBox();
      const panel = await p
        .getByRole("complementary", { name: "Downloads" })
        .boundingBox();
      if (!popover || !panel) throw new Error("popover or panel not shown");
      expect(popover.x + popover.width).toBeLessThanOrEqual(panel.x);
      expect(popover.x).toBeGreaterThanOrEqual(0);
    },
    [{ width: 1024, height: 768, fullPage: false }],
  );
});

// The docked panel's resize handle, from the keyboard: Home is the widest
// the window allows, End the narrowest.
async function resizePanel(page: Page, key: "Home" | "End") {
  const handle = page.getByRole("separator", {
    name: "Resize downloads panel",
  });
  await handle.focus();
  await page.keyboard.press(key);
  await expect(handle).toHaveAttribute(
    "aria-valuenow",
    (await handle.getAttribute(
      key === "Home" ? "aria-valuemax" : "aria-valuemin",
    )) ?? "",
  );
}

for (const [state, key] of [
  ["panel-width-min", "End"],
  ["panel-width-max", "Home"],
] as const) {
  test(`Downloads panel resized: ${state}`, async ({ page }) => {
    await mockJobs(page, [{ ...baseJob, ...panelJobs.downloading }]);
    await check(
      page,
      state,
      async (p) => {
        await openPanel(p);
        await resizePanel(p, key);
        await expect(p.getByRole("article")).toHaveCount(1);
        await settled(p);
      },
      [{ width: 1280, height: 900, fullPage: true }],
    );
  });
}

// At the panel's widest, the form and the Advanced popover still fit in
// the column beside it.
for (const width of [1024, 1280]) {
  test(`the form fits beside the widest panel at ${width}`, async ({
    page,
  }) => {
    await mockJobs(page, []);
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    await expect(page.getByRole("banner")).toContainText(/yt-dlp \d/);
    await openPanel(page);
    await resizePanel(page, "Home");
    const panel = await page
      .getByRole("complementary", { name: "Downloads" })
      .boundingBox();
    expect(panel?.width).toBe(Math.min(720, Math.floor(width * 0.6)));
    await openAdvancedTab(page, /^SponsorBlock/);
    await settled(page);
    for (const box of await Promise.all([
      page.getByRole("textbox", { name: "Video URL" }).boundingBox(),
      page.getByRole("button", { name: "Download", exact: true }).boundingBox(),
      page.getByRole("dialog").boundingBox(),
    ])) {
      if (!box || !panel) throw new Error("control or panel not shown");
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(panel.x);
    }
  });
}

test("keyboard focus shows a visible ring on the header's link and button", async ({
  page,
}) => {
  await page.goto("/");
  const licences = page.getByRole("link", { name: "Licences" });
  // The link arrives with /api/info; a Tab before it would skip to the button.
  await expect(licences).toBeVisible();
  await page.keyboard.press("Tab");
  await expect(licences).toBeFocused();
  await expect(licences).not.toHaveCSS("box-shadow", "none");
  const button = page.getByRole("button", { name: /^Downloads/ });
  await page.keyboard.press("Tab");
  await expect(button).toBeFocused();
  await expect(button).not.toHaveCSS("box-shadow", "none");
});

test("phones keep the Licences link and drop only the version text", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await expect(page.getByRole("link", { name: "Licences" })).toBeVisible();
  await expect(page.getByText(/yt-dlp \d/)).toBeHidden();
});
