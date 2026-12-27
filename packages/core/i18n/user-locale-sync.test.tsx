// @vitest-environment jsdom
import { act, cleanup, render } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleAdapterProvider } from "./adapter-context";
import { I18nextProvider } from "react-i18next";
import { createI18n } from "./create-i18n";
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

it("does not restore the old account preference during an in-place switch", async () => {
  stored.language = "fr";
  const instance = createI18n("fr", { fr: {}, en: {} });
  const adapter = {
    getUserChoice: () => "en",
    getSystemPreferences: () => ["en"],
    persist: vi.fn(),
  };
  render(
    <I18nextProvider i18n={instance}>
      <LocaleAdapterProvider adapter={adapter}>
        <UserLocaleSync />
      </LocaleAdapterProvider>
    </I18nextProvider>,
  );
  await act(async () => {
    await instance.changeLanguage("en");
  });
  expect(adapter.persist).not.toHaveBeenCalled();
});
