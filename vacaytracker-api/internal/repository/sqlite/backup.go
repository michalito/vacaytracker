package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"vacaytracker-api/internal/domain"
)

// Backup writes a copy of the database to a new file, also while a server is using the database.
// Copying the file itself would miss what is still in the write-ahead log. The new file only gets
// its name once it is complete and checked. That makes this a check of a backup, too.
func Backup(ctx context.Context, dbPath, target string) (err error) {
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("there is no database to back up: %w", err)
	}
	if _, err := os.Lstat(target); err == nil {
		return fmt.Errorf("%s already exists", target)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	// SQLite accepts an empty file, and this one is not readable for other users: it will contain
	// the password hashes
	partial := target + ".partial"
	file, err := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(partial)
		}
	}()

	if err := copyDatabase(ctx, dbPath, partial); err != nil {
		return fmt.Errorf("failed to copy the database: %w", err)
	}
	if err := checkDatabase(ctx, partial); err != nil {
		return fmt.Errorf("the copy cannot be used: %w", err)
	}
	if err := syncFile(partial); err != nil {
		return fmt.Errorf("failed to save the copy: %w", err)
	}
	return os.Rename(partial, target)
}

func copyDatabase(ctx context.Context, dbPath, target string) error {
	db, err := openReadOnly(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, "VACUUM INTO ?", target)
	return err
}

func checkDatabase(ctx context.Context, path string) error {
	db, err := openReadOnly(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New(result)
	}

	// There is always an admin. A database file that was copied without its write-ahead log can be
	// intact, but empty.
	admins, err := NewUserRepository(db).GetByRole(ctx, domain.RoleAdmin)
	if err != nil {
		return err
	}
	if len(admins) == 0 {
		return errors.New("it has no admin")
	}
	// The other tables with all their columns
	if _, err := NewVacationRepository(db).ListPending(ctx); err != nil {
		return err
	}
	settings, err := NewSettingsRepository(db).Get(ctx)
	if err != nil {
		return err
	}
	today := time.Now()
	_, err = NewBalanceRepository(db).List(ctx, nil, "", settings.VacationYear(today), today)
	return err
}

func openReadOnly(path string) (*sql.DB, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// The form of the path in a URI: slashes, and a leading one also before a Windows drive
	path = filepath.ToSlash(path)
	if path[0] != '/' {
		path = "/" + path
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(5000)"}
	return sql.Open("sqlite", uri.String())
}

// syncFile makes sure that a file survives a power failure, which SQLite does not do for a copy
func syncFile(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}
