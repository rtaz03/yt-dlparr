import { test as base, expect, type Page } from "@playwright/test";

const report = "__reportCSPViolation";

export async function watchCSP(page: Page): Promise<string[]> {
  const violations: string[] = [];
  page.on("console", (message) => {
    if (/Content Security Policy/i.test(message.text())) {
      violations.push(message.text());
    }
  });
  await page.exposeBinding(report, (_source, text: string) => {
    violations.push(text);
  });
  await page.addInitScript({
    content: `document.addEventListener("securitypolicyviolation", (e) =>
      window.${report}(e.effectiveDirective + " blocked " + (e.blockedURI || "inline") + " at " + e.sourceFile + ":" + e.lineNumber));`,
  });
  return violations;
}

export const test = base.extend<{ cspViolations: string[] }>({
  cspViolations: [
    async ({ page }, use) => {
      const violations = await watchCSP(page);
      await use(violations);
      expect(violations, "Content-Security-Policy violations").toEqual([]);
    },
    { auto: true },
  ],
});

export { expect };
