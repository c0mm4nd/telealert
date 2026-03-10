package storage

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/pkg/errors"
)

type MonitorAlertStats struct {
	Count           int64
	LastTriggeredAt *time.Time
}

func (db *DB) GetAlertStatsByMonitorIDs(monitorIDs []int64) (map[int64]MonitorAlertStats, error) {
	result := make(map[int64]MonitorAlertStats, len(monitorIDs))
	if len(monitorIDs) == 0 {
		return result, nil
	}

	placeholders := make([]string, len(monitorIDs))
	args := make([]interface{}, len(monitorIDs))
	for index, id := range monitorIDs {
		placeholders[index] = "?"
		args[index] = id
		result[id] = MonitorAlertStats{}
	}

	query := fmt.Sprintf(`
		SELECT monitor_config_id, COUNT(*), MAX(created_at)
		FROM alert_history
		WHERE monitor_config_id IN (%s)
		GROUP BY monitor_config_id
	`, strings.Join(placeholders, ", "))

	rows, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, errors.Wrap(err, "failed to query alert stats by monitor ids")
	}
	defer rows.Close()

	for rows.Next() {
		var monitorConfigID int64
		var count int64
		var lastTriggeredAtRaw sql.NullString
		if err := rows.Scan(&monitorConfigID, &count, &lastTriggeredAtRaw); err != nil {
			return nil, errors.Wrap(err, "failed to scan alert stats")
		}

		stats := MonitorAlertStats{Count: count}
		if lastTriggeredAtRaw.Valid && strings.TrimSpace(lastTriggeredAtRaw.String) != "" {
			parsed, err := parseSQLiteTimestamp(lastTriggeredAtRaw.String)
			if err != nil {
				return nil, errors.Wrap(err, "failed to parse last trigger time")
			}
			stats.LastTriggeredAt = parsed
		}
		result[monitorConfigID] = stats
	}

	return result, nil
}

func (db *DB) GetAlertCountsByMonitorIDs(monitorIDs []int64) (map[int64]int64, error) {
	stats, err := db.GetAlertStatsByMonitorIDs(monitorIDs)
	if err != nil {
		return nil, err
	}

	result := make(map[int64]int64, len(stats))
	for monitorID, stat := range stats {
		result[monitorID] = stat.Count
	}
	return result, nil
}

func parseSQLiteTimestamp(raw string) (*time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999-07:00",
		"2006-01-02T15:04:05-07:00",
	}

	trimmed := strings.TrimSpace(raw)
	for _, layout := range layouts {
		var (
			parsed time.Time
			err    error
		)
		if strings.Contains(layout, "Z07:00") || strings.Contains(layout, "-07:00") {
			parsed, err = time.Parse(layout, trimmed)
		} else {
			parsed, err = time.ParseInLocation(layout, trimmed, time.UTC)
		}
		if err == nil {
			return &parsed, nil
		}
	}

	return nil, fmt.Errorf("unsupported sqlite timestamp format: %s", raw)
}
