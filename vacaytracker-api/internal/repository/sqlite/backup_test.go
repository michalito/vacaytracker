package sqlite_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/testutil"
)

// newDatabase creates a database with one admin in a directory whose name needs escaping in a URI
func newDatabase(t *testing.T) (db *sqlite.DB, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "50% & more #1", "vacay tracker.db")
	db, err := sqlite.New(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.RunMigrations(time.Now()))
	testutil.CreateTestUser(t, sqlite.NewUserRepository(db), "anna", "anna@test.com", "Anna", domain.RoleAdmin, 20)
	return db, path
}

func TestRunMigrations_LeaveOtherApplicationsAlone(t *testing.T) {
	for name, schema := range map[string]string{
		"without migrations":       "CREATE TABLE users (id, email, role)",
		"with migrations":          "CREATE TABLE users (id, email, role); CREATE TABLE schema_migrations (version, dirty); INSERT INTO schema_migrations VALUES (1, 0)",
		"with none of our columns": "CREATE TABLE orders (number)",
	} {
		t.Run(name, func(t *testing.T) {
			db, err := sqlite.New(filepath.Join(t.TempDir(), "other.db"))
			require.NoError(t, err)
			defer db.Close()
			_, err = db.Exec(schema)
			require.NoError(t, err)

			assert.ErrorContains(t, db.RunMigrations(time.Now()), "belongs to another application")

			var ours bool
			require.NoError(t, db.QueryRow("SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE name = 'vacation_requests')").Scan(&ours))
			assert.False(t, ours)
		})
	}
}

// The first start was interrupted before the first migration
func TestRunMigrations_ContinueAnInterruptedStart(t *testing.T) {
	db, err := sqlite.New(filepath.Join(t.TempDir(), "new.db"))
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec("CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (datetime('now')))")
	require.NoError(t, err)

	require.NoError(t, db.RunMigrations(time.Now()))
	assert.NoError(t, db.RunMigrations(time.Now()))
}

func TestBackup_OfARunningServer(t *testing.T) {
	ctx := context.Background()
	db, path := newDatabase(t)
	target := filepath.Join(t.TempDir(), "backup.db")

	// The server is in the middle of a change, which must neither be part of the backup nor stop it
	tx, err := db.Begin()
	require.NoError(t, err)
	_, err = tx.Exec("UPDATE users SET yearly_days = 5")
	require.NoError(t, err)
	require.NoError(t, sqlite.Backup(ctx, path, target))
	require.NoError(t, tx.Rollback())

	copied, err := sqlite.New(target)
	require.NoError(t, err)
	defer copied.Close()
	require.NoError(t, copied.RunMigrations(time.Now()))
	anna, err := sqlite.NewUserRepository(copied).GetByID(ctx, "anna")
	require.NoError(t, err)
	require.NotNil(t, anna)
	assert.Equal(t, 20, *anna.YearlyDays)
	assert.NoFileExists(t, target+".partial")
}

func TestBackup_OfAStoppedServer(t *testing.T) {
	db, path := newDatabase(t)
	require.NoError(t, db.Close())
	target := filepath.Join(t.TempDir(), "backup.db")

	require.NoError(t, sqlite.Backup(context.Background(), path, target))

	assert.FileExists(t, target)
}

func TestBackup_Refuses(t *testing.T) {
	ctx := context.Background()
	_, path := newDatabase(t)
	dir := t.TempDir()

	t.Run("to replace a file", func(t *testing.T) {
		target := filepath.Join(dir, "existing.db")
		require.NoError(t, os.WriteFile(target, []byte("precious"), 0o600))
		assert.ErrorContains(t, sqlite.Backup(ctx, path, target), "already exists")
		content, err := os.ReadFile(target)
		require.NoError(t, err)
		assert.Equal(t, "precious", string(content))
	})

	t.Run("a missing database, without creating it", func(t *testing.T) {
		missing := filepath.Join(dir, "missing.db")
		assert.ErrorIs(t, sqlite.Backup(ctx, missing, filepath.Join(dir, "backup.db")), os.ErrNotExist)
		assert.NoFileExists(t, missing)
	})

	t.Run("something that is not a database, without leaving anything behind", func(t *testing.T) {
		broken := filepath.Join(dir, "broken.db")
		require.NoError(t, os.WriteFile(broken, []byte("this is not a database, but it is long enough to look like one"), 0o600))
		target := filepath.Join(dir, "backup.db")
		assert.Error(t, sqlite.Backup(ctx, broken, target))
		assert.NoFileExists(t, target)
		assert.NoFileExists(t, target+".partial")
	})

	for name, change := range map[string]string{
		"a database with damaged data": `
			ALTER TABLE users ADD COLUMN damaged TEXT;
			PRAGMA writable_schema = ON;
			UPDATE sqlite_schema SET sql = replace(sql, 'damaged TEXT', 'damaged TEXT NOT NULL') WHERE name = 'users'`,
		"a database without an admin":      "UPDATE users SET role = 'employee'",
		"a database with incomplete users": "ALTER TABLE users DROP COLUMN password_hash",
		"a database without requests":      "DROP TABLE vacation_requests",
		"a database without days":          "DROP TABLE vacation_days",
		"a database without corrections":   "DROP TABLE balance_corrections",
		"a database without settings":      "DROP TABLE settings",
	} {
		t.Run(name+", without leaving anything behind", func(t *testing.T) {
			db, path := newDatabase(t)
			_, err := db.Exec(change)
			require.NoError(t, err)
			target := filepath.Join(dir, "backup.db")
			assert.ErrorContains(t, sqlite.Backup(ctx, path, target), "the copy cannot be used")
			assert.NoFileExists(t, target)
			assert.NoFileExists(t, target+".partial")
		})
	}
}
