import { faker } from "@faker-js/faker";
import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";
import type { Job } from "@/api/client.ts";
import { job, trackRequests } from "@/test-fakes.ts";
import { server } from "@/test-server.ts";

describe("job", () => {
  it("takes the fields it is given", () => {
    const j = job({ id: "job-1", state: "running", files: [] });
    expect(j).toMatchObject({ id: "job-1", state: "running", files: [] });
  });

  it("gives each job its own options and files", () => {
    const options = { audioOnly: true };
    const files: Job["files"] = [
      { id: "f1", name: "a.mp3", size: 1, savedPath: null, role: "main" },
    ];
    const j = job({ options, files });
    options.audioOnly = false;
    files.pop();
    expect(j.options.audioOnly).toBe(true);
    expect(j.files).toHaveLength(1);
  });

  it("puts one main file first, as the server does", () => {
    for (let seed = 0; seed < 20; seed++) {
      faker.seed(seed);
      const roles = job({}).files.map((f) => f.role);
      expect(roles[0]).toBe("main");
      expect(roles.slice(1)).not.toContain("main");
    }
  });

  it("fills the rest the same way after each reseed", () => {
    faker.seed(7);
    const a = job({});
    faker.seed(7);
    expect(job({})).toEqual(a);
  });
});

describe("trackRequests", () => {
  it("records each request's method, path and body", async () => {
    server.use(http.post("*/api/jobs", () => HttpResponse.json({})));
    const requests = trackRequests();
    await fetch("/api/jobs", { method: "POST", body: '{"url":"u"}' });
    expect(requests.to("POST", "/api/jobs")).toHaveLength(1);
    expect(requests.to("GET", "/api/jobs")).toHaveLength(0);
    expect(requests.methods()).toEqual(["POST"]);
    expect(await requests.to("POST", "/api/jobs")[0]?.json()).toEqual({
      url: "u",
    });
  });
});
