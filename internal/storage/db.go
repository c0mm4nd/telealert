package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/mattn/go-sqlite3"
	"github.com/pkg/errors"
)

// DB represents the database connection and operations
type DB struct {
	conn *sql.DB
}

// NewDB creates a new database connection
func NewDB(dbPath string) (*DB, error) {
	// Ensure the directory exists
	dbDir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return nil, errors.Wrap(err, "failed to create database directory")
	}

	// Open database connection
	conn, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, errors.Wrap(err, "failed to open database")
	}

	// Set connection pool settings
	conn.SetMaxOpenConns(25)
	conn.SetMaxIdleConns(5)

	// Test connection
	if err := conn.Ping(); err != nil {
		return nil, errors.Wrap(err, "failed to ping database")
	}

	db := &DB{conn: conn}
	return db, nil
}

// Close closes the database connection
func (db *DB) Close() error {
	return db.conn.Close()
}

// Conn returns the underlying *sql.DB connection
func (db *DB) Conn() *sql.DB {
	return db.conn
}

// Migrate runs database migrations
func (db *DB) Migrate() error {
	// Create schema_migrations table if not exists
	if err := db.createMigrationsTable(); err != nil {
		return errors.Wrap(err, "failed to create migrations table")
	}

	// Read migration files from migrations directory
	migrations := []string{
		"migrations/001_init.sql",
		"migrations/002_add_indexes.sql",
		"migrations/003_extend_state_monitoring.sql",
		"migrations/004_add_query_plan.sql",
		"migrations/005_add_monitor_query_count.sql",
		"migrations/006_add_monitor_runtime_fields.sql",
		"migrations/007_add_state_call_context.sql",
	}

	for _, migration := range migrations {
		// Check if migration has already been run
		applied, err := db.isMigrationApplied(migration)
		if err != nil {
			return errors.Wrapf(err, "failed to check migration status: %s", migration)
		}

		if applied {
			continue
		}

		// Run the migration
		if err := db.runMigration(migration); err != nil {
			return errors.Wrapf(err, "failed to run migration %s", migration)
		}

		// Mark migration as applied
		if err := db.markMigrationApplied(migration); err != nil {
			return errors.Wrapf(err, "failed to mark migration as applied: %s", migration)
		}
	}

	return nil
}

// createMigrationsTable creates the schema_migrations table
func (db *DB) createMigrationsTable() error {
	query := `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			migration TEXT UNIQUE NOT NULL,
			applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`
	_, err := db.conn.Exec(query)
	return err
}

// isMigrationApplied checks if a migration has been applied
func (db *DB) isMigrationApplied(migration string) (bool, error) {
	var count int
	err := db.conn.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE migration = ?", migration).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// markMigrationApplied marks a migration as applied
func (db *DB) markMigrationApplied(migration string) error {
	_, err := db.conn.Exec("INSERT INTO schema_migrations (migration) VALUES (?)", migration)
	return err
}

// runMigration executes a single migration file
func (db *DB) runMigration(path string) error {
	// Read migration file
	content, err := os.ReadFile(path)
	if err != nil {
		return errors.Wrap(err, "failed to read migration file")
	}

	// Split into individual statements (handles CREATE TRIGGER blocks)
	statements := splitSQLStatements(string(content))

	// Execute each statement
	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}

		if _, err := db.conn.Exec(stmt); err != nil {
			return errors.Wrapf(err, "failed to execute statement: %s", stmt)
		}
	}

	return nil
}

// splitSQLStatements splits SQL content into individual statements
// handling CREATE TRIGGER blocks that contain BEGIN...END
func splitSQLStatements(content string) []string {
	var statements []string
	var current strings.Builder
	inTrigger := false

	lines := strings.Split(content, "\n")

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip empty lines and comment-only lines
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}

		// Detect CREATE TRIGGER start
		upperLine := strings.ToUpper(trimmed)
		if strings.Contains(upperLine, "CREATE TRIGGER") {
			inTrigger = true
		}

		current.WriteString(line)
		current.WriteString("\n")

		// Check if statement ends with semicolon
		if strings.HasSuffix(trimmed, ";") {
			if inTrigger {
				// Only end trigger block if we see "END;"
				if strings.HasPrefix(upperLine, "END") {
					inTrigger = false
					statements = append(statements, current.String())
					current.Reset()
				}
			} else {
				// Regular statement ends
				statements = append(statements, current.String())
				current.Reset()
			}
		}
	}

	// Add any remaining content
	if current.Len() > 0 {
		statements = append(statements, current.String())
	}

	return statements
}

// Begin starts a new transaction
func (db *DB) Begin() (*sql.Tx, error) {
	return db.conn.Begin()
}

// WithTransaction executes a function within a transaction
func (db *DB) WithTransaction(fn func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()

	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}
