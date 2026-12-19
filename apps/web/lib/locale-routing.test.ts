// @vitest-environment node
import { describe, expect, it } from "vitest";
import {
  isSupportedLocale,
  resolveLocaleFromSignals,
} from "./locale-routing";

describe("locale routing", () => {
  it("accepts only app-supported locale identifiers", () => {
    expect(isSupportedLocale("en")).toBe(true);
    expect(isSupportedLocale("zh-Hant")).toBe(true);
    expect(isSupportedLocale("ko")).toBe(true);
    expect(isSupportedLocale("ja")).toBe(true);
    expect(isSupportedLocale("zh")).toBe(false);
    expect(isSupportedLocale(null)).toBe(false);
  });

  it("defaults new visitors to Traditional Chinese", () => {
    expect(resolveLocaleFromSignals({})).toBe("zh-Hant");
    expect(resolveLocaleFromSignals({ cookieLocale: "" })).toBe("zh-Hant");
  });

  it("normalizes legacy landing zh cookies to the app locale", () => {
    expect(resolveLocaleFromSignals({ cookieLocale: "zh" })).toBe("zh-Hant");
  });

  it.each(["en", "zh-Hant", "ko", "ja"])(
    "preserves the saved %s preference",
    (locale) => {
      expect(resolveLocaleFromSignals({ cookieLocale: locale })).toBe(locale);
    },
  );
});
