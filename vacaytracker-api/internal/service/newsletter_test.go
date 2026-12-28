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
	"vacaytracker-api/internal/resend"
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
	transactor *afterFirstTx
	settings   *sqlite.SettingsRepository
	resend     *fakeResend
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
	emails, fake := newTestEmailService(t, f.users)
	s := NewNewsletterService(f.db, emails)
	s.now = func() time.Time { return now }
	transactor := &afterFirstTx{Transactor: f.db}
	s.transactor = transactor
	return &newsletterFixture{s, f, transactor, settings, fake}
}

// afterFirstTx calls a function right after the first transaction, which is when the newsletter has
// been collected, but not sent
type afterFirstTx struct {
	repository.Transactor
	once sync.Once
	call func()
}

func (a *afterFirstTx) WithinTx(ctx context.Context, fn func(tx repository.Repositories) error) error {
	err := a.Transactor.WithinTx(ctx, fn)
	if a.call != nil {
		a.once.Do(a.call)
	}
	return err
}

func (f *newsletterFixture) makeWeekly(t *testing.T) {
	t.Helper()
	settings, err := f.settings.Get(context.Background())
	require.NoError(t, err)
	settings.Newsletter = domain.NewsletterConfig{Enabled: true, Frequency: "weekly", DayOfMonth: 1}
	require.NoError(t, f.settings.Update(context.Background(), settings))
}

func (f *newsletterFixture) lastSent(t *testing.T) *time.Time {
	t.Helper()
	settings, err := f.settings.Get(context.Background())
	require.NoError(t, err)
	return settings.Newsletter.LastSentAt
}

func TestNewsletter_Send(t *testing.T) {
	f := newNewsletterFixture(t, monday14June)

	count, err := f.Send(context.Background(), "monthly")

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
	f.makeWeekly(t)

	// If the date cannot be saved, the next check would send the newsletter again
	testutil.FailWrites(t, f.db, "UPDATE ON settings")
	require.Error(t, f.sendIfDue(context.Background()))
	_, err := f.db.Exec("DROP TRIGGER fail_writes")
	require.NoError(t, err)

	require.NoError(t, f.sendIfDue(context.Background()))
	require.NoError(t, f.sendIfDue(context.Background()))
	assert.Len(t, sentEmails(f.emailService, f.resend), 2, "one for each subscriber")
}

func TestNewsletter_ScheduleWaitsForAnAdminWhoIsSendingIt(t *testing.T) {
	ctx := context.Background()
	f := newNewsletterFixture(t, monday14June)
	f.makeWeekly(t)

	scheduled := make(chan error, 1)
	f.transactor.call = func() {
		go func() { scheduled <- f.sendIfDue(ctx) }()
		time.Sleep(100 * time.Millisecond) // enough to send it, if nothing stopped the schedule
	}

	_, err := f.Send(ctx, "weekly")

	require.NoError(t, err)
	require.NoError(t, <-scheduled)
	assert.Len(t, sentEmails(f.emailService, f.resend), 2, "one for each subscriber")
}

// If its parts were from different moments, somebody who is no longer an admin could get the balances
// of today, or a monthly edition could be sent on a Monday
func TestNewsletter_IsFromOneMoment(t *testing.T) {
	ctx := context.Background()
	f := newNewsletterFixture(t, monday14June)
	f.makeWeekly(t)
	require.NoError(t, f.users.UpdateVacationBalance(ctx, "other", 2))
	f.transactor.call = func() {
		f.now = func() time.Time { return monday14June.AddDate(0, 0, 1) }
		settings, err := f.settings.Get(ctx)
		require.NoError(t, err)
		settings.Newsletter.Frequency = "monthly"
		require.NoError(t, f.settings.Update(ctx, settings))
		require.NoError(t, f.users.UpdateProfile(ctx, &domain.User{ID: "admin", Email: "admin@test.com", Name: "Admin", Role: domain.RoleEmployee}))
		require.NoError(t, f.users.UpdateVacationBalance(ctx, "other", 3))
	}

	require.NoError(t, f.sendIfDue(ctx))

	texts := map[string]string{}
	for _, email := range sentEmails(f.emailService, f.resend) {
		texts[email.To] = email.Text
	}
	require.Len(t, texts, 2)
	assert.Contains(t, texts["admin@test.com"], "VacayTracker Weekly Summary - 7 June - 13 June 2027\n")
	assert.Contains(t, texts["admin@test.com"], "- Other Employee: 2 days remaining")
	assert.True(t, f.lastSent(t).Equal(monday14June))
}

// waitingTransactor lets time pass before a transaction starts, as if another one took that long
type waitingTransactor struct {
	repository.Transactor
	wait func()
}

func (w *waitingTransactor) WithinTx(ctx context.Context, fn func(tx repository.Repositories) error) error {
	w.wait()
	return w.Transactor.WithinTx(ctx, fn)
}

func TestNewsletter_IsFromTheDayItsTransactionStarts(t *testing.T) {
	ctx := context.Background()
	midnight := time.Date(2027, time.June, 14, 0, 0, 0, 0, time.UTC)
	f := newNewsletterFixture(t, midnight.Add(-time.Second))
	f.makeWeekly(t)
	f.NewsletterService.transactor = &waitingTransactor{f.db, func() {
		f.now = func() time.Time { return midnight }
	}}

	require.NoError(t, f.sendIfDue(ctx))

	require.NotNil(t, f.lastSent(t))
	assert.True(t, f.lastSent(t).Equal(midnight))

	f.now = func() time.Time { return midnight.Add(-time.Second) }
	preview, err := f.Preview(ctx, "admin")
	require.NoError(t, err)
	assert.Contains(t, preview.Content.Text, "7 June - 13 June 2027")
}

// In Santiago, clocks go from Saturday 23:59 to Sunday 1:00 on 5 September 2027
func TestNewsletter_WeekEndsOnADayWithoutMidnight(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	f := newNewsletterFixture(t, time.Date(2027, time.September, 6, 9, 0, 0, 0, santiago))
	f.makeWeekly(t)

	preview, err := f.Preview(context.Background(), "admin")

	require.NoError(t, err)
	assert.Contains(t, preview.Content.Text, "30 August - 5 September 2027")
}

// On the Azores, 31 March 2030 begins at 1:00
func TestNewsletter_NextMonthEndsOnADayWithoutMidnight(t *testing.T) {
	azores, err := time.LoadLocation("Atlantic/Azores")
	require.NoError(t, err)
	f := newNewsletterFixture(t, time.Date(2030, time.February, 4, 9, 0, 0, 0, azores))
	testutil.CreateTestVacation(t, f.requests, "april", "emp", "2030-03-31", "2030-04-01", 2, domain.StatusApproved)

	preview, err := f.Preview(context.Background(), "admin")

	require.NoError(t, err)
	assert.Contains(t, preview.Content.Text, "Team members on vacation until 31 March 2030:\n- Employee: ")
}

// The frequency decides what the newsletter is about: what is sent is what the admin has seen
func TestNewsletter_FrequencyHasChanged(t *testing.T) {
	f := newNewsletterFixture(t, monday14June)
	preview, err := f.Preview(context.Background(), "admin")
	require.NoError(t, err)
	assert.Equal(t, "monthly", preview.Frequency)
	f.makeWeekly(t)

	_, err = f.Send(context.Background(), preview.Frequency)

	assertAppError(t, err, dto.ErrFrequencyChanged)
	assert.Nil(t, f.lastSent(t))
	assert.Empty(t, sentEmails(f.emailService, f.resend))
}

// The middleware has let them in as an admin, but that was before the preview is made
func TestNewsletter_PreviewIsOnlyForAdmins(t *testing.T) {
	f := newNewsletterFixture(t, monday14June)

	preview, err := f.Preview(context.Background(), "emp")
	assertAppError(t, err, dto.ErrAdminRequired)
	assert.Nil(t, preview)

	_, err = f.Preview(context.Background(), "nobody")
	assertAppError(t, err, dto.ErrUserNotFound)
}

func TestNewsletter_NobodyToSendTo(t *testing.T) {
	t.Run("no subscribers", func(t *testing.T) {
		f := newNewsletterFixture(t, monday14June)
		for _, id := range []string{"emp", "admin"} {
			require.NoError(t, f.users.UpdateEmailPreferences(context.Background(), id, domain.EmailPreferences{}))
		}
		count, err := f.Send(context.Background(), "monthly")
		require.NoError(t, err)
		assert.Zero(t, count)
		assert.Nil(t, f.lastSent(t))
		assert.Empty(t, sentEmails(f.emailService, f.resend))
	})

	t.Run("email is not configured", func(t *testing.T) {
		f := newNewsletterFixture(t, monday14June)
		f.emailService.Close(context.Background())
		f.emailService.outbox = nil
		_, err := f.Send(context.Background(), "monthly")
		assertAppError(t, err, dto.ErrEmailNotConfigured)
		assert.Nil(t, f.lastSent(t))
	})
}

// February has no 31st: a month before 31 March must not be a day in March
func TestNewsletter_AtTheEndOfAMonth(t *testing.T) {
	f := newNewsletterFixture(t, time.Date(2027, time.March, 31, 9, 0, 0, 0, time.UTC))

	preview, err := f.Preview(context.Background(), "admin")

	require.NoError(t, err)
	assert.Contains(t, preview.Content.Text, "Monthly Summary - February 2027")
}

// Everybody learns their own balance, but only admins learn that of others
func TestNewsletter_KeepsBalancesPrivate(t *testing.T) {
	ctx := context.Background()
	f := newNewsletterFixture(t, monday14June)
	require.NoError(t, f.users.UpdateVacationBalance(ctx, "emp", 1))
	require.NoError(t, f.users.UpdateVacationBalance(ctx, "other", 2))

	_, err := f.Send(ctx, "monthly")

	require.NoError(t, err)
	emails := map[string]resend.Email{}
	for _, email := range sentEmails(f.emailService, f.resend) {
		emails[email.To] = email
	}
	require.Len(t, emails, 2)
	employee, admin := emails["emp@test.com"], emails["admin@test.com"]
	assert.Contains(t, employee.Text, "You have 1 day of vacation left yourself")
	assert.NotContains(t, employee.Text, "LOW BALANCES")
	assert.NotContains(t, employee.HTML, "Low Balances")
	assert.Contains(t, admin.Text, "- Other Employee: 2 days remaining")
	assert.Contains(t, admin.HTML, "Low Balances")
}

func TestNewsletter_WeeklyIsAboutTheLastWeek(t *testing.T) {
	ctx := context.Background()
	f := newNewsletterFixture(t, monday14June)
	f.makeWeekly(t)
	for id, submitted := range map[string]string{
		"the week before": "2027-06-06 23:59:59",
		"last Monday":     "2027-06-07 00:00:00",
		"yesterday":       "2027-06-13 23:59:59",
		"today":           "2027-06-14 00:00:00",
	} {
		testutil.CreateTestVacation(t, f.requests, id, "emp", "2028-01-10", "2028-01-10", 1, domain.StatusPending)
		_, err := f.db.Exec("UPDATE vacation_requests SET created_at = ? WHERE id = ?", submitted, id)
		require.NoError(t, err)
	}

	preview, err := f.Preview(ctx, "admin")

	require.NoError(t, err)
	content := preview.Content
	assert.Equal(t, "VacayTracker Weekly Summary", content.Subject)
	assert.Contains(t, content.Text, "Weekly Summary - 7 June - 13 June 2027\n")
	assert.Contains(t, content.Text, "Requests Submitted: 2\n")
	assert.NotContains(t, content.Text+content.HTML, "onthly")
}

func TestLastWeek(t *testing.T) {
	athens, err := time.LoadLocation("Europe/Athens")
	require.NoError(t, err)
	for now, want := range map[time.Time][2]string{
		time.Date(2027, time.June, 14, 0, 0, 0, 0, athens):    {"2027-06-07T00:00:00+03:00", "2027-06-14T00:00:00+03:00"},
		time.Date(2027, time.June, 20, 23, 59, 0, 0, athens):  {"2027-06-07T00:00:00+03:00", "2027-06-14T00:00:00+03:00"},
		time.Date(2027, time.January, 2, 12, 0, 0, 0, athens): {"2026-12-21T00:00:00+02:00", "2026-12-28T00:00:00+02:00"},
		time.Date(2027, time.March, 29, 12, 0, 0, 0, athens):  {"2027-03-22T00:00:00+02:00", "2027-03-29T00:00:00+03:00"}, // summer time began
	} {
		from, until := lastWeek(now)
		assert.Equal(t, want, [2]string{from.Format(time.RFC3339), until.Format(time.RFC3339)}, now)
	}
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

	preview, err := f.Preview(ctx, "admin")

	require.NoError(t, err)
	content := preview.Content
	assert.Equal(t, "VacayTracker Monthly Summary", content.Subject)
	assert.Equal(t, `VacayTracker Monthly Summary - December 2026

Ahoy, Admin!

Here's what happened in your team. You have 10 days of vacation left yourself.

=== STATISTICS ===
Requests Submitted: 3
Approved: 2
Rejected: 1
Pending: 0
Days Approved: 6

=== UPCOMING VACATIONS ===
Team members on vacation until 28 February 2027:
- Employee: 2027-01-29 - 2027-01-31 (1 day)
- Employee: 2027-02-28 - 2027-03-05 (6 days)

=== LOW BALANCES ===
Only admins get this list. The following team members have few days left:
- Employee: 1 day remaining

View your dashboard at: https://vacay.example.com/dashboard

---
VacayTracker - Your vacation tracking companion
You're receiving this because you opted in to digest emails.
`, content.Text)
	for _, part := range []string{"<title>VacayTracker Monthly Summary</title>", "Employee</td>", "December 2026", "until 28 February 2027", "(1 day)", "(6 days)", "opted in to digest emails"} {
		assert.Contains(t, content.HTML, part)
	}
	f.emailService.Close(ctx)
}
