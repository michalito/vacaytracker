package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/testutil"
)

func TestSecurityLogging(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name   string
		method string
		path   string
		status int
		want   []string // nothing is logged if empty
	}{
		{"a failed login", http.MethodPost, "/api/auth/login", 401, []string{"LOGIN_FAILED", "IP: 203.0.113.7", `Email: "anna@example.com"`}},
		{"a login", http.MethodPost, "/api/auth/login", 200, []string{"LOGIN_SUCCESS", `Email: "anna@example.com"`}},
		{"too many requests", http.MethodPost, "/api/auth/login", 429, []string{"RATE_LIMIT_EXCEEDED"}},
		{"no permission", http.MethodGet, "/api/admin/users/:id", 403, []string{"ACCESS_DENIED", "GET /api/admin/users/usr_2", "UserID: usr_1"}},
		{"a change by an admin", http.MethodDelete, "/api/admin/users/:id", 200, []string{"ADMIN_ACTION", "DELETE /api/admin/users/usr_2", "UserID: usr_1"}},
		{"an admin who only looks", http.MethodGet, "/api/admin/users/:id", 200, nil},
		{"an ordinary request", http.MethodGet, "/api/vacation/requests", 200, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logged := captureLog(t)
			router := gin.New()
			router.Use(SecurityLogging())
			router.Handle(tt.method, tt.path, func(c *gin.Context) {
				if tt.path == "/api/auth/login" {
					c.Set(ContextKeyLoginEmail, "anna@example.com")
				} else {
					testutil.SetAuthContext(c, "usr_1", domain.RoleAdmin)
				}
				c.Status(tt.status)
			})

			target := tt.path
			if target == "/api/admin/users/:id" {
				target = "/api/admin/users/usr_2"
			}
			req := httptest.NewRequest(tt.method, target, nil)
			req.RemoteAddr = "203.0.113.7:12345"
			router.ServeHTTP(httptest.NewRecorder(), req)

			if tt.want == nil {
				assert.Empty(t, logged.String())
			}
			for _, part := range tt.want {
				assert.Contains(t, logged.String(), part)
			}
		})
	}
}
