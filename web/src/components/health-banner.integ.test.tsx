import { faker } from "@faker-js/faker";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getReadyzMockHandler } from "@/api/gen/probes/probes.msw.ts";
import { notReady, trackRequests } from "@/test-fakes.ts";
import { server } from "@/test-server.ts";
import { HealthBanner } from "./health-banner.tsx";

const passed =
  "[+]startup ok\n[+]shutdown ok\n[+]folders ok\n[+]job-store ok\nreadyz check passed\n";

function failing(...lines: string[]): string {
  return `[+]startup ok\n${lines.join("\n")}\nreadyz check failed\n`;
}

let visibility: DocumentVisibilityState = "visible";

async function tick(ms = 0) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

async function setVisibility(state: DocumentVisibilityState) {
  visibility = state;
  await act(async () => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await tick();
}

beforeEach(() => {
  vi.useFakeTimers();
  visibility = "visible";
  vi.spyOn(document, "visibilityState", "get").mockImplementation(
    () => visibility,
  );
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("HealthBanner", () => {
  it("shows nothing while every check passes", async () => {
    server.use(getReadyzMockHandler(passed));
    render(<HealthBanner />);
    await tick();
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("names a failing check in plain words", async () => {
    server.use(
      notReady(
        failing(
          "[-]folders failed: not writable: YTDLPARR_VIDEO_DIR",
          "[+]job-store ok",
        ),
      ),
    );
    render(<HealthBanner />);
    await tick();
    const banner = screen.getByRole("status");
    expect(banner).toHaveTextContent("Downloads may fail.");
    expect(banner).toHaveTextContent(
      "A data or save folder can't be written to. Check its permissions and free space.",
    );
    expect(banner).not.toHaveTextContent("YTDLPARR_VIDEO_DIR");
  });

  it("gives each failing check its own sentence", async () => {
    server.use(
      notReady(
        failing(
          "[-]shutdown failed: shutting down",
          "[-]job-store failed: disk full",
        ),
      ),
    );
    render(<HealthBanner />);
    await tick();
    const items = screen.getAllByRole("listitem");
    expect(items.map((li) => li.textContent)).toEqual([
      "The server is shutting down.",
      "The server can't save the download list. Check the data folder.",
    ]);
  });

  it("names a check it doesn't know", async () => {
    const name = faker.lorem.slug(2);
    server.use(notReady(failing(`[-]${name} failed: broken`)));
    render(<HealthBanner />);
    await tick();
    expect(screen.getByRole("status")).toHaveTextContent(
      `The server's ${name} check is failing.`,
    );
  });

  it("says the server isn't ready when it names no check", async () => {
    server.use(
      http.get("*/readyz", () =>
        HttpResponse.text("Bad Gateway", { status: 502 }),
      ),
    );
    render(<HealthBanner />);
    await tick();
    expect(screen.getByRole("status")).toHaveTextContent(
      "The server isn't ready.",
    );
  });

  it("says when the server can't be reached", async () => {
    server.use(http.get("*/readyz", () => HttpResponse.error()));
    render(<HealthBanner />);
    await tick();
    expect(screen.getByRole("status")).toHaveTextContent(
      "Can't reach the server. Check it's running.",
    );
  });

  it("polls every 30 seconds and clears on recovery", async () => {
    server.use(notReady(failing("[-]job-store failed: disk full")));
    const requests = trackRequests();
    render(<HealthBanner />);
    await tick();
    expect(requests.to("GET", "/readyz")).toHaveLength(1);
    expect(screen.getByRole("status")).toHaveTextContent("Downloads may fail.");

    server.use(getReadyzMockHandler(passed));
    await tick(29_999);
    expect(requests.to("GET", "/readyz")).toHaveLength(1);
    expect(screen.getByRole("status")).not.toBeEmptyDOMElement();
    await tick(1);
    expect(requests.to("GET", "/readyz")).toHaveLength(2);
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("pauses while the tab is hidden and polls again on return", async () => {
    server.use(getReadyzMockHandler(passed));
    const requests = trackRequests();
    render(<HealthBanner />);
    await tick();
    expect(requests.to("GET", "/readyz")).toHaveLength(1);

    await setVisibility("hidden");
    await tick(120_000);
    expect(requests.to("GET", "/readyz")).toHaveLength(1);

    server.use(notReady(failing("[-]folders failed: not writable")));
    await setVisibility("visible");
    expect(requests.to("GET", "/readyz")).toHaveLength(2);
    expect(screen.getByRole("status")).toHaveTextContent("Downloads may fail.");
    await tick(30_000);
    expect(requests.to("GET", "/readyz")).toHaveLength(3);
  });

  it("hides when dismissed, until the problems change", async () => {
    server.use(notReady(failing("[-]job-store failed: disk full")));
    render(<HealthBanner />);
    await tick();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Hide" }));
    });
    expect(screen.getByRole("status")).toBeEmptyDOMElement();

    await tick(30_000);
    expect(screen.getByRole("status")).toBeEmptyDOMElement();

    server.use(
      notReady(
        failing(
          "[-]folders failed: not writable",
          "[-]job-store failed: disk full",
        ),
      ),
    );
    await tick(30_000);
    expect(screen.getByRole("status")).toHaveTextContent(
      "A data or save folder can't be written to.",
    );
  });

  it("announces once and lists each cause as an item", async () => {
    server.use(
      notReady(
        failing(
          "[-]folders failed: not writable",
          "[-]job-store failed: disk full",
        ),
      ),
    );
    render(<HealthBanner />);
    await tick();
    expect(screen.getAllByRole("status")).toHaveLength(1);
    const items = screen.getAllByRole("listitem");
    expect(items).toHaveLength(2);
    expect(items[0]).toHaveTextContent("A data or save folder");
    expect(items[1]).toHaveTextContent("can't save the download list");
  });

  it("shows a dismissed problem again after a recovery", async () => {
    server.use(notReady(failing("[-]job-store failed: disk full")));
    render(<HealthBanner />);
    await tick();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Hide" }));
    });
    server.use(getReadyzMockHandler(passed));
    await tick(30_000);
    server.use(notReady(failing("[-]job-store failed: disk full")));
    await tick(30_000);
    expect(screen.getByRole("status")).toHaveTextContent("Downloads may fail.");
  });

  it("doesn't poll when mounted in a hidden tab", async () => {
    visibility = "hidden";
    const requests = trackRequests();
    render(<HealthBanner />);
    await tick(60_000);
    expect(requests.to("GET", "/readyz")).toHaveLength(0);
  });
});
