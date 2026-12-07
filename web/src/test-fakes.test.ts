import { describe, expect, it } from "vitest";
import { makeJob, sampleJob } from "@/test-fakes.ts";

describe("makeJob", () => {
  it("gives each job its own options and files", () => {
    const job = makeJob({});
    job.options.audioFormat = "flac";
    job.files.push({ id: "f1", name: "a.mp3", size: 1, savedPath: null });
    expect(sampleJob.options.audioFormat).toBe("mp3");
    expect(sampleJob.files).toEqual([]);
  });

  it("copies the options and files it is given", () => {
    const options = { audioOnly: true };
    const job = makeJob({ options });
    options.audioOnly = false;
    expect(job.options.audioOnly).toBe(true);
  });
});
