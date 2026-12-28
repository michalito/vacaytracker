package repository

import (
	"context"
	"errors"
	"time"

	"vacaytracker-api/internal/domain"
)

// Errors returned by guarded writes: the row did not meet the write's precondition,
// so nothing was changed.
var (
	// ErrNotPending means no pending vacation request has the given ID
	ErrNotPending = errors.New("no pending vacation request with this ID")
	// ErrPasswordChanged means the user is missing or has another password by now
	ErrPasswordChanged = errors.New("password has changed in the meantime")
)

// Repositories is a set of repositories that share one database transaction
type Repositories struct {
	Users     UserRepository
	Vacations VacationRepository
	Balances  BalanceRepository
	Settings  SettingsRepository
}

// Transactor runs a unit of work in a database transaction
type Transactor interface {
	// WithinTx commits if fn returns nil and rolls back otherwise. Write transactions are
	// serialised, so what fn reads cannot change before it writes.
	//
	// fn must only use the repositories it is given: the database has a single connection,
	// which the transaction holds, so any other repository would wait for it forever.
	WithinTx(ctx context.Context, fn func(tx Repositories) error) error
}

// UserRepository defines user data access operations
//
// Email addresses are kept as they were entered but compared without regard to case.
type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	GetByID(ctx context.Context, id string) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	GetByRole(ctx context.Context, role domain.Role) ([]*domain.User, error)
	CountByRole(ctx context.Context, role domain.Role) (int, error)
	// UpdateProfile saves the email, name, role, yearly days and start date. The email preferences
	// have their own method, so a profile edit cannot overwrite them.
	UpdateProfile(ctx context.Context, user *domain.User) error
	// UpdatePassword replaces the password hash the caller has read, or returns ErrPasswordChanged
	UpdatePassword(ctx context.Context, id, currentHash, newHash string) error
	UpdateEmailPreferences(ctx context.Context, id string, prefs domain.EmailPreferences) error
	Delete(ctx context.Context, id string) error
	EmailExists(ctx context.Context, email string) (bool, error)
	EmailExistsExcluding(ctx context.Context, email, excludeID string) (bool, error)
}

// BalanceRepository computes the balances of a vacation year. They are as current as what they are
// computed from, so a transaction that checks one also has to write what depends on it.
type BalanceRepository interface {
	// Get returns a user with their balance, or nil if there is no such user
	Get(ctx context.Context, userID string, year domain.VacationYear, today time.Time) (*domain.UserBalance, error)
	// List returns the users with a role, or all of them, whose name or email address contains the
	// search text
	List(ctx context.Context, role *domain.Role, search string, year domain.VacationYear, today time.Time) ([]*domain.UserBalance, error)
	// Correct adds days to a user's days, or takes them away, in the vacation year of the given day
	Correct(ctx context.Context, userID string, day time.Time, days int) error
}

// VacationRepository defines vacation request data access operations
type VacationRepository interface {
	Create(ctx context.Context, req *domain.VacationRequest) error
	GetByID(ctx context.Context, id string) (*domain.VacationRequest, error)
	ListByUser(ctx context.Context, userID string, status *domain.VacationStatus, year *int) ([]*domain.VacationRequest, error)
	ListPending(ctx context.Context) ([]*domain.VacationRequest, error)
	// ListTeam returns the approved vacations of all users that share at least one day with the
	// given range (YYYY-MM-DD)
	ListTeam(ctx context.Context, from, to string) ([]*domain.TeamVacation, error)
	// Review records the decision on a pending request, or returns ErrNotPending
	Review(ctx context.Context, id string, status domain.VacationStatus, reviewedBy string, rejectionReason *string) error
	// DeletePending deletes a pending request, or returns ErrNotPending: a review is final
	DeletePending(ctx context.Context, id string) error
	// HasOverlap checks if a user has a request with one of the statuses that shares at least
	// one day with the given range
	HasOverlap(ctx context.Context, userID, startDate, endDate string, statuses ...domain.VacationStatus) (bool, error)
	// GetStats counts the requests that were submitted from one time until just before another
	GetStats(ctx context.Context, from, until time.Time) (*RequestStats, error)
}

// SettingsRepository defines settings data access operations
type SettingsRepository interface {
	Get(ctx context.Context) (*domain.Settings, error)
	Update(ctx context.Context, settings *domain.Settings) error
	UpdateLastNewsletterSent(ctx context.Context, sentAt time.Time) error
}

// RequestStats tells what became of the requests that were submitted in a period
type RequestStats struct {
	TotalSubmitted int
	TotalApproved  int
	TotalRejected  int
	TotalPending   int
	DaysApproved   int
}
