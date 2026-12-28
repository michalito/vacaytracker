package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/server"
	"vacaytracker-api/internal/testutil"
)

// app is the complete application on a database of its own
type app struct {
	t       *testing.T
	users   *sqlite.UserRepository
	server  *server.Server
	handler http.Handler
}

// newApp creates the application without email, unless the options change its configuration
func newApp(t *testing.T, options ...func(*config.Config)) *app {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testutil.SetupTestDB(t)
	cfg := &config.Config{
		Port:          "0",
		Env:           "production",
		AppURL:        "https://vacay.example.com",
		JWTSecret:     "test-secret-key-that-is-at-least-32-chars",
		AdminEmail:    "admin@example.com",
		AdminName:     "Captain",
		AdminPassword: "password123",
	}
	for _, option := range options {
		option(cfg)
	}
	s, err := server.New(context.Background(), cfg, db)
	require.NoError(t, err)
	return &app{t, sqlite.NewUserRepository(db), s, s.Handler()}
}

// request sends a JSON request, signed in if there is a token
func (a *app) request(method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

func (a *app) login(email, password string) *httptest.ResponseRecorder {
	return a.request(http.MethodPost, "/api/auth/login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password))
}

// token signs a user in who has the password of testutil.CreateTestUser
func (a *app) token(email string) string {
	a.t.Helper()
	rec := a.login(email, "password123")
	require.Equal(a.t, http.StatusOK, rec.Code, rec.Body.String())
	var body dto.LoginResponse
	require.NoError(a.t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Token
}

func (a *app) createUser(id string, role domain.Role) *domain.User {
	return testutil.CreateTestUser(a.t, a.users, id, id+"@example.com", id, role, 20)
}

// A new route is behind the login unless it is added to this list
func TestRoutes_RequireLogin(t *testing.T) {
	public := map[string]bool{"GET /health": true, "POST /api/auth/login": true}
	a := newApp(t)

	routes := a.handler.(*gin.Engine).Routes()
	require.Greater(t, len(routes), 20)
	for _, route := range routes {
		if public[route.Method+" "+route.Path] {
			continue
		}
		rec := a.request(route.Method, route.Path, "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s", route.Method, route.Path)
	}
}

func TestRoutes_AdminOnly(t *testing.T) {
	a := newApp(t)
	a.createUser("anna", domain.RoleEmployee)
	token := a.token("anna@example.com")

	for _, route := range a.handler.(*gin.Engine).Routes() {
		if !strings.HasPrefix(route.Path, "/api/admin") {
			continue
		}
		rec := a.request(route.Method, route.Path, token, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s", route.Method, route.Path)
	}
}

func TestSession_FollowsTheUser(t *testing.T) {
	ctx := context.Background()

	t.Run("a demoted admin loses access at once", func(t *testing.T) {
		a := newApp(t)
		ben := a.createUser("ben", domain.RoleAdmin)
		token := a.token(ben.Email)
		require.Equal(t, http.StatusOK, a.request(http.MethodGet, "/api/admin/users", token, "").Code)

		ben.Role = domain.RoleEmployee
		require.NoError(t, a.users.UpdateProfile(ctx, ben))

		assert.Equal(t, http.StatusForbidden, a.request(http.MethodGet, "/api/admin/users", token, "").Code)
		assert.Equal(t, http.StatusOK, a.request(http.MethodGet, "/api/auth/me", token, "").Code)
	})

	t.Run("a deleted user is signed out", func(t *testing.T) {
		a := newApp(t)
		ben := a.createUser("ben", domain.RoleAdmin)
		token := a.token(ben.Email)

		require.NoError(t, a.users.Delete(ctx, ben.ID))

		assert.Equal(t, http.StatusUnauthorized, a.request(http.MethodGet, "/api/admin/users", token, "").Code)
	})

	t.Run("a password change ends the other sessions", func(t *testing.T) {
		a := newApp(t)
		a.createUser("anna", domain.RoleEmployee)
		here, elsewhere := a.token("anna@example.com"), a.token("anna@example.com")

		rec := a.request(http.MethodPut, "/api/auth/password", here, `{"currentPassword":"password123","newPassword":"password456"}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body dto.ChangePasswordResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))

		assert.Equal(t, http.StatusUnauthorized, a.request(http.MethodGet, "/api/auth/me", elsewhere, "").Code)
		assert.Equal(t, http.StatusOK, a.request(http.MethodGet, "/api/auth/me", body.Token, "").Code)
	})
}

func TestLimits_CountPerUserAndFailedLogin(t *testing.T) {
	a := newApp(t)
	a.createUser("anna", domain.RoleEmployee)
	a.createUser("ben", domain.RoleEmployee)

	// All requests of a test come from one address, like those of an office
	anna, ben := a.token("anna@example.com"), a.token("ben@example.com")
	for range 100 {
		require.Equal(t, http.StatusOK, a.request(http.MethodGet, "/api/auth/me", anna, "").Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, a.request(http.MethodGet, "/api/auth/me", anna, "").Code)
	assert.Equal(t, http.StatusOK, a.request(http.MethodGet, "/api/auth/me", ben, "").Code)

	for range 5 {
		require.Equal(t, http.StatusUnauthorized, a.login("anna@example.com", "wrong-password").Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, a.login("anna@example.com", "password123").Code)
}

// Passwords from before the minimum length was raised keep working
func TestLogin_TakesShortPasswords(t *testing.T) {
	a := newApp(t)
	anna := a.createUser("anna", domain.RoleEmployee)
	hash, err := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.MinCost)
	require.NoError(t, err)
	require.NoError(t, a.users.UpdatePassword(context.Background(), anna.ID, anna.PasswordHash, string(hash)))

	assert.Equal(t, http.StatusOK, a.login(anna.Email, "123456").Code)
	assert.Equal(t, http.StatusUnauthorized, a.login(anna.Email, "12345").Code)
}

func TestLogin_IgnoresTheCaseOfTheEmailAddress(t *testing.T) {
	a := newApp(t)
	a.createUser("Anna", domain.RoleEmployee)
	assert.Equal(t, http.StatusOK, a.login("aNNa@example.com", "password123").Code)

	rec := a.request(http.MethodPost, "/api/admin/users", a.token("admin@example.com"),
		`{"email":"ANNA@example.com","password":"password123","name":"Another Anna","role":"employee"}`)
	assert.Equal(t, http.StatusConflict, rec.Code)
}
