import type { LocaleResources } from "@multica/core/i18n";
import { applyLocaleOverlay, taiwanGlossary, type GlossaryChange } from "@multica/core/i18n/locale-overlay";
import additions from "./zh-tw/additions.json";
import simplifiedAdditions from "./zh-tw/additions.zh-Hans.json";
import overrides from "./zh-tw/overrides.json";

// zh-Hant carries the Taiwan wording. zh-Hans stays as upstream wrote it and
// only gains the keys this edition adds, so both bundles keep the same keys.
export function applyTaiwanLocaleOverlay(
  locale: "zh-Hans" | "zh-Hant",
  resources: LocaleResources,
  onGlossaryChange?: (change: GlossaryChange) => void,
) {
  return applyLocaleOverlay(
    resources,
    locale === "zh-Hant"
      ? { glossary: taiwanGlossary, overrides, additions }
      : { additions: simplifiedAdditions },
    onGlossaryChange,
  );
}
