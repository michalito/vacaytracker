package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/handler"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/service"
	"vacaytracker-api/internal/testutil"
)

// ---------------------------------------------------------------------------
// Test setup helpers
// ---------------------------------------------------------------------------

type adminTestDeps struct {
	userRepo     *testutil.MockUserRepository
	vacRepo      *testutil.MockVacationRepository
	balances     *testutil.MockBalanceRepository
	settingsRepo *testutil.MockSettingsRepository
	handler      *handler.AdminHandler
	router       *gin.Engine
}

func setupAdminTest(t *testing.T) *adminTestDeps {
	t.Helper()
	gin.SetMode(gin.TestMode)

	userRepo := &testutil.MockUserRepository{}
	vacRepo := &testutil.MockVacationRepository{}
	settingsRepo := &testutil.MockSettingsRepository{}
	balances := balancesOf(userRepo)
	transactor := &testutil.MockTransactor{
		Repos: repository.Repositories{Users: userRepo, Vacations: vacRepo, Balances: balances, Settings: settingsRepo},
	}

	cfg := &config.Config{
		JWTSecret: "test-secret-key-that-is-at-least-32-chars",
		AppURL:    "http://localhost:3000",
	}

	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	userService := service.NewUserService(userRepo, transactor, authService)
	vacationService := service.NewVacationService(vacRepo, transactor)
	settingsService := service.NewSettingsService(settingsRepo, transactor)
	emailService := service.NewEmailService(cfg, userRepo)
	newsletterService := service.NewNewsletterService(transactor, emailService)

	h := handler.NewAdminHandler(userService, vacationService, settingsService, emailService, newsletterService)

	r := gin.New()
	admin := r.Group("/api/admin")
	admin.Use(signedIn("admin-1", domain.RoleAdmin))
	{
		admin.GET("/users", h.ListUsers)
		admin.POST("/users", h.CreateUser)
		admin.GET("/users/:id", h.GetUser)
		admin.PUT("/users/:id", h.UpdateUser)
		admin.DELETE("/users/:id", h.DeleteUser)
		admin.PUT("/users/:id/balance", h.UpdateBalance)
		admin.GET("/vacation/pending", h.ListPending)
		admin.PUT("/vacation/:id/review", h.Review)
		admin.GET("/settings", h.GetSettings)
		admin.PUT("/settings", h.UpdateSettings)
	}

	return &adminTestDeps{
		userRepo:     userRepo,
		vacRepo:      vacRepo,
		balances:     balances,
		settingsRepo: settingsRepo,
		handler:      h,
		router:       r,
	}
}

// balancesOf returns a balance repository for the users of another one. None of them has requested
// any days.
func balancesOf(users *testutil.MockUserRepository) *testutil.MockBalanceRepository {
	corrections := 0
	return &testutil.MockBalanceRepository{
		GetFn: func(ctx context.Context, userID string, year domain.VacationYear, _ time.Time) (*domain.UserBalance, error) {
			user, err := users.GetByID(ctx, userID)
			if user == nil || err != nil {
				return nil, err
			}
			total := domain.DefaultSettings().DefaultVacationDays
			if user.YearlyDays != nil {
				total = *user.YearlyDays
			}
			return &domain.UserBalance{User: user, Balance: domain.Balance{Year: year, Total: total + corrections}}, nil
		},
		CorrectFn: func(_ context.Context, _ string, _ time.Time, days int) error {
			corrections += days
			return nil
		},
	}
}

// sampleUser builds a domain.User for testing.
func sampleUser(id, email, name string, role domain.Role, yearlyDays int) *domain.User {
	now := time.Now()
	return &domain.User{
		ID:               id,
		Email:            email,
		Name:             name,
		Role:             role,
		YearlyDays:       &yearlyDays,
		PasswordHash:     "$2a$04$fakehashfortest",
		EmailPreferences: domain.DefaultEmailPreferences(),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

// sampleVacation builds a domain.VacationRequest for testing.
func sampleVacation(id, userID string, status domain.VacationStatus, totalDays int) *domain.VacationRequest {
	now := time.Now()
	return &domain.VacationRequest{
		ID:        id,
		UserID:    userID,
		UserName:  "Test Employee",
		UserEmail: "employee@test.com",
		StartDate: "2026-03-01",
		EndDate:   "2026-03-05",
		Days:      testutil.Days("2026-03-01", totalDays),
		Status:    status,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// ===================================================================
// ListUsers tests
// ===================================================================

func TestAdminListUsers_Success(t *testing.T) {
	deps := setupAdminTest(t)

	deps.balances.ListFn = func(_ context.Context, _ *domain.Role, _ string, year domain.VacationYear, _ time.Time) ([]*domain.UserBalance, error) {
		return []*domain.UserBalance{
			{
				User:    sampleUser("u1", "alice@test.com", "Alice", domain.RoleEmployee, 20),
				Balance: domain.Balance{Year: year, Total: 21, Used: 3, Upcoming: 4, Pending: 5},
			},
			{User: &domain.User{ID: "u2", Role: domain.RoleAdmin}, Balance: domain.Balance{Year: year, Total: 25}},
		}, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.UserListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Len(t, resp.Users, 2)
	require.NotNil(t, resp.Pagination)
	assert.Equal(t, 1, resp.Pagination.Page)
	assert.Equal(t, 20, resp.Pagination.Limit)
	assert.Equal(t, 2, resp.Pagination.Total)
	assert.Equal(t, 1, resp.Pagination.TotalPages)
	assert.Equal(t, 14+25, resp.TotalBalance)
	thisYear := strconv.Itoa(time.Now().Year())
	assert.Equal(t, dto.VacationYearResponse{From: thisYear + "-01-01", To: thisYear + "-12-31"}, resp.VacationYear)
	assert.Equal(t, "u1", resp.Users[0].ID)
	assert.Equal(t, 20, *resp.Users[0].YearlyDays)
	year := time.Now().Format("2006")
	assert.Equal(t, &dto.BalanceResponse{
		From: year + "-01-01", To: year + "-12-31", Total: 21, Used: 3, Upcoming: 4, Pending: 5, Left: 14, Available: 9,
	}, resp.Users[0].Balance)
	assert.Equal(t, "u2", resp.Users[1].ID)
	assert.Nil(t, resp.Users[1].YearlyDays)
}

func TestAdminListUsers_WithRoleFilter(t *testing.T) {
	deps := setupAdminTest(t)

	var capturedRole *domain.Role
	deps.balances.ListFn = func(_ context.Context, role *domain.Role, _ string, _ domain.VacationYear, _ time.Time) ([]*domain.UserBalance, error) {
		capturedRole = role
		return []*domain.UserBalance{{User: sampleUser("u1", "alice@test.com", "Alice", domain.RoleEmployee, 20)}}, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users?role=employee", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	require.NotNil(t, capturedRole)
	assert.Equal(t, domain.RoleEmployee, *capturedRole)

	var resp dto.UserListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Len(t, resp.Users, 1)
}

func TestAdminListUsers_InvalidRole(t *testing.T) {
	deps := setupAdminTest(t)

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users?role=invalid", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrValidation, resp.Code)
	assert.Contains(t, resp.Message, "Invalid role")
}

// ===================================================================
// CreateUser tests
// ===================================================================

func TestAdminCreateUser_Success(t *testing.T) {
	deps := setupAdminTest(t)

	deps.userRepo.EmailExistsFn = func(ctx context.Context, email string) (bool, error) {
		return false, nil
	}
	deps.userRepo.CreateFn = func(ctx context.Context, user *domain.User) error {
		deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
			return user, nil
		}
		return nil
	}

	body := `{"email":"new@test.com","password":"securePass1","name":"New User","role":"employee"}`
	req := httptest.NewRequest(http.MethodPost, "/api/admin/users", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp dto.ManagedUserResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "new@test.com", resp.Email)
	assert.Equal(t, "New User", resp.Name)
	assert.Equal(t, "employee", resp.Role)
	assert.Nil(t, resp.YearlyDays)
	assert.Equal(t, 25, resp.Balance.Left) // default
}

func TestAdminCreateUser_InvalidBody(t *testing.T) {
	deps := setupAdminTest(t)

	for name, body := range map[string]string{
		"missing fields":                         `{"email":"notanemail"}`,
		"a start date in the format of requests": `{"email":"new@test.com","password":"securePass1","name":"New User","role":"employee","startDate":"15/01/2024"}`,
		"a line break in a password":             `{"email":"new@test.com","password":"securePass1\n","name":"New User","role":"employee"}`,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/admin/users", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			deps.router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code)

			var resp dto.ErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			assert.Equal(t, dto.ErrValidation, resp.Code)
		})
	}
}

// These are email addresses, but the login form does not take them
func TestAdminUsers_RefuseEmailsThatBrowsersRefuse(t *testing.T) {
	deps := setupAdminTest(t)

	for _, email := range []string{
		"andré@example.com",
		"a@münchen.de",
		`\"anna\"@example.com`,
		"a@exam~ple.org",
		"a@foo.-bar.org",
		"a@" + strings.Repeat("b", 64) + ".org",
	} {
		for _, request := range [][3]string{
			{http.MethodPost, "/api/admin/users", `{"email":"` + email + `","password":"securePass1","name":"New User","role":"employee"}`},
			{http.MethodPut, "/api/admin/users/user-42", `{"email":"` + email + `"}`},
		} {
			method, body := request[0], request[2]
			req := httptest.NewRequest(method, request[1], strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			deps.router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code, method+body)
			assert.Contains(t, w.Body.String(), "Email", method+body)
		}
	}
}

func TestAdminCreateUser_DaysLeftNeedTheVacationYear(t *testing.T) {
	for _, daysLeft := range []string{"0", "12"} {
		deps := setupAdminTest(t)
		body := `{"email":"new@test.com","password":"securePass1","name":"New User","role":"employee","daysLeft":` + daysLeft + `}`
		req := httptest.NewRequest(http.MethodPost, "/api/admin/users", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		deps.router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "ExpectedFrom")
	}
}

func TestAdminCreateUser_DuplicateEmail(t *testing.T) {
	deps := setupAdminTest(t)

	deps.userRepo.EmailExistsFn = func(ctx context.Context, email string) (bool, error) {
		return true, nil
	}

	body := `{"email":"exists@test.com","password":"securePass1","name":"Dup User","role":"employee"}`
	req := httptest.NewRequest(http.MethodPost, "/api/admin/users", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusConflict, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrAlreadyExists, resp.Code)
}

// ===================================================================
// GetUser tests
// ===================================================================

func TestAdminGetUser_Success(t *testing.T) {
	deps := setupAdminTest(t)

	user := sampleUser("user-42", "jane@test.com", "Jane Doe", domain.RoleEmployee, 18)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		if id == "user-42" {
			return user, nil
		}
		return nil, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users/user-42", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.ManagedUserResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "user-42", resp.ID)
	assert.Equal(t, "jane@test.com", resp.Email)
	assert.Equal(t, "Jane Doe", resp.Name)
	assert.Equal(t, 18, resp.Balance.Left)
}

func TestAdminGetUser_NotFound(t *testing.T) {
	deps := setupAdminTest(t)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		return nil, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users/nonexistent", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrUserNotFound, resp.Code)
}

// ===================================================================
// UpdateUser tests
// ===================================================================

func TestAdminUpdateUser_Success(t *testing.T) {
	deps := setupAdminTest(t)

	user := sampleUser("user-42", "old@test.com", "Old Name", domain.RoleEmployee, 20)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		if id == "user-42" {
			return user, nil
		}
		return nil, nil
	}
	deps.userRepo.EmailExistsExcludingFn = func(ctx context.Context, email, excludeID string) (bool, error) {
		return false, nil
	}
	deps.userRepo.UpdateProfileFn = func(ctx context.Context, u *domain.User) error {
		return nil
	}

	body := `{"name":"New Name","email":"new@test.com"}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/users/user-42", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.UserResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "user-42", resp.ID)
	assert.Equal(t, "New Name", resp.Name)
	assert.Equal(t, "new@test.com", resp.Email)
}

func TestAdminUpdateUser_NotFound(t *testing.T) {
	deps := setupAdminTest(t)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		return nil, nil
	}

	body := `{"name":"New Name"}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/users/nonexistent", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrUserNotFound, resp.Code)
}

func TestAdminUpdateUser_InvalidBody(t *testing.T) {
	deps := setupAdminTest(t)

	for _, body := range []string{`{"role":"superuser"}`, `{"startDate":"15/01/2024"}`, `{"startDate":"2024-02-30"}`} {
		t.Run(body, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/api/admin/users/user-42", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			deps.router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code)

			var resp dto.ErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			assert.Equal(t, dto.ErrValidation, resp.Code)
		})
	}
}

func TestAdminUpdateUser_StartDate(t *testing.T) {
	for body, want := range map[string]*string{
		`{"startDate":"2025-03-01"}`: new("2025-03-01"),
		`{"startDate":""}`:           nil,
		`{"name":"Renamed"}`:         new("2024-01-15"),
	} {
		t.Run(body, func(t *testing.T) {
			deps := setupAdminTest(t)
			user := sampleUser("user-42", "emp@test.com", "Employee", domain.RoleEmployee, 20)
			user.StartDate = new("2024-01-15")
			deps.userRepo.GetByIDFn = func(context.Context, string) (*domain.User, error) { return user, nil }
			deps.userRepo.UpdateProfileFn = func(context.Context, *domain.User) error { return nil }

			req := httptest.NewRequest(http.MethodPut, "/api/admin/users/user-42", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			deps.router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
			assert.Equal(t, want, user.StartDate)
		})
	}
}

// ===================================================================
// DeleteUser tests
// ===================================================================

func TestAdminDeleteUser_Success(t *testing.T) {
	deps := setupAdminTest(t)

	user := sampleUser("user-42", "target@test.com", "Target User", domain.RoleEmployee, 20)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		if id == "user-42" {
			return user, nil
		}
		return nil, nil
	}
	deps.userRepo.DeleteFn = func(ctx context.Context, id string) error {
		return nil
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/users/user-42", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.MessageResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "User deleted successfully", resp.Message)
}

func TestAdminDeleteUser_CannotDeleteSelf(t *testing.T) {
	deps := setupAdminTest(t)

	// The auth context sets userID to "admin-1", so deleting "admin-1" = self-delete
	req := httptest.NewRequest(http.MethodDelete, "/api/admin/users/admin-1", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrForbidden, resp.Code)
	assert.Contains(t, resp.Message, "cannot delete your own account")
}

func TestAdminDeleteUser_NotFound(t *testing.T) {
	deps := setupAdminTest(t)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		return nil, nil
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/users/nonexistent", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrUserNotFound, resp.Code)
}

// ===================================================================
// UpdateBalance tests
// ===================================================================

// correctionOf returns the body for a correction by an admin who has seen a balance of this year
func correctionOf(left int, daysLeft string) string {
	return fmt.Sprintf(`{"daysLeft":%s,"expectedFrom":"%d-01-01","expectedDaysLeft":%d}`, daysLeft, time.Now().Year(), left)
}

func TestAdminUpdateBalance_Success(t *testing.T) {
	deps := setupAdminTest(t)

	user := sampleUser("user-42", "emp@test.com", "Employee", domain.RoleEmployee, 20)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		if id == "user-42" {
			return user, nil
		}
		return nil, nil
	}

	body := correctionOf(20, "30")
	req := httptest.NewRequest(http.MethodPut, "/api/admin/users/user-42/balance", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.ManagedUserResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "user-42", resp.ID)
	assert.Equal(t, 30, resp.Balance.Left)
}

func TestAdminUpdateBalance_UserNotFound(t *testing.T) {
	deps := setupAdminTest(t)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		return nil, nil
	}

	body := correctionOf(20, "30")
	req := httptest.NewRequest(http.MethodPut, "/api/admin/users/nonexistent/balance", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrUserNotFound, resp.Code)
}

func TestAdminUpdateBalance_InvalidBody(t *testing.T) {
	for name, body := range map[string]string{
		"empty":                     `{}`,
		"without the days left":     `{"expectedFrom":"2027-01-01","expectedDaysLeft":20}`,
		"without the vacation year": `{"daysLeft":30,"expectedDaysLeft":20}`,
		"without the expected days": `{"daysLeft":30,"expectedFrom":"2027-01-01"}`,
		"another date format":       `{"daysLeft":30,"expectedFrom":"01/01/2027","expectedDaysLeft":20}`,
	} {
		t.Run(name, func(t *testing.T) {
			deps := setupAdminTest(t)
			req := httptest.NewRequest(http.MethodPut, "/api/admin/users/user-42/balance", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			deps.router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code)
			var resp dto.ErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			assert.Equal(t, dto.ErrValidation, resp.Code)
		})
	}
}

// Ignoring a field that the API does not know would report success for something it did not do
func TestAdmin_RefusesUnknownFields(t *testing.T) {
	for name, request := range map[string][3]string{
		"balance of a user before vacation years": {http.MethodPut, "/api/admin/users/user-42", `{"name":"X","vacationBalance":8,"expectedBalance":20}`},
		"new user before vacation years": {http.MethodPost, "/api/admin/users",
			`{"email":"new@test.com","password":"securePass1","name":"New User","role":"employee","vacationBalance":8}`},
		"misspelled": {http.MethodPut, "/api/admin/users/user-42/balance",
			`{"daysLeft":5,"expectedFrom":"2027-01-01","expectedDaysLeft":20,"expectedBalance":99}`},
	} {
		t.Run(name, func(t *testing.T) {
			deps := setupAdminTest(t)
			deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
				t.Error("must not get as far as the service")
				return nil, nil
			}
			req := httptest.NewRequest(request[0], request[1], strings.NewReader(request[2]))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			deps.router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		})
	}
}

// The expected number of 0 checks that it is not mistaken for a missing one
func TestAdminUpdateBalance_ChangedInTheMeantime(t *testing.T) {
	deps := setupAdminTest(t)
	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		return sampleUser("user-42", "emp@test.com", "Employee", domain.RoleEmployee, 20), nil
	}
	deps.balances.CorrectFn = func(context.Context, string, time.Time, int) error {
		t.Error("must not correct the balance")
		return nil
	}

	body := correctionOf(0, "30")
	req := httptest.NewRequest(http.MethodPut, "/api/admin/users/user-42/balance", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusConflict, w.Code)
	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrBalanceChanged, resp.Code)
	assert.Equal(t, map[string]any{"from": fmt.Sprintf("%d-01-01", time.Now().Year()), "left": 20.0}, resp.Details)
}

// null is a value for the yearly days, so it must not be mistaken for a missing field
func TestAdminUpdateUser_YearlyDays(t *testing.T) {
	for body, want := range map[string]*int{
		`{"name":"Renamed"}`:   new(20),
		`{"yearlyDays":28}`:    new(28),
		`{"yearlyDays":0}`:     new(0),
		`{"yearlyDays":null}`:  nil,
		`{"yearlyDays": null}`: nil,
	} {
		t.Run(body, func(t *testing.T) {
			deps := setupAdminTest(t)
			user := sampleUser("user-42", "emp@test.com", "Employee", domain.RoleEmployee, 20)
			deps.userRepo.GetByIDFn = func(context.Context, string) (*domain.User, error) { return user, nil }

			req := httptest.NewRequest(http.MethodPut, "/api/admin/users/user-42", strings.NewReader(body))
			w := httptest.NewRecorder()
			deps.router.ServeHTTP(w, req)

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var resp dto.ManagedUserResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			assert.Equal(t, want, resp.YearlyDays)
		})
	}
}

// ===================================================================
// ListPending tests
// ===================================================================

func TestAdminListPending_Success(t *testing.T) {
	deps := setupAdminTest(t)

	pending := []*domain.VacationRequest{
		sampleVacation("vac-1", "user-10", domain.StatusPending, 3),
		sampleVacation("vac-2", "user-20", domain.StatusPending, 5),
	}

	deps.vacRepo.ListPendingFn = func(ctx context.Context) ([]*domain.VacationRequest, error) {
		return pending, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/vacation/pending", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.VacationListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 2, resp.Total)
	assert.Len(t, resp.Requests, 2)
	assert.Equal(t, "vac-1", resp.Requests[0].ID)
	assert.Equal(t, "pending", resp.Requests[0].Status)
	assert.Equal(t, "vac-2", resp.Requests[1].ID)
}

// ===================================================================
// Review tests
// ===================================================================

func TestAdminReview_ApproveSuccess(t *testing.T) {
	deps := setupAdminTest(t)

	vacation := sampleVacation("vac-1", "user-10", domain.StatusPending, 3)
	user := sampleUser("user-10", "emp@test.com", "Employee", domain.RoleEmployee, 20)

	approvedVacation := *vacation
	approvedVacation.Status = domain.StatusApproved

	callCount := 0
	deps.vacRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.VacationRequest, error) {
		if id == "vac-1" {
			callCount++
			// First call: pending (for Approve check); subsequent calls: approved (after update)
			if callCount <= 1 {
				return vacation, nil
			}
			return &approvedVacation, nil
		}
		return nil, nil
	}

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		if id == "user-10" {
			return user, nil
		}
		return nil, nil
	}

	deps.vacRepo.ReviewFn = func(ctx context.Context, id string, status domain.VacationStatus, reviewedBy string, rejectionReason *string) error {
		assert.Equal(t, "vac-1", id)
		assert.Equal(t, domain.StatusApproved, status)
		assert.Equal(t, "admin-1", reviewedBy)
		assert.Nil(t, rejectionReason)
		return nil
	}

	body := `{"status":"approved"}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/vacation/vac-1/review", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.VacationRequestResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "vac-1", resp.ID)
	assert.Equal(t, "approved", resp.Status)
}

func TestAdminReview_RejectSuccess(t *testing.T) {
	deps := setupAdminTest(t)

	vacation := sampleVacation("vac-2", "user-10", domain.StatusPending, 5)

	rejectedVacation := *vacation
	rejectedVacation.Status = domain.StatusRejected
	reason := "Project deadline conflict"
	rejectedVacation.RejectionReason = &reason

	callCount := 0
	deps.vacRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.VacationRequest, error) {
		if id == "vac-2" {
			callCount++
			if callCount <= 1 {
				return vacation, nil
			}
			return &rejectedVacation, nil
		}
		return nil, nil
	}

	deps.vacRepo.ReviewFn = func(ctx context.Context, id string, status domain.VacationStatus, reviewedBy string, rejectionReason *string) error {
		assert.Equal(t, "vac-2", id)
		assert.Equal(t, domain.StatusRejected, status)
		assert.Equal(t, "admin-1", reviewedBy)
		require.NotNil(t, rejectionReason)
		assert.Equal(t, "Project deadline conflict", *rejectionReason)
		return nil
	}

	// For reject, the user repo GetByID is called in the async sendReviewEmail goroutine.
	// We set it up to avoid nil pointer issues but it does not affect the HTTP response.
	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		return sampleUser(id, "emp@test.com", "Employee", domain.RoleEmployee, 20), nil
	}

	body := `{"status":"rejected","reason":"Project deadline conflict"}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/vacation/vac-2/review", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.VacationRequestResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "vac-2", resp.ID)
	assert.Equal(t, "rejected", resp.Status)
}

func TestAdminReview_InvalidBody(t *testing.T) {
	deps := setupAdminTest(t)

	// Status must be "approved" or "rejected"
	body := `{"status":"cancelled"}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/vacation/vac-1/review", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrValidation, resp.Code)
}

// ===================================================================
// GetSettings tests
// ===================================================================

func TestAdminGetSettings_Success(t *testing.T) {
	deps := setupAdminTest(t)

	settings := domain.DefaultSettings()
	settings.DefaultVacationDays = 30
	settings.VacationResetMonth = 4

	deps.settingsRepo.GetFn = func(ctx context.Context) (*domain.Settings, error) {
		return &settings, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/settings", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.SettingsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 30, resp.DefaultVacationDays)
	assert.Equal(t, 4, resp.VacationResetMonth)
	assert.True(t, resp.WeekendPolicy.ExcludeWeekends)
}

// ===================================================================
// UpdateSettings tests
// ===================================================================

func TestAdminUpdateSettings_Success(t *testing.T) {
	deps := setupAdminTest(t)

	settings := domain.DefaultSettings()

	callCount := 0
	deps.settingsRepo.GetFn = func(ctx context.Context) (*domain.Settings, error) {
		callCount++
		if callCount == 1 {
			// First call: return current settings
			return &settings, nil
		}
		// Second call: return updated settings (after update)
		updated := settings
		updated.DefaultVacationDays = 30
		updated.VacationResetMonth = 6
		return &updated, nil
	}

	var updatedSettings *domain.Settings
	deps.settingsRepo.UpdateFn = func(ctx context.Context, s *domain.Settings) error {
		updatedSettings = s
		return nil
	}

	body := `{"defaultVacationDays":30,"vacationResetMonth":6}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	// Verify Update was called with the right values
	require.NotNil(t, updatedSettings)
	assert.Equal(t, 30, updatedSettings.DefaultVacationDays)
	assert.Equal(t, 6, updatedSettings.VacationResetMonth)

	var resp dto.SettingsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 30, resp.DefaultVacationDays)
	assert.Equal(t, 6, resp.VacationResetMonth)
}

func TestAdminUpdateSettings_InvalidBody(t *testing.T) {
	for name, body := range map[string]string{
		"month":                       `{"vacationResetMonth":13}`,
		"weekday above the range":     `{"weekendPolicy":{"excludedDays":[7]}}`,
		"weekday below the range":     `{"weekendPolicy":{"excludedDays":[-1]}}`,
		"the same weekday twice":      `{"weekendPolicy":{"excludedDays":[6,6]}}`,
		"no weekday left for a leave": `{"weekendPolicy":{"excludedDays":[0,1,2,3,4,5,6]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			deps := setupAdminTest(t)
			req := httptest.NewRequest(http.MethodPut, "/api/admin/settings", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			deps.router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code)

			var resp dto.ErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			assert.Equal(t, dto.ErrValidation, resp.Code)
		})
	}
}

// ===================================================================
// Additional edge-case tests
// ===================================================================

func TestAdminListUsers_WithPagination(t *testing.T) {
	deps := setupAdminTest(t)
	deps.balances.ListFn = func(context.Context, *domain.Role, string, domain.VacationYear, time.Time) ([]*domain.UserBalance, error) {
		users := make([]*domain.UserBalance, 25)
		for i := range users {
			users[i] = &domain.UserBalance{User: &domain.User{ID: fmt.Sprint("u", i)}, Balance: domain.Balance{Total: 2}}
		}
		return users, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users?page=3&limit=10", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp dto.UserListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, &dto.PaginationInfo{Page: 3, Limit: 10, Total: 25, TotalPages: 3}, resp.Pagination)
	assert.Equal(t, 50, resp.TotalBalance)
	require.Len(t, resp.Users, 5)
	assert.Equal(t, "u20", resp.Users[0].ID)
}

func TestAdminReview_VacationNotFound(t *testing.T) {
	deps := setupAdminTest(t)

	deps.vacRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.VacationRequest, error) {
		return nil, nil
	}

	body := `{"status":"approved"}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/vacation/nonexistent/review", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrRequestNotFound, resp.Code)
}

func TestAdminReview_AlreadyProcessed(t *testing.T) {
	deps := setupAdminTest(t)

	// Vacation is already approved, cannot be reviewed again
	vacation := sampleVacation("vac-1", "user-10", domain.StatusApproved, 3)

	deps.vacRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.VacationRequest, error) {
		if id == "vac-1" {
			return vacation, nil
		}
		return nil, nil
	}

	body := `{"status":"rejected","reason":"too late"}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/vacation/vac-1/review", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusConflict, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrRequestAlreadyProcessed, resp.Code)
}

func TestAdminGetSettings_RepoError(t *testing.T) {
	deps := setupAdminTest(t)

	deps.settingsRepo.GetFn = func(ctx context.Context) (*domain.Settings, error) {
		return nil, fmt.Errorf("database connection lost")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/settings", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrInternal, resp.Code)
}

func TestAdminUpdateSettings_WeekendPolicy(t *testing.T) {
	deps := setupAdminTest(t)

	settings := domain.DefaultSettings()

	callCount := 0
	deps.settingsRepo.GetFn = func(ctx context.Context) (*domain.Settings, error) {
		callCount++
		if callCount == 1 {
			return &settings, nil
		}
		updated := settings
		updated.WeekendPolicy.ExcludeWeekends = false
		return &updated, nil
	}
	deps.settingsRepo.UpdateFn = func(ctx context.Context, s *domain.Settings) error {
		return nil
	}

	body := `{"weekendPolicy":{"excludeWeekends":false}}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.SettingsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.False(t, resp.WeekendPolicy.ExcludeWeekends)
}

func TestAdminDeleteUser_LastAdmin(t *testing.T) {
	deps := setupAdminTest(t)

	// Target is a different admin, but they are the last admin.
	user := sampleUser("other-admin", "otheradmin@test.com", "Other Admin", domain.RoleAdmin, 25)

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		if id == "other-admin" {
			return user, nil
		}
		return nil, nil
	}
	deps.userRepo.CountByRoleFn = func(ctx context.Context, role domain.Role) (int, error) {
		if role == domain.RoleAdmin {
			return 1, nil // only one admin left
		}
		return 0, nil
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/users/other-admin", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrForbidden, resp.Code)
	assert.Contains(t, resp.Message, "last admin")
}

func TestAdminCreateUser_WithCustomBalance(t *testing.T) {
	deps := setupAdminTest(t)

	deps.userRepo.EmailExistsFn = func(ctx context.Context, email string) (bool, error) {
		return false, nil
	}
	deps.userRepo.CreateFn = func(ctx context.Context, user *domain.User) error {
		deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
			return user, nil
		}
		return nil
	}

	body := fmt.Sprintf(`{"email":"custom@test.com","password":"securePass1","name":"Custom Balance","role":"employee",
		"yearlyDays":30,"daysLeft":15,"expectedFrom":"%d-01-01"}`, time.Now().Year())
	req := httptest.NewRequest(http.MethodPost, "/api/admin/users", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp dto.ManagedUserResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 30, *resp.YearlyDays)
	assert.Equal(t, 15, resp.Balance.Left)
}

func TestAdminListPending_Empty(t *testing.T) {
	deps := setupAdminTest(t)

	deps.vacRepo.ListPendingFn = func(ctx context.Context) ([]*domain.VacationRequest, error) {
		return []*domain.VacationRequest{}, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/vacation/pending", nil)
	w := httptest.NewRecorder()
	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp dto.VacationListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 0, resp.Total)
	assert.Len(t, resp.Requests, 0)
}

func TestAdminReview_ApproveInsufficientBalance(t *testing.T) {
	deps := setupAdminTest(t)

	vacation := sampleVacation("vac-1", "user-10", domain.StatusPending, 10)
	// User only has 5 days left, but request is for 10
	user := sampleUser("user-10", "emp@test.com", "Employee", domain.RoleEmployee, 5)

	deps.vacRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.VacationRequest, error) {
		if id == "vac-1" {
			return vacation, nil
		}
		return nil, nil
	}

	deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
		if id == "user-10" {
			return user, nil
		}
		return nil, nil
	}

	body := `{"status":"approved"}`
	req := httptest.NewRequest(http.MethodPut, "/api/admin/vacation/vac-1/review", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	deps.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, dto.ErrInsufficientBalance, resp.Code)
}

// ===================================================================
// Limits, the same wherever days can be set
// ===================================================================

func TestAdminDayLimits(t *testing.T) {
	const newUser = `{"email":"new@test.com","password":"securePass1","name":"New User","role":"employee",`
	routes := []struct {
		name, method, path, body string
		okStatus                 int
	}{
		{"yearly days of a new user", http.MethodPost, "/api/admin/users", newUser + `"yearlyDays":%s}`, http.StatusCreated},
		{"days left of a new user", http.MethodPost, "/api/admin/users", newUser + fmt.Sprintf(`"expectedFrom":"%d-01-01",`, time.Now().Year()) + `"daysLeft":%s}`, http.StatusCreated},
		{"yearly days", http.MethodPut, "/api/admin/users/user-42", `{"yearlyDays":%s}`, http.StatusOK},
		{"days left", http.MethodPut, "/api/admin/users/user-42/balance", correctionOf(20, "%s"), http.StatusOK},
	}
	numbers := map[string]bool{"0": true, "365": true, "-1": false, "366": false, "1.5": false, `"1"`: false}

	for _, route := range routes {
		for number, valid := range numbers {
			t.Run(route.name+" "+number, func(t *testing.T) {
				deps := setupAdminTest(t)
				deps.userRepo.GetByIDFn = func(ctx context.Context, id string) (*domain.User, error) {
					return sampleUser(id, "emp@test.com", "Employee", domain.RoleEmployee, 20), nil
				}

				req := httptest.NewRequest(route.method, route.path, strings.NewReader(fmt.Sprintf(route.body, number)))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				deps.router.ServeHTTP(w, req)

				if valid {
					assert.Equal(t, route.okStatus, w.Code, w.Body.String())
				} else {
					assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
				}
			})
		}
	}
}
