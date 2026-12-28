package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository"
)

// userColumns lists the columns scanUser expects, in order
const userColumns = "id, email, password_hash, name, role, yearly_days, start_date, email_preferences, created_at, updated_at"

// UserRepository handles user database operations
type UserRepository struct {
	db querier
}

// NewUserRepository creates a new UserRepository
func NewUserRepository(db querier) *UserRepository {
	return &UserRepository{db: db}
}

// Create inserts a new user into the database
func (r *UserRepository) Create(ctx context.Context, user *domain.User) error {
	emailPrefsJSON, err := user.EmailPreferences.ToJSONString()
	if err != nil {
		return fmt.Errorf("failed to serialize email preferences: %w", err)
	}

	query := `
		INSERT INTO users (id, email, password_hash, name, role, yearly_days, start_date, email_preferences, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))
	`

	_, err = r.db.ExecContext(ctx, query,
		user.ID,
		user.Email,
		user.PasswordHash,
		user.Name,
		string(user.Role),
		user.YearlyDays,
		user.StartDate,
		emailPrefsJSON,
	)

	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}

	return nil
}

// GetByID retrieves a user by their ID
func (r *UserRepository) GetByID(ctx context.Context, id string) (*domain.User, error) {
	query := `
		SELECT ` + userColumns + `
		FROM users
		WHERE id = ?
	`

	return r.getOne(ctx, query, id)
}

// GetByEmail retrieves a user by their email address, in any case. An old database can have several
// users whose addresses only differ in case. Each of them is found by their own spelling.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `
		SELECT ` + userColumns + `
		FROM users
		WHERE email = ? COLLATE NOCASE
		ORDER BY email = ? DESC
		LIMIT 1
	`

	return r.getOne(ctx, query, email, email)
}

// GetByRole retrieves all users with a specific role
func (r *UserRepository) GetByRole(ctx context.Context, role domain.Role) ([]*domain.User, error) {
	query := `
		SELECT ` + userColumns + `
		FROM users
		WHERE role = ?
		ORDER BY name ASC
	`

	rows, err := r.db.QueryContext(ctx, query, string(role))
	if err != nil {
		return nil, fmt.Errorf("failed to query users by role: %w", err)
	}
	defer rows.Close()

	return scanUsers(rows)
}

// CountByRole counts users with a specific role
func (r *UserRepository) CountByRole(ctx context.Context, role domain.Role) (int, error) {
	query := `SELECT COUNT(*) FROM users WHERE role = ?`

	var count int
	if err := r.db.QueryRowContext(ctx, query, string(role)).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count users by role: %w", err)
	}

	return count, nil
}

// UpdateProfile saves a user's email, name, role, yearly days and start date
func (r *UserRepository) UpdateProfile(ctx context.Context, user *domain.User) error {
	query := `UPDATE users SET email = ?, name = ?, role = ?, yearly_days = ?, start_date = ? WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query,
		user.Email, user.Name, string(user.Role), user.YearlyDays, user.StartDate, user.ID)
	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	return requireRow(result, sql.ErrNoRows)
}

// UpdatePassword replaces a user's password hash, unless it is no longer the current one
func (r *UserRepository) UpdatePassword(ctx context.Context, id, currentHash, newHash string) error {
	query := `UPDATE users SET password_hash = ? WHERE id = ? AND password_hash = ?`

	result, err := r.db.ExecContext(ctx, query, newHash, id, currentHash)
	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	return requireRow(result, repository.ErrPasswordChanged)
}

// UpdateEmailPreferences updates a user's email preferences
func (r *UserRepository) UpdateEmailPreferences(ctx context.Context, id string, prefs domain.EmailPreferences) error {
	prefsJSON, err := prefs.ToJSONString()
	if err != nil {
		return fmt.Errorf("failed to serialize email preferences: %w", err)
	}

	query := `UPDATE users SET email_preferences = ? WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, prefsJSON, id)
	if err != nil {
		return fmt.Errorf("failed to update email preferences: %w", err)
	}

	return requireRow(result, sql.ErrNoRows)
}

// Delete removes a user from the database
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM users WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	return requireRow(result, sql.ErrNoRows)
}

// EmailExists checks if an email address is already in use
func (r *UserRepository) EmailExists(ctx context.Context, email string) (bool, error) {
	query := `SELECT COUNT(*) FROM users WHERE email = ? COLLATE NOCASE`

	var count int
	if err := r.db.QueryRowContext(ctx, query, email).Scan(&count); err != nil {
		return false, fmt.Errorf("failed to check email existence: %w", err)
	}

	return count > 0, nil
}

// EmailExistsExcluding checks if an email is in use by another user
func (r *UserRepository) EmailExistsExcluding(ctx context.Context, email, excludeID string) (bool, error) {
	query := `SELECT COUNT(*) FROM users WHERE email = ? COLLATE NOCASE AND id != ?`

	var count int
	if err := r.db.QueryRowContext(ctx, query, email, excludeID).Scan(&count); err != nil {
		return false, fmt.Errorf("failed to check email existence: %w", err)
	}

	return count > 0, nil
}

// getOne runs a query for at most one user; it returns nil if there is none
func (r *UserRepository) getOne(ctx context.Context, query string, args ...any) (*domain.User, error) {
	user, err := scanUser(r.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return user, err
}

// scanUser scans one row of userColumns, and what the query selects after them into more
func scanUser(row scanner, more ...any) (*domain.User, error) {
	var user domain.User
	var emailPrefsJSON string
	var createdAt, updatedAt timestamp

	err := row.Scan(append([]any{
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.Name,
		&user.Role,
		&user.YearlyDays,
		&user.StartDate,
		&emailPrefsJSON,
		&createdAt,
		&updatedAt,
	}, more...)...)
	if err != nil {
		return nil, fmt.Errorf("failed to scan user: %w", err)
	}

	user.EmailPreferences, _ = domain.ParseEmailPreferences(emailPrefsJSON)
	user.CreatedAt = createdAt.Time
	user.UpdatedAt = updatedAt.Time

	return &user, nil
}

// scanUsers scans multiple user rows
func scanUsers(rows *sql.Rows) ([]*domain.User, error) {
	var users []*domain.User

	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user rows: %w", err)
	}

	return users, nil
}
