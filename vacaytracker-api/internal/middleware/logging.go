package middleware

import (
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ContextKeyLoginEmail holds the email address of a login attempt, for the log
const ContextKeyLoginEmail = "loginEmail"

// SecurityLogging logs logins, refused requests and every change an admin makes
func SecurityLogging() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if event := securityEvent(c); event != "" {
			log.Printf("[SECURITY] %s | %s %s | Status: %d | IP: %s | UserID: %s | Email: %q",
				event, c.Request.Method, c.Request.URL.Path, c.Writer.Status(), c.ClientIP(),
				GetUserID(c), c.GetString(ContextKeyLoginEmail))
		}
	}
}

// securityEvent names what is worth logging about a finished request, if anything
func securityEvent(c *gin.Context) string {
	status := c.Writer.Status()
	isLogin := c.FullPath() == "/api/auth/login"

	switch {
	case isLogin && status == http.StatusOK:
		return "LOGIN_SUCCESS"
	case isLogin && status == http.StatusUnauthorized:
		return "LOGIN_FAILED"
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "ACCESS_DENIED"
	case status == http.StatusTooManyRequests:
		return "RATE_LIMIT_EXCEEDED"
	case strings.HasPrefix(c.FullPath(), "/api/admin/") && c.Request.Method != http.MethodGet:
		return "ADMIN_ACTION"
	default:
		return ""
	}
}
