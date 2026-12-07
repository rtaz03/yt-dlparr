// The MSW server every web test runs against (started in test-msw.ts).
// Tests add the handlers they need with server.use(), usually Orval's
// generated ones from src/api/gen/*/*.msw.ts.

import { setupServer } from "msw/node";

export const server = setupServer();
