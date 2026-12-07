import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { chooseLocale, localeKey } from "@/i18n/i18n.ts";
import { act, fireEvent, render, screen } from "@/test-render.tsx";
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

  it("switches the text and the page's language and direction", async () => {
    render(
      <Header
        versions={versions}
        activeCount={0}
        panelOpen={false}
        onTogglePanel={() => {}}
      />,
    );
    const button = screen.getByRole("button", { expanded: false });
    expect(button).toHaveTextContent("Downloads");

    await act(() => chooseLocale("en-XA"));
    expect(button).not.toHaveTextContent("Downloads");
    expect(document.documentElement).toHaveAttribute("lang", "en-XA");
    expect(document.documentElement).toHaveAttribute("dir", "ltr");

    await act(() => chooseLocale("ar-XB"));
    expect(document.documentElement).toHaveAttribute("lang", "ar-XB");
    expect(document.documentElement).toHaveAttribute("dir", "rtl");

    await act(() => chooseLocale("en"));
    expect(button).toHaveTextContent("Downloads");
    expect(document.documentElement).toHaveAttribute("lang", "en");
    expect(document.documentElement).toHaveAttribute("dir", "ltr");
  });

  it("offers each language in its own name and saves the choice", async () => {
    const user = userEvent.setup();
    render(
      <Header
        versions={versions}
        activeCount={0}
        panelOpen={false}
        onTogglePanel={() => {}}
      />,
    );
    await user.click(screen.getByRole("combobox", { name: "Language" }));
    expect(
      await screen.findByRole("option", { name: "English" }),
    ).toBeInTheDocument();
    for (const name of ["Deutsch", "Español", "日本語", "简体中文"]) {
      expect(
        screen.getByRole("option", { name: `${name}, machine-translated` }),
      ).toBeInTheDocument();
    }
    expect(screen.queryByRole("option", { name: /Pseudo/ })).toBeNull();

    await user.click(
      screen.getByRole("option", { name: "Deutsch, machine-translated" }),
    );
    await vi.waitFor(() =>
      expect(document.documentElement).toHaveAttribute("lang", "de"),
    );
    expect(localStorage.getItem(localeKey)).toBe("de");
  });
});
