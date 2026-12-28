package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"strings"
	"time"

	"vacaytracker-api/migrations"
)

// RunMigrations executes all pending database migrations. They get the day of now as the parameter
// :today, because SQLite only knows the day in UTC, which can be another one.
func (db *DB) RunMigrations(now time.Time) error {
	// Create schema_migrations table if it doesn't exist
	if err := db.createMigrationsTable(); err != nil {
		return fmt.Errorf("failed to create migrations table: %w", err)
	}

	// Get list of already applied migrations
	applied, err := db.getAppliedMigrations()
	if err != nil {
		return fmt.Errorf("failed to get applied migrations: %w", err)
	}

	// Glob sorts by name, and the names begin with a number
	files, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		return fmt.Errorf("failed to get migration files: %w", err)
	}

	// Every database of VacayTracker that has tables has had the first migration. The migrations
	// would take the tables of another application for their own.
	if !applied[extractVersion(files[0])] {
		empty, err := db.isEmpty()
		if err != nil {
			return fmt.Errorf("failed to look for tables: %w", err)
		}
		if !empty {
			return errors.New("the database belongs to another application")
		}
	}

	// Execute pending migrations
	for _, file := range files {
		version := extractVersion(file)
		if applied[version] {
			continue // Already applied
		}

		if err := db.executeMigration(file, version, sql.Named("today", now.Format(time.DateOnly))); err != nil {
			return fmt.Errorf("failed to execute migration %s: %w", file, err)
		}

		log.Printf("Applied migration: %s", file)
	}

	return nil
}

// createMigrationsTable creates the schema_migrations table if it doesn't exist
func (db *DB) createMigrationsTable() error {
	query := `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL DEFAULT (datetime('now'))
		)
	`
	_, err := db.Exec(query)
	return err
}

// isEmpty tells whether the database only has the schema_migrations table
func (db *DB) isEmpty() (bool, error) {
	var empty bool
	err := db.QueryRow(`
		SELECT NOT EXISTS (
			SELECT 1 FROM sqlite_schema
			WHERE type = 'table' AND name <> 'schema_migrations'
		)
	`).Scan(&empty)
	return empty, err
}

// getAppliedMigrations returns a map of already applied migration versions
func (db *DB) getAppliedMigrations() (map[string]bool, error) {
	rows, err := db.Query("SELECT version FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := make(map[string]bool)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		applied[version] = true
	}

	return applied, rows.Err()
}

// extractVersion extracts the version from a migration filename
// e.g., "001_init.sql" -> "001"
func extractVersion(filename string) string {
	version, _, _ := strings.Cut(strings.TrimSuffix(filename, ".sql"), "_")
	return version
}

// executeMigration executes a single migration file within a transaction. Every statement gets the
// parameters that it uses.
func (db *DB) executeMigration(filename, version string, params ...any) error {
	// Read migration file
	content, err := fs.ReadFile(migrations.Files, filename)
	if err != nil {
		return fmt.Errorf("failed to read migration file: %w", err)
	}

	// Execute migration within a transaction
	return db.transaction(context.Background(), func(tx *sql.Tx) error {
		// Execute the migration SQL
		if _, err := tx.Exec(string(content), params...); err != nil {
			return fmt.Errorf("failed to execute migration SQL: %w", err)
		}

		// Record the migration as applied
		if _, err := tx.Exec(
			"INSERT INTO schema_migrations (version) VALUES (?)",
			version,
		); err != nil {
			return fmt.Errorf("failed to record migration: %w", err)
		}

		return nil
	})
}
