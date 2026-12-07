import { allLocales, LOCALES, sourceLocale } from "./locales.ts";

function maximized(tag: string): Intl.Locale | undefined {
  try {
    return new Intl.Locale(tag).maximize();
  } catch {
    return undefined;
  }
}

export function matchLocale(tag: string): string | undefined {
  const exact = LOCALES.find((l) => l.code.toLowerCase() === tag.toLowerCase());
  if (exact) return exact.code;
  const wanted = maximized(tag);
  if (!wanted) return undefined;
  return LOCALES.find((l) => {
    const offered = maximized(l.code);
    return (
      offered?.language === wanted.language && offered.script === wanted.script
    );
  })?.code;
}

export function detectLocale(
  saved: string | null | undefined,
  languages: readonly string[],
): string {
  if (saved && allLocales.some((l) => l.code === saved)) return saved;
  for (const tag of languages) {
    const locale = matchLocale(tag);
    if (locale) return locale;
  }
  return sourceLocale;
}
