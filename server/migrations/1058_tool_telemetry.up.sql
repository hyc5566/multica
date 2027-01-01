ALTER TABLE task_message ADD COLUMN IF NOT EXISTS tool_telemetry jsonb;
ALTER TABLE agent_task_queue ADD COLUMN IF NOT EXISTS tool_drop_reports jsonb;
