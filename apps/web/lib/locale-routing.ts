import {
  matchLocale,
  SUPPORTED_LOCALES,
  type SupportedLocale,
} from "@multica/core/i18n";

export const MULTICA_LOCALE_HEADER = "x-multica-locale";

export function isSupportedLocale(
  value: string | null,
): value is SupportedLocale {
  return (
    value !== null &&
    (SUPPORTED_LOCALES as readonly string[]).includes(value)
  );
}

export function resolveLocaleFromSignals({
  cookieLocale,
}: {
  cookieLocale?: string | null;
}): SupportedLocale {
  // The Taiwan edition defaults to Traditional Chinese (zh-Hant). Only an
  // explicit saved preference overrides the initial language.
  return cookieLocale ? matchLocale([cookieLocale]) : "zh-Hant";
}
