import type { SupportedLocale } from "./types";

// HTML lang uses BCP-47 region tags widely recognized by screen readers and
// font stacks. The Taiwan edition retains zh-Hans as a compatibility
// resource key while exposing zh-TW for accessibility and CJK fallback.
export const HTML_LANG: Record<SupportedLocale, string> = {
  en: "en",
  "zh-Hans": "zh-TW",
  "zh-Hant": "zh-TW",
  ko: "ko-KR",
  ja: "ja-JP",
  fr: "fr-FR",
  es: "es",
  ru: "ru",
  "pt-BR": "pt-BR",
};
