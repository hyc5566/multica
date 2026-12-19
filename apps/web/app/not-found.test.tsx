import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { I18nProvider } from "@multica/core/i18n/react";
import { RESOURCES } from "@multica/views/locales";
import NotFound from "./not-found";

describe("NotFound", () => {
  it("renders the not-found page in the selected locale", () => {
    render(
      <I18nProvider locale="zh-Hant" resources={RESOURCES}>
        <NotFound />
      </I18nProvider>,
    );

    expect(
      screen.getByRole("heading", { name: "頁面未找到" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("你要查詢的頁面不存在或已被移動。"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "返回 Multica" })).toHaveAttribute(
      "href",
      "/",
    );
  });
});
