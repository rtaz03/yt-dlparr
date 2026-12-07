import net from "node:net";
import os from "node:os";
import path from "node:path";
import { defineConfig, devices } from "@playwright/test";

// Browser journeys against the built binary. scripts/e2e-server.sh builds the
// UI, the binary and the fake yt-dlp, puts the fake first on PATH, and serves
// from fresh folders under YTDLPARR_E2E_DIR. The specs read the save folders
// from the same variable.
//
// Each run takes a free port, and the server folder and Playwright's output
// folder are named after it, so two runs at once don't collide. The values go
// into the environment here: workers load this file again and inherit them,
// so the server and every worker agree.

function freePort(): Promise<string> {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.unref();
    srv.on("error", reject);
    srv.listen(0, "127.0.0.1", () => {
      const addr = srv.address();
      srv.close(() => {
        if (addr && typeof addr === "object") resolve(String(addr.port));
        else reject(new Error("no port"));
      });
    });
  });
}

process.env.YTDLPARR_E2E_PORT ??= await freePort();
const port = process.env.YTDLPARR_E2E_PORT;
process.env.YTDLPARR_E2E_DIR ??= path.join(
  os.tmpdir(),
  `yt-dlparr-e2e-${port}`,
);
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: "e2e",
  // Per run, so one run's cleanup can't delete another's traces.
  outputDir: path.join("test-results", `e2e-${port}`),
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  reporter: "list",
  use: {
    baseURL,
    trace: "retain-on-failure",
  },
  projects: [
    {
      name: "chromium",
      testIgnore: /ui-check\.spec\.ts$/,
      use: { ...devices["Desktop Chrome"] },
    },
    // The ui-check skill: screenshots at 390, 844 and 1280 px into
    // test-results/ui-check/ and axe on every state (`--project ui-check`).
    {
      name: "ui-check",
      testMatch: /ui-check\.spec\.ts$/,
      use: { ...devices["Desktop Chrome"] },
    },
  ],
  webServer: {
    command: "../scripts/e2e-server.sh",
    url: `${baseURL}/readyz`,
    timeout: 180_000,
    // Never attach to a server some other run started on this port.
    reuseExistingServer: false,
    gracefulShutdown: { signal: "SIGTERM", timeout: 10_000 },
    stdout: "pipe",
    stderr: "pipe",
  },
});
