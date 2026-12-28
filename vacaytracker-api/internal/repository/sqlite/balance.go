package sqlite

import (
	"context"
	"fmt"
	"strings"
	"time"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository"
)

// BalanceRepository computes balances and stores their corrections
type BalanceRepository struct {
	db querier
}

var _ repository.BalanceRepository = (*BalanceRepository)(nil)

// NewBalanceRepository creates a new BalanceRepository
func NewBalanceRepository(db querier) *BalanceRepository {
	return &BalanceRepository{db: db}
}

// queryBalances runs a query for users with their balances. The conditions can use the columns of
// users as u; their parameters must not be numbered.
func (r *BalanceRepository) queryBalances(ctx context.Context, year domain.VacationYear, today time.Time, conditions string, args ...any) ([]*domain.UserBalance, error) {
	// ?1 and ?2 are the first and the last day of the vacation year, ?3 is today
	query := `
		SELECT u.` + strings.ReplaceAll(userColumns, ", ", ", u.") + `,
		       COALESCE(u.yearly_days, (SELECT default_vacation_days FROM settings)) + (
		           SELECT COALESCE(SUM(c.days), 0)
		           FROM balance_corrections c
		           WHERE c.user_id = u.id AND c.day BETWEEN ?1 AND ?2
		       ),
		       COUNT(d.day) FILTER (WHERE r.status = 'approved' AND d.day <= ?3),
		       COUNT(d.day) FILTER (WHERE r.status = 'approved' AND d.day > ?3),
		       COUNT(d.day) FILTER (WHERE r.status = 'pending')
		FROM users u
		LEFT JOIN vacation_requests r ON r.user_id = u.id
		LEFT JOIN vacation_days d ON d.request_id = r.id AND d.day BETWEEN ?1 AND ?2
		WHERE ` + conditions + `
		GROUP BY u.id
		ORDER BY u.created_at DESC, u.id
	`
	args = append([]any{
		year.First.Format(time.DateOnly),
		year.Last.Format(time.DateOnly),
		today.Format(time.DateOnly),
	}, args...)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query balances: %w", err)
	}
	defer rows.Close()

	var users []*domain.UserBalance
	for rows.Next() {
		balance := domain.Balance{Year: year}
		user, err := scanUser(rows, &balance.Total, &balance.Used, &balance.Upcoming, &balance.Pending)
		if err != nil {
			return nil, err
		}
		users = append(users, &domain.UserBalance{User: user, Balance: balance})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating balances: %w", err)
	}
	return users, nil
}

// Get returns a user with their balance, or nil if there is no such user
func (r *BalanceRepository) Get(ctx context.Context, userID string, year domain.VacationYear, today time.Time) (*domain.UserBalance, error) {
	users, err := r.queryBalances(ctx, year, today, "u.id = ?", userID)
	if err != nil || len(users) == 0 {
		return nil, err
	}
	return users[0], nil
}

// List returns the users with their balances, the newest users first
func (r *BalanceRepository) List(ctx context.Context, role *domain.Role, search string, year domain.VacationYear, today time.Time) ([]*domain.UserBalance, error) {
	conditions := "TRUE"
	var args []any

	if role != nil {
		conditions += " AND u.role = ?"
		args = append(args, string(*role))
	}
	if search != "" {
		conditions += " AND (u.name LIKE ? OR u.email LIKE ?)"
		pattern := "%" + search + "%"
		args = append(args, pattern, pattern)
	}

	return r.queryBalances(ctx, year, today, conditions, args...)
}

// Correct adds days to a user's days, or takes them away, in the vacation year of the given day
func (r *BalanceRepository) Correct(ctx context.Context, userID string, day time.Time, days int) error {
	query := `
		INSERT INTO balance_corrections (user_id, day, days) VALUES (?, ?, ?)
		ON CONFLICT (user_id, day) DO UPDATE SET days = days + excluded.days
	`
	if _, err := r.db.ExecContext(ctx, query, userID, day.Format(time.DateOnly), days); err != nil {
		return fmt.Errorf("failed to correct a balance: %w", err)
	}
	return nil
}
