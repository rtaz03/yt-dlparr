import { mkdtemp, readdir, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { restoreGitkeep } from "./keep-gitkeep.ts";

let dir = "";

beforeEach(async () => {
  dir = await mkdtemp(path.join(os.tmpdir(), "keep-gitkeep-"));
});

afterEach(async () => {
  await rm(dir, { recursive: true, force: true });
});

describe("restoreGitkeep", () => {
  it("puts .gitkeep back into an emptied output folder", async () => {
    await writeFile(path.join(dir, "index.html"), "<html></html>");
    await restoreGitkeep(dir);
    expect((await readdir(dir)).sort()).toEqual([".gitkeep", "index.html"]);
  });

  it("creates the output folder when the build left none", async () => {
    const out = path.join(dir, "dist");
    await restoreGitkeep(out);
    expect(await readdir(out)).toEqual([".gitkeep"]);
  });

  it("leaves an existing .gitkeep alone", async () => {
    await restoreGitkeep(dir);
    await restoreGitkeep(dir);
    expect(await readdir(dir)).toEqual([".gitkeep"]);
  });
});
