export type Direction = "ltr" | "rtl";

export type LocaleInfo = {
  readonly code: string;
  readonly name: string;
  readonly machineTranslated: boolean;
  readonly dir: Direction;
};

export const sourceLocale = "en";

export const LOCALES: readonly LocaleInfo[] = [
  { code: "en", name: "English", machineTranslated: false, dir: "ltr" },
  { code: "es", name: "Español", machineTranslated: true, dir: "ltr" },
  { code: "de", name: "Deutsch", machineTranslated: true, dir: "ltr" },
  { code: "fr", name: "Français", machineTranslated: true, dir: "ltr" },
  {
    code: "pt-BR",
    name: "Português (Brasil)",
    machineTranslated: true,
    dir: "ltr",
  },
  { code: "zh-Hans", name: "简体中文", machineTranslated: true, dir: "ltr" },
  { code: "ja", name: "日本語", machineTranslated: true, dir: "ltr" },
];

export const PSEUDO_LOCALES: readonly LocaleInfo[] = [
  { code: "en-XA", name: "Pseudo", machineTranslated: false, dir: "ltr" },
  { code: "ar-XB", name: "Pseudo RTL", machineTranslated: false, dir: "rtl" },
];

export const allLocales: readonly LocaleInfo[] = [
  ...LOCALES,
  ...PSEUDO_LOCALES,
];

export function localeInfo(code: string): LocaleInfo | undefined {
  return allLocales.find((l) => l.code === code);
}

export function localeDir(code: string): Direction {
  return localeInfo(code)?.dir ?? "ltr";
}
