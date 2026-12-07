type RoleFile = { name: string; role?: "main" | "nfo" };

export const isMainFile = (file: RoleFile) => file.role !== "nfo";

export function mainFile<T extends RoleFile>(files: T[]): T | undefined {
  return files.find(isMainFile) ?? files[0];
}

export function mainFirst<T extends RoleFile>(files: T[]): T[] {
  return [...files.filter(isMainFile), ...files.filter((f) => !isMainFile(f))];
}
