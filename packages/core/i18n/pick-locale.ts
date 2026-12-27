import { match } from "@formatjs/intl-localematcher";
import {
  DEFAULT_LOCALE,
  SUPPORTED_LOCALES,
  type LocaleAdapter,
  type SupportedLocale,
} from "./types";

// Taiwan edition: every Chinese tag (zh, zh-CN, zh-Hans, zh-TW, ...) resolves
// to the Taiwan Traditional bundle. The zh-Hans bundle stays an upstream copy
// so upstream syncs never leak Simplified strings into the Traditional UI.
function editionCandidate(tag: string): string {
  return /^zh($|[-_])/i.test(tag) ? "zh-Hant" : tag;
}

export function matchLocale(candidates: string[]): SupportedLocale {
  if (candidates.length === 0) return DEFAULT_LOCALE;
  try {
    return match(
      candidates.map(editionCandidate),
      SUPPORTED_LOCALES,
      DEFAULT_LOCALE,
    ) as SupportedLocale;
  } catch {
    return DEFAULT_LOCALE;
  }
}

export function pickLocale(adapter: LocaleAdapter): SupportedLocale {
  const choice = adapter.getUserChoice();
  if (choice) return matchLocale([choice]);
  return matchLocale(adapter.getSystemPreferences());
}
