package resend

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newClient returns a client of a server that answers every request the same way
func newClient(t *testing.T, answer http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	return &Client{BaseURL: server.URL, APIKey: "re_test", HTTP: server.Client()}
}

func TestSend(t *testing.T) {
	var got *http.Request
	var body map[string]any
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		_, _ = w.Write([]byte(`{"id":"email-1"}`))
	})

	id, err := client.Send(context.Background(), Email{
		From: "VacayTracker <from@example.com>", To: "anna@example.com", ReplyTo: "ben@example.com",
		Subject: "Hello", HTML: "<p>Hi</p>", Text: "Hi", Tags: []Tag{{"type", "welcome"}},
	}, "key-1")

	require.NoError(t, err)
	assert.Equal(t, "email-1", id)
	assert.Equal(t, "POST /emails", got.Method+" "+got.URL.Path)
	assert.Equal(t, "Bearer re_test", got.Header.Get("Authorization"))
	assert.Equal(t, "application/json", got.Header.Get("Content-Type"))
	assert.Equal(t, "key-1", got.Header.Get("Idempotency-Key"))
	assert.NotEmpty(t, got.UserAgent())
	assert.Equal(t, map[string]any{
		"from": "VacayTracker <from@example.com>", "to": "anna@example.com", "reply_to": "ben@example.com",
		"subject": "Hello", "html": "<p>Hi</p>", "text": "Hi",
		"tags": []any{map[string]any{"name": "type", "value": "welcome"}},
	}, body)
}

func TestSend_Refused(t *testing.T) {
	tests := []struct {
		name          string
		status        int
		answer        string
		wantMessage   string
		wantTemporary bool
	}{
		{"unverified domain", 403, `{"name":"validation_error","message":"The domain is not verified"}`, "The domain is not verified", false},
		{"invalid key", 401, `{"name":"invalid_api_key","message":"API key is invalid"}`, "API key is invalid", false},
		{"too many requests", 429, `{"name":"rate_limit_exceeded","message":"Slow down"}`, "Slow down", true},
		{"daily quota", 429, `{"name":"daily_quota_exceeded","message":"Quota reached"}`, "Quota reached", false},
		{"monthly quota", 429, `{"name":"monthly_quota_exceeded","message":"Quota reached"}`, "Quota reached", false},
		{"first attempt still running", 409, `{"name":"concurrent_idempotent_requests","message":"In progress"}`, "In progress", true},
		{"key used for another email", 409, `{"name":"invalid_idempotent_request","message":"Different body"}`, "Different body", false},
		{"outage", 500, `{"name":"application_error","message":"Unexpected error"}`, "Unexpected error", true},
		{"outage of a proxy", 502, `<html>Bad Gateway</html>`, "Bad Gateway", true},
		{"proxy without a body", 403, ``, "Forbidden", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.answer))
			})

			_, err := client.Send(context.Background(), Email{}, "key")

			var refusal *Error
			require.ErrorAs(t, err, &refusal)
			assert.Equal(t, tt.status, refusal.Status)
			assert.Equal(t, tt.wantMessage, refusal.Message)
			assert.Equal(t, 7*time.Second, refusal.RetryAfter)
			assert.Equal(t, tt.wantTemporary, IsTemporary(err))
		})
	}
}

func TestIsTemporary_WithoutAnAnswer(t *testing.T) {
	client := newClient(t, nil)
	client.BaseURL = "http://127.0.0.1:1"

	_, err := client.Send(context.Background(), Email{}, "key")

	assert.True(t, IsTemporary(err))
	assert.True(t, IsTemporary(errors.New("connection reset")))
	assert.False(t, IsTemporary(nil))
}
