package storage

import (
	"database/sql"
	"time"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/pkg/errors"
)

// CreateAlert creates a new alert history record
func (db *DB) CreateAlert(alert *models.Alert) error {
	query := `
		INSERT INTO alert_history (
			monitor_config_id, alert_type, title, message,
			block_number, transaction_hash, event_data,
			is_sent, retry_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	result, err := db.conn.Exec(query,
		alert.MonitorConfigID,
		alert.AlertType,
		alert.Title,
		alert.Message,
		alert.BlockNumber,
		alert.TransactionHash,
		alert.EventData,
		alert.IsSent,
		alert.RetryCount,
	)

	if err != nil {
		return errors.Wrap(err, "failed to create alert")
	}

	id, err := result.LastInsertId()
	if err != nil {
		return errors.Wrap(err, "failed to get last insert id")
	}

	alert.ID = id
	return nil
}

// MarkAlertSent marks an alert as sent
func (db *DB) MarkAlertSent(id int64) error {
	query := `
		UPDATE alert_history
		SET is_sent = 1, sent_at = ?
		WHERE id = ?
	`

	now := time.Now()
	_, err := db.conn.Exec(query, now, id)
	return errors.Wrap(err, "failed to mark alert as sent")
}

// IncrementAlertRetry increments the retry count for an alert
func (db *DB) IncrementAlertRetry(id int64) error {
	query := `
		UPDATE alert_history
		SET retry_count = retry_count + 1
		WHERE id = ?
	`

	_, err := db.conn.Exec(query, id)
	return errors.Wrap(err, "failed to increment alert retry")
}

// GetRecentAlerts retrieves recent alerts for a user
func (db *DB) GetRecentAlerts(userID int64, limit int) ([]*models.Alert, error) {
	query := `
		SELECT a.id, a.monitor_config_id, a.alert_type, a.title, a.message,
			a.block_number, a.transaction_hash, a.event_data,
			a.sent_at, a.is_sent, a.retry_count, a.created_at
		FROM alert_history a
		JOIN monitor_configs m ON a.monitor_config_id = m.id
		WHERE m.user_id = ?
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT ?
	`

	rows, err := db.conn.Query(query, userID, limit)
	if err != nil {
		return nil, errors.Wrap(err, "failed to query recent alerts")
	}
	defer rows.Close()

	alerts, err := scanAlerts(rows)
	if err != nil {
		return nil, err
	}
	for _, alert := range alerts {
		alert.UserID = userID
	}

	return alerts, nil
}

// GetRecentAlertsByMonitorID retrieves recent alerts for a specific monitor owned by a user.
func (db *DB) GetRecentAlertsByMonitorID(userID, monitorConfigID int64, limit int) ([]*models.Alert, error) {
	query := `
		SELECT a.id, a.monitor_config_id, a.alert_type, a.title, a.message,
			a.block_number, a.transaction_hash, a.event_data,
			a.sent_at, a.is_sent, a.retry_count, a.created_at
		FROM alert_history a
		JOIN monitor_configs m ON a.monitor_config_id = m.id
		WHERE m.user_id = ? AND a.monitor_config_id = ?
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT ?
	`

	rows, err := db.conn.Query(query, userID, monitorConfigID, limit)
	if err != nil {
		return nil, errors.Wrap(err, "failed to query recent alerts by monitor id")
	}
	defer rows.Close()

	alerts, err := scanAlerts(rows)
	if err != nil {
		return nil, err
	}
	for _, alert := range alerts {
		alert.UserID = userID
	}

	return alerts, nil
}

func scanAlerts(rows *sql.Rows) ([]*models.Alert, error) {
	var alerts []*models.Alert
	for rows.Next() {
		var alert models.Alert
		var sentAt sql.NullTime

		err := rows.Scan(
			&alert.ID,
			&alert.MonitorConfigID,
			&alert.AlertType,
			&alert.Title,
			&alert.Message,
			&alert.BlockNumber,
			&alert.TransactionHash,
			&alert.EventData,
			&sentAt,
			&alert.IsSent,
			&alert.RetryCount,
			&alert.CreatedAt,
		)
		if err != nil {
			return nil, errors.Wrap(err, "failed to scan alert")
		}

		if sentAt.Valid {
			alert.SentAt = &sentAt.Time
		}
		alerts = append(alerts, &alert)
	}

	return alerts, nil
}

// IsDuplicate checks if an alert is a duplicate within the dedup window
func (db *DB) IsDuplicate(monitorConfigID int64, dedupKey string, windowSeconds int) bool {
	query := `
		SELECT COUNT(*)
		FROM alert_dedup
		WHERE monitor_config_id = ? AND dedup_key = ? AND expires_at > ?
	`

	var count int
	expiresAfter := time.Now()
	err := db.conn.QueryRow(query, monitorConfigID, dedupKey, expiresAfter).Scan(&count)
	if err != nil {
		return false
	}

	return count > 0
}

// RecordDedupKey records a deduplication key
func (db *DB) RecordDedupKey(monitorConfigID int64, dedupKey string, windowSeconds int) error {
	query := `
		INSERT OR REPLACE INTO alert_dedup (monitor_config_id, dedup_key, expires_at)
		VALUES (?, ?, ?)
	`

	expiresAt := time.Now().Add(time.Duration(windowSeconds) * time.Second)
	_, err := db.conn.Exec(query, monitorConfigID, dedupKey, expiresAt)
	return errors.Wrap(err, "failed to record dedup key")
}

// CleanupExpiredDedupKeys removes expired deduplication keys
func (db *DB) CleanupExpiredDedupKeys() error {
	query := `DELETE FROM alert_dedup WHERE expires_at <= ?`

	_, err := db.conn.Exec(query, time.Now())
	return errors.Wrap(err, "failed to cleanup expired dedup keys")
}
