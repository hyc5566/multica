// @vitest-environment node
import { describe, expect, it } from "vitest";
import type { RuntimeProviderUsageWindow } from "@multica/core/types";
import { antigravityQuotaPool, isAntigravityClosestLimitPool, prioritizeAntigravityWindows } from "./antigravity-usage";

const windows: RuntimeProviderUsageWindow[] = [
  { id: "3p-weekly", group: "Claude and GPT models", label: "Weekly", window_duration_mins: 10080, used_percent: 15, unit: "percent" },
  { id: "gemini-weekly", group: "Gemini Models", label: "Weekly", window_duration_mins: 10080, used_percent: 25, unit: "percent" },
  { id: "3p-5h", group: "Claude and GPT models", label: "Five Hour", window_duration_mins: 300, used_percent: 30, unit: "percent" },
  { id: "gemini-5h", group: "Gemini Models", label: "Five Hour", window_duration_mins: 300, used_percent: 40, unit: "percent" },
];
describe("Antigravity quota pools", () => {
  it.each(["claude-sonnet-4-6", "gpt-oss-120b-medium"])("highlights the shared third-party pool for %s", (model) => {
    const rows = prioritizeAntigravityWindows(windows, model);
    expect(rows.map((r) => r.window.id)).toEqual(["3p-5h", "3p-weekly", "gemini-5h", "gemini-weekly"]);
    expect(rows.map((r) => r.current)).toEqual([true, true, false, false]);
    expect(rows.map((r) => r.window.used_percent)).toEqual([30, 15, 40, 25]);
  });
  it("highlights Google and preserves per-window values", () => {
    const rows = prioritizeAntigravityWindows(windows, "gemini-3.1-pro-high");
    expect(rows.map((r) => r.window.id)).toEqual(["gemini-5h", "gemini-weekly", "3p-5h", "3p-weekly"]);
    expect(rows.map((r) => r.current)).toEqual([true, true, false, false]);
  });
  it("treats Argon as its own weekly-only pool", () => {
    const argon: RuntimeProviderUsageWindow = { id: "gemini-argon-wtu-weekly", group: "Gemini 4 Argon", label: "Weekly", window_duration_mins: 10080, used_percent: 5, unit: "percent" };
    const rows = prioritizeAntigravityWindows([...windows, argon], "gemini-4-argon-high");
    expect(rows.map((r) => r.window.id)).toEqual(["gemini-argon-wtu-weekly", "gemini-5h", "gemini-weekly", "3p-5h", "3p-weekly"]);
    expect(rows.map((r) => r.current)).toEqual([true, false, false, false, false]);
    expect(rows[0]!.displayLabel).toBe("Gemini 4 Argon");
    const flash = prioritizeAntigravityWindows([...windows, argon], "gemini-3.8-flash-high");
    expect(flash.map((r) => r.window.id)).toEqual(["gemini-5h", "gemini-weekly", "gemini-argon-wtu-weekly", "3p-5h", "3p-weekly"]);
    expect(flash.map((r) => r.current)).toEqual([true, true, false, false, false]);
  });
  it("keeps missing windows unknown and never borrows another pool's percentage", () => {
    const rows = prioritizeAntigravityWindows([windows[3]!], "gemini-pro");
    expect(rows).toHaveLength(4);
    expect(rows[0]!.window.used_percent).toBe(40);
    for (const { window } of rows.slice(1)) {
      expect(window.used_percent).toBeUndefined();
      expect(window.remaining_percent).toBeUndefined();
      expect(window.resets_at).toBeUndefined();
    }
  });
  it("preserves independent and historical model buckets without marking an unknown model current", () => {
    const independent = ["new-a", "new-b", "gemini-old"].map((id) => ({ id, group: "Same label", label: "Quota", used_percent: 20, unit: "percent" }));
    const rows = prioritizeAntigravityWindows(independent, "unknown");
    expect(rows.filter((r) => r.window.used_percent !== undefined).map((r) => r.window.id)).toEqual(["new-a", "new-b", "gemini-old"]);
    expect(rows.some((r) => r.current)).toBe(false);
  });
});

describe("mixed daemon versions", () => {
  it("shows only real legacy model windows instead of prepending four empty pool cards", () => {
    const legacy: RuntimeProviderUsageWindow[] = [{ id: "gemini-3.8-flash-high", label: "Legacy quota", used_percent: 12, unit: "percent" }];
    const rows = prioritizeAntigravityWindows(legacy, "gemini-3.8-flash-high");
    expect(rows).toEqual([{ window: legacy[0], current: true, displayLabel: "gemini-3.8-flash-high" }]);
  });
  it("prefers explicit independent model quota over a guessed shared pool", () => {
    const own: RuntimeProviderUsageWindow = { id: "gemini-special", label: "Independent", used_percent: 73, unit: "percent" };
    const rows = prioritizeAntigravityWindows([...windows, own], "gemini-special");
    expect(rows[0]?.window).toEqual(own);
    expect(rows.filter((row) => row.current)).toHaveLength(1);
  });
});

describe("per-model summary pools", () => {
  const pools: RuntimeProviderUsageWindow[] = [
    { id: "pool-3p", group: "Claude / GPT", label: "Closest limit", used_percent: 75, remaining_percent: 25, unit: "percent" },
    { id: "pool-gemini-flash", group: "Gemini Flash", label: "Closest limit", used_percent: 5, remaining_percent: 95, unit: "percent" },
    { id: "pool-gemini-pro", group: "Gemini Pro", label: "Closest limit", used_percent: 60, remaining_percent: 40, unit: "percent" },
  ];
  it("maps the three closest-limit pools", () => {
    expect(pools.map((w) => antigravityQuotaPool(w.id))).toEqual(["other", "gemini-flash", "gemini-pro"]);
    expect(pools.every((w) => isAntigravityClosestLimitPool(w.id))).toBe(true);
    expect(isAntigravityClosestLimitPool("gemini-5h")).toBe(false);
  });
  it.each([
    ["gemini-3.8-flash-high", "pool-gemini-flash"],
    ["gemini-3.1-pro-high", "pool-gemini-pro"],
    ["gemini-4-neon-xhigh", "pool-gemini-pro"],
    ["gemini-4-argon-high", "pool-gemini-pro"],
    ["claude-opus-5-5-max", "pool-3p"],
    ["gpt-oss-120b-medium", "pool-3p"],
  ])("highlights the pool for %s without adding legacy placeholders", (model, pool) => {
    const rows = prioritizeAntigravityWindows(pools, model);
    expect(rows).toHaveLength(3);
    expect(rows[0]!.window.id).toBe(pool);
    expect(rows.map((r) => r.current)).toEqual([true, false, false]);
  });
  it("orders Pro, Flash, Claude/GPT when no model is selected", () => {
    const rows = prioritizeAntigravityWindows(pools, "");
    expect(rows.map((r) => r.window.id)).toEqual(["pool-gemini-pro", "pool-gemini-flash", "pool-3p"]);
    expect(rows.some((r) => r.current)).toBe(false);
  });
});
