package sqlite_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/testutil"
)

// newDatabase creates a database with one user in a directory whose name needs escaping in a URI
func newDatabase(t *testing.T) (db *sqlite.DB, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "50% & more #1", "vacay tracker.db")
	db, err := sqlite.New(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.RunMigrations())
	testutil.CreateTestUser(t, sqlite.NewUserRepository(db), "anna", "anna@test.com", "Anna", domain.RoleEmployee, 20)
	return db, path
}

func TestBackup_OfARunningServer(t *testing.T) {
	ctx := context.Background()
	db, path := newDatabase(t)
	target := filepath.Join(t.TempDir(), "backup.db")

	// The server is in the middle of a change, which must neither be part of the backup nor stop it
	tx, err := db.Begin()
	require.NoError(t, err)
	_, err = tx.Exec("UPDATE users SET vacation_balance = 5")
	require.NoError(t, err)
	require.NoError(t, sqlite.Backup(ctx, path, target))
	require.NoError(t, tx.Rollback())

	copied, err := sqlite.New(target)
	require.NoError(t, err)
	defer copied.Close()
	require.NoError(t, copied.RunMigrations())
	anna, err := sqlite.NewUserRepository(copied).GetByID(ctx, "anna")
	require.NoError(t, err)
	require.NotNil(t, anna)
	assert.Equal(t, 20, anna.VacationBalance)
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
		"a database without users":          "DELETE FROM users",
		"a database of another application": "DROP TABLE users",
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
