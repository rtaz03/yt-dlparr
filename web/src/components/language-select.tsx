import { useLingui } from "@lingui/react/macro";
import { LanguagesIcon } from "lucide-react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { chooseLocale } from "@/i18n/i18n.ts";
import { LOCALES, localeInfo } from "@/i18n/locales.ts";

export function LanguageSelect() {
  const { i18n, t } = useLingui();
  const current = localeInfo(i18n.locale);
  return (
    <Select
      value={i18n.locale}
      onValueChange={(locale) => {
        chooseLocale(locale).catch(() => {});
      }}
    >
      <SelectTrigger
        aria-label={t`Language`}
        className="h-11! rounded-full! border-input bg-surface! px-3 text-foreground max-sm:w-11 max-sm:justify-center max-sm:px-0 md:h-9.5! max-sm:[&>svg:last-child]:hidden"
      >
        <LanguagesIcon className="size-4" aria-hidden="true" />
        <SelectValue>
          <span lang={current?.code} className="hidden sm:inline">
            {current?.name}
          </span>
        </SelectValue>
      </SelectTrigger>
      <SelectContent position="popper" align="end">
        {LOCALES.map((l) => (
          <SelectItem key={l.code} value={l.code} className="min-h-9">
            <span lang={l.code}>{l.name}</span>
            {l.machineTranslated && (
              <>
                <span className="sr-only">{","}</span>{" "}
                <span className="text-xs text-muted-foreground">
                  {t`machine-translated`}
                </span>
              </>
            )}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
