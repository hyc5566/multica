import { z } from "zod";

const count = z.number().int().nonnegative().default(0);
const totals = z.object({
  calls: count,
  incidents: count,
  failures: count,
  nonzero_exits: count,
  permission_calls: count,
  unknown_outcomes: count,
});
const coverage = z.object({
  runs: count,
  observed_runs: count,
  drop_report_runs: count,
  buffer_dropped: count,
  upload_dropped: count,
});
const recent = z.object({
  id: z.string(),
  task_id: z.string(),
  agent_name: z.string().default(""),
  runtime_id: z.string().default(""),
  created_at: z.string(),
  cli: z.string(),
  failed: z.boolean().nullish(),
  exit_code: z.number().int().nullish(),
  failure_kind: z.string().default(""),
  permissions: z.array(z.string()).default([]),
});

export const ToolTelemetrySchema = z.object({
  coverage,
  totals: totals.nullable().default(null),
  trend: z.array(totals.extend({ day: z.string() })).default([]),
  permission_ranking: z.record(z.string(), count).default({}),
  error_ranking: z.record(z.string(), count).default({}),
  machines: z.array(coverage.extend({ id: z.string().default(""), runtime_ids: z.array(z.string()).default([]) })).default([]),
  agents: z.array(z.object({ id: z.string(), name: z.string().default("") })).default([]),
  clis: z.array(z.string()).default([]),
  recent: z.array(recent).default([]),
});

export type ToolTelemetry = z.infer<typeof ToolTelemetrySchema>;

const runtimeStatus = z.enum([
  "queued", "dispatched", "waiting_local_directory", "deferred",
  "running", "completed", "failed", "cancelled",
]);

export const ToolTelemetryRunSchema = z.object({
  id: z.string(),
  agent_id: z.string(),
  agent_name: z.string().default(""),
  issue_id: z.string().default(""),
  runtime_id: z.string().default(""),
  status: runtimeStatus.catch("queued"),
  priority: z.number().default(0),
  created_at: z.string(),
  dispatched_at: z.string().nullable().default(null),
  started_at: z.string().nullable().default(null),
  completed_at: z.string().nullable().default(null),
  transcript_purged_at: z.string().nullish(),
  transcript_purged_by: z.string().optional(),
}).transform(({ agent_name, ...task }) => ({
  agentName: agent_name,
  task: { ...task, result: null, error: null },
}));

export type ToolTelemetryRun = z.infer<typeof ToolTelemetryRunSchema>;

export interface ToolTelemetryFilters {
  days: number;
  machine_id?: string;
  agent_id?: string;
  cli?: string;
  kind?: string;
}
