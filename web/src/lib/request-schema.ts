// The spec's request schema, for the form to load on demand, built with
// zod's JIT off (zod-jitless.ts, imported first so it runs first).

import "./zod-jitless.ts";

export { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
