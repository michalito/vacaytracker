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
	// ErrInsufficientBalance means the user is missing or has fewer days than requested
	ErrInsufficientBalance = errors.New("vacation balance too low")
	// ErrPasswordChanged means the user is missing or has another password by now
	ErrPasswordChanged = errors.New("password has changed in the meantime")
)

// Repositories is a set of repositories that share one database transaction
type Repositories struct {
	Users     UserRepository
	Vacations VacationRepository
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

// UserPage is one page of the users that match a query, with figures over all of them
type UserPage struct {
	Users []*domain.User
	// Total is the number of matching users on all pages
	Total int
	// TotalBalance is the number of days left of the matching users on all pages
	TotalBalance int
}

// UserRepository defines user data access operations
//
// Email addresses are kept as they were entered but compared without regard to case.
type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	GetByID(ctx context.Context, id string) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	GetAll(ctx context.Context, role *domain.Role, search string, limit, offset int) (*UserPage, error)
	GetByRole(ctx context.Context, role domain.Role) ([]*domain.User, error)
	CountByRole(ctx context.Context, role domain.Role) (int, error)
	// UpdateProfile saves the email, name, role and start date. The balance and the email
	// preferences have their own methods, so a profile edit cannot overwrite them.
	UpdateProfile(ctx context.Context, user *domain.User) error
	// UpdatePassword replaces the password hash the caller has read, or returns ErrPasswordChanged
	UpdatePassword(ctx context.Context, id, currentHash, newHash string) error
	UpdateEmailPreferences(ctx context.Context, id string, prefs domain.EmailPreferences) error
	// UpdateVacationBalance sets the balance to an absolute value (admin correction)
	UpdateVacationBalance(ctx context.Context, id string, balance int) error
	// DeductVacationBalance subtracts days from the current balance. It returns
	// ErrInsufficientBalance instead of letting the balance go below zero.
	DeductVacationBalance(ctx context.Context, id string, days int) error
	Delete(ctx context.Context, id string) error
	EmailExists(ctx context.Context, email string) (bool, error)
	EmailExistsExcluding(ctx context.Context, email, excludeID string) (bool, error)
	GetNewsletterRecipients(ctx context.Context) ([]*domain.User, error)
	GetLowBalanceUsers(ctx context.Context, threshold int) ([]*domain.User, error)
	UpdateAllBalances(ctx context.Context, balance int) (int64, error)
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
	// DeletePending deletes a pending request, or returns ErrNotPending. A review is final:
	// deleting an approved request would lose the days it deducted.
	DeletePending(ctx context.Context, id string) error
	// HasOverlap checks if a user has a request with one of the statuses that shares at least
	// one day with the given range
	HasOverlap(ctx context.Context, userID, startDate, endDate string, statuses ...domain.VacationStatus) (bool, error)
	// GetMonthlyStats counts the requests that were submitted in the month that begins at the
	// given time. The time zone of that time decides when the month ends.
	GetMonthlyStats(ctx context.Context, month time.Time) (*MonthlyStats, error)
}

// SettingsRepository defines settings data access operations
type SettingsRepository interface {
	Get(ctx context.Context) (*domain.Settings, error)
	Update(ctx context.Context, settings *domain.Settings) error
	UpdateLastNewsletterSent(ctx context.Context, sentAt time.Time) error
}

// MonthlyStats tells what became of the requests that were submitted in a month
type MonthlyStats struct {
	TotalSubmitted int
	TotalApproved  int
	TotalRejected  int
	TotalPending   int
	DaysApproved   int
}
