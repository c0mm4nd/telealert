package storage

import "github.com/pkg/errors"

func (db *DB) CountUsers() (int, error) {
	return db.countQuery(`SELECT COUNT(*) FROM users`)
}

func (db *DB) CountMonitorConfigs() (int, error) {
	return db.countQuery(`SELECT COUNT(*) FROM monitor_configs`)
}

func (db *DB) CountAlerts() (int, error) {
	return db.countQuery(`SELECT COUNT(*) FROM alert_history`)
}

func (db *DB) countQuery(query string) (int, error) {
	var count int
	if err := db.conn.QueryRow(query).Scan(&count); err != nil {
		return 0, errors.Wrap(err, "failed to execute count query")
	}

	return count, nil
}
