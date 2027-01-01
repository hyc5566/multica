-- name: StoreToolDropReport :exec
-- Replaying the same execution report cannot increment the counters, and a
-- transcript purge takes this row lock before clearing its reports.
UPDATE agent_task_queue
SET tool_drop_reports = COALESCE(tool_drop_reports, '{}'::jsonb)
    || jsonb_build_object(sqlc.arg(report_id)::text,
         sqlc.arg(report)::jsonb || jsonb_build_object('recorded_at', now()))
WHERE id = sqlc.arg(task_id)::uuid
  AND transcript_purged_at IS NULL
  AND NOT COALESCE(tool_drop_reports ? sqlc.arg(report_id)::text, false);

-- name: ListToolTelemetryRuns :many
-- This is a tenant-scoped candidate list. The handler applies the same
-- transcript access gate to every run before counting it or querying results.
SELECT sqlc.embed(t), a.name AS agent_name, a.owner_id AS agent_owner_id, a.permission_mode AS agent_permission_mode,
       COALESCE(rt.provider, '')::text AS runtime_provider,
       COALESCE(NULLIF(rt.daemon_id, ''), t.runtime_id::text, '')::text AS machine_key
FROM agent a
JOIN agent_task_queue t ON t.agent_id = a.id
LEFT JOIN agent_runtime rt ON rt.id = t.runtime_id AND rt.workspace_id = a.workspace_id
LEFT JOIN agent_runtime selected_machine
    ON selected_machine.id = sqlc.narg(machine_id)::uuid
   AND selected_machine.workspace_id = a.workspace_id
WHERE a.workspace_id = sqlc.arg(workspace_id)::uuid
  AND t.started_at < sqlc.arg(until_time)::timestamptz
  AND (t.completed_at >= sqlc.arg(since_time)::timestamptz OR t.completed_at IS NULL)
  AND t.transcript_purged_at IS NULL
  AND (sqlc.narg(agent_id)::uuid IS NULL OR t.agent_id = sqlc.narg(agent_id)::uuid)
  AND (sqlc.narg(runtime_id)::uuid IS NULL OR t.runtime_id = sqlc.narg(runtime_id)::uuid)
  AND (sqlc.narg(machine_id)::uuid IS NULL
     OR t.runtime_id = sqlc.narg(machine_id)::uuid
     OR NULLIF(selected_machine.daemon_id, '') = rt.daemon_id);

-- name: ListToolTelemetryBuckets :many
SELECT m.task_id, timezone('UTC', m.created_at)::date AS day, m.tool_telemetry, count(*) AS count
FROM task_message m
JOIN agent_task_queue t ON t.id = m.task_id AND t.transcript_purged_at IS NULL
WHERE m.task_id = ANY(sqlc.arg(task_ids)::uuid[])
  AND m.type = 'tool_result' AND m.tool_telemetry IS NOT NULL
  AND m.created_at >= sqlc.arg(since_time)::timestamptz
  AND m.created_at < sqlc.arg(until_time)::timestamptz
  AND (sqlc.arg(cli)::text = '' OR m.tool_telemetry->>'cli' = sqlc.arg(cli)::text)
GROUP BY m.task_id, day, m.tool_telemetry;

-- name: ListRecentToolTelemetry :many
SELECT m.task_id, m.id, m.created_at, m.tool_telemetry
FROM task_message m
JOIN agent_task_queue t ON t.id = m.task_id AND t.transcript_purged_at IS NULL
WHERE m.task_id = ANY(sqlc.arg(task_ids)::uuid[])
  AND m.type = 'tool_result' AND m.tool_telemetry IS NOT NULL
  AND m.created_at >= sqlc.arg(since_time)::timestamptz
  AND m.created_at < sqlc.arg(until_time)::timestamptz
  AND (sqlc.arg(cli)::text = '' OR m.tool_telemetry->>'cli' = sqlc.arg(cli)::text)
  AND CASE sqlc.arg(kind)::text
    WHEN '' THEN (m.tool_telemetry->>'failed' = 'true'
        OR jsonb_array_length(COALESCE(m.tool_telemetry->'permissions', '[]')) > 0)
    WHEN 'permission' THEN (m.tool_telemetry->>'failure_kind' = 'declined'
        OR jsonb_array_length(COALESCE(m.tool_telemetry->'permissions', '[]')) > 0)
    WHEN 'nonzero_exit' THEN m.tool_telemetry->>'exit_code' <> '0'
    WHEN 'failed' THEN m.tool_telemetry->>'failed' = 'true'
    WHEN 'declined' THEN m.tool_telemetry->>'failure_kind' = 'declined'
    WHEN 'tool_denied' THEN (m.tool_telemetry->'permissions' ? 'tool_denied'
        OR m.tool_telemetry->>'failure_kind' = 'declined')
    ELSE m.tool_telemetry->'permissions' ? sqlc.arg(kind)::text
  END
ORDER BY m.created_at DESC, m.id DESC
LIMIT 30;
