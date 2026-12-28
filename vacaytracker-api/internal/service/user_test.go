package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/service"
	"vacaytracker-api/internal/testutil"
)

type userFixture struct {
	*service.UserService
	db    *sqlite.DB
	users *sqlite.UserRepository
}

// newUserFixture sets up the employee "emp" and the only admin "admin", with 10 vacation
// days each
func newUserFixture(t *testing.T) *userFixture {
	t.Helper()
	db := testutil.SetupTestDB(t)
	users := sqlite.NewUserRepository(db)
	auth := service.NewAuthService(users, "test-secret-key-for-jwt-signing")

	testutil.CreateTestUser(t, users, "emp", "emp@test.com", "Employee", domain.RoleEmployee, 10)
	testutil.CreateTestUser(t, users, "admin", "admin@test.com", "Admin", domain.RoleAdmin, 10)

	return &userFixture{UserService: service.NewUserService(users, db, auth), db: db, users: users}
}

// stored returns the user from the database, or nil if there is none
func (f *userFixture) stored(t *testing.T, id string) *domain.User {
	t.Helper()
	user, err := f.users.GetByID(context.Background(), id)
	require.NoError(t, err)
	return user
}

func intPtr(v int) *int { return &v }

func requireAppError(t *testing.T, err error, code string) {
	t.Helper()
	var appErr *dto.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, code, appErr.Code)
}

// ============================================
// SetPassword
// ============================================

func TestUserSetPassword(t *testing.T) {
	ctx := context.Background()
	f := newUserFixture(t)
	auth := service.NewAuthService(f.users, "test-secret-key-for-jwt-signing")
	oldToken, _, err := auth.Login(ctx, "emp@test.com", "password123")
	require.NoError(t, err)

	user, err := f.SetPassword(ctx, "emp", "a new password", "admin")

	require.NoError(t, err)
	assert.Equal(t, "emp@test.com", user.Email)
	_, _, err = auth.Login(ctx, "emp@test.com", "password123")
	requireAppError(t, err, dto.ErrInvalidCredentials)
	_, _, err = auth.Login(ctx, "emp@test.com", "a new password")
	require.NoError(t, err)
	claims, err := auth.ParseToken(oldToken)
	require.NoError(t, err)
	_, err = auth.Authenticate(ctx, claims)
	requireAppError(t, err, dto.ErrAuthTokenInvalid)
}

func TestUserSetPassword_Refused(t *testing.T) {
	f := newUserFixture(t)
	for name, tt := range map[string]struct{ id, password, code string }{
		// It would work without the current password
		"for oneself":  {"admin", "a new password", dto.ErrForbidden},
		"unknown user": {"nobody", "a new password", dto.ErrUserNotFound},
		"too short":    {"emp", "1234567", dto.ErrValidation},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.SetPassword(context.Background(), tt.id, tt.password, "admin")
			requireAppError(t, err, tt.code)
		})
	}
	auth := service.NewAuthService(f.users, "test-secret-key-for-jwt-signing")
	for _, email := range []string{"emp@test.com", "admin@test.com"} {
		_, _, err := auth.Login(context.Background(), email, "password123")
		assert.NoError(t, err)
	}
}

// readHook calls a function after a user was read
type readHook struct {
	repository.UserRepository
	after func()
}

func (r *readHook) GetByID(ctx context.Context, id string) (*domain.User, error) {
	user, err := r.UserRepository.GetByID(ctx, id)
	r.after()
	return user, err
}

// Hashing the password takes a moment, in which another admin can edit or delete the user
func TestUserSetPassword_WhileTheUserChanges(t *testing.T) {
	ctx := context.Background()
	f := newUserFixture(t)
	users := &readHook{UserRepository: f.users}
	auth := service.NewAuthService(f.users, "test-secret-key-for-jwt-signing")
	svc := service.NewUserService(users, f.db, auth)

	users.after = func() {
		_, err := f.Update(ctx, "emp", dto.UpdateUserRequest{Email: "moved@test.com"}, "admin")
		require.NoError(t, err)
	}
	user, err := svc.SetPassword(ctx, "emp", "a new password", "admin")
	require.NoError(t, err)
	assert.Equal(t, "moved@test.com", user.Email, "gets the password")
	_, _, err = auth.Login(ctx, "moved@test.com", "a new password")
	require.NoError(t, err)

	users.after = func() { require.NoError(t, f.Delete(ctx, "emp", "admin")) }
	_, err = svc.SetPassword(ctx, "emp", "another password", "admin")
	requireAppError(t, err, dto.ErrUserNotFound)
}

// ============================================
// ResetPassword (the command for whoever runs the server)
// ============================================

func TestResetPassword(t *testing.T) {
	ctx := context.Background()
	f := newUserFixture(t)
	auth := service.NewAuthService(f.users, "test-secret-key-for-jwt-signing")

	password, err := auth.ResetPassword(ctx, "Admin@test.com")
	require.NoError(t, err)
	_, _, err = auth.Login(ctx, "admin@test.com", password)
	require.NoError(t, err)
	_, _, err = auth.Login(ctx, "admin@test.com", "password123")
	requireAppError(t, err, dto.ErrInvalidCredentials)

	another, err := auth.ResetPassword(ctx, "admin@test.com")
	require.NoError(t, err)
	assert.NotEqual(t, password, another)

	_, err = auth.ResetPassword(ctx, "nobody@test.com")
	requireAppError(t, err, dto.ErrUserNotFound)
}

// ============================================
// Create
// ============================================

func TestUserCreate(t *testing.T) {
	f := newUserFixture(t)

	user, err := f.Create(context.Background(), dto.CreateUserRequest{
		Email:           "new@test.com",
		Password:        "securepassword",
		Name:            "New User",
		Role:            "admin",
		VacationBalance: intPtr(30),
		StartDate:       "2024-06-01",
	})

	require.NoError(t, err)
	assert.Equal(t, "new@test.com", user.Email)
	assert.Equal(t, "New User", user.Name)
	assert.Equal(t, domain.RoleAdmin, user.Role)
	assert.Equal(t, 30, user.VacationBalance)
	require.NotNil(t, user.StartDate)
	assert.Equal(t, "2024-06-01", *user.StartDate)
	assert.Equal(t, domain.DefaultEmailPreferences(), user.EmailPreferences)
	assert.NotContains(t, user.PasswordHash, "securepassword")
	assert.Equal(t, f.stored(t, user.ID), user, "returns the user as stored")
}

func TestUserCreate_Balance(t *testing.T) {
	f := newUserFixture(t)
	ctx := context.Background()
	settingsRepo := sqlite.NewSettingsRepository(f.db)
	settings, err := settingsRepo.Get(ctx)
	require.NoError(t, err)
	settings.DefaultVacationDays = 28
	require.NoError(t, settingsRepo.Update(ctx, settings))

	request := dto.CreateUserRequest{Password: "securepassword", Name: "New User", Role: "employee"}

	request.Email = "default@test.com"
	user, err := f.Create(ctx, request)
	require.NoError(t, err)
	assert.Equal(t, 28, user.VacationBalance, "defaults to the company setting")

	request.Email = "zero@test.com"
	request.VacationBalance = intPtr(0)
	user, err = f.Create(ctx, request)
	require.NoError(t, err)
	assert.Equal(t, 0, user.VacationBalance, "an explicit zero is not a missing value")
}

func TestUserCreate_DuplicateEmail(t *testing.T) {
	f := newUserFixture(t)

	user, err := f.Create(context.Background(), dto.CreateUserRequest{
		Email: "emp@test.com", Password: "securepassword", Name: "Copy", Role: "employee",
	})

	requireAppError(t, err, dto.ErrAlreadyExists)
	assert.Nil(t, user)
}

// ============================================
// Update
// ============================================

func TestUserUpdate(t *testing.T) {
	tests := []struct {
		name   string
		req    dto.UpdateUserRequest
		change func(user *domain.User) // the only difference expected afterwards
	}{
		{"name", dto.UpdateUserRequest{Name: "Renamed"}, func(u *domain.User) { u.Name = "Renamed" }},
		{"email", dto.UpdateUserRequest{Email: "moved@test.com"}, func(u *domain.User) { u.Email = "moved@test.com" }},
		{"unchanged email", dto.UpdateUserRequest{Email: "emp@test.com"}, func(*domain.User) {}},
		{"role", dto.UpdateUserRequest{Role: "admin"}, func(u *domain.User) { u.Role = domain.RoleAdmin }},
		{"start date", dto.UpdateUserRequest{StartDate: new("2025-03-01")}, func(u *domain.User) { u.StartDate = new("2025-03-01") }},
		{"no start date", dto.UpdateUserRequest{StartDate: new("")}, func(u *domain.User) { u.StartDate = nil }},
		{"balance", dto.UpdateUserRequest{VacationBalance: intPtr(42)}, func(u *domain.User) { u.VacationBalance = 42 }},
		{"balance to zero", dto.UpdateUserRequest{VacationBalance: intPtr(0)}, func(u *domain.User) { u.VacationBalance = 0 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUserFixture(t)
			want := f.stored(t, "emp")
			tt.change(want)

			updated, err := f.Update(context.Background(), "emp", tt.req, "admin")

			require.NoError(t, err)
			want.UpdatedAt = updated.UpdatedAt
			assert.Equal(t, want, updated)
			assert.Equal(t, want, f.stored(t, "emp"))
		})
	}
}

func TestUserUpdate_Rejections(t *testing.T) {
	tests := []struct {
		name        string
		id          string
		req         dto.UpdateUserRequest
		currentUser string
		wantCode    string
		wantMessage string
	}{
		{"unknown user", "nope", dto.UpdateUserRequest{Name: "X"}, "admin", dto.ErrUserNotFound, "User not found"},
		{"email of another user", "emp", dto.UpdateUserRequest{Name: "X", Email: "admin@test.com"}, "admin", dto.ErrAlreadyExists, "email already exists"},
		{"balance that changed since", "emp", dto.UpdateUserRequest{Name: "X", VacationBalance: intPtr(12), ExpectedBalance: intPtr(13)}, "admin", dto.ErrBalanceChanged, "changed to 10"},
		{"own role", "admin", dto.UpdateUserRequest{Role: "employee"}, "admin", dto.ErrForbidden, "cannot modify your own role"},
		{"role of the last admin", "admin", dto.UpdateUserRequest{Role: "employee"}, "someone", dto.ErrForbidden, "cannot demote the last admin"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUserFixture(t)
			emp, admin := f.stored(t, "emp"), f.stored(t, "admin")

			user, err := f.Update(context.Background(), tt.id, tt.req, tt.currentUser)

			requireAppError(t, err, tt.wantCode)
			assert.Contains(t, err.Error(), tt.wantMessage)
			assert.Nil(t, user)
			assert.Equal(t, emp, f.stored(t, "emp"))
			assert.Equal(t, admin, f.stored(t, "admin"))
		})
	}
}

func TestUserUpdate_CanDemoteOneOfSeveralAdmins(t *testing.T) {
	f := newUserFixture(t)
	testutil.CreateTestUser(t, f.users, "admin2", "admin2@test.com", "Second Admin", domain.RoleAdmin, 10)

	user, err := f.Update(context.Background(), "admin2", dto.UpdateUserRequest{Role: "employee"}, "admin")

	require.NoError(t, err)
	assert.Equal(t, domain.RoleEmployee, user.Role)
}

// ============================================
// Delete
// ============================================

func TestUserDelete(t *testing.T) {
	f := newUserFixture(t)
	testutil.CreateTestUser(t, f.users, "admin2", "admin2@test.com", "Second Admin", domain.RoleAdmin, 10)

	for _, id := range []string{"emp", "admin2"} {
		require.NoError(t, f.Delete(context.Background(), id, "admin"))
		assert.Nil(t, f.stored(t, id))
	}
}

func TestUserDelete_Rejections(t *testing.T) {
	tests := []struct {
		name        string
		id          string
		currentUser string
		wantCode    string
		wantMessage string
	}{
		{"own account", "admin", "admin", dto.ErrForbidden, "cannot delete your own account"},
		{"last admin", "admin", "someone", dto.ErrForbidden, "cannot delete the last admin"},
		{"unknown user", "nope", "admin", dto.ErrUserNotFound, "User not found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUserFixture(t)

			err := f.Delete(context.Background(), tt.id, tt.currentUser)

			requireAppError(t, err, tt.wantCode)
			assert.Contains(t, err.Error(), tt.wantMessage)
			assert.NotNil(t, f.stored(t, "admin"))
		})
	}
}

// ============================================
// Balances
// ============================================

func TestUserUpdateBalance(t *testing.T) {
	f := newUserFixture(t)

	for _, balance := range []int{30, 0} {
		user, err := f.UpdateBalance(context.Background(), "emp", balance, nil)
		require.NoError(t, err)
		assert.Equal(t, balance, user.VacationBalance)
		assert.Equal(t, balance, f.stored(t, "emp").VacationBalance)
	}

	_, err := f.UpdateBalance(context.Background(), "emp", -5, nil)
	requireAppError(t, err, dto.ErrValidation)
	assert.Equal(t, 0, f.stored(t, "emp").VacationBalance)

	_, err = f.UpdateBalance(context.Background(), "nope", 10, nil)
	requireAppError(t, err, dto.ErrUserNotFound)
}

func TestUserUpdateBalance_OnlyReplacesTheExpectedBalance(t *testing.T) {
	f := newUserFixture(t)
	ctx := context.Background()

	_, err := f.UpdateBalance(ctx, "emp", 12, intPtr(13))
	requireAppError(t, err, dto.ErrBalanceChanged)
	assert.Equal(t, 10, f.stored(t, "emp").VacationBalance)

	for _, balance := range []int{0, 12} { // the second one expects 0, which is not "nothing"
		before := f.stored(t, "emp").VacationBalance
		_, err = f.UpdateBalance(ctx, "emp", balance, &before)
		require.NoError(t, err)
		assert.Equal(t, balance, f.stored(t, "emp").VacationBalance)
	}

	_, err = f.Update(ctx, "emp", dto.UpdateUserRequest{VacationBalance: intPtr(15), ExpectedBalance: intPtr(12)}, "admin")
	require.NoError(t, err)
	assert.Equal(t, 15, f.stored(t, "emp").VacationBalance)
}

func TestUserResetAllBalances(t *testing.T) {
	f := newUserFixture(t)
	_, err := f.db.Exec("UPDATE settings SET default_vacation_days = 28")
	require.NoError(t, err)

	before := f.stored(t, "emp").VacationBalance

	_, err = f.ResetAllBalances(context.Background(), 25)
	assertAppError(t, err, dto.ErrDefaultChanged)
	assert.Equal(t, before, f.stored(t, "emp").VacationBalance, "the admin has confirmed another number")

	employees, err := f.ResetAllBalances(context.Background(), 28)

	require.NoError(t, err)
	assert.Equal(t, 1, employees)
	assert.Equal(t, 28, f.stored(t, "emp").VacationBalance)
	assert.Equal(t, 10, f.stored(t, "admin").VacationBalance, "admins are not reset")
}

// ============================================
// Reads and unexpected errors
// ============================================

func TestUserGetByID(t *testing.T) {
	f := newUserFixture(t)

	user, err := f.GetByID(context.Background(), "emp")
	require.NoError(t, err)
	assert.Equal(t, "emp@test.com", user.Email)

	_, err = f.GetByID(context.Background(), "nope")
	requireAppError(t, err, dto.ErrUserNotFound)
}

func TestUserList_NormalizesPagination(t *testing.T) {
	tests := []struct {
		name       string
		page       int
		limit      int
		wantLimit  int
		wantOffset int
	}{
		{"first page", 1, 20, 20, 0},
		{"third page", 3, 25, 25, 50},
		{"page zero", 0, 20, 20, 0},
		{"negative page", -5, 10, 10, 0},
		{"no limit", 1, 0, 20, 0},
		{"negative limit", 1, -1, 20, 0},
		{"largest limit", 1, 100, 100, 0},
		{"limit too large", 1, 101, 20, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			role := domain.RoleAdmin
			repo := &testutil.MockUserRepository{
				GetAllFn: func(_ context.Context, gotRole *domain.Role, search string, limit, offset int) (*repository.UserPage, error) {
					assert.Equal(t, &role, gotRole)
					assert.Equal(t, "ali", search)
					assert.Equal(t, tt.wantLimit, limit)
					assert.Equal(t, tt.wantOffset, offset)
					return &repository.UserPage{Users: []*domain.User{{ID: "user-1"}}, Total: 7}, nil
				},
			}

			// Only the transaction can reach the repository: the totals and the page are two reads
			transactor := &testutil.MockTransactor{Repos: repository.Repositories{Users: repo}}
			page, err := service.NewUserService(nil, transactor, nil).List(context.Background(), &role, "ali", tt.page, tt.limit)

			require.NoError(t, err)
			assert.Len(t, page.Users, 1)
			assert.Equal(t, 7, page.Total)
		})
	}
}

// Database failures must not look like business errors: the handler logs them and answers 500
func TestUserService_UnexpectedErrorsAreNotAppErrors(t *testing.T) {
	f := newUserFixture(t)
	require.NoError(t, f.db.Close())
	ctx := context.Background()

	calls := map[string]func() error{
		"Create": func() error {
			_, err := f.Create(ctx, dto.CreateUserRequest{Email: "new@test.com", Password: "securepassword", Name: "New", Role: "employee"})
			return err
		},
		"Update":           func() error { _, err := f.Update(ctx, "emp", dto.UpdateUserRequest{Name: "X"}, "admin"); return err },
		"Delete":           func() error { return f.Delete(ctx, "emp", "admin") },
		"GetByID":          func() error { _, err := f.GetByID(ctx, "emp"); return err },
		"List":             func() error { _, err := f.List(ctx, nil, "", 1, 20); return err },
		"UpdateBalance":    func() error { _, err := f.UpdateBalance(ctx, "emp", 5, nil); return err },
		"ResetAllBalances": func() error { _, err := f.ResetAllBalances(ctx, 25); return err },
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call()
			require.Error(t, err)
			var appErr *dto.AppError
			assert.NotErrorAs(t, err, &appErr)
		})
	}
}

func TestUserUpdate_SavesNothingWhenTheLastWriteFails(t *testing.T) {
	f := newUserFixture(t)
	testutil.FailWrites(t, f.db, "UPDATE OF vacation_balance ON users")
	before := f.stored(t, "emp")

	_, err := f.Update(context.Background(), "emp", dto.UpdateUserRequest{Name: "Renamed", VacationBalance: intPtr(5)}, "admin")

	require.ErrorContains(t, err, testutil.WriteFailure)
	var appErr *dto.AppError
	assert.NotErrorAs(t, err, &appErr)
	assert.Equal(t, before, f.stored(t, "emp"))
}
