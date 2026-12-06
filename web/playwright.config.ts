import os from "node:os";
import path from "node:path";
import { defineConfig, devices } from "@playwright/test";

// Browser journeys against the built binary. scripts/e2e-server.sh builds the
// UI, the binary and the fake yt-dlp, puts the fake first on PATH, and serves
// from fresh folders under YTDLPARR_E2E_DIR. The specs read the save folders
// from the same variable. Set here, so the server and every worker agree.
const port = process.env.YTDLPARR_E2E_PORT ?? "8181";
process.env.YTDLPARR_E2E_PORT = port;
process.env.YTDLPARR_E2E_DIR ??= path.join(
  os.tmpdir(),
  `yt-dlparr-e2e-${port}`,
);
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: "e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  reporter: "list",
  use: {
    baseURL,
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "../scripts/e2e-server.sh",
    url: `${baseURL}/readyz`,
    timeout: 180_000,
    reuseExistingServer: !process.env.CI,
    gracefulShutdown: { signal: "SIGTERM", timeout: 10_000 },
    stdout: "pipe",
    stderr: "pipe",
  },
});
