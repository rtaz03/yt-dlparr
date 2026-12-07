import { describe, expect, it } from "vitest";
import { mainFile, mainFirst } from "./job-files.ts";

describe("a file without a role", () => {
  it("is the main file, so an older record still opens and downloads", () => {
    const file = { name: "a.mkv" };
    expect(mainFile([file])).toBe(file);
    expect(mainFirst([{ name: "a.nfo", role: "nfo" as const }, file])[0]).toBe(
      file,
    );
  });

  it("loses to an explicit main file only when both exist", () => {
    const main = { name: "a.mkv", role: "main" as const };
    const nfo = { name: "a.nfo", role: "nfo" as const };
    expect(mainFile([nfo, main])).toBe(main);
    expect(mainFile([nfo])).toBe(nfo);
    expect(mainFile([])).toBeUndefined();
  });
});
