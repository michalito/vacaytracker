package service

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"vacaytracker-api/internal/resend"
)

const (
	// outboxSize is the number of emails that can wait. It is far more than a newsletter needs and
	// only keeps the memory bounded.
	outboxSize = 1000
	// sendAttempts is how often an email is tried when Resend or the network fails temporarily
	sendAttempts = 4
	// sendTimeout limits a single attempt
	sendTimeout = 15 * time.Second
	// firstRetryDelay is the pause after the first attempt. It doubles with every further one.
	firstRetryDelay = time.Second
	// maxRetryDelay is the longest pause Resend can ask for
	maxRetryDelay = 30 * time.Second
)

// outbox sends emails in the background, one after the other: that keeps to Resend's limit of
// requests per second and makes it possible to finish before the program exits.
//
// Emails wait in memory only. Whatever is lost is logged with its recipient.
type outbox struct {
	client *resend.Client
	queue  chan resend.Email
	// sending ends when there is no time left to send what is waiting
	sending     context.Context
	stopSending context.CancelFunc
	finished    chan struct{}

	mu     sync.Mutex
	closed bool
}

// newOutbox starts an outbox, which runs until it is closed
func newOutbox(client *resend.Client) *outbox {
	sending, stopSending := context.WithCancel(context.Background())
	o := &outbox{
		client:      client,
		queue:       make(chan resend.Email, outboxSize),
		sending:     sending,
		stopSending: stopSending,
		finished:    make(chan struct{}),
	}
	go o.run()
	return o
}

// newResendClient creates the client for an outbox
func newResendClient(baseURL, apiKey string) *resend.Client {
	return &resend.Client{BaseURL: baseURL, APIKey: apiKey, HTTP: &http.Client{Timeout: sendTimeout}}
}

// add queues an email. It never waits.
func (o *outbox) add(email resend.Email) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.closed {
		logLost(email, errors.New("the server is shutting down"))
		return
	}
	select {
	case o.queue <- email:
	default:
		logLost(email, errors.New("too many emails are waiting"))
	}
}

// close sends the waiting emails until the context ends and refuses new ones
func (o *outbox) close(ctx context.Context) {
	o.mu.Lock()
	if !o.closed {
		o.closed = true
		close(o.queue)
	}
	o.mu.Unlock()

	select {
	case <-o.finished:
	case <-ctx.Done():
	}
	// The rest fails at once, which logs it
	o.stopSending()
	<-o.finished
}

func (o *outbox) run() {
	defer close(o.finished)
	for email := range o.queue {
		id, err := o.send(email)
		if err != nil {
			logLost(email, err)
			continue
		}
		log.Printf("[EMAIL] Sent %q to %s (Resend ID %s)", email.Subject, email.To, id)
	}
}

// sendOnce sends an email right away, past the waiting ones, and does not try again
func (o *outbox) sendOnce(ctx context.Context, email resend.Email) error {
	_, err := o.client.Send(ctx, email, uuid.NewString())
	return err
}

// send tries an email until Resend takes it or there is no point in trying again
func (o *outbox) send(email resend.Email) (id string, err error) {
	key := uuid.NewString()
	delay := firstRetryDelay
	for attempt := 1; ; attempt++ {
		if o.sending.Err() != nil {
			return "", errors.Join(errors.New("the server is shutting down"), err)
		}
		id, err = o.client.Send(o.sending, email, key)
		if err == nil || attempt == sendAttempts || !resend.IsTemporary(err) {
			return id, err
		}

		pause := delay
		var refusal *resend.Error
		if errors.As(err, &refusal) {
			pause = min(max(pause, refusal.RetryAfter), maxRetryDelay)
		}
		log.Printf("[EMAIL] Attempt %d to send %q to %s failed, trying again in %s: %v", attempt, email.Subject, email.To, pause, err)
		select {
		case <-time.After(pause):
		case <-o.sending.Done():
		}
		delay *= 2
	}
}

func logLost(email resend.Email, err error) {
	log.Printf("[EMAIL ERROR] %q to %s was not sent: %v", email.Subject, email.To, err)
}
