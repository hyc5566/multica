ALTER TABLE agent_task_queue DROP COLUMN IF EXISTS tool_drop_reports;
ALTER TABLE task_message DROP COLUMN IF EXISTS tool_telemetry;
