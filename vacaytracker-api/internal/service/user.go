package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
)

// UserService handles user management business logic.
//
// Business rule violations are returned as *dto.AppError. Any other error is unexpected.
type UserService struct {
	userRepo    repository.UserRepository
	transactor  repository.Transactor
	authService *AuthService
	now         func() time.Time
}

// UserPage is one page of the users that match a query, with figures over all of them
type UserPage struct {
	// VacationYear is the one that the balances are of
	VacationYear domain.VacationYear
	Users        []*domain.UserBalance
	// Total is the number of matching users on all pages
	Total int
	// TotalBalance is the number of days left of the matching users on all pages
	TotalBalance int
}

// NewUserService creates a new UserService
func NewUserService(userRepo repository.UserRepository, transactor repository.Transactor, authService *AuthService) *UserService {
	return &UserService{
		userRepo:    userRepo,
		transactor:  transactor,
		authService: authService,
		now:         time.Now,
	}
}

// Create creates a new user
func (s *UserService) Create(ctx context.Context, req dto.CreateUserRequest) (*domain.UserBalance, error) {
	// Hash before the transaction: it is slow by design and would block the database
	hash, err := s.authService.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.UserBalance, error) {
		return createUser(ctx, tx, req, hash, calendarDate(s.now()))
	})
}

// Update updates a user's information. Fields that are absent from the request keep their value.
func (s *UserService) Update(ctx context.Context, id string, req dto.UpdateUserRequest, currentUserID string) (*domain.UserBalance, error) {
	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.UserBalance, error) {
		return updateUser(ctx, tx, id, req, currentUserID, calendarDate(s.now()))
	})
}

// SetPassword gives another user a new password, for example because they forgot theirs. That ends
// all of the user's sessions.
func (s *UserService) SetPassword(ctx context.Context, id, password, currentUserID string) (*domain.User, error) {
	// Changing the own password takes the current one, so that a session left open is not enough
	if id == currentUserID {
		return nil, dto.ErrForbiddenError("change your own password in your settings")
	}
	user, err := requireUser(ctx, s.userRepo, id)
	if err != nil {
		return nil, err
	}
	hash, err := s.authService.HashPassword(password)
	if err != nil {
		return nil, err
	}

	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.User, error) {
		return replacePassword(ctx, tx, id, user.PasswordHash, hash)
	})
}

// Delete deletes a user
func (s *UserService) Delete(ctx context.Context, id, currentUserID string) error {
	// Cannot delete self
	if id == currentUserID {
		return dto.ErrForbiddenError("cannot delete your own account")
	}

	return s.transactor.WithinTx(ctx, func(tx repository.Repositories) error {
		return deleteUser(ctx, tx, id)
	})
}

// GetByID retrieves a user by ID
func (s *UserService) GetByID(ctx context.Context, id string) (*domain.UserBalance, error) {
	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.UserBalance, error) {
		return currentBalance(ctx, tx, id, calendarDate(s.now()))
	})
}

// List lists the users with optional filtering and pagination. The total takes the balances of all
// matching users, so the page is cut out here and not in the database.
func (s *UserService) List(ctx context.Context, role *domain.Role, search string, page, limit int) (*UserPage, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	result := &UserPage{}
	users, err := withinTx(ctx, s.transactor, func(tx repository.Repositories) ([]*domain.UserBalance, error) {
		today := calendarDate(s.now())
		settings, err := tx.Settings.Get(ctx)
		if err != nil {
			return nil, err
		}
		result.VacationYear = settings.VacationYear(today)
		return tx.Balances.List(ctx, role, search, result.VacationYear, today)
	})
	if err != nil {
		return nil, err
	}

	result.Total = len(users)
	for _, user := range users {
		result.TotalBalance += user.Balance.Left()
	}
	if pages := slices.Collect(slices.Chunk(users, limit)); page <= len(pages) {
		result.Users = pages[page-1]
	}
	return result, nil
}

// SetDaysLeft corrects how many days a user has left in the current vacation year
func (s *UserService) SetDaysLeft(ctx context.Context, id string, req dto.SetDaysLeftRequest) (*domain.UserBalance, error) {
	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.UserBalance, error) {
		return setDaysLeft(ctx, tx, id, req, calendarDate(s.now()))
	})
}

// ============================================
// Transaction bodies
//
// These are functions rather than methods so that the transaction's repositories are the
// only ones they can reach (see repository.Transactor).
// ============================================

func createUser(ctx context.Context, tx repository.Repositories, req dto.CreateUserRequest, passwordHash string, today time.Time) (*domain.UserBalance, error) {
	exists, err := tx.Users.EmailExists(ctx, req.Email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, dto.ErrConflictError("email already exists")
	}

	user := &domain.User{
		ID:               uuid.New().String(),
		Email:            req.Email,
		PasswordHash:     passwordHash,
		Name:             req.Name,
		Role:             domain.Role(req.Role),
		YearlyDays:       req.YearlyDays,
		EmailPreferences: domain.DefaultEmailPreferences(),
	}
	if req.StartDate != "" {
		user.StartDate = &req.StartDate
	}

	if err := tx.Users.Create(ctx, user); err != nil {
		return nil, err
	}
	created, err := currentBalance(ctx, tx, user.ID, today)
	if err != nil || req.DaysLeft == nil {
		return created, err
	}
	return correctBalance(ctx, tx, created, *req.DaysLeft, req.ExpectedFrom, today)
}

func updateUser(ctx context.Context, tx repository.Repositories, id string, req dto.UpdateUserRequest, currentUserID string, today time.Time) (*domain.UserBalance, error) {
	user, err := requireUser(ctx, tx.Users, id)
	if err != nil {
		return nil, err
	}

	// Check email uniqueness if changing
	if req.Email != "" && req.Email != user.Email {
		exists, err := tx.Users.EmailExistsExcluding(ctx, req.Email, id)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, dto.ErrConflictError("email already exists")
		}
		user.Email = req.Email
	}

	// Check role change restrictions
	if req.Role != "" && domain.Role(req.Role) != user.Role {
		// Cannot modify own role
		if id == currentUserID {
			return nil, dto.ErrForbiddenError("cannot modify your own role")
		}

		// Cannot demote if last admin
		if user.IsAdmin() {
			if err := requireAnotherAdmin(ctx, tx.Users, "cannot demote the last admin"); err != nil {
				return nil, err
			}
		}

		user.Role = domain.Role(req.Role)
	}

	// Update other fields
	if req.Name != "" {
		user.Name = req.Name
	}
	if req.StartDate != nil {
		user.StartDate = req.StartDate
		if *req.StartDate == "" {
			user.StartDate = nil
		}
	}

	if req.YearlyDays.Set {
		user.YearlyDays = req.YearlyDays.Value
	}

	if err := tx.Users.UpdateProfile(ctx, user); err != nil {
		return nil, err
	}

	return currentBalance(ctx, tx, id, today)
}

// setDaysLeft refuses to replace another number than the one the admin has seen: it would take back
// what was approved in the meantime
func setDaysLeft(ctx context.Context, tx repository.Repositories, id string, req dto.SetDaysLeftRequest, today time.Time) (*domain.UserBalance, error) {
	user, err := currentBalance(ctx, tx, id, today)
	if err != nil {
		return nil, err
	}
	if user.Balance.Left() != *req.ExpectedDaysLeft {
		return nil, dto.ErrBalanceChangedError(user.Balance)
	}
	return correctBalance(ctx, tx, user, *req.DaysLeft, req.ExpectedFrom, today)
}

// correctBalance stores the difference to the number of days that will be left. It refuses a number
// that was meant for another vacation year than the current one.
func correctBalance(ctx context.Context, tx repository.Repositories, user *domain.UserBalance, daysLeft int, expectedFrom string, today time.Time) (*domain.UserBalance, error) {
	if user.Balance.Year.First.Format(time.DateOnly) != expectedFrom {
		return nil, dto.ErrBalanceChangedError(user.Balance)
	}
	if err := tx.Balances.Correct(ctx, user.ID, today, daysLeft-user.Balance.Left()); err != nil {
		return nil, err
	}
	return currentBalance(ctx, tx, user.ID, today)
}

// replacePassword returns the user as of now. Hashing takes long enough for other changes to come
// first, and the new password must go to the user's current email address.
func replacePassword(ctx context.Context, tx repository.Repositories, id, expectedHash, newHash string) (*domain.User, error) {
	user, err := requireUser(ctx, tx.Users, id)
	if err != nil {
		return nil, err
	}
	err = tx.Users.UpdatePassword(ctx, id, expectedHash, newHash)
	if errors.Is(err, repository.ErrPasswordChanged) {
		// Whoever changed it has already told the user a password, or knows it
		return nil, dto.ErrPasswordChangedError()
	}
	if err != nil {
		return nil, err
	}
	return user, nil
}

func deleteUser(ctx context.Context, tx repository.Repositories, id string) error {
	user, err := requireUser(ctx, tx.Users, id)
	if err != nil {
		return err
	}

	if user.IsAdmin() {
		if err := requireAnotherAdmin(ctx, tx.Users, "cannot delete the last admin"); err != nil {
			return err
		}
	}

	return tx.Users.Delete(ctx, id)
}

// requireUser loads a user that must exist
func requireUser(ctx context.Context, users repository.UserRepository, id string) (*domain.User, error) {
	user, err := users.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, dto.ErrUserNotFoundError()
	}
	return user, nil
}

// requireAnotherAdmin returns a forbidden error unless at least two admins exist
func requireAnotherAdmin(ctx context.Context, users repository.UserRepository, message string) error {
	count, err := users.CountByRole(ctx, domain.RoleAdmin)
	if err != nil {
		return err
	}
	if count <= 1 {
		return dto.ErrForbiddenError(message)
	}
	return nil
}
