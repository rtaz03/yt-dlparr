// zod compiles object schemas with new Function unless told not to, and even
// its probe for whether it may breaks the server's Content-Security-Policy
// (script-src without 'unsafe-eval'). zod decides when each schema is built,
// so this module must run before any module that builds one.

import { config } from "zod";

config({ jitless: true });
