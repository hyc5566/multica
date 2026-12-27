import type { LocaleResources } from "@multica/core/i18n";
import { applyLocaleOverlay, taiwanGlossary } from "@multica/core/i18n/locale-overlay";
import approvedOverrides from "./zh-TW-overrides.json";

export function applyTaiwanLocaleOverlay(
  locale: keyof typeof approvedOverrides,
  resources: LocaleResources,
): LocaleResources {
  return applyLocaleOverlay(resources, {
    glossary: taiwanGlossary,
    overrides: approvedOverrides[locale],
  }).resources;
}
