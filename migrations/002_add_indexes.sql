-- Performance optimization indexes

-- User indexes
CREATE INDEX IF NOT EXISTS idx_users_telegram_id ON users(telegram_id);
CREATE INDEX IF NOT EXISTS idx_users_is_active ON users(is_active);

-- Monitor config indexes
CREATE INDEX IF NOT EXISTS idx_monitor_configs_user_id ON monitor_configs(user_id);
CREATE INDEX IF NOT EXISTS idx_monitor_configs_chain_id ON monitor_configs(chain_id);
CREATE INDEX IF NOT EXISTS idx_monitor_configs_is_active ON monitor_configs(is_active);
CREATE INDEX IF NOT EXISTS idx_monitor_configs_monitor_type ON monitor_configs(monitor_type);
CREATE INDEX IF NOT EXISTS idx_monitor_configs_target_address ON monitor_configs(target_address);
CREATE INDEX IF NOT EXISTS idx_monitor_configs_user_active ON monitor_configs(user_id, is_active);

-- Alert history indexes
CREATE INDEX IF NOT EXISTS idx_alert_history_monitor_config_id ON alert_history(monitor_config_id);
CREATE INDEX IF NOT EXISTS idx_alert_history_created_at ON alert_history(created_at);
CREATE INDEX IF NOT EXISTS idx_alert_history_is_sent ON alert_history(is_sent);
CREATE INDEX IF NOT EXISTS idx_alert_history_tx_hash ON alert_history(transaction_hash);
CREATE INDEX IF NOT EXISTS idx_alert_history_block_number ON alert_history(block_number);

-- Alert deduplication indexes
CREATE INDEX IF NOT EXISTS idx_alert_dedup_expires_at ON alert_dedup(expires_at);
CREATE INDEX IF NOT EXISTS idx_alert_dedup_monitor_dedup ON alert_dedup(monitor_config_id, dedup_key);

-- Chain states indexes
CREATE INDEX IF NOT EXISTS idx_chain_states_chain_id ON chain_states(chain_id);
