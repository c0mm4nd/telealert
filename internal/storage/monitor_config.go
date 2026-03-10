package storage

import (
	"database/sql"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/pkg/errors"
)

// CreateMonitorConfig creates a new monitor configuration
func (db *DB) CreateMonitorConfig(config *models.MonitorConfig) error {
	eventTopicsJSON, _ := config.EventTopicsJSON()
	methodParamsJSON, _ := config.MethodParamsJSON()

	query := `
		INSERT INTO monitor_configs (
			user_id, chain_id, monitor_type, name, target_address,
			event_signature, event_topics,
			token_address, balance_threshold, threshold_condition, last_balance,
			tx_direction, min_value,
			method_signature, method_abi, method_params, method_from, method_value, query_plan, return_type, last_value, expected_value,
			check_interval, last_checked_block, query_count, last_query_at, last_error, is_active
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	result, err := db.conn.Exec(query,
		config.UserID,
		config.ChainID,
		config.MonitorType,
		config.Name,
		config.TargetAddress,
		config.EventSignature,
		eventTopicsJSON,
		config.TokenAddress,
		config.BalanceThreshold,
		config.ThresholdCondition,
		config.LastBalance,
		config.TxDirection,
		config.MinValue,
		config.MethodSignature,
		config.MethodABI,
		methodParamsJSON,
		config.MethodFrom,
		config.MethodValue,
		config.QueryPlan,
		config.ReturnType,
		config.LastValue,
		config.ExpectedValue,
		config.CheckInterval,
		config.LastCheckedBlock,
		config.QueryCount,
		config.LastQueryAt,
		config.LastError,
		config.IsActive,
	)

	if err != nil {
		return errors.Wrap(err, "failed to create monitor config")
	}

	id, err := result.LastInsertId()
	if err != nil {
		return errors.Wrap(err, "failed to get last insert id")
	}

	config.ID = id
	return nil
}

// GetMonitorConfig retrieves a monitor configuration by ID
func (db *DB) GetMonitorConfig(id int64) (*models.MonitorConfig, error) {
	query := `
		SELECT id, user_id, chain_id, monitor_type, name, target_address,
			event_signature, event_topics,
			token_address, balance_threshold, threshold_condition, last_balance,
			tx_direction, min_value,
			method_signature, method_abi, method_params, method_from, method_value, query_plan, return_type, last_value, expected_value,
			check_interval, last_checked_block, query_count, last_query_at, last_error, is_active, created_at, updated_at
		FROM monitor_configs
		WHERE id = ?
	`

	var config models.MonitorConfig
	var eventTopicsJSON, methodParamsJSON, lastError sql.NullString
	var lastQueryAt sql.NullTime

	err := db.conn.QueryRow(query, id).Scan(
		&config.ID,
		&config.UserID,
		&config.ChainID,
		&config.MonitorType,
		&config.Name,
		&config.TargetAddress,
		&config.EventSignature,
		&eventTopicsJSON,
		&config.TokenAddress,
		&config.BalanceThreshold,
		&config.ThresholdCondition,
		&config.LastBalance,
		&config.TxDirection,
		&config.MinValue,
		&config.MethodSignature,
		&config.MethodABI,
		&methodParamsJSON,
		&config.MethodFrom,
		&config.MethodValue,
		&config.QueryPlan,
		&config.ReturnType,
		&config.LastValue,
		&config.ExpectedValue,
		&config.CheckInterval,
		&config.LastCheckedBlock,
		&config.QueryCount,
		&lastQueryAt,
		&lastError,
		&config.IsActive,
		&config.CreatedAt,
		&config.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrap(err, "failed to get monitor config")
	}

	if eventTopicsJSON.Valid {
		_ = config.LoadEventTopicsFromJSON(eventTopicsJSON.String)
	}
	if methodParamsJSON.Valid {
		_ = config.LoadMethodParamsFromJSON(methodParamsJSON.String)
	}
	if lastQueryAt.Valid {
		timestamp := lastQueryAt.Time
		config.LastQueryAt = &timestamp
	}
	if lastError.Valid {
		config.LastError = lastError.String
	}

	return &config, nil
}

// GetActiveMonitorConfigs retrieves all active monitor configurations
func (db *DB) GetActiveMonitorConfigs() ([]*models.MonitorConfig, error) {
	query := `
		SELECT id, user_id, chain_id, monitor_type, name, target_address,
			event_signature, event_topics,
			token_address, balance_threshold, threshold_condition, last_balance,
			tx_direction, min_value,
			method_signature, method_abi, method_params, method_from, method_value, query_plan, return_type, last_value, expected_value,
			check_interval, last_checked_block, query_count, last_query_at, last_error, is_active, created_at, updated_at
		FROM monitor_configs
		WHERE is_active = 1
		ORDER BY created_at ASC
	`

	rows, err := db.conn.Query(query)
	if err != nil {
		return nil, errors.Wrap(err, "failed to query active monitor configs")
	}
	defer rows.Close()

	var configs []*models.MonitorConfig
	for rows.Next() {
		var config models.MonitorConfig
		var eventTopicsJSON, methodParamsJSON, lastError sql.NullString
		var lastQueryAt sql.NullTime

		err := rows.Scan(
			&config.ID,
			&config.UserID,
			&config.ChainID,
			&config.MonitorType,
			&config.Name,
			&config.TargetAddress,
			&config.EventSignature,
			&eventTopicsJSON,
			&config.TokenAddress,
			&config.BalanceThreshold,
			&config.ThresholdCondition,
			&config.LastBalance,
			&config.TxDirection,
			&config.MinValue,
			&config.MethodSignature,
			&config.MethodABI,
			&methodParamsJSON,
			&config.MethodFrom,
			&config.MethodValue,
			&config.QueryPlan,
			&config.ReturnType,
			&config.LastValue,
			&config.ExpectedValue,
			&config.CheckInterval,
			&config.LastCheckedBlock,
			&config.QueryCount,
			&lastQueryAt,
			&lastError,
			&config.IsActive,
			&config.CreatedAt,
			&config.UpdatedAt,
		)

		if err != nil {
			return nil, errors.Wrap(err, "failed to scan monitor config")
		}

		if eventTopicsJSON.Valid {
			_ = config.LoadEventTopicsFromJSON(eventTopicsJSON.String)
		}
		if methodParamsJSON.Valid {
			_ = config.LoadMethodParamsFromJSON(methodParamsJSON.String)
		}
		if lastQueryAt.Valid {
			timestamp := lastQueryAt.Time
			config.LastQueryAt = &timestamp
		}
		if lastError.Valid {
			config.LastError = lastError.String
		}

		configs = append(configs, &config)
	}

	return configs, nil
}

// GetUserMonitorConfigs retrieves all monitor configurations for a user
func (db *DB) GetUserMonitorConfigs(userID int64) ([]*models.MonitorConfig, error) {
	query := `
		SELECT id, user_id, chain_id, monitor_type, name, target_address,
			event_signature, event_topics,
			token_address, balance_threshold, threshold_condition, last_balance,
			tx_direction, min_value,
			method_signature, method_abi, method_params, method_from, method_value, query_plan, return_type, last_value, expected_value,
			check_interval, last_checked_block, query_count, last_query_at, last_error, is_active, created_at, updated_at
		FROM monitor_configs
		WHERE user_id = ?
		ORDER BY created_at DESC
	`

	rows, err := db.conn.Query(query, userID)
	if err != nil {
		return nil, errors.Wrap(err, "failed to query user monitor configs")
	}
	defer rows.Close()

	var configs []*models.MonitorConfig
	for rows.Next() {
		var config models.MonitorConfig
		var eventTopicsJSON, methodParamsJSON, lastError sql.NullString
		var lastQueryAt sql.NullTime

		err := rows.Scan(
			&config.ID,
			&config.UserID,
			&config.ChainID,
			&config.MonitorType,
			&config.Name,
			&config.TargetAddress,
			&config.EventSignature,
			&eventTopicsJSON,
			&config.TokenAddress,
			&config.BalanceThreshold,
			&config.ThresholdCondition,
			&config.LastBalance,
			&config.TxDirection,
			&config.MinValue,
			&config.MethodSignature,
			&config.MethodABI,
			&methodParamsJSON,
			&config.MethodFrom,
			&config.MethodValue,
			&config.QueryPlan,
			&config.ReturnType,
			&config.LastValue,
			&config.ExpectedValue,
			&config.CheckInterval,
			&config.LastCheckedBlock,
			&config.QueryCount,
			&lastQueryAt,
			&lastError,
			&config.IsActive,
			&config.CreatedAt,
			&config.UpdatedAt,
		)

		if err != nil {
			return nil, errors.Wrap(err, "failed to scan monitor config")
		}

		if eventTopicsJSON.Valid {
			_ = config.LoadEventTopicsFromJSON(eventTopicsJSON.String)
		}
		if methodParamsJSON.Valid {
			_ = config.LoadMethodParamsFromJSON(methodParamsJSON.String)
		}
		if lastQueryAt.Valid {
			timestamp := lastQueryAt.Time
			config.LastQueryAt = &timestamp
		}
		if lastError.Valid {
			config.LastError = lastError.String
		}

		configs = append(configs, &config)
	}

	return configs, nil
}

// UpdateMonitorConfig updates an existing monitor configuration
func (db *DB) UpdateMonitorConfig(config *models.MonitorConfig) error {
	eventTopicsJSON, _ := config.EventTopicsJSON()
	methodParamsJSON, _ := config.MethodParamsJSON()

	query := `
		UPDATE monitor_configs
		SET chain_id = ?,
			name = ?, target_address = ?,
			event_signature = ?, event_topics = ?,
			token_address = ?, balance_threshold = ?, threshold_condition = ?, last_balance = ?,
			tx_direction = ?, min_value = ?,
			method_signature = ?, method_abi = ?, method_params = ?, method_from = ?, method_value = ?, query_plan = ?, return_type = ?, last_value = ?, expected_value = ?,
			check_interval = ?, last_checked_block = ?, query_count = ?, last_query_at = ?, last_error = ?, is_active = ?
		WHERE id = ?
	`

	_, err := db.conn.Exec(query,
		config.ChainID,
		config.Name,
		config.TargetAddress,
		config.EventSignature,
		eventTopicsJSON,
		config.TokenAddress,
		config.BalanceThreshold,
		config.ThresholdCondition,
		config.LastBalance,
		config.TxDirection,
		config.MinValue,
		config.MethodSignature,
		config.MethodABI,
		methodParamsJSON,
		config.MethodFrom,
		config.MethodValue,
		config.QueryPlan,
		config.ReturnType,
		config.LastValue,
		config.ExpectedValue,
		config.CheckInterval,
		config.LastCheckedBlock,
		config.QueryCount,
		config.LastQueryAt,
		config.LastError,
		config.IsActive,
		config.ID,
	)

	return errors.Wrap(err, "failed to update monitor config")
}

// DeleteMonitorConfig deletes a monitor configuration and related runtime data.
func (db *DB) DeleteMonitorConfig(id int64) error {
	return errors.Wrap(db.WithTransaction(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM alert_history WHERE monitor_config_id = ?`, id); err != nil {
			return errors.Wrap(err, "failed to delete monitor alerts")
		}
		if _, err := tx.Exec(`DELETE FROM alert_dedup WHERE monitor_config_id = ?`, id); err != nil {
			return errors.Wrap(err, "failed to delete monitor dedup keys")
		}
		if _, err := tx.Exec(`DELETE FROM monitor_configs WHERE id = ?`, id); err != nil {
			return errors.Wrap(err, "failed to delete monitor config")
		}
		return nil
	}), "failed to delete monitor config")
}

// CountUserMonitors counts the number of monitors for a user
func (db *DB) CountUserMonitors(userID int64) (int, error) {
	query := `SELECT COUNT(*) FROM monitor_configs WHERE user_id = ?`

	var count int
	err := db.conn.QueryRow(query, userID).Scan(&count)
	if err != nil {
		return 0, errors.Wrap(err, "failed to count user monitors")
	}

	return count, nil
}
