package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/resend"
	"vacaytracker-api/internal/testutil"
)

// newTestEmailService creates an EmailService whose emails end up in the returned stand-in.
// They have arrived once the service is closed.
func newTestEmailService(t *testing.T, users repository.UserRepository) (*EmailService, *fakeResend) {
	t.Helper()
	fake := &fakeResend{}
	s := NewEmailService(&config.Config{AppURL: "https://vacay.example.com"}, users)
	s.from = "VacayTracker <from@example.com>"
	s.outbox = newOutbox(fake.client())
	t.Cleanup(func() { s.Close(context.Background()) })
	return s, fake
}

// sentEmails closes the service and returns what it sent
func sentEmails(s *EmailService, fake *fakeResend) []resend.Email {
	s.Close(context.Background())
	emails := []resend.Email{}
	for _, a := range fake.attempts {
		emails = append(emails, a.email)
	}
	return emails
}

func TestEmail_WhoIsToldAboutARequest(t *testing.T) {
	created, reviewed := (*EmailService).RequestCreated, (*EmailService).RequestReviewed
	tests := []struct {
		name     string
		event    func(*EmailService, context.Context, *domain.VacationRequest)
		status   domain.VacationStatus
		silenced []string
		want     map[string]string
	}{
		{"new request", created, domain.StatusPending, nil,
			map[string]string{"emp@test.com": "request_submitted", "admin@test.com": "admin_notification", "admin2@test.com": "admin_notification"}},
		{"new request that needs no review", created, domain.StatusApproved, nil,
			map[string]string{"emp@test.com": "request_approved"}},
		{"approval", reviewed, domain.StatusApproved, nil,
			map[string]string{"emp@test.com": "request_approved"}},
		{"rejection", reviewed, domain.StatusRejected, nil,
			map[string]string{"emp@test.com": "request_rejected"}},
		{"new request, some want no emails", created, domain.StatusPending, []string{"emp", "admin2"},
			map[string]string{"admin@test.com": "admin_notification"}},
		{"approval, owner wants no emails", reviewed, domain.StatusApproved, []string{"emp"},
			map[string]string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newVacationFixture(t)
			testutil.CreateTestUser(t, f.users, "admin2", "admin2@test.com", "Second Admin", domain.RoleAdmin, 10)
			for _, id := range []string{"emp", "admin", "admin2"} {
				require.NoError(t, f.users.UpdateEmailPreferences(context.Background(), id,
					domain.EmailPreferences{VacationUpdates: true, TeamNotifications: true}))
			}
			for _, id := range tt.silenced {
				require.NoError(t, f.users.UpdateEmailPreferences(context.Background(), id, domain.EmailPreferences{}))
			}
			f.addRequest(t, "r1", 5, tt.status)
			s, fake := newTestEmailService(t, f.users)

			// The browser may be gone by now
			gone, cancel := context.WithCancel(context.Background())
			cancel()
			tt.event(s, gone, f.request(t, "r1"))

			got := map[string]string{}
			for _, email := range sentEmails(s, fake) {
				require.Len(t, email.Tags, 1)
				got[email.To] = email.Tags[0].Value
				assert.Equal(t, "VacayTracker <from@example.com>", email.From)
				if email.Tags[0].Value == "admin_notification" {
					assert.Equal(t, "emp@test.com", email.ReplyTo)
				} else {
					assert.Empty(t, email.ReplyTo)
				}
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEmail_WithoutConfigurationNothingHappens(t *testing.T) {
	users := &testutil.MockUserRepository{
		GetByIDFn: func(context.Context, string) (*domain.User, error) {
			t.Error("there is no reason to look up anyone")
			return nil, nil
		},
	}
	s := NewEmailService(&config.Config{}, users)

	s.UserCreated(&domain.User{}, "secret")
	s.PasswordReset(&domain.User{}, "secret")
	s.RequestCreated(context.Background(), &domain.VacationRequest{})
	s.RequestReviewed(context.Background(), &domain.VacationRequest{})
	assertAppError(t, s.SendTest(context.Background(), "welcome", "a@test.com", &EmailContent{}), dto.ErrEmailNotConfigured)
	s.Close(context.Background())
}

func TestEmail_FailedLookupsAreLogged(t *testing.T) {
	broken := errors.New("disk full")
	logged := captureLog(t)
	s, fake := newTestEmailService(t, &testutil.MockUserRepository{
		GetByIDFn: func(context.Context, string) (*domain.User, error) { return nil, broken },
	})

	s.RequestReviewed(context.Background(), &domain.VacationRequest{ID: "r1"})

	assert.Empty(t, sentEmails(s, fake))
	assert.Contains(t, logged.String(), "Nobody was told about request r1: disk full")
}

func TestEmail_Contents(t *testing.T) {
	owner := &domain.User{Name: "Pat O'Brien", Email: "pat@test.com", EmailPreferences: domain.EmailPreferences{VacationUpdates: true}}
	reason := "Rosen & <b>Söhne</b>"
	users := &testutil.MockUserRepository{
		GetByIDFn: func(context.Context, string) (*domain.User, error) { return owner, nil },
	}
	s, fake := newTestEmailService(t, users)
	s.RequestReviewed(context.Background(), &domain.VacationRequest{
		StartDate: "2027-06-21", EndDate: "2027-06-25", Days: testutil.Days("2027-06-21", 5), Status: domain.StatusRejected, RejectionReason: &reason,
	})
	s.UserCreated(owner, "p&ss'word")
	s.PasswordReset(owner, " an<other  one ")

	emails := sentEmails(s, fake)
	require.Len(t, emails, 3)

	rejected := emails[0]
	assert.Equal(t, "Vacation Request Update", rejected.Subject)
	assert.Equal(t, `Hi Pat O'Brien,

Unfortunately, your vacation request could not be approved at this time.

Request Details:
- Start Date: 2027-06-21
- End Date: 2027-06-25
- Total Days: 5

Reason: Rosen & <b>Söhne</b>

Please contact your manager if you have questions or would like to submit a new request for different dates.

View your dashboard at: https://vacay.example.com/dashboard

---
VacayTracker - Your vacation tracking companion
`, rejected.Text)
	assert.Contains(t, rejected.HTML, "Pat O&#39;Brien")
	assert.Contains(t, rejected.HTML, "Rosen &amp; &lt;b&gt;Söhne&lt;/b&gt;")
	assert.Contains(t, rejected.HTML, `href="https://vacay.example.com/dashboard"`)
	assert.Contains(t, rejected.HTML, `src="https://vacay.example.com/logo.png"`)

	welcome := emails[1]
	assert.Contains(t, welcome.Text, "- Temporary Password: p&ss'word\n")
	assert.Contains(t, welcome.HTML, "p&amp;ss&#39;word")
	assert.Contains(t, welcome.HTML, `href="https://vacay.example.com"`)

	reset := emails[2]
	assert.Equal(t, "Your New VacayTracker Password", reset.Subject)
	assert.Equal(t, strings.ReplaceAll(`Hi Pat O'Brien,

An admin has given you a new password for VacayTracker. The old one no longer works, and you are signed out on all devices.

Your login credentials:
- Email: pat@test.com
- Temporary Password: {password}

Please change your password in your settings after signing in. If you did not ask for a new one, tell your admin.

Login at: https://vacay.example.com

---
VacayTracker - Your vacation tracking companion
`, "{password}", " an<other  one "), reset.Text)
	assert.Contains(t, reset.HTML, `white-space: pre-wrap;"> an&lt;other  one </code>`, "HTML would show one space")
	assert.Contains(t, reset.HTML, "pat@test.com")
}

func TestEmail_SendTest(t *testing.T) {
	content := &EmailContent{Subject: "Hello"}

	t.Run("goes to the admin", func(t *testing.T) {
		s, fake := newTestEmailService(t, &testutil.MockUserRepository{})
		require.NoError(t, s.SendTest(context.Background(), "welcome", "admin@test.com", content))
		assert.Equal(t, []string{"admin@test.com"}, fake.recipients())
		s.Close(context.Background())
	})

	t.Run("tells what is wrong, without trying again", func(t *testing.T) {
		s, fake := newTestEmailService(t, &testutil.MockUserRepository{})
		fake.answer = outage
		err := s.SendTest(context.Background(), "welcome", "admin@test.com", content)
		assertAppError(t, err, dto.ErrEmailFailed)
		assert.ErrorContains(t, err, "Outage")
		assert.Len(t, fake.attempts, 1)
		s.Close(context.Background())
	})
}
