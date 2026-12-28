package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/testutil"
)

func TestNewsletterDue(t *testing.T) {
	monday := time.Date(2027, time.June, 14, 9, 0, 0, 0, time.UTC)
	monthly := domain.NewsletterConfig{Enabled: true, Frequency: "monthly", DayOfMonth: 14}
	weekly := domain.NewsletterConfig{Enabled: true, Frequency: "weekly", DayOfMonth: 1}
	sent := func(c domain.NewsletterConfig, at time.Time) domain.NewsletterConfig {
		c.LastSentAt = &at
		return c
	}
	disabled := monthly
	disabled.Enabled = false

	athens := time.FixedZone("Athens", 3*60*60)
	halfPastMidnight := time.Date(2027, time.June, 14, 0, 30, 0, 0, athens)

	tests := []struct {
		name   string
		config domain.NewsletterConfig
		now    time.Time
		want   bool
	}{
		{"monthly, on the day", monthly, monday, true},
		{"monthly, on another day", monthly, monday.AddDate(0, 0, 1), false},
		{"monthly, sent an hour ago", sent(monthly, monday.Add(-time.Hour)), monday, false},
		{"monthly, sent yesterday", sent(monthly, monday.AddDate(0, 0, -1)), monday, true},
		{"monthly, sent a month ago", sent(monthly, monday.AddDate(0, -1, 0)), monday, true},
		{"weekly, on Monday", weekly, monday, true},
		{"weekly, on Tuesday", weekly, monday.AddDate(0, 0, 1), false},
		{"weekly, sent an hour ago", sent(weekly, monday.Add(-time.Hour)), monday, false},
		{"disabled", disabled, monday, false},
		{"unknown frequency", domain.NewsletterConfig{Enabled: true, Frequency: "daily"}, monday, false},
		// 00:30 in Athens is still the day before in UTC
		{"sent today, saved in another time zone", sent(monthly, halfPastMidnight.UTC()), halfPastMidnight.Add(time.Hour), false},
		{"sent yesterday, saved in another time zone", sent(monthly, halfPastMidnight.Add(-time.Hour).UTC()), halfPastMidnight, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, newsletterDue(tt.config, tt.now))
		})
	}
}

type newsletterFixture struct {
	*NewsletterService
	*vacationFixture
	settings *sqlite.SettingsRepository
	resend   *fakeResend
}

// newNewsletterFixture sets up the users of a vacationFixture, two of whom subscribed
func newNewsletterFixture(t *testing.T, now time.Time) *newsletterFixture {
	t.Helper()
	f := newVacationFixture(t)
	for _, id := range []string{"emp", "admin"} {
		require.NoError(t, f.users.UpdateEmailPreferences(context.Background(), id, domain.EmailPreferences{WeeklyDigest: true}))
	}
	require.NoError(t, f.users.UpdateEmailPreferences(context.Background(), "other", domain.EmailPreferences{VacationUpdates: true, TeamNotifications: true}))
	settings := sqlite.NewSettingsRepository(f.db)
	emails, fake := newTestEmailService(f.users)
	s := NewNewsletterService(f.users, f.requests, settings, emails)
	s.now = func() time.Time { return now }
	return &newsletterFixture{s, f, settings, fake}
}

func (f *newsletterFixture) lastSent(t *testing.T) *time.Time {
	t.Helper()
	settings, err := f.settings.Get(context.Background())
	require.NoError(t, err)
	return settings.Newsletter.LastSentAt
}

func TestNewsletter_Send(t *testing.T) {
	f := newNewsletterFixture(t, monday14June)

	count, err := f.Send(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 2, count)
	require.NotNil(t, f.lastSent(t))
	assert.True(t, f.lastSent(t).Equal(monday14June))
	texts := map[string]string{}
	for _, email := range sentEmails(f.emailService, f.resend) {
		texts[email.To] = email.Text
	}
	require.Len(t, texts, 2)
	assert.Contains(t, texts["emp@test.com"], "Ahoy, Employee!")
	assert.Contains(t, texts["admin@test.com"], "Ahoy, Admin!")
}

func TestNewsletter_IsNotSentTwice(t *testing.T) {
	f := newNewsletterFixture(t, monday14June)
	settings, err := f.settings.Get(context.Background())
	require.NoError(t, err)
	settings.Newsletter = domain.NewsletterConfig{Enabled: true, Frequency: "weekly", DayOfMonth: 1}
	require.NoError(t, f.settings.Update(context.Background(), settings))

	// If the date cannot be saved, the next check would send the newsletter again
	testutil.FailWrites(t, f.db, "UPDATE ON settings")
	require.Error(t, f.sendIfDue(context.Background()))
	_, err = f.db.Exec("DROP TRIGGER fail_writes")
	require.NoError(t, err)

	require.NoError(t, f.sendIfDue(context.Background()))
	require.NoError(t, f.sendIfDue(context.Background()))
	assert.Len(t, sentEmails(f.emailService, f.resend), 2, "one for each subscriber")
}

// duringStats calls a function while a newsletter is being put together
type duringStats struct {
	repository.VacationRepository
	call func()
}

func (r duringStats) GetMonthlyStats(ctx context.Context, month time.Time) (*repository.MonthlyStats, error) {
	r.call()
	return r.VacationRepository.GetMonthlyStats(ctx, month)
}

func TestNewsletter_ScheduleWaitsForAnAdminWhoIsSendingIt(t *testing.T) {
	ctx := context.Background()
	f := newNewsletterFixture(t, monday14June)
	settings, err := f.settings.Get(ctx)
	require.NoError(t, err)
	settings.Newsletter = domain.NewsletterConfig{Enabled: true, Frequency: "weekly", DayOfMonth: 1}
	require.NoError(t, f.settings.Update(ctx, settings))

	scheduled := make(chan error, 1)
	var once sync.Once
	f.vacationRepo = duringStats{f.vacationRepo, func() {
		once.Do(func() {
			go func() { scheduled <- f.sendIfDue(ctx) }()
			time.Sleep(100 * time.Millisecond) // enough to send it, if nothing stopped the schedule
		})
	}}

	_, err = f.Send(ctx)

	require.NoError(t, err)
	require.NoError(t, <-scheduled)
	assert.Len(t, sentEmails(f.emailService, f.resend), 2, "one for each subscriber")
}

func TestNewsletter_NobodyToSendTo(t *testing.T) {
	t.Run("no subscribers", func(t *testing.T) {
		f := newNewsletterFixture(t, monday14June)
		for _, id := range []string{"emp", "admin"} {
			require.NoError(t, f.users.UpdateEmailPreferences(context.Background(), id, domain.EmailPreferences{}))
		}
		count, err := f.Send(context.Background())
		require.NoError(t, err)
		assert.Zero(t, count)
		assert.Nil(t, f.lastSent(t))
		assert.Empty(t, sentEmails(f.emailService, f.resend))
	})

	t.Run("email is not configured", func(t *testing.T) {
		f := newNewsletterFixture(t, monday14June)
		f.emailService.Close(context.Background())
		f.emailService.outbox = nil
		_, err := f.Send(context.Background())
		assertAppError(t, err, dto.ErrEmailNotConfigured)
		assert.Nil(t, f.lastSent(t))
	})
}

// February has no 31st: a month before 31 March must not be a day in March
func TestNewsletter_AtTheEndOfAMonth(t *testing.T) {
	f := newNewsletterFixture(t, time.Date(2027, time.March, 31, 9, 0, 0, 0, time.UTC))
	reader, err := f.users.GetByID(context.Background(), "admin")
	require.NoError(t, err)

	content, err := f.Render(context.Background(), reader)

	require.NoError(t, err)
	assert.Contains(t, content.Text, "Monthly Summary - February 2027")
}

func TestNewsletter_Contents(t *testing.T) {
	now := time.Date(2027, time.January, 31, 9, 0, 0, 0, time.UTC)
	f := newNewsletterFixture(t, now)
	ctx := context.Background()
	require.NoError(t, f.users.UpdateVacationBalance(ctx, "emp", 1))
	add := func(id, submitted, start, end string, days int, status domain.VacationStatus) {
		testutil.CreateTestVacation(t, f.requests, id, "emp", start, end, days, status)
		_, err := f.db.Exec("UPDATE vacation_requests SET created_at = ? WHERE id = ?", submitted, id)
		require.NoError(t, err)
	}
	add("over", "2026-12-01 08:00:00", "2027-01-25", "2027-01-30", 5, domain.StatusApproved)
	add("today", "2026-12-31 23:59:59", "2027-01-29", "2027-01-31", 1, domain.StatusApproved)
	add("rejected", "2026-12-15 08:00:00", "2027-02-01", "2027-02-02", 2, domain.StatusRejected)
	add("next month", "2027-01-01 00:00:00", "2027-02-28", "2027-03-05", 6, domain.StatusApproved)
	add("later", "2026-11-30 23:59:59", "2027-03-01", "2027-03-03", 3, domain.StatusApproved)
	reader, err := f.users.GetByID(ctx, "admin")
	require.NoError(t, err)

	content, err := f.Render(ctx, reader)

	require.NoError(t, err)
	assert.Equal(t, `VacayTracker Monthly Summary - December 2026

Ahoy, Admin!

Here's your monthly vacation summary from VacayTracker.

=== MONTHLY STATISTICS ===
Requests Submitted: 3
Approved: 2
Rejected: 1
Pending: 0
Days Approved: 6

=== UPCOMING VACATIONS ===
Team members on vacation until 28 February 2027:
- Employee: 2027-01-29 - 2027-01-31 (1 day)
- Employee: 2027-02-28 - 2027-03-05 (6 days)

=== LOW BALANCE REMINDER ===
The following team members have low vacation balances:
- Employee: 1 day remaining

View your dashboard at: https://vacay.example.com/dashboard

---
VacayTracker - Your vacation tracking companion
You're receiving this because you opted in to digest emails.
`, content.Text)
	for _, part := range []string{"December 2026", "until 28 February 2027", "(1 day)", "(6 days)", "opted in to digest emails"} {
		assert.Contains(t, content.HTML, part)
	}
	f.emailService.Close(ctx)
}
