package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/middleware"
)

// respondError writes a service error to the client. Unexpected errors are logged and hidden.
func respondError(c *gin.Context, err error) {
	middleware.AbortWithError(c, err)
}

// respondInvalidBody writes the error for a request body that failed to bind or validate
func respondInvalidBody(c *gin.Context, err error) {
	c.JSON(http.StatusBadRequest, dto.ErrorResponse{
		Code:    dto.ErrValidation,
		Message: "Invalid request body: " + err.Error(),
	})
}
