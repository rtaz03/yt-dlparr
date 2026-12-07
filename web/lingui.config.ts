import { defineConfig } from "@lingui/conf";
import { formatter } from "@lingui/format-po";
import { createSwcExtractor } from "@lingui/native-tools";
import { codesExtractor } from "./plugins/lingui-codes.ts";
import { allLocales, sourceLocale } from "./src/i18n/locales.ts";

export default defineConfig({
  sourceLocale,
  locales: allLocales.map((l) => l.code),
  pseudoLocale: [
    { locale: "en-XA", extend: 0.4, prepend: "[", append: "]" },
    { locale: "ar-XB", rightToLeft: true },
  ],
  fallbackLocales: { default: sourceLocale },
  catalogs: [
    {
      path: "<rootDir>/src/locales/{locale}/messages",
      include: ["<rootDir>/src"],
      exclude: [
        "**/*.test.ts",
        "**/*.test.tsx",
        "<rootDir>/src/test-*",
        "<rootDir>/src/api/gen/**",
      ],
    },
  ],
  format: formatter({ lineNumbers: false }),
  extractors: [codesExtractor(), createSwcExtractor()],
  orderBy: "messageId",
});
