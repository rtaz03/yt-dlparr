import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Header } from "./header.tsx";

const versions = { app: "0.1.0", ytDlp: "2026.12.06" };

describe("Header", () => {
  it("shows the app name as the level-1 heading and both versions", () => {
    render(
      <Header
        versions={versions}
        activeCount={0}
        panelOpen={false}
        onTogglePanel={() => {}}
      />,
    );
    expect(
      screen.getByRole("heading", { level: 1, name: "yt-dlparr" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("banner")).toHaveTextContent(
      "v0.1.0 · yt-dlp 2026.12.06",
    );
  });

  it("links the version line to the third-party notices", () => {
    render(
      <Header
        versions={versions}
        activeCount={0}
        panelOpen={false}
        onTogglePanel={() => {}}
      />,
    );
    expect(screen.getByRole("link", { name: "Licences" })).toHaveAttribute(
      "href",
      "/third-party-notices.txt",
    );
  });

  it("shows a development build's version without a v", () => {
    render(
      <Header
        versions={{ app: "dev", ytDlp: "2026.12.06" }}
        activeCount={0}
        panelOpen={false}
        onTogglePanel={() => {}}
      />,
    );
    expect(screen.getByRole("banner")).toHaveTextContent(
      "dev · yt-dlp 2026.12.06",
    );
    expect(screen.getByRole("banner")).not.toHaveTextContent("vdev");
  });

  it("leaves the versions out until they are known", () => {
    render(
      <Header activeCount={0} panelOpen={false} onTogglePanel={() => {}} />,
    );
    expect(screen.getByRole("banner")).not.toHaveTextContent(/yt-dlp \d/);
  });

  it("names the active count on the Downloads button", () => {
    render(
      <Header
        versions={versions}
        activeCount={2}
        panelOpen={false}
        onTogglePanel={() => {}}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Downloads 2 active" }),
    ).toBeInTheDocument();
  });

  it("names the button without a count when nothing is active", () => {
    render(
      <Header
        versions={versions}
        activeCount={0}
        panelOpen={false}
        onTogglePanel={() => {}}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Downloads" }),
    ).toBeInTheDocument();
  });

  it("reflects the panel state and toggles it", () => {
    const onTogglePanel = vi.fn();
    render(
      <Header
        versions={versions}
        activeCount={1}
        panelOpen
        onTogglePanel={onTogglePanel}
      />,
    );
    const button = screen.getByRole("button", { name: /^Downloads/ });
    expect(button).toHaveAttribute("aria-expanded", "true");
    fireEvent.click(button);
    expect(onTogglePanel).toHaveBeenCalledOnce();
  });
});
