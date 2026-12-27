package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/dto"
)

func TestRespondError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		want       dto.ErrorResponse
	}{
		{
			name:       "business error is sent as it is",
			err:        dto.ErrInsufficientBalanceError(5, 3),
			wantStatus: http.StatusUnprocessableEntity,
			want: dto.ErrorResponse{
				Code:    dto.ErrInsufficientBalance,
				Message: "Insufficient vacation balance: requested 5 days, available 3 days",
				Details: map[string]interface{}{"requested": 5.0, "available": 3.0},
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
