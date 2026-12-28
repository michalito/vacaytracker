package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/service"
	"vacaytracker-api/internal/testutil"
)

const testJWTSecret = "test-secret-key-for-middleware-tests-32chars!"

// serve sends a GET request through the middleware to a handler that answers 200
func serve(header http.Header, middleware ...gin.HandlerFunc) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware...)
	router.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": GetUserID(c), "role": GetUserRole(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header = header
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body dto.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Code
}

func TestAuthMiddleware(t *testing.T) {
	user := &domain.User{ID: "usr_1", Role: domain.RoleEmployee}
	auth := service.NewAuthService(&testutil.MockUserRepository{
		GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
			if id == "usr_broken" {
				return nil, errors.New("disk I/O error")
			}
			if id != user.ID {
				return nil, nil
			}
			return user, nil
		},
	}, testJWTSecret)
	token := func(id string) string {
		token, err := auth.GenerateToken(&domain.User{ID: id})
		require.NoError(t, err)
		return token
	}

	tests := []struct {
		name       string
		header     string
		wantStatus int
		wantCode   string
	}{
		{"no header", "", http.StatusUnauthorized, dto.ErrAuthTokenMissing},
		{"another scheme", "Token " + token("usr_1"), http.StatusUnauthorized, dto.ErrAuthTokenInvalid},
		{"no token", "Bearer", http.StatusUnauthorized, dto.ErrAuthTokenInvalid},
		{"not a token", "Bearer made-up", http.StatusUnauthorized, dto.ErrAuthTokenInvalid},
		{"a user who no longer exists", "Bearer " + token("usr_2"), http.StatusUnauthorized, dto.ErrAuthTokenInvalid},
		{"a failing database", "Bearer " + token("usr_broken"), http.StatusInternalServerError, dto.ErrInternal},
		{"a valid token", "Bearer " + token("usr_1"), http.StatusOK, ""},
		{"the scheme in lower case", "bearer " + token("usr_1"), http.StatusOK, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(http.Header{"Authorization": {tt.header}}, AuthMiddleware(auth, APIRateLimiter()))

			assert.Equal(t, tt.wantStatus, rec.Code)
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, errorCode(t, rec))
			} else {
				assert.JSONEq(t, `{"id":"usr_1","role":"employee"}`, rec.Body.String())
			}
		})
	}
}

func TestAuthMiddleware_CountsRequestsPerUser(t *testing.T) {
	loaded := 0
	auth := service.NewAuthService(&testutil.MockUserRepository{
		GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
			loaded++
			return &domain.User{ID: id}, nil
		},
	}, testJWTSecret)
	middleware := AuthMiddleware(auth, NewRateLimiter(2, time.Minute))
	request := func(id string) *httptest.ResponseRecorder {
		token, err := auth.GenerateToken(&domain.User{ID: id})
		require.NoError(t, err)
		return serve(http.Header{"Authorization": {"Bearer " + token}}, middleware)
	}

	assert.Equal(t, http.StatusOK, request("anna").Code)
	assert.Equal(t, http.StatusOK, request("anna").Code)

	refused := request("anna")
	assert.Equal(t, http.StatusTooManyRequests, refused.Code)
	assert.Equal(t, dto.ErrRateLimitExceeded, errorCode(t, refused))
	assert.Equal(t, 2, loaded, "a refused request must not reach the database")

	assert.Equal(t, http.StatusOK, request("ben").Code, "a colleague at the same address has their own limit")
}

func TestAdminMiddleware(t *testing.T) {
	as := func(role domain.Role) gin.HandlerFunc {
		return func(c *gin.Context) { testutil.SetAuthContext(c, "usr_1", role) }
	}

	assert.Equal(t, http.StatusOK, serve(nil, as(domain.RoleAdmin), AdminMiddleware()).Code)

	for _, rec := range []*httptest.ResponseRecorder{
		serve(nil, as(domain.RoleEmployee), AdminMiddleware()),
		serve(nil, AdminMiddleware()), // not signed in
	} {
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, dto.ErrAdminRequired, errorCode(t, rec))
	}
}
