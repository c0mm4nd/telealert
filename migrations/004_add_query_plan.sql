-- Add support for advanced multi-step state query plans
ALTER TABLE monitor_configs ADD COLUMN query_plan TEXT;
