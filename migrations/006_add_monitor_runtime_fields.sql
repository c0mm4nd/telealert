ALTER TABLE monitor_configs ADD COLUMN last_query_at DATETIME;
ALTER TABLE monitor_configs ADD COLUMN last_error TEXT DEFAULT '';
