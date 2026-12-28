package middleware

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
)

// captureLog returns what is logged until the test ends
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &buf
}

func TestAbortWithError(t *testing.T) {
	fail := func(err error) gin.HandlerFunc {
		return func(c *gin.Context) { AbortWithError(c, err) }
	}

	t.Run("sends a business rule violation as it is", func(t *testing.T) {
		year := domain.VacationYear{
			First: time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
			Last:  time.Date(2027, time.December, 31, 0, 0, 0, 0, time.UTC),
		}
		logged := captureLog(t)
		rec := serve(nil, fail(fmt.Errorf("wrapped: %w", dto.ErrInsufficientBalanceError(4, 3, year))))

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{
			"code": "INSUFFICIENT_BALANCE",
			"message": "Not enough vacation days from 1 January 2027 to 31 December 2027: 4 requested, 3 available",
			"details": {"requested": 4, "available": 3, "from": "2027-01-01", "to": "2027-12-31"}
		}`, rec.Body.String())
		assert.Empty(t, logged.String())
	})

	t.Run("logs an unexpected error and hides it", func(t *testing.T) {
		logged := captureLog(t)
		rec := serve(nil, fail(errors.New("disk I/O error")))

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, dto.ErrInternal, errorCode(t, rec))
		assert.NotContains(t, rec.Body.String(), "disk")
		assert.Contains(t, logged.String(), "GET /test: disk I/O error")
	})
}

func TestRecoveryMiddleware(t *testing.T) {
	var logged bytes.Buffer
	previous := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &logged
	t.Cleanup(func() { gin.DefaultErrorWriter = previous })

	rec := serve(nil, RecoveryMiddleware(), func(*gin.Context) { panic("out of cheese") })

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, dto.ErrInternal, errorCode(t, rec))
	assert.NotContains(t, rec.Body.String(), "cheese")
	assert.Contains(t, logged.String(), "out of cheese")
}
