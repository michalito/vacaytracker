package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/dto"
)

// respondError writes a service error to the client. An *dto.AppError is sent as it is; the
// client only sees a generic message for anything else, so the cause is logged here.
func respondError(c *gin.Context, err error) {
	var appErr *dto.AppError
	if !errors.As(err, &appErr) {
		log.Printf("ERROR: %s %s: %v", c.Request.Method, c.FullPath(), err)
		appErr = dto.ErrInternalError()
	}
	c.JSON(appErr.HTTPStatus, appErr.ToResponse())
}

// respondInvalidBody writes the error for a request body that failed to bind or validate
func respondInvalidBody(c *gin.Context, err error) {
	c.JSON(http.StatusBadRequest, dto.ErrorResponse{
		Code:    dto.ErrValidation,
		Message: "Invalid request body: " + err.Error(),
	})
}
