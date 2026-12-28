// Package resend sends emails with the Resend API (https://resend.com/docs/api-reference).
package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Client is an account at Resend
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// Email is the body of the request that sends an email
type Email struct {
	From    string `json:"from"`
	To      string `json:"to"`
	ReplyTo string `json:"reply_to,omitempty"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"text"`
	Tags    []Tag  `json:"tags,omitempty"`
}

// Tag labels an email in Resend's reports
type Tag struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Error is Resend's refusal to send an email
type Error struct {
	Status     int           `json:"-"`
	RetryAfter time.Duration `json:"-"`
	Name       string        `json:"name"`
	Message    string        `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("resend answered %d %s: %s", e.Status, e.Name, e.Message)
}

// temporary tells whether the same request can succeed in a moment. An exhausted quota lasts for
// hours, although it has the same status as too many requests per second.
func (e *Error) temporary() bool {
	switch e.Status {
	case http.StatusTooManyRequests:
		return !strings.HasSuffix(e.Name, "_quota_exceeded")
	case http.StatusConflict:
		return e.Name == "concurrent_idempotent_requests"
	default:
		return e.Status >= http.StatusInternalServerError
	}
}

// IsTemporary tells whether it is worth trying to send the email again. Besides Resend's
// temporary errors this includes every failure to reach it or to get its answer.
func IsTemporary(err error) bool {
	var refusal *Error
	if errors.As(err, &refusal) {
		return refusal.temporary()
	}
	return err != nil
}

// Send sends an email and returns Resend's ID for it. Resend sends only one email per idempotency
// key within 24 hours, so an email whose fate is unknown can be sent again with the same key.
func (c *Client) Send(ctx context.Context, email Email, idempotencyKey string) (string, error) {
	body, err := json.Marshal(email)
	if err != nil {
		return "", fmt.Errorf("failed to encode the email: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/emails", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to prepare the request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotencyKey)
	req.Header.Set("User-Agent", "vacaytracker") // Resend refuses requests without one

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	answer, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", fmt.Errorf("failed to read the answer: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		return "", newError(resp, answer)
	}

	// The email is accepted whatever the answer says, so an unreadable ID is no failure
	var accepted struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(answer, &accepted)
	return accepted.ID, nil
}

func newError(resp *http.Response, answer []byte) *Error {
	refusal := &Error{}
	// Not every error comes from Resend itself: a proxy in between answers with something else
	if json.Unmarshal(answer, refusal) != nil || refusal.Message == "" {
		refusal.Message = http.StatusText(resp.StatusCode)
	}
	refusal.Status = resp.StatusCode
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
		refusal.RetryAfter = time.Duration(seconds) * time.Second
	}
	return refusal
}
