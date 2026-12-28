package service

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/testutil"
)

type userFixture struct {
	*UserService
	db    *sqlite.DB
	users *sqlite.UserRepository
}

// newUserFixture sets up the employee "emp" and the only admin "admin", with 10 yearly days
// each. Today is monday14June.
func newUserFixture(t *testing.T) *userFixture {
	t.Helper()
	db := testutil.SetupTestDB(t)
	users := sqlite.NewUserRepository(db)
	service := NewUserService(users, db, NewAuthService(users, "test-secret-key-for-jwt-signing"))
	service.now = func() time.Time { return monday14June }

	testutil.CreateTestUser(t, users, "emp", "emp@test.com", "Employee", domain.RoleEmployee, 10)
	testutil.CreateTestUser(t, users, "admin", "admin@test.com", "Admin", domain.RoleAdmin, 10)

	return &userFixture{UserService: service, db: db, users: users}
}

// stored returns the user from the database, or nil if there is none
func (f *userFixture) stored(t *testing.T, id string) *domain.User {
	t.Helper()
	user, err := f.users.GetByID(context.Background(), id)
	require.NoError(t, err)
	return user
}

// left returns what a user has left of the current vacation year, as the API reports it
func (f *userFixture) left(t *testing.T, id string) int {
	t.Helper()
	user, err := f.GetByID(context.Background(), id)
	require.NoError(t, err)
	return user.Balance.Left()
}

// ============================================
// SetPassword
// ============================================

func TestUserSetPassword(t *testing.T) {
	ctx := context.Background()
	f := newUserFixture(t)
	auth := NewAuthService(f.users, "test-secret-key-for-jwt-signing")
	oldToken, _, err := auth.Login(ctx, "emp@test.com", "password123")
	require.NoError(t, err)

	user, err := f.SetPassword(ctx, "emp", "a new password", "admin")

	require.NoError(t, err)
	assert.Equal(t, "emp@test.com", user.Email)
	_, _, err = auth.Login(ctx, "emp@test.com", "password123")
	assertAppError(t, err, dto.ErrInvalidCredentials)
	_, _, err = auth.Login(ctx, "emp@test.com", "a new password")
	require.NoError(t, err)
	claims, err := auth.ParseToken(oldToken)
	require.NoError(t, err)
	_, err = auth.Authenticate(ctx, claims)
	assertAppError(t, err, dto.ErrAuthTokenInvalid)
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
			assertAppError(t, err, tt.code)
		})
	}
	auth := NewAuthService(f.users, "test-secret-key-for-jwt-signing")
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
	auth := NewAuthService(f.users, "test-secret-key-for-jwt-signing")
	svc := NewUserService(users, f.db, auth)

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
	assertAppError(t, err, dto.ErrUserNotFound)
}

// ============================================
// ResetPassword (the command for whoever runs the server)
// ============================================

func TestResetPassword(t *testing.T) {
	ctx := context.Background()
	f := newUserFixture(t)
	auth := NewAuthService(f.users, "test-secret-key-for-jwt-signing")

	password, err := auth.ResetPassword(ctx, "Admin@test.com")
	require.NoError(t, err)
	_, _, err = auth.Login(ctx, "admin@test.com", password)
	require.NoError(t, err)
	_, _, err = auth.Login(ctx, "admin@test.com", "password123")
	assertAppError(t, err, dto.ErrInvalidCredentials)

	another, err := auth.ResetPassword(ctx, "admin@test.com")
	require.NoError(t, err)
	assert.NotEqual(t, password, another)

	_, err = auth.ResetPassword(ctx, "nobody@test.com")
	assertAppError(t, err, dto.ErrUserNotFound)
}

// ============================================
// Create
// ============================================

func TestUserCreate(t *testing.T) {
	f := newUserFixture(t)

	user, err := f.Create(context.Background(), dto.CreateUserRequest{
		Email:      "new@test.com",
		Password:   "securepassword",
		Name:       "New User",
		Role:       "admin",
		YearlyDays: new(30),
		StartDate:  "2024-06-01",
	})

	require.NoError(t, err)
	assert.Equal(t, "new@test.com", user.Email)
	assert.Equal(t, "New User", user.Name)
	assert.Equal(t, domain.RoleAdmin, user.Role)
	assert.Equal(t, new(30), user.YearlyDays)
	assert.Equal(t, domain.Balance{Year: yearOf(2027), Total: 30}, user.Balance)
	require.NotNil(t, user.StartDate)
	assert.Equal(t, "2024-06-01", *user.StartDate)
	assert.Equal(t, domain.DefaultEmailPreferences(), user.EmailPreferences)
	assert.NotContains(t, user.PasswordHash, "securepassword")
	assert.Equal(t, f.stored(t, user.ID), user.User, "returns the user as stored")
}

func TestUserCreate_Balance(t *testing.T) {
	f := newUserFixture(t)
	ctx := context.Background()
	_, err := f.db.Exec("UPDATE settings SET default_vacation_days = 28")
	require.NoError(t, err)

	for name, tt := range map[string]struct {
		yearlyDays, daysLeft *int
		thisYear, nextYear   int
	}{
		"company default":                   {nil, nil, 28, 28},
		"zero is not a missing number":      {new(0), nil, 0, 0},
		"joins during the year":             {nil, new(12), 12, 28},
		"joins during the year, own number": {new(30), new(0), 0, 30},
	} {
		t.Run(name, func(t *testing.T) {
			user, err := f.Create(ctx, dto.CreateUserRequest{
				Email: name + "@test.com", Password: "securepassword", Name: "New User", Role: "employee",
				YearlyDays: tt.yearlyDays, DaysLeft: tt.daysLeft, ExpectedFrom: "2027-01-01",
			})

			require.NoError(t, err)
			assert.Equal(t, tt.yearlyDays, user.YearlyDays)
			assert.Equal(t, domain.Balance{Year: yearOf(2027), Total: tt.thisYear}, user.Balance)
			nextYear, err := sqlite.NewBalanceRepository(f.db).Get(ctx, user.ID, yearOf(2028), monday14June)
			require.NoError(t, err)
			assert.Equal(t, tt.nextYear, nextYear.Balance.Total)
		})
	}
}

// The admin filled in the form before midnight
func TestUserCreate_VacationYearHasEnded(t *testing.T) {
	f := newUserFixture(t)
	f.now = func() time.Time { return time.Date(2028, time.January, 1, 0, 0, 0, 0, time.UTC) }

	_, err := f.Create(context.Background(), dto.CreateUserRequest{
		Email: "new@test.com", Password: "securepassword", Name: "New User", Role: "employee",
		DaysLeft: new(1), ExpectedFrom: "2027-01-01",
	})

	assertAppError(t, err, dto.ErrBalanceChanged)
	assert.ErrorContains(t, err, "from 1 January 2028 to 31 December 2028")
	page, err := f.List(context.Background(), nil, "new@test.com", 1, 20)
	require.NoError(t, err)
	assert.Empty(t, page.Users, "or the admin could not try again")
	assert.Equal(t, yearOf(2028), page.VacationYear)
}

func TestUserCreate_DuplicateEmail(t *testing.T) {
	f := newUserFixture(t)

	user, err := f.Create(context.Background(), dto.CreateUserRequest{
		Email: "emp@test.com", Password: "securepassword", Name: "Copy", Role: "employee",
	})

	assertAppError(t, err, dto.ErrAlreadyExists)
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
		{"yearly days", dto.UpdateUserRequest{YearlyDays: dto.Nullable[int]{Set: true, Value: new(42)}}, func(u *domain.User) { u.YearlyDays = new(42) }},
		{"no yearly days", dto.UpdateUserRequest{YearlyDays: dto.Nullable[int]{Set: true, Value: new(0)}}, func(u *domain.User) { u.YearlyDays = new(0) }},
		{"the company's yearly days", dto.UpdateUserRequest{YearlyDays: dto.Nullable[int]{Set: true}}, func(u *domain.User) { u.YearlyDays = nil }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUserFixture(t)
			want := f.stored(t, "emp")
			tt.change(want)

			updated, err := f.Update(context.Background(), "emp", tt.req, "admin")

			require.NoError(t, err)
			want.UpdatedAt = updated.UpdatedAt
			assert.Equal(t, want, updated.User)
			total := 25 // the company default
			if want.YearlyDays != nil {
				total = *want.YearlyDays
			}
			assert.Equal(t, domain.Balance{Year: yearOf(2027), Total: total}, updated.Balance)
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
		{"own role", "admin", dto.UpdateUserRequest{Role: "employee"}, "admin", dto.ErrForbidden, "cannot modify your own role"},
		{"role of the last admin", "admin", dto.UpdateUserRequest{Role: "employee"}, "someone", dto.ErrForbidden, "cannot demote the last admin"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUserFixture(t)
			emp, admin := f.stored(t, "emp"), f.stored(t, "admin")

			user, err := f.Update(context.Background(), tt.id, tt.req, tt.currentUser)

			assertAppError(t, err, tt.wantCode)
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

			assertAppError(t, err, tt.wantCode)
			assert.Contains(t, err.Error(), tt.wantMessage)
			assert.NotNil(t, f.stored(t, "admin"))
		})
	}
}

// ============================================
// Balances
// ============================================

// correction builds a request from the balance that the user has now
func (f *userFixture) correction(t *testing.T, id string, days int) dto.SetDaysLeftRequest {
	t.Helper()
	user, err := f.GetByID(context.Background(), id)
	require.NoError(t, err)
	return dto.SetDaysLeftRequest{
		DaysLeft:         &days,
		ExpectedFrom:     user.Balance.Year.First.Format(time.DateOnly),
		ExpectedDaysLeft: new(user.Balance.Left()),
	}
}

func TestUserSetDaysLeft(t *testing.T) {
	f := newUserFixture(t)
	ctx := context.Background()
	requests := sqlite.NewVacationRepository(f.db)
	testutil.CreateTestVacation(t, requests, "used", "emp", "2027-03-01", "2027-03-03", 3, domain.StatusApproved)
	testutil.CreateTestVacation(t, requests, "waiting", "emp", "2027-07-05", "2027-07-06", 2, domain.StatusPending)
	before := f.stored(t, "emp")

	// More than the yearly days, none at all, and from there back, always on the same day
	for _, days := range []int{30, 0, 7} {
		user, err := f.SetDaysLeft(ctx, "emp", f.correction(t, "emp", days))
		require.NoError(t, err)
		assert.Equal(t, domain.Balance{Year: yearOf(2027), Total: days + 3, Used: 3, Pending: 2}, user.Balance)
		assert.Equal(t, days, f.left(t, "emp"))
	}
	assert.Equal(t, before, f.stored(t, "emp"), "the yearly days stay as they are")
	assert.Equal(t, 10, f.left(t, "admin"))
	nextYear, err := sqlite.NewBalanceRepository(f.db).Get(ctx, "emp", yearOf(2028), monday14June)
	require.NoError(t, err)
	assert.Equal(t, 10, nextYear.Balance.Total, "the correction ends with the vacation year")

	_, err = f.SetDaysLeft(ctx, "nope", f.correction(t, "emp", 10))
	assertAppError(t, err, dto.ErrUserNotFound)
}

func TestUserSetDaysLeft_ChangedInTheMeantime(t *testing.T) {
	f := newUserFixture(t)
	seen := f.correction(t, "emp", 12)
	testutil.CreateTestVacation(t, sqlite.NewVacationRepository(f.db), "approved", "emp", "2027-07-05", "2027-07-06", 2, domain.StatusApproved)

	_, err := f.SetDaysLeft(context.Background(), "emp", seen)

	assertAppError(t, err, dto.ErrBalanceChanged)
	assert.ErrorContains(t, err, "Days left from 1 January 2027 to 31 December 2027: 8")
	assert.Equal(t, 8, f.left(t, "emp"))
}

// The number of days is the same in the new year, but the correction was meant for the old one
func TestUserSetDaysLeft_VacationYearHasEnded(t *testing.T) {
	f := newUserFixture(t)
	seen := f.correction(t, "emp", 12)
	f.now = func() time.Time { return time.Date(2028, time.January, 1, 0, 0, 0, 0, time.UTC) }
	require.Equal(t, 10, f.left(t, "emp"))

	_, err := f.SetDaysLeft(context.Background(), "emp", seen)

	assertAppError(t, err, dto.ErrBalanceChanged)
	assert.ErrorContains(t, err, "Days left from 1 January 2028 to 31 December 2028: 10")
	assert.Equal(t, 10, f.left(t, "emp"))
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
	assertAppError(t, err, dto.ErrUserNotFound)
}

func TestUserList_Pages(t *testing.T) {
	var users []*domain.UserBalance
	for i := range 45 {
		users = append(users, &domain.UserBalance{
			User:    &domain.User{ID: strconv.Itoa(i)},
			Balance: domain.Balance{Total: 10, Used: 2, Upcoming: 1, Pending: 4},
		})
	}
	tests := []struct {
		name        string
		page, limit int
		wantFirst   string
		wantUsers   int
	}{
		{"first page", 1, 20, "0", 20},
		{"last page", 3, 20, "40", 5},
		{"after the last page", 4, 20, "", 0},
		{"page zero", 0, 20, "0", 20},
		{"negative page", -5, 10, "0", 10},
		{"no limit", 1, 0, "0", 20},
		{"negative limit", 2, -1, "20", 20},
		{"largest limit", 1, 100, "0", 45},
		{"limit too large", 1, 101, "0", 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			role := domain.RoleAdmin
			repo := &testutil.MockBalanceRepository{
				ListFn: func(_ context.Context, gotRole *domain.Role, search string, year domain.VacationYear, today time.Time) ([]*domain.UserBalance, error) {
					assert.Equal(t, &role, gotRole)
					assert.Equal(t, "ali", search)
					assert.Equal(t, domain.VacationYear{First: date("2027-04-01"), Last: date("2028-03-31")}, year)
					assert.Equal(t, date("2027-06-14"), today)
					return users, nil
				},
			}
			settings := &testutil.MockSettingsRepository{GetFn: func(context.Context) (*domain.Settings, error) {
				return &domain.Settings{VacationResetMonth: 4}, nil
			}}
			transactor := &testutil.MockTransactor{Repos: repository.Repositories{Balances: repo, Settings: settings}}
			service := NewUserService(nil, transactor, nil)
			service.now = func() time.Time { return monday14June }

			page, err := service.List(context.Background(), &role, "ali", tt.page, tt.limit)

			require.NoError(t, err)
			require.Len(t, page.Users, tt.wantUsers)
			if tt.wantUsers > 0 {
				assert.Equal(t, tt.wantFirst, page.Users[0].ID)
			}
			assert.Equal(t, 45, page.Total)
			assert.Equal(t, 45*7, page.TotalBalance, "of all pages")
		})
	}
}

// Database failures must not look like business errors: the handler logs them and answers 500
func TestUserService_UnexpectedErrorsAreNotAppErrors(t *testing.T) {
	f := newUserFixture(t)
	correction := f.correction(t, "emp", 5)
	require.NoError(t, f.db.Close())
	ctx := context.Background()

	calls := map[string]func() error{
		"Create": func() error {
			_, err := f.Create(ctx, dto.CreateUserRequest{Email: "new@test.com", Password: "securepassword", Name: "New", Role: "employee"})
			return err
		},
		"Update":      func() error { _, err := f.Update(ctx, "emp", dto.UpdateUserRequest{Name: "X"}, "admin"); return err },
		"Delete":      func() error { return f.Delete(ctx, "emp", "admin") },
		"GetByID":     func() error { _, err := f.GetByID(ctx, "emp"); return err },
		"List":        func() error { _, err := f.List(ctx, nil, "", 1, 20); return err },
		"SetDaysLeft": func() error { _, err := f.SetDaysLeft(ctx, "emp", correction); return err },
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

func TestUserCreate_SavesNothingWhenTheLastWriteFails(t *testing.T) {
	f := newUserFixture(t)
	testutil.FailWrites(t, f.db, "INSERT ON balance_corrections")

	_, err := f.Create(context.Background(), dto.CreateUserRequest{
		Email: "new@test.com", Password: "securepassword", Name: "New", Role: "employee",
		DaysLeft: new(5), ExpectedFrom: "2027-01-01",
	})

	require.ErrorContains(t, err, testutil.WriteFailure)
	var appErr *dto.AppError
	assert.NotErrorAs(t, err, &appErr)
	exists, err := f.users.EmailExists(context.Background(), "new@test.com")
	require.NoError(t, err)
	assert.False(t, exists)
}
