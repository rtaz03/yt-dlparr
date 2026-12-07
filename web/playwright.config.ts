import net from "node:net";
import os from "node:os";
import path from "node:path";
import { defineConfig, devices } from "@playwright/test";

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
    reuseExistingServer: false,
    gracefulShutdown: { signal: "SIGTERM", timeout: 10_000 },
    stdout: "pipe",
    stderr: "pipe",
  },
});
