"use client";

import { useMemo, useState, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import {
  dashboardKeys,
  toolTelemetryOptions,
  toolTelemetryRunOptions,
  type ToolTelemetry,
  type ToolTelemetryFilters,
  type ToolTelemetryRun,
} from "@multica/core/dashboard";
import { useTaskMessages } from "@multica/core/chat/queries";
import { runtimeDisplayName } from "@multica/core/runtimes";
import { runtimeListOptions } from "@multica/core/runtimes/queries";
import { Button } from "@multica/ui/components/ui/button";
import { ChartContainer, ChartTooltip, ChartTooltipContent } from "@multica/ui/components/ui/chart";
import { Skeleton } from "@multica/ui/components/ui/skeleton";
import { AgentTranscriptDialog, buildTimeline } from "../../common/task-transcript";
import { useT } from "../../i18n";
import { AppLink, useNavigation } from "../../navigation";
import { KpiCard } from "../../runtimes/components/shared";

const PERMISSION_KINDS = ["ssh_key", "file_permission", "http_401", "http_403", "tool_denied"] as const;
const FILTER_KINDS = ["permission", "failed", "nonzero_exit", "declined", ...PERMISSION_KINDS] as const;

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="min-w-0 space-y-3 rounded-lg border bg-card p-4">
      <h3 className="text-heading font-semibold">{title}</h3>
      {children}
    </section>
  );
}

function Filter({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  options: { value: string; label: string }[];
  onChange: (value: string) => void;
}) {
  return (
    <label className="flex min-w-0 flex-col gap-1 text-caption text-muted-foreground">
      <span>{label}</span>
      <select
        aria-label={label}
        className="h-8 w-full rounded-md border bg-background px-2 text-body text-foreground"
        value={value}
        onChange={(event) => onChange(event.target.value)}
      >
        {options.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
      </select>
    </label>
  );
}

function Ranking({
  title, counts, label, empty, format,
}: {
  title: string;
  counts: Record<string, number>;
  label: (key: string) => string;
  empty: string;
  format: (value: number) => string;
}) {
  const ranks = Object.entries(counts).sort(([a, an], [b, bn]) => bn - an || a.localeCompare(b)).slice(0, 8);
  return (
    <Section title={title}>
      {ranks.length === 0 ? <p className="text-body text-muted-foreground">{empty}</p> : (
        <ol className="divide-y">
          {ranks.map(([key, count]) => (
            <li key={key} className="flex items-center justify-between gap-4 py-2 text-body">
              <span>{label(key)}</span>
              <span className="font-medium tabular-nums">{format(count)}</span>
            </li>
          ))}
        </ol>
      )}
    </Section>
  );
}

function ToolTrend({ trend }: { trend: ToolTelemetry["trend"] }) {
  const { t } = useT("usage");
  const config = {
    permission_calls: { label: t(($) => $.tools.permission), color: "var(--chart-1)" },
    nonzero_exits: { label: t(($) => $.tools.nonzero_exit), color: "var(--chart-2)" },
    failures: { label: t(($) => $.tools.failed), color: "var(--chart-3)" },
  };
  return (
    <Section title={t(($) => $.tools.trend)}>
      <ul className="flex flex-wrap gap-x-4 gap-y-1 text-caption text-muted-foreground">
        {Object.entries(config).map(([key, value]) => (
          <li className="flex items-center gap-1.5" key={key}>
            <span className="size-2 rounded-sm" aria-hidden="true" style={{ backgroundColor: value.color }} />
            {value.label}
          </li>
        ))}
      </ul>
      <ChartContainer config={config} className="aspect-auto h-48 w-full">
        <BarChart data={trend} accessibilityLayer>
          <CartesianGrid vertical={false} />
          <XAxis dataKey="day" tickLine={false} axisLine={false} tickFormatter={(day: string) => day.slice(5)} />
          <YAxis width="auto" allowDecimals={false} tickLine={false} axisLine={false} />
          <ChartTooltip content={<ChartTooltipContent />} />
          {Object.keys(config).map((key) => <Bar key={key} dataKey={key} fill={`var(--color-${key})`} isAnimationActive={false} />)}
        </BarChart>
      </ChartContainer>
    </Section>
  );
}

function LogDialog({
  run, onClose, onPurge,
}: {
  run: ToolTelemetryRun;
  onClose: () => void;
  onPurge: () => void;
}) {
  const { t } = useT("usage");
  const [open, setOpen] = useState(true);
  const isLive = run.task.status === "running";
  const messages = useTaskMessages(run.task, isLive);
  const items = useMemo(() => buildTimeline(messages.data ?? []), [messages.data]);
  return (
    <AgentTranscriptDialog
      open={open}
      onOpenChange={setOpen}
      onCloseComplete={onClose}
      task={run.task}
      agentName={run.agentName}
      isLive={isLive}
      items={items}
      onTranscriptPurged={onPurge}
      contentState={messages.isPending ? <Skeleton className="h-16 w-full" /> : messages.isError ? (
        <p role="alert" className="text-body text-muted-foreground">{t(($) => $.tools.request_failed)}</p>
      ) : undefined}
    />
  );
}

export function ToolTelemetryTab({ wsId, maxDays }: { wsId: string; maxDays: number | null }) {
  const { t, i18n } = useT("usage");
  const navigation = useNavigation();
  const queryClient = useQueryClient();
  const [days, setDays] = useState(7);
  const range = Math.min(days, maxDays ?? 30);
  const [runtime, setRuntime] = useState("");
  const [agent, setAgent] = useState("");
  const [cli, setCLI] = useState("");
  const [kind, setKind] = useState("");
  const filters: ToolTelemetryFilters = { days: range };
  if (runtime) filters.machine_id = runtime;
  if (agent) filters.agent_id = agent;
  if (cli) filters.cli = cli;
  if (kind) filters.kind = kind;
  const query = useQuery(toolTelemetryOptions(wsId, filters));
  const catalog = useQuery(toolTelemetryOptions(wsId, { days: range }));
  const runtimes = useQuery(runtimeListOptions(wsId));
  const knownRuntimes = new Map(runtimes.data?.map((item) => [item.id, runtimeDisplayName(item)]));
  const hasScopeData = Boolean(query.data?.coverage.observed_runs);
  const format = new Intl.NumberFormat(i18n.resolvedLanguage ?? i18n.language).format;
  const dateTime = new Intl.DateTimeFormat(i18n.resolvedLanguage ?? i18n.language, {
    dateStyle: "short", timeStyle: "short",
  });
  const machineName = (id: string) => {
    if (!id) return t(($) => $.tools.unknown_machine);
    const machine = catalog.data?.machines.find((item) => item.id === id || item.runtime_ids.includes(id));
    const visibleName = machine?.runtime_ids.map((runtimeId) => knownRuntimes.get(runtimeId)).find(Boolean);
    return visibleName ?? knownRuntimes.get(id) ?? (machine?.id ?? id).slice(0, 8);
  };
  const kindLabel = (key: string) => {
    switch (key) {
      case "permission": return t(($) => $.tools.permission);
      case "nonzero_exit": return t(($) => $.tools.nonzero_exit);
      case "failed": return t(($) => $.tools.failed);
      case "declined": return t(($) => $.tools.declined);
      case "ssh_key": return t(($) => $.tools.ssh_key);
      case "file_permission": return t(($) => $.tools.file_permission);
      case "http_401": return "HTTP 401";
      case "http_403": return "HTTP 403";
      case "tool_denied": return t(($) => $.tools.tool_denied);
      default: return key.startsWith("exit:")
        ? t(($) => $.tools.exit_code, { code: key.slice(5) })
        : t(($) => $.tools.unknown);
    }
  };
  const runId = navigation.searchParams.get("run") ?? "";
  const run = useQuery(toolTelemetryRunOptions(wsId, query.data ? runId : ""));
  const hrefForRun = (taskId: string) => {
    const params = new URLSearchParams(navigation.searchParams);
    if (taskId) params.set("run", taskId);
    else params.delete("run");
    return `${navigation.pathname}?${params.toString()}`;
  };
  const data = query.data;
  const all = t(($) => $.tools.all);
  const noRecords = t(($) => $.tools.no_records);
  const scopeText = (coverage: ToolTelemetry["coverage"]) => t(($) => $.tools.coverage, {
    observed: format(coverage.observed_runs),
    total: format(coverage.runs),
  });
  const machineOptions = catalog.data?.machines ?? [];
  const agentOptions = catalog.data?.agents ?? [];
  const periods = [...new Set([1, 7, 30, range].filter((period) => period <= (maxDays ?? 30)))].sort((a, b) => a - b);
  const visibleRuntimes = data?.machines ?? [];
  const visibleTotals = data?.totals;
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <h2 className="min-w-0 text-heading font-semibold">{t(($) => $.tools.title)}</h2>
        <Button type="button" size="sm" variant="outline" disabled={query.isFetching}
          onClick={() => void queryClient.invalidateQueries({ queryKey: [...dashboardKeys.all(wsId), "tool-telemetry"] })}>
          {t(($) => $.header.refresh)}
        </Button>
      </div>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <Filter label={t(($) => $.filter.period_label)} value={String(range)}
          options={periods.map((period) => ({ value: String(period), label: t(($) => $.tools.days, { days: period }) }))}
          onChange={(value) => setDays(Number(value))} />
        <Filter label={t(($) => $.tools.machine)} value={runtime}
          options={[{ value: "", label: all }, ...machineOptions.filter((item) => item.id).map((item) => ({ value: item.id, label: machineName(item.id) }))]}
          onChange={setRuntime} />
        <Filter label={t(($) => $.tools.agent)} value={agent} options={[{ value: "", label: all }, ...agentOptions.map((item) => ({ value: item.id, label: item.name || item.id.slice(0, 8) }))]} onChange={setAgent} />
        <Filter label="CLI" value={cli} options={[{ value: "", label: all }, ...(catalog.data?.clis ?? []).map((value) => ({ value, label: value }))]} onChange={setCLI} />
        <Filter label={t(($) => $.tools.kind)} value={kind} options={[{ value: "", label: all }, ...FILTER_KINDS.map((value) => ({ value, label: kindLabel(value) }))]} onChange={setKind} />
      </div>

      {query.isPending ? <Skeleton className="h-28 w-full" /> : query.isError ? (
        <p role="alert" className="rounded-lg border p-4 text-body text-muted-foreground">{t(($) => $.tools.request_failed)}</p>
      ) : !data || !visibleTotals ? (
        <p role="status" className="rounded-lg border bg-card p-6 text-body text-muted-foreground">
          {data ? t(($) => $.tools.no_data) : t(($) => $.tools.old_server)}
        </p>
      ) : (
        <>
          <section className="overflow-hidden rounded-lg border bg-card">
            <div className="grid grid-cols-2 divide-x divide-y sm:grid-cols-4 sm:divide-y-0">
              <KpiCard label={t(($) => $.tools.incidents)} value={format(visibleTotals.incidents)} />
              <KpiCard label={t(($) => $.tools.permission)} value={format(visibleTotals.permission_calls)} />
              <KpiCard label={t(($) => $.tools.nonzero_exit)} value={format(visibleTotals.nonzero_exits)} />
              <KpiCard label={t(($) => $.tools.unknown)} value={format(visibleTotals.unknown_outcomes)} />
            </div>
            <p className="border-t px-4 py-3 text-caption text-muted-foreground">
              {scopeText(data.coverage)} · {t(($) => $.tools.call_count, { total: format(visibleTotals.calls) })} · {t(($) => $.tools.nonzero_hint)}
            </p>
          </section>
          <ToolTrend trend={data.trend} />
          <div className="grid gap-4 md:grid-cols-2">
            <Ranking title={t(($) => $.tools.permission_ranking)} counts={data.permission_ranking} label={kindLabel} empty={noRecords} format={format} />
            <Ranking title={t(($) => $.tools.error_ranking)} counts={data.error_ranking} label={kindLabel} empty={noRecords} format={format} />
          </div>
          <Section title={t(($) => $.tools.recent)}>
            {data.recent.length === 0 ? <p className="text-body text-muted-foreground">{noRecords}</p> : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-body">
                  <thead className="border-b text-caption text-muted-foreground">
                    <tr>
                      <th className="px-2 py-2">{t(($) => $.tools.time)}</th>
                      <th className="px-2 py-2">{t(($) => $.tools.machine)} / {t(($) => $.tools.agent)}</th>
                      <th className="px-2 py-2">CLI</th>
                      <th className="px-2 py-2">{t(($) => $.tools.cli_signal)}</th>
                      <th className="px-2 py-2">{t(($) => $.tools.text_signal)}</th>
                      <th className="px-2 py-2"><span className="sr-only">{t(($) => $.tools.open_run)}</span></th>
                    </tr>
                  </thead>
                  <tbody className="divide-y">
                    {data.recent.map((event) => (
                      <tr key={event.id}>
                        <td className="px-2 py-2 tabular-nums">{dateTime.format(new Date(event.created_at))}</td>
                        <td className="px-2 py-2">{machineName(event.runtime_id)} · {event.agent_name}</td>
                        <td className="px-2 py-2">{event.cli}</td>
                        <td className="px-2 py-2">
                          {[event.failure_kind ? kindLabel(event.failure_kind) : event.failed == null ? kindLabel("") : event.failed ? kindLabel("failed") : t(($) => $.tools.success),
                            event.exit_code == null ? null : t(($) => $.tools.exit_code, { code: String(event.exit_code) })].filter(Boolean).join(" · ")}
                        </td>
                        <td className="px-2 py-2">{event.permissions.map(kindLabel).join(" · ") || "—"}</td>
                        <td className="px-2 py-2 text-right">
                          <AppLink href={hrefForRun(event.task_id)} className="whitespace-nowrap text-link hover:underline">{t(($) => $.tools.open_run)}</AppLink>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Section>
        </>
      )}

      {visibleRuntimes.length > 0 && (
        <Section title={t(($) => $.tools.machine_coverage)}>
          {hasScopeData && <p className="text-caption text-muted-foreground">{t(($) => $.tools.drop_coverage, {
            covered: format(data?.coverage.drop_report_runs ?? 0), observed: format(data?.coverage.observed_runs ?? 0),
          })}</p>}
          <div className="overflow-x-auto">
            <table className="w-full text-left text-body">
              <thead className="border-b text-caption text-muted-foreground">
                <tr>
                  <th className="px-2 py-2">{t(($) => $.tools.machine)}</th>
                  <th className="px-2 py-2">{t(($) => $.tools.machine_coverage)}</th>
                  <th className="px-2 py-2 text-right">{t(($) => $.tools.buffer_dropped)}</th>
                  <th className="px-2 py-2 text-right">{t(($) => $.tools.upload_dropped)}</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {visibleRuntimes.map((coverage) => (
                  <tr key={coverage.id}>
                    <td className="px-2 py-2 font-medium">{machineName(coverage.id)}</td>
                    <td className="px-2 py-2 text-muted-foreground">{coverage.observed_runs > 0 ? scopeText(coverage) : t(($) => $.tools.no_data)}</td>
                    <td className="px-2 py-2 text-right tabular-nums">{coverage.drop_report_runs > 0 ? format(coverage.buffer_dropped) : "—"}</td>
                    <td className="px-2 py-2 text-right tabular-nums">{coverage.drop_report_runs > 0 ? format(coverage.upload_dropped) : "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Section>
      )}

      {runId && run.data && (
        <LogDialog key={runId} run={run.data} onClose={() => navigation.replace(hrefForRun(""))}
          onPurge={() => void queryClient.invalidateQueries({ queryKey: [...dashboardKeys.all(wsId), "tool-telemetry"] })} />
      )}
      {runId && !run.isPending && !run.data && (
        <p role="status" className="text-body text-muted-foreground">{t(($) => $.tools.run_unavailable)}</p>
      )}
    </div>
  );
}
