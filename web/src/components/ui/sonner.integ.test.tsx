import { toast } from "sonner";
import { describe, expect, it } from "vitest";
import { act, render, screen } from "@/test-render.tsx";
import { Toaster } from "./sonner.tsx";

describe("Toaster between tests", () => {
  it("shows a toast while its test runs", async () => {
    render(<Toaster />);
    act(() => {
      toast("Left over from the last test.");
    });
    expect(
      await screen.findByText("Left over from the last test."),
    ).toBeInTheDocument();
  });

  it("starts with no toast left from an earlier test", () => {
    expect(toast.getToasts()).toEqual([]);
  });
});
