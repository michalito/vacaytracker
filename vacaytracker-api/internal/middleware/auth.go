package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/service"
)

// Context keys for storing user information
const (
	ContextKeyUserID = "userID"
	ContextKeyRole   = "role"
)

// AuthMiddleware only lets signed-in users through and counts their requests with the limiter.
//
// The user is loaded for every request, because an admin can delete or demote them while their
// token is still valid. Requests are counted per user rather than per address, since an office
// often shares one address, and before the database is asked.
func AuthMiddleware(authService *service.AuthService, limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := bearerToken(c)
		if err != nil {
			AbortWithError(c, err)
			return
		}

		claims, err := authService.ParseToken(token)
		if err != nil {
			AbortWithError(c, err)
			return
		}

		if limiter.takeOrAbort(c, claims.Subject) == nil {
			return
		}

		user, err := authService.Authenticate(c.Request.Context(), claims)
		if err != nil {
			AbortWithError(c, err)
			return
		}

		c.Set(ContextKeyUserID, user.ID)
		c.Set(ContextKeyRole, user.Role)

		c.Next()
	}
}

// bearerToken returns the token of the Authorization header
func bearerToken(c *gin.Context) (string, error) {
	header := c.GetHeader("Authorization")
	if header == "" {
		return "", dto.ErrTokenMissingError()
	}

	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "bearer") {
		return "", dto.ErrTokenInvalidError()
	}
	return token, nil
}

// AdminMiddleware ensures the user has admin role
// Must be used after AuthMiddleware
func AdminMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if GetUserRole(c) != domain.RoleAdmin {
			AbortWithError(c, dto.ErrAdminRequiredError())
			return
		}

		c.Next()
	}
}

// GetUserID retrieves the user ID from the context
func GetUserID(c *gin.Context) string {
	return c.GetString(ContextKeyUserID)
}

// GetUserRole retrieves the user role from the context
func GetUserRole(c *gin.Context) domain.Role {
	role, _ := c.Get(ContextKeyRole)
	r, _ := role.(domain.Role)
	return r
}
