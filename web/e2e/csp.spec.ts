import { expect, test } from "@playwright/test";
import { watchCSP } from "./csp.ts";

// The planted fixture for the CSP watch in csp.ts: a page served with the
// server's own policy runs an inline script, which the policy must block and
// the watch must report. Uses Playwright's plain test, so the watch's own
// failure on a violation doesn't fire here.

test("the server's policy blocks an inline script and the watch reports it", async ({
  browser,
  baseURL,
}) => {
  const page = await browser.newPage({ baseURL });
  try {
    const violations = await watchCSP(page);
    const policy = (await page.request.get("/")).headers()[
      "content-security-policy"
    ];
    expect(policy).toContain("script-src 'self'");
    await page.route("**/csp-planted", (route) =>
      route.fulfill({
        contentType: "text/html",
        headers: { "Content-Security-Policy": policy ?? "" },
        body: `<!doctype html><title>planted</title><script>document.title = "ran";</script>`,
      }),
    );
    await page.goto("/csp-planted");
    await expect.poll(() => violations.length).toBeGreaterThan(0);
    expect(violations.join("\n")).toMatch(/script-src/);
    await expect(page).toHaveTitle("planted");
  } finally {
    await page.close();
  }
});
