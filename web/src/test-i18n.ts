import { afterEach } from "vitest";
import { activate, localeKey } from "@/i18n/i18n.ts";

await activate("en");

afterEach(async () => {
  if (typeof localStorage !== "undefined") localStorage.removeItem(localeKey);
  await activate("en");
});
