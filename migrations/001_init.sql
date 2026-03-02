-- TeleAlert Initial Database Schema
-- Creates all necessary tables for the Telegram blockchain monitoring bot

-- User table
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    telegram_id INTEGER UNIQUE NOT NULL,
    username TEXT,
    first_name TEXT,
    last_name TEXT,
    language_code TEXT DEFAULT 'en',
    is_active BOOLEAN DEFAULT 1,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- Chains table (predefined supported chains)
CREATE TABLE IF NOT EXISTS chains (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    chain_id INTEGER UNIQUE NOT NULL,      -- EVM Chain ID (1=Ethereum, 56=BSC, etc.)
    name TEXT NOT NULL,                     -- Display name (Ethereum, BSC, Polygon)
    symbol TEXT NOT NULL,                   -- Native token symbol (ETH, BNB, MATIC)
    rpc_urls TEXT NOT NULL,                 -- JSON array of RPC endpoints
    ws_urls TEXT,                           -- JSON array of WebSocket endpoints
    explorer_url TEXT,                      -- Block explorer base URL
    decimals INTEGER DEFAULT 18,            -- Native token decimals
    is_active BOOLEAN DEFAULT 1,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- Monitor configurations table
CREATE TABLE IF NOT EXISTS monitor_configs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    chain_id INTEGER NOT NULL,
    monitor_type TEXT NOT NULL,             -- 'event', 'balance', 'transaction'
    name TEXT NOT NULL,                     -- User-defined monitor name

    -- Monitoring target
    target_address TEXT NOT NULL,           -- Contract address or account address

    -- Event monitoring specific fields
    event_signature TEXT,                   -- Event signature: "Transfer(address,address,uint256)"
    event_topics TEXT,                      -- JSON array of topic filters

    -- Balance monitoring specific fields
    token_address TEXT,                     -- NULL = native token, otherwise ERC20 address
    balance_threshold TEXT,                 -- Threshold value (stored as string for big numbers)
    threshold_condition TEXT,               -- 'above', 'below', 'change'
    last_balance TEXT,                      -- Last checked balance

    -- Transaction monitoring specific fields
    tx_direction TEXT,                      -- 'in', 'out', 'both'
    min_value TEXT,                         -- Minimum transaction value to alert

    -- Common fields
    check_interval INTEGER DEFAULT 60,     -- Check interval in seconds
    last_checked_block INTEGER DEFAULT 0,  -- Last checked block number
    is_active BOOLEAN DEFAULT 1,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (chain_id) REFERENCES chains(id)
);

-- Alert history table
CREATE TABLE IF NOT EXISTS alert_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_config_id INTEGER NOT NULL,
    alert_type TEXT NOT NULL,               -- 'event', 'balance', 'transaction'

    -- Alert content
    title TEXT NOT NULL,
    message TEXT NOT NULL,

    -- On-chain data
    block_number INTEGER,
    transaction_hash TEXT,
    event_data TEXT,                        -- JSON formatted event data

    -- Sending status
    sent_at DATETIME,
    is_sent BOOLEAN DEFAULT 0,
    retry_count INTEGER DEFAULT 0,

    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (monitor_config_id) REFERENCES monitor_configs(id) ON DELETE CASCADE
);

-- Chain state table (tracks sync status for each chain)
CREATE TABLE IF NOT EXISTS chain_states (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    chain_id INTEGER UNIQUE NOT NULL,
    latest_block INTEGER DEFAULT 0,
    latest_synced_block INTEGER DEFAULT 0,
    last_sync_at DATETIME,
    is_syncing BOOLEAN DEFAULT 0,

    FOREIGN KEY (chain_id) REFERENCES chains(id)
);

-- Alert deduplication table (prevents duplicate alerts)
CREATE TABLE IF NOT EXISTS alert_dedup (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_config_id INTEGER NOT NULL,
    dedup_key TEXT NOT NULL,                -- Deduplication key (e.g., tx_hash)
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    expires_at DATETIME NOT NULL,           -- Expiration time

    UNIQUE(monitor_config_id, dedup_key)
);

-- Triggers for updated_at timestamps
CREATE TRIGGER IF NOT EXISTS update_users_timestamp
AFTER UPDATE ON users
BEGIN
    UPDATE users SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
END;

CREATE TRIGGER IF NOT EXISTS update_monitor_configs_timestamp
AFTER UPDATE ON monitor_configs
BEGIN
    UPDATE monitor_configs SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
END;
