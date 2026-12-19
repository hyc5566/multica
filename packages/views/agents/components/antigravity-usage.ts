import type { RuntimeProviderUsageWindow } from "@multica/core/types";

export type AntigravityQuotaPool = "google" | "argon" | "gemini-pro" | "gemini-flash" | "other";

// Only provider-confirmed bucket IDs identify a shared pool. Other buckets
// remain independent, even when their labels or percentages happen to match.
export function antigravityQuotaPool(id: string): AntigravityQuotaPool | undefined {
  // Per-model summaries: the probe groups model buckets into the three pools
  // Google documents, each showing the cap closest to being reached.
  if (id === "pool-gemini-pro") return "gemini-pro";
  if (id === "pool-gemini-flash") return "gemini-flash";
  if (id === "pool-3p") return "other";
  // Legacy summaries with explicit 5-hour and weekly shared windows.
  if (id === "gemini-5h" || id === "gemini-weekly") return "google";
  if (id === "3p-5h" || id === "3p-weekly") return "other";
  // Argon had its own weekly-only legacy group, separate from the Gemini pool.
  if (id.startsWith("gemini-argon-")) return "argon";
  return undefined;
}

// A closest-limit pool reports whichever of its 5-hour or weekly caps is
// nearer to being used up, not one fixed window.
export function isAntigravityClosestLimitPool(id: string) {
  return id === "pool-gemini-pro" || id === "pool-gemini-flash" || id === "pool-3p";
}

function antigravityModelPool(modelKey: string, perModelPools: boolean): AntigravityQuotaPool | undefined {
  if (/^(claude-|gpt-)/.test(modelKey)) return "other";
  if (!modelKey.startsWith("gemini-")) return undefined;
  if (perModelPools) return modelKey.includes("flash") ? "gemini-flash" : "gemini-pro";
  return modelKey.includes("-argon") ? "argon" : "google";
}

const poolOrder: Record<AntigravityQuotaPool, number> = {
  "gemini-pro": 0,
  google: 0,
  "gemini-flash": 1,
  argon: 1,
  other: 2,
};

export function prioritizeAntigravityWindows(
  windows: RuntimeProviderUsageWindow[],
  model: string | undefined,
) {
  const modelKey = model?.trim().toLowerCase() ?? "";
  const exact = windows.some((row) => row.id.toLowerCase() === modelKey && !antigravityQuotaPool(row.id));
  const perModelPools = windows.some((row) => isAntigravityClosestLimitPool(row.id));
  const currentPool = exact ? undefined : antigravityModelPool(modelKey, perModelPools);
  const rows = [...windows];
  // Only the legacy explicit-window format has a fixed set of four windows;
  // a missing one gets a value-free placeholder.
  if (windows.some((row) => antigravityQuotaPool(row.id) && !isAntigravityClosestLimitPool(row.id))) {
    for (const [id, group, duration] of [
      ["gemini-5h", "Gemini Models", 300],
      ["gemini-weekly", "Gemini Models", 10080],
      ["3p-5h", "Claude and GPT models", 300],
      ["3p-weekly", "Claude and GPT models", 10080],
    ] as const) {
      if (!rows.some((row) => row.id === id)) {
        rows.push({ id, group, label: id, unit: "percent", window_duration_mins: duration });
      }
    }
  }
  return rows.map((window, index) => {
    const pool = antigravityQuotaPool(window.id);
    return {
      window,
      current: pool ? pool === currentPool : modelKey !== "" && window.id.toLowerCase() === modelKey,
      displayLabel: window.group || window.id,
      index,
      order: pool ? poolOrder[pool] : 3,
    };
  }).sort((a, b) =>
    Number(b.current) - Number(a.current) || a.order - b.order ||
    (a.window.window_duration_mins ?? Infinity) - (b.window.window_duration_mins ?? Infinity) || a.index - b.index,
  ).map(({ window, current, displayLabel }) => ({ window, current, displayLabel }));
}
