import type { SupportedLocale } from "@multica/core/i18n";

export function docsHrefForLocale(locale: SupportedLocale): string {
  // The Taiwan-revised pages live under /docs/zh; /docs/zh-Hant is upstream's copy.
  if (locale === "zh-Hans" || locale === "zh-Hant") return "/docs/zh";
  if (locale === "ko") return "/docs/ko";
  if (locale === "ja") return "/docs/ja";
  if (locale === "fr") return "/docs/fr";
  if (locale === "pt-BR") return "/docs/pt-BR";
  return "/docs";
}
