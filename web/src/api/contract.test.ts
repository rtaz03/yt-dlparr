import { describe, expect, it } from "vitest";
import { parse } from "yaml";
import type { z } from "zod";
import raw from "../../../api/testdata/requests.yaml?raw";
import { CreateJobBody } from "./gen/zod/jobs/jobs.ts";

// api/testdata/requests.yaml is shared with the spec check (tools/cmd/speccheck)
// and the server's handler tests, so the three cannot drift apart. Cases
// marked `zod: false` use a keyword Orval's zod output ignores (uniqueItems);
// the server still rejects them.

interface RequestCase {
  name: string;
  valid: boolean;
  field?: string;
  schema?: boolean;
  zod?: boolean;
  fill?: Record<string, number>;
  request: Record<string, unknown>;
}

const cases = parse(raw) as RequestCase[];

function body(c: RequestCase): Record<string, unknown> {
  const b = { ...c.request };
  for (const [k, n] of Object.entries(c.fill ?? {})) {
    const s = typeof b[k] === "string" ? b[k] : "";
    b[k] = s + "a".repeat(n - s.length);
  }
  return b;
}

function fieldsOf(issues: z.core.$ZodIssue[]): string[] {
  const fields = new Set<string>();
  for (const issue of issues) {
    if (issue.code === "unrecognized_keys") {
      for (const k of issue.keys) fields.add(k);
      continue;
    }
    const name = issue.path.filter((p) => typeof p === "string").at(-1);
    fields.add(typeof name === "string" ? name : "(root)");
  }
  return [...fields].sort();
}

const checkable = cases.filter((c) => c.schema !== false && c.zod !== false);

describe("CreateJobRequest zod schema", () => {
  it("has cases of each kind", () => {
    expect(checkable.some((c) => c.valid)).toBe(true);
    expect(checkable.some((c) => !c.valid)).toBe(true);
  });

  it.each(checkable.map((c) => [c.name, c] as const))("%s", (_, c) => {
    const result = CreateJobBody.safeParse(body(c));
    if (c.valid) {
      expect(result.error?.issues ?? []).toEqual([]);
      return;
    }
    expect(result.success).toBe(false);
    expect(fieldsOf(result.error?.issues ?? [])).toEqual([c.field]);
  });
});
