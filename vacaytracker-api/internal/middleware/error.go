package middleware

import (
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/dto"
)

// AbortWithError answers with an error and stops the request. An *dto.AppError is sent as it is;
// the client only sees a generic message for anything else, so the cause is logged here.
func AbortWithError(c *gin.Context, err error) {
	var appErr *dto.AppError
	if !errors.As(err, &appErr) {
		log.Printf("ERROR: %s %s: %v", c.Request.Method, c.FullPath(), err)
		appErr = dto.ErrInternalError()
	}
	c.AbortWithStatusJSON(appErr.HTTPStatus, appErr.ToResponse())
}

// RecoveryMiddleware answers a request that panicked like any other unexpected error. Gin logs
// the panic.
func RecoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, _ any) {
		AbortWithError(c, dto.ErrInternalError())
	})
}
