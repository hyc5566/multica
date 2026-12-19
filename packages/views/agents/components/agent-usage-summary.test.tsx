// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RuntimeProviderUsageWindow } from "@multica/core/types";
import { AgentUsageSummary, prioritizeUsageWindows } from "./agent-usage-summary";

const codexWindows: RuntimeProviderUsageWindow[] = [
  {
    id: "codex-primary",
    group: "Codex",
    label: "5 hour limit",
    used_percent: 20,
    remaining_percent: 80,
    window_duration_mins: 300,
    unit: "percent",
  },
  {
    id: "codex-secondary",
    group: "Codex",
    label: "Weekly limit",
    used_percent: 35,
    remaining_percent: 65,
    window_duration_mins: 10080,
    unit: "percent",
  },
  {
    id: "spark-primary",
    group: "GPT-5.3-Codex-Spark",
    label: "5 hour limit",
    used_percent: 25,
    remaining_percent: 75,
    window_duration_mins: 300,
    unit: "percent",
  },
  {
    id: "spark-secondary",
    group: "GPT-5.3-Codex-Spark",
    label: "Weekly limit",
    used_percent: 40,
    remaining_percent: 60,
    window_duration_mins: 10080,
    unit: "percent",
  },
  {
    id: "code-review-primary",
    group: "Code Review",
    label: "Weekly limit",
    used_percent: 2,
    remaining_percent: 98,
    window_duration_mins: 10080,
    unit: "percent",
  },
];

describe("prioritizeUsageWindows", () => {
  it("highlights both current-model Codex windows and lists Spark beside them", () => {
    const rows = prioritizeUsageWindows(codexWindows, "gpt-5.6-sol", "codex");

    expect(rows.map(({ current }) => current)).toEqual([true, true, false, false]);
    expect(rows.map(({ displayLabel }) => displayLabel)).toEqual([
      "gpt-5.6-sol",
      "gpt-5.6-sol",
      "GPT-5.3-Codex-Spark",
      "GPT-5.3-Codex-Spark",
    ]);
    expect(rows.map(({ window }) => window.window_duration_mins)).toEqual([
      300,
      10080,
      300,
      10080,
    ]);
  });

  it("moves Spark's independent limits first when Spark is the current model", () => {
    const rows = prioritizeUsageWindows(
      codexWindows,
      "gpt-5.3-codex-spark",
      "codex",
    );

    expect(rows.map(({ current }) => current)).toEqual([true, true, false, false]);
    expect(rows.slice(0, 2).map(({ displayLabel }) => displayLabel)).toEqual([
      "gpt-5.3-codex-spark",
      "gpt-5.3-codex-spark",
    ]);
    expect(rows.slice(0, 2).map(({ window }) => window.window_duration_mins)).toEqual([
      300,
      10080,
    ]);
  });

  it("marks Claude's shared five-hour and weekly windows as current", () => {
    const rows = prioritizeUsageWindows(
      [
        { ...codexWindows[1]!, id: "seven-day", group: "Claude Code" },
        { ...codexWindows[0]!, id: "five-hour", group: "Claude Code" },
      ],
      "claude-sonnet-4-6",
      "claude",
    );

    expect(rows.map(({ current }) => current)).toEqual([true, true]);
    expect(rows.map(({ displayLabel }) => displayLabel)).toEqual([
      "claude-sonnet-4-6",
      "claude-sonnet-4-6",
    ]);
    expect(rows.map(({ window }) => window.window_duration_mins)).toEqual([
      300,
      10080,
    ]);
  });
});

// Refresh polling/failure matrices live in core/runtimes/provider-usage.test.ts.
// These checks cover the user-visible wiring and stale-data regression.

const mocks = vi.hoisted(() => ({ read: vi.fn(), start: vi.fn(), poll: vi.fn(), tokens: vi.fn() }));
vi.mock("@multica/core/api", () => ({ api: {
  getProviderUsageSnapshot: mocks.read,
  initiateProviderUsage: mocks.start,
  getProviderUsageResult: mocks.poll,
  getRuntimeUsageByAgent: mocks.tokens,
} }));
vi.mock("../../common/use-viewing-timezone", () => ({ useViewingTimezone: () => "Asia/Taipei" }));

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../../locales/en/common.json";
import enAgents from "../../locales/en/agents.json";
import zhAgents from "../../locales/zh-Hans/agents.json";
import type { Agent, AgentRuntime, RuntimeProviderUsage } from "@multica/core/types";

const resources = { en: { common: enCommon, agents: enAgents }, "zh-Hans": { common: enCommon, agents: zhAgents } };
const agent = { id: "agent-1", model: "gpt-6-astra" } as Agent;
const runtime = { id: "rt-1", provider: "codex", status: "online" } as AgentRuntime;
let client: QueryClient;
let snapshot: RuntimeProviderUsage;
function mountSummary(provider = "codex", model = agent.model, locale: "en" | "zh-Hans" = "en") {
  client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(<QueryClientProvider client={client}><I18nProvider locale={locale} resources={resources}>
    <AgentUsageSummary agent={{ ...agent, model }} runtime={{ ...runtime, provider }} />
  </I18nProvider></QueryClientProvider>);
}
beforeEach(() => {
  vi.resetAllMocks();
  snapshot = { provider: "codex", status: "available", source: "official", observed_at: new Date().toISOString(), windows: [codexWindows[0]!] };
  mocks.read.mockImplementation(async () => snapshot);
  mocks.tokens.mockResolvedValue([]);
});
afterEach(() => { cleanup(); client?.clear(); });

describe("AgentUsageSummary refresh", () => {
  it("keeps opening cache-only, then the button requests a refresh and displays the new value", async () => {
    mountSummary();
    await screen.findByText("20% used");
    expect(mocks.start).not.toHaveBeenCalled();
    snapshot = { ...snapshot, windows: [{ ...codexWindows[0]!, used_percent: 42 }] };
    mocks.start.mockResolvedValue({ id: "req-1", status: "completed", provider_usage: snapshot });
    fireEvent.click(screen.getByRole("button", { name: "Refresh usage" }));
    await screen.findByText("42% used");
    expect(mocks.start).toHaveBeenCalledWith("rt-1");
    await waitFor(() => expect(screen.getByRole("button", { name: "Refresh usage" })).toBeEnabled());
  });
  it("reports request failures while retaining the last successful observation", async () => {
    mountSummary();
    await screen.findByText("20% used");
    mocks.start.mockRejectedValue(new Error("offline"));
    fireEvent.click(screen.getByRole("button", { name: "Refresh usage" }));
    await screen.findByText(enAgents.detail.usage.refresh_failed);
    expect(screen.getByText("20% used")).toBeInTheDocument();
  });
  it("shows stale/failure metadata, a dated observation and no current percentages for reset windows", async () => {
    snapshot = { ...snapshot, status: "partial", stale: true, last_error_code: "error", observed_at: "2026-09-09T06:22:28Z",
      windows: [{ ...codexWindows[0]!, used_percent: 41, resets_at: "2020-01-01T00:00:00Z" }] };
    mountSummary();
    await screen.findByText(enAgents.detail.usage.stale);
    expect(screen.getByText(enAgents.detail.usage.refresh_failed)).toBeInTheDocument();
    expect(screen.getByText(enAgents.detail.usage.window_expired)).toBeInTheDocument();
    expect(screen.queryByText("41% used")).not.toBeInTheDocument();
    expect(document.querySelector("time")?.textContent).toContain("2026");
    expect(document.querySelector("time")?.textContent).toContain("02:22 PM");
  });
});

describe("AgentUsageSummary cooldown", () => {
  it("counts down server cooldown without hiding quota or submitting automatically", async () => {
    snapshot = { ...snapshot, refresh_available_at: new Date(Date.now() + 1500).toISOString(), last_error_code: "rate_limited" };
    mountSummary();
    await screen.findByText("20% used");
    const button = screen.getByRole("button", { name: "Refresh usage" });
    expect(button).toBeDisabled();
    expect(screen.getByRole("status")).toHaveTextContent(/Refresh available in [12]s/);
    expect(screen.queryByText(enAgents.detail.usage.refresh_failed)).not.toBeInTheDocument();
    fireEvent.click(button);
    expect(mocks.start).not.toHaveBeenCalled();
    await waitFor(() => expect(button).toBeEnabled(), { timeout: 3000 });
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
    expect(screen.getByText("20% used")).toBeInTheDocument();
    expect(mocks.start).not.toHaveBeenCalled();
  });
  it("keeps quota during the request and displays a server rejection as a countdown", async () => {
    let complete!: (value: unknown) => void;
    mocks.start.mockImplementation(() => new Promise((resolve) => { complete = resolve; }));
    mountSummary();
    await screen.findByText("20% used");
    fireEvent.click(screen.getByRole("button", { name: "Refresh usage" }));
    await waitFor(() => expect(mocks.start).toHaveBeenCalledTimes(1));
    expect(screen.getByText("20% used")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Refresh usage" })).toBeDisabled();
    snapshot = { ...snapshot, refresh_available_at: new Date(Date.now() + 60_000).toISOString() };
    complete({ id: "req-1", status: "completed", provider_usage: snapshot });
    await screen.findByRole("status");
    expect(screen.getByText("20% used")).toBeInTheDocument();
    expect(screen.queryByText(enAgents.detail.usage.refresh_failed)).not.toBeInTheDocument();
  });
  it("retains quota when a subsequent snapshot read fails", async () => {
    mountSummary();
    await screen.findByText("20% used");
    mocks.read.mockRejectedValue(new Error("temporary connection failure"));
    mocks.start.mockResolvedValue({ status: "completed", provider_usage: snapshot });
    fireEvent.click(screen.getByRole("button", { name: "Refresh usage" }));
    await screen.findByText(enAgents.detail.usage.refresh_failed);
    expect(screen.getByText("20% used")).toBeInTheDocument();
  });
});

// Pool classification and missing-window matrices live in antigravity-usage.test.ts.
describe("AgentUsageSummary Antigravity", () => {
  it("renders Google and third-party shared pools, actual windows and Taiwan copy", async () => {
    snapshot = { ...snapshot, provider: "antigravity", windows: [
      { ...codexWindows[0]!, id: "gemini-5h", group: "Gemini Models", used_percent: 26, remaining_percent: 74 },
      { ...codexWindows[1]!, id: "gemini-weekly", group: "Gemini Models", used_percent: 9, remaining_percent: 91 },
      { ...codexWindows[0]!, id: "3p-5h", group: "Claude and GPT models", used_percent: 0, remaining_percent: 100 },
      { ...codexWindows[1]!, id: "3p-weekly", group: "Claude and GPT models", used_percent: 2, remaining_percent: 98 },
    ] };
    mountSummary("antigravity", "claude-sonnet-4-6", "zh-Hans");
    await screen.findByText("已用 26%");
    expect(screen.getByText("剩餘 74%")).toBeInTheDocument();
    expect(screen.getByText("已用 0%")).toBeInTheDocument();
    expect(screen.getAllByText(zhAgents.detail.usage.antigravity_google)).toHaveLength(2);
    expect(screen.getAllByText(zhAgents.detail.usage.window_weekly)).toHaveLength(2);
    expect(screen.getAllByText(zhAgents.detail.usage.antigravity_third_party)).toHaveLength(2);
    expect(screen.getAllByText(zhAgents.detail.usage.window_5h)).toHaveLength(2);
    expect(document.querySelectorAll('[data-current-model-usage="true"]')).toHaveLength(2);
    expect(document.querySelector('[data-provider-quota-scroll]')).toHaveClass("overflow-x-auto");
    expect(mocks.start).not.toHaveBeenCalled();
  });
  it("lists each shared pool's models and gives Argon its own weekly limit", async () => {
    const gemini = ["Gemini 4 Neon", "Gemini 3.8 Flash"];
    snapshot = { ...snapshot, provider: "antigravity", windows: [
      { ...codexWindows[0]!, id: "gemini-5h", group: "Gemini Models", models: gemini, used_percent: 1, remaining_percent: 99 },
      { ...codexWindows[1]!, id: "gemini-weekly", group: "Gemini Models", models: gemini, used_percent: 10, remaining_percent: 90 },
      { ...codexWindows[0]!, id: "3p-5h", group: "Claude and GPT models", models: ["Claude Opus 5.5"], used_percent: 0, remaining_percent: 100 },
      { ...codexWindows[1]!, id: "3p-weekly", group: "Claude and GPT models", models: ["Claude Opus 5.5"], used_percent: 0, remaining_percent: 100 },
      { ...codexWindows[1]!, id: "gemini-argon-wtu-weekly", group: "Gemini 4 Argon", used_percent: 40, remaining_percent: 60 },
    ] };
    mountSummary("antigravity", "gemini-4-argon-high");
    await screen.findByText("40% used");
    expect(screen.getAllByText("Gemini 4 Neon, Gemini 3.8 Flash")).toHaveLength(2);
    expect(screen.getAllByText("Claude Opus 5.5")).toHaveLength(2);
    const current = document.querySelectorAll('[data-current-model-usage="true"]');
    expect(current).toHaveLength(1);
    expect(current[0]).toHaveTextContent("Gemini 4 Argon");
    expect(current[0]?.querySelector("[data-quota-models]")).toBeNull();
  });
  it("renders the three closest-limit pools with Taiwan copy", async () => {
    snapshot = { ...snapshot, provider: "antigravity", windows: [
      { id: "pool-gemini-pro", group: "Gemini Pro", label: "Closest limit", unit: "percent",
        models: ["Gemini 4 Neon (High)", "Gemini 3.1 Pro (High)"], used_percent: 60, remaining_percent: 40 },
      { id: "pool-gemini-flash", group: "Gemini Flash", label: "Closest limit", unit: "percent",
        models: ["Gemini 3.8 Flash (Medium)"], used_percent: 5, remaining_percent: 95,
        window_duration_mins: 300, resets_at: "2099-01-01T00:00:00Z" },
      { id: "pool-3p", group: "Claude / GPT", label: "Closest limit", unit: "percent",
        models: ["Claude Opus 5.5 (Max)"], used_percent: 75, remaining_percent: 25 },
    ] };
    mountSummary("antigravity", "gemini-3.8-flash-high", "zh-Hans");
    await screen.findByText("剩餘 40%");
    expect(screen.getByText(zhAgents.detail.usage.antigravity_gemini_pro)).toBeInTheDocument();
    expect(screen.getByText(zhAgents.detail.usage.antigravity_gemini_flash)).toBeInTheDocument();
    expect(screen.getByText(zhAgents.detail.usage.antigravity_third_party)).toBeInTheDocument();
    expect(screen.getAllByText(zhAgents.detail.usage.window_closest)).toHaveLength(2);
    expect(screen.getByText(zhAgents.detail.usage.window_closest_5h)).toBeInTheDocument();
    expect(screen.queryByText(zhAgents.detail.usage.window_5h)).not.toBeInTheDocument();
    expect(screen.getByText(zhAgents.detail.usage.antigravity_closest_hint)).toBeInTheDocument();
    expect(screen.getByText("Gemini 4 Neon (High), Gemini 3.1 Pro (High)")).toBeInTheDocument();
    const current = document.querySelectorAll('[data-current-model-usage="true"]');
    expect(current).toHaveLength(1);
    expect(current[0]).toHaveTextContent(zhAgents.detail.usage.antigravity_gemini_flash);
  });
  it("shows unavailable and expired windows without inventing percentages", async () => {
    snapshot = { ...snapshot, provider: "antigravity", status: "partial", windows: [
      { ...codexWindows[0]!, id: "gemini-5h", group: "Gemini Models", resets_at: "2020-01-01T00:00:00Z" },
    ] };
    mountSummary("antigravity", "gemini-pro");
    await screen.findByText(enAgents.detail.usage.window_expired);
    expect(screen.getAllByText(enAgents.detail.usage.window_value_unavailable)).toHaveLength(3);
    expect(screen.queryByText(/% used/)).not.toBeInTheDocument();
    expect(screen.getAllByText(enAgents.detail.usage.remaining_unknown)).toHaveLength(4);
  });
});


describe("quota failure identity", () => {
  it("keeps last-known quota but explains provider credential failure", async () => {
    snapshot = { ...snapshot, status: "partial", stale: true, last_error_code: "auth_required" };
    mountSummary();
    await screen.findByText(enAgents.detail.usage.auth_required);
    expect(screen.getByText("20% used")).toBeInTheDocument();
  });
  it("shows offline even with retained quota and prevents a futile refresh", async () => {
    client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(<QueryClientProvider client={client}><I18nProvider locale="en" resources={resources}>
      <AgentUsageSummary agent={agent} runtime={{ ...runtime, status: "offline" }} />
    </I18nProvider></QueryClientProvider>);
    await screen.findByText("20% used");
    expect(screen.getByText(enAgents.detail.usage.runtime_offline)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Refresh usage" })).toBeDisabled();
  });
});
