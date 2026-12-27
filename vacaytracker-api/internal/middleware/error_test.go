package middleware

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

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
		logged := captureLog(t)
		rec := serve(nil, fail(fmt.Errorf("wrapped: %w", dto.ErrBalanceChangedError(7))))

		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.JSONEq(t, `{"code":"BALANCE_CHANGED","message":"The balance has changed to 7 in the meantime","details":{"current":7}}`,
			rec.Body.String())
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
