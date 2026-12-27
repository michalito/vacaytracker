package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/resend"
)

// fakeResend stands in for Resend's server. It takes every email unless answer says otherwise.
type fakeResend struct {
	answer func(attempt int) (*http.Response, error)

	mu       sync.Mutex
	attempts []attempt
}

type attempt struct {
	at    time.Time
	key   string
	email resend.Email
}

func (f *fakeResend) RoundTrip(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := attempt{at: time.Now(), key: req.Header.Get("Idempotency-Key")}
	if err := json.NewDecoder(req.Body).Decode(&a.email); err != nil {
		return nil, err
	}
	f.attempts = append(f.attempts, a)
	if f.answer != nil {
		return f.answer(len(f.attempts))
	}
	return response(http.StatusOK, `{"id":"x"}`), nil
}

// recipients lists who got an email, or at least an attempt
func (f *fakeResend) recipients() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	recipients := []string{}
	for _, a := range f.attempts {
		recipients = append(recipients, a.email.To)
	}
	return recipients
}

func (f *fakeResend) client() *resend.Client {
	return &resend.Client{BaseURL: "https://resend.test", APIKey: "re_test", HTTP: &http.Client{Transport: f}}
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func outage(int) (*http.Response, error) {
	return response(http.StatusInternalServerError, `{"name":"application_error","message":"Outage"}`), nil
}

// captureLog collects what is logged during the test
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &logged
}

func TestOutbox_RetriesUntilResendTakesTheEmail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := &fakeResend{answer: func(attempt int) (*http.Response, error) {
			switch attempt {
			case 1:
				return nil, errors.New("connection reset")
			case 2:
				return outage(attempt)
			case 3:
				busy := response(http.StatusTooManyRequests, `{"name":"rate_limit_exceeded","message":"Slow down"}`)
				busy.Header.Set("Retry-After", "9")
				return busy, nil
			default:
				return response(http.StatusOK, `{"id":"x"}`), nil
			}
		}}
		start := time.Now()
		o := newOutbox(fake.client())
		o.add(resend.Email{To: "anna"})
		o.add(resend.Email{To: "ben"})
		o.close(context.Background())

		require.Equal(t, []string{"anna", "anna", "anna", "anna", "ben"}, fake.recipients())
		var pauses []time.Duration
		keys := map[string]bool{}
		for _, a := range fake.attempts[:4] {
			pauses = append(pauses, a.at.Sub(start))
			keys[a.key] = true
		}
		// 1 and 2 seconds, and then as long as Resend asks for instead of 4
		assert.Equal(t, []time.Duration{0, 1 * time.Second, 3 * time.Second, 12 * time.Second}, pauses)
		assert.Len(t, keys, 1, "Resend must recognise the attempts as one email")
		assert.NotContains(t, keys, fake.attempts[4].key)
	})
}

func TestOutbox_GivesUp(t *testing.T) {
	quota := func(int) (*http.Response, error) {
		return response(http.StatusTooManyRequests, `{"name":"daily_quota_exceeded","message":"Quota reached"}`), nil
	}
	patience := func(int) (*http.Response, error) {
		busy := response(http.StatusTooManyRequests, `{"name":"rate_limit_exceeded","message":"Slow down"}`)
		busy.Header.Set("Retry-After", "86400")
		return busy, nil
	}
	tests := []struct {
		name         string
		answer       func(int) (*http.Response, error)
		wantAttempts int
		wantDuration time.Duration
		wantLog      string
	}{
		{"after a lasting outage", outage, 4, 7 * time.Second, "Outage"},
		{"at once if trying again is pointless", quota, 1, 0, "Quota reached"},
		{"without waiting for a day", patience, 4, 90 * time.Second, "Slow down"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				logged := captureLog(t)
				fake := &fakeResend{answer: tt.answer}
				start := time.Now()
				o := newOutbox(fake.client())
				o.add(resend.Email{To: "anna", Subject: "Hello"})
				o.close(context.Background())

				assert.Len(t, fake.attempts, tt.wantAttempts)
				assert.Equal(t, tt.wantDuration, time.Since(start))
				assert.Contains(t, logged.String(), `"Hello" to anna was not sent`)
				assert.Contains(t, logged.String(), tt.wantLog)
			})
		})
	}
}

func TestOutbox_CloseStopsInTimeAndLogsTheRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logged := captureLog(t)
		fake := &fakeResend{answer: outage}
		o := newOutbox(fake.client())
		o.add(resend.Email{To: "anna"})
		o.add(resend.Email{To: "ben"})

		start := time.Now()
		limited, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		o.close(limited)
		o.add(resend.Email{To: "cleo"})
		o.close(limited) // closing twice does no harm

		assert.Equal(t, 2*time.Second, time.Since(start))
		assert.Equal(t, []string{"anna", "anna"}, fake.recipients())
		for _, name := range []string{"anna", "ben", "cleo"} {
			assert.Contains(t, logged.String(), fmt.Sprintf("to %s was not sent: the server is shutting down", name))
		}
	})
}

func TestOutbox_NeverBlocksTheRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logged := captureLog(t)
		fake := &fakeResend{answer: outage}
		o := newOutbox(fake.client())
		start := time.Now()
		o.add(resend.Email{To: "first"})
		synctest.Wait() // the first email is on its way and no longer in the queue
		for range outboxSize {
			o.add(resend.Email{To: "waiting"})
		}
		o.add(resend.Email{To: "one too many"})

		assert.Equal(t, start, time.Now())
		assert.Equal(t, 1, strings.Count(logged.String(), "too many emails are waiting"))
		assert.Contains(t, logged.String(), "to one too many was not sent")

		expired, cancel := context.WithCancel(context.Background())
		cancel()
		o.close(expired)
	})
}
