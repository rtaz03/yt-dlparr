import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { withValue } from "./with-value.tsx";

const mark = (v: string) => <b>{v}</b>;

describe("withValue", () => {
  it("wraps the value wherever the translation puts it", () => {
    expect(
      renderToStaticMarkup(withValue("Saved to /a/b.mp3", "/a/b.mp3", mark)),
    ).toBe("Saved to <b>/a/b.mp3</b>");
    expect(
      renderToStaticMarkup(
        withValue("/a/b.mp3 に保存しました", "/a/b.mp3", mark),
      ),
    ).toBe("<b>/a/b.mp3</b> に保存しました");
  });

  it("keeps the text when the value is missing from it", () => {
    expect(renderToStaticMarkup(withValue("Saved", "/a.mp3", mark))).toBe(
      "Saved",
    );
    expect(renderToStaticMarkup(withValue("Saved", "", mark))).toBe("Saved");
  });
});
