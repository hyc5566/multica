// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleAdapterProvider } from "./adapter-context";
import { I18nProvider } from "./provider";
import { UserLocaleSync } from "./user-locale-sync";
import type { SupportedLocale } from "./types";

const stored = vi.hoisted(() => ({ language: "fr" }));

vi.mock("../auth", () => ({
  useAuthStore: (selector: (state: { user: { language: string } }) => unknown) =>
    selector({ user: stored }),
}));

afterEach(cleanup);

it.each([
  ["fr", "fr"],
  ["zh-Hans", "zh-Hant"],
] as const)("restores %s once and stops reloading when it resolves to %s", (saved, resolved) => {
  stored.language = saved;
  const reload = vi.fn();
  const location = window.location;
  Object.defineProperty(window, "location", {
    configurable: true,
    value: { reload },
  });
  const adapter = {
    getUserChoice: () => null,
    getSystemPreferences: () => ["en"],
    persist: vi.fn(),
  };
  const resources = {
    en: { common: { save: "Save" } },
    fr: { common: { save: "Enregistrer" } },
    "zh-Hant": { common: { save: "儲存" } },
  };
  const tree = (locale: SupportedLocale) => (
    <I18nProvider locale={locale} resources={resources}>
      <LocaleAdapterProvider adapter={adapter}>
        <UserLocaleSync />
      </LocaleAdapterProvider>
    </I18nProvider>
  );

  try {
    const first = render(tree("en"));
    expect(adapter.persist).toHaveBeenCalledExactlyOnceWith(saved);
    expect(reload).toHaveBeenCalledTimes(1);
    first.unmount();

    adapter.persist.mockClear();
    reload.mockClear();
    render(tree(resolved));
    expect(adapter.persist).not.toHaveBeenCalled();
    expect(reload).not.toHaveBeenCalled();
  } finally {
    Object.defineProperty(window, "location", {
      configurable: true,
      value: location,
    });
  }
});
