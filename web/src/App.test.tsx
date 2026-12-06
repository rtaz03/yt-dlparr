import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import App from "./App.tsx";

describe("App", () => {
  it("renders the app name as the level-1 heading", () => {
    render(<App />);
    expect(
      screen.getByRole("heading", { level: 1, name: "yt-dlparr" }),
    ).toBeInTheDocument();
  });

  it("renders a disabled Download button", () => {
    render(<App />);
    expect(screen.getByRole("button", { name: "Download" })).toBeDisabled();
  });
});
