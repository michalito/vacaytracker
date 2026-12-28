package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
)

func TestRespondError(t *testing.T) {
	year := domain.VacationYear{
		First: time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
		Last:  time.Date(2027, time.December, 31, 0, 0, 0, 0, time.UTC),
	}
	tests := []struct {
		name       string
		err        error
		wantStatus int
		want       dto.ErrorResponse
	}{
		{
			name:       "business error is sent as it is",
			err:        dto.ErrInsufficientBalanceError(4, 3, year),
			wantStatus: http.StatusUnprocessableEntity,
			want: dto.ErrorResponse{
				Code:    dto.ErrInsufficientBalance,
				Message: "Not enough vacation days from 1 January 2027 to 31 December 2027: 4 requested, 3 available",
				Details: map[string]interface{}{"requested": 4.0, "available": 3.0, "from": "2027-01-01", "to": "2027-12-31"},
			},
		},
		{
			name:       "wrapped business error is recognised",
			err:        fmt.Errorf("approving: %w", dto.ErrRequestAlreadyProcessedError()),
			wantStatus: http.StatusConflict,
			want: dto.ErrorResponse{
				Code:    dto.ErrRequestAlreadyProcessed,
				Message: "This request has already been processed",
			},
		},
		{
			name:       "anything else hides its cause",
			err:        errors.New("no such column: secret"),
			wantStatus: http.StatusInternalServerError,
			want: dto.ErrorResponse{
				Code:    dto.ErrInternal,
				Message: "An internal error occurred",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

			respondError(c, tt.err)

			assert.Equal(t, tt.wantStatus, w.Code)
			var got dto.ErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
			assert.Equal(t, tt.want, got)
		})
	}
}
