package service

import (
	"context"
	"errors"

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
}

// NewUserService creates a new UserService
func NewUserService(userRepo repository.UserRepository, transactor repository.Transactor, authService *AuthService) *UserService {
	return &UserService{
		userRepo:    userRepo,
		transactor:  transactor,
		authService: authService,
	}
}

// Create creates a new user. Without an explicit balance the user gets the company's
// default vacation days.
func (s *UserService) Create(ctx context.Context, req dto.CreateUserRequest) (*domain.User, error) {
	// Hash before the transaction: it is slow by design and would block the database
	hash, err := s.authService.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.User, error) {
		return createUser(ctx, tx, req, hash)
	})
}

// Update updates a user's information. Fields that are absent from the request keep their value.
func (s *UserService) Update(ctx context.Context, id string, req dto.UpdateUserRequest, currentUserID string) (*domain.User, error) {
	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.User, error) {
		return updateUser(ctx, tx, id, req, currentUserID)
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
func (s *UserService) GetByID(ctx context.Context, id string) (*domain.User, error) {
	return requireUser(ctx, s.userRepo, id)
}

// List lists all users with optional filtering and pagination. It reads in a transaction, so
// that the totals and the users on the page describe the same moment.
func (s *UserService) List(ctx context.Context, role *domain.Role, search string, page, limit int) (*repository.UserPage, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*repository.UserPage, error) {
		return tx.Users.GetAll(ctx, role, search, limit, (page-1)*limit)
	})
}

// UpdateBalance sets a user's vacation balance to an absolute value. See setBalance for the
// optional expected balance.
func (s *UserService) UpdateBalance(ctx context.Context, id string, balance int, expected *int) (*domain.User, error) {
	if balance < 0 {
		return nil, dto.ErrValidationError("vacation balance cannot be negative")
	}

	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.User, error) {
		user, err := requireUser(ctx, tx.Users, id)
		if err != nil {
			return nil, err
		}
		if err := setBalance(ctx, tx, user, balance, expected); err != nil {
			return nil, err
		}
		return requireUser(ctx, tx.Users, id)
	})
}

// ResetAllBalances sets every employee's vacation balance to the company's default vacation
// days, unless that is no longer the expected number: this cannot be undone, so it only does what
// the admin has seen. It returns the number of employees. Admins are not affected.
func (s *UserService) ResetAllBalances(ctx context.Context, expectedDefault int) (employees int, err error) {
	err = s.transactor.WithinTx(ctx, func(tx repository.Repositories) error {
		settings, err := tx.Settings.Get(ctx)
		if err != nil {
			return err
		}
		if settings.DefaultVacationDays != expectedDefault {
			return dto.ErrDefaultChangedError(settings.DefaultVacationDays)
		}
		count, err := tx.Users.UpdateAllBalances(ctx, settings.DefaultVacationDays)
		employees = int(count)
		return err
	})
	return employees, err
}

// ============================================
// Transaction bodies
//
// These are functions rather than methods so that the transaction's repositories are the
// only ones they can reach (see repository.Transactor).
// ============================================

func createUser(ctx context.Context, tx repository.Repositories, req dto.CreateUserRequest, passwordHash string) (*domain.User, error) {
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
		EmailPreferences: domain.DefaultEmailPreferences(),
	}
	if req.StartDate != "" {
		user.StartDate = &req.StartDate
	}

	if req.VacationBalance != nil {
		user.VacationBalance = *req.VacationBalance
	} else {
		settings, err := tx.Settings.Get(ctx)
		if err != nil {
			return nil, err
		}
		user.VacationBalance = settings.DefaultVacationDays
	}

	if err := tx.Users.Create(ctx, user); err != nil {
		return nil, err
	}

	return requireUser(ctx, tx.Users, user.ID)
}

func updateUser(ctx context.Context, tx repository.Repositories, id string, req dto.UpdateUserRequest, currentUserID string) (*domain.User, error) {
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

	if err := tx.Users.UpdateProfile(ctx, user); err != nil {
		return nil, err
	}
	if req.VacationBalance != nil {
		if err := setBalance(ctx, tx, user, *req.VacationBalance, req.ExpectedBalance); err != nil {
			return nil, err
		}
	}

	return requireUser(ctx, tx.Users, id)
}

// setBalance replaces the balance of a user read in the same transaction. An absolute value
// takes back every approval since the admin looked at the balance, so a caller that says which
// balance it expected is refused if the user has another one.
func setBalance(ctx context.Context, tx repository.Repositories, user *domain.User, balance int, expected *int) error {
	if expected != nil && *expected != user.VacationBalance {
		return dto.ErrBalanceChangedError(user.VacationBalance)
	}
	return tx.Users.UpdateVacationBalance(ctx, user.ID, balance)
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

// requireAdmin loads a user that must be an admin. The middleware has checked that already, but
// before the transaction in which it matters.
func requireAdmin(ctx context.Context, users repository.UserRepository, id string) (*domain.User, error) {
	user, err := requireUser(ctx, users, id)
	if err != nil {
		return nil, err
	}
	if !user.IsAdmin() {
		return nil, dto.ErrAdminRequiredError()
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
