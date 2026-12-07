import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import type { Plugin } from "vite";

export async function restoreGitkeep(distDir: string): Promise<void> {
  await mkdir(distDir, { recursive: true });
  await writeFile(path.join(distDir, ".gitkeep"), "", { flag: "a" });
}

export function keepGitkeep(distDir: string): Plugin {
  return {
    name: "keep-gitkeep",
    apply: "build",
    closeBundle: {
      order: "post",
      handler: () => restoreGitkeep(distDir),
    },
  };
}
