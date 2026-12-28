package service

import (
	"cmp"
	"context"
	"log"
	"slices"
	"sync"
	"time"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/resend"
)

const (
	// lowBalanceThreshold is the number of days left up to which the newsletter tells admins about a
	// user
	lowBalanceThreshold = 5
	// scheduleInterval is how often the newsletter's schedule is checked
	scheduleInterval = time.Hour
)

// NewsletterService sends a summary of the team's vacations to everyone who subscribed to it
type NewsletterService struct {
	transactor   repository.Transactor
	emailService *EmailService
	now          func() time.Time
	// sending is held while a newsletter is sent, so that the schedule does not send another one
	// before the date of the first is saved
	sending sync.Mutex
}

// NewNewsletterService creates a new NewsletterService
func NewNewsletterService(transactor repository.Transactor, emailService *EmailService) *NewsletterService {
	return &NewsletterService{
		transactor:   transactor,
		emailService: emailService,
		now:          time.Now,
	}
}

// edition is the newsletter as of one moment. Everything in it is read in one transaction: with an
// older list of recipients, somebody who is no longer an admin could get the balances of today.
type edition struct {
	time       time.Time
	frequency  string
	data       newsletterData
	recipients []*domain.UserBalance
}

// NewsletterPreview is the newsletter as it would be sent to an admin today
type NewsletterPreview struct {
	Frequency  string // it decides what the newsletter is about
	Content    *EmailContent
	Admin      *domain.UserBalance
	Recipients []*domain.UserBalance // who subscribed to it
}

// Preview returns today's newsletter for an admin, without sending it
func (s *NewsletterService) Preview(ctx context.Context, adminID string) (*NewsletterPreview, error) {
	var admin *domain.UserBalance
	today, err := withinTx(ctx, s.transactor, func(tx repository.Repositories) (*edition, error) {
		settings, err := tx.Settings.Get(ctx)
		if err != nil {
			return nil, err
		}
		now := s.now()
		day := calendarDate(now)
		if admin, err = requireBalance(ctx, tx, adminID, settings.VacationYear(day), day); err != nil {
			return nil, err
		}
		// The middleware has checked that already, but before the transaction
		if !admin.IsAdmin() {
			return nil, dto.ErrAdminRequiredError()
		}
		return collectEdition(ctx, tx, settings, now)
	})
	if err != nil {
		return nil, err
	}
	content, err := s.renderFor(admin, today.data)
	if err != nil {
		return nil, err
	}
	return &NewsletterPreview{
		Frequency:  today.frequency,
		Content:    content,
		Admin:      admin,
		Recipients: today.recipients,
	}, nil
}

// Send sends the newsletter to everyone who subscribed to it and returns how many they are. It
// refuses to if the newsletter no longer has the frequency that the admin has seen.
func (s *NewsletterService) Send(ctx context.Context, expectedFrequency string) (int, error) {
	s.sending.Lock()
	defer s.sending.Unlock()

	today, err := withinTx(ctx, s.transactor, func(tx repository.Repositories) (*edition, error) {
		settings, err := tx.Settings.Get(ctx)
		if err != nil {
			return nil, err
		}
		if current := settings.Newsletter.Frequency; current != expectedFrequency {
			return nil, dto.ErrFrequencyChangedError(current)
		}
		return collectEdition(ctx, tx, settings, s.now())
	})
	if err != nil {
		return 0, err
	}
	return s.send(ctx, today)
}

// send sends an edition of the newsletter. The caller has held the lock since before it was
// collected.
func (s *NewsletterService) send(ctx context.Context, e *edition) (int, error) {
	if err := s.emailService.requireConfigured(); err != nil {
		return 0, err
	}
	if len(e.recipients) == 0 {
		return 0, nil
	}

	emails := make([]resend.Email, len(e.recipients))
	for i, recipient := range e.recipients {
		content, err := s.renderFor(recipient, e.data)
		if err != nil {
			return 0, err
		}
		emails[i] = s.emailService.address(newsletterEmail.name, recipient.Email, content)
	}

	// The date comes first: if it cannot be saved, the schedule would send the newsletter again
	// every hour
	err := s.transactor.WithinTx(ctx, func(tx repository.Repositories) error {
		return tx.Settings.UpdateLastNewsletterSent(ctx, e.time)
	})
	if err != nil {
		return 0, err
	}
	for _, email := range emails {
		s.emailService.outbox.add(email)
	}
	return len(emails), nil
}

// collectEdition gathers what the newsletter is about: the numbers of the last week or month,
// depending on how often it is sent, and who is on vacation until the end of the next month.
//
// The caller reads the clock within the transaction, which may have waited for another one, even
// past midnight.
func collectEdition(ctx context.Context, tx repository.Repositories, settings *domain.Settings, now time.Time) (*edition, error) {
	// Counting from the first of the month: a month before 31 March would be 3 March
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	// At noon, because not every day has a midnight in every time zone
	endOfNextMonth := time.Date(now.Year(), now.Month()+2, 0, 12, 0, 0, 0, now.Location())

	title, period := "Monthly Summary", thisMonth.AddDate(0, -1, 0).Format("January 2006")
	from, until := thisMonth.AddDate(0, -1, 0), thisMonth
	if settings.Newsletter.Frequency == "weekly" {
		from, until = lastWeek(now)
		title = "Weekly Summary"
		// Not a day before until: where Sunday has no midnight, that would be on Saturday
		lastDay := until.Add(-time.Nanosecond)
		period = from.Format("2 January") + " - " + lastDay.Format("2 January 2006")
	}

	stats, err := tx.Vacations.GetStats(ctx, from, until)
	if err != nil {
		return nil, err
	}
	upcoming, err := tx.Vacations.ListTeam(ctx, now.Format(time.DateOnly), endOfNextMonth.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	today := calendarDate(now)
	users, err := tx.Balances.List(ctx, nil, "", settings.VacationYear(today), today)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(users, func(a, b *domain.UserBalance) int { return cmp.Compare(a.Name, b.Name) })
	var recipients, lowBalance []*domain.UserBalance
	for _, user := range users {
		if user.EmailPreferences.WeeklyDigest {
			recipients = append(recipients, user)
		}
		if user.Balance.Left() <= lowBalanceThreshold {
			lowBalance = append(lowBalance, user)
		}
	}
	slices.SortStableFunc(lowBalance, func(a, b *domain.UserBalance) int {
		return cmp.Compare(a.Balance.Left(), b.Balance.Left())
	})

	return &edition{
		time:      now,
		frequency: settings.Newsletter.Frequency,
		data: newsletterData{
			Title:         title,
			Period:        period,
			Stats:         stats,
			Upcoming:      upcoming,
			UpcomingUntil: endOfNextMonth.Format("2 January 2006"),
			LowBalance:    lowBalance,
		},
		recipients: recipients,
	}, nil
}

// lastWeek returns when the last complete week began, on a Monday, and when it was over
func lastWeek(now time.Time) (from, until time.Time) {
	sinceMonday := (int(now.Weekday()) + 6) % 7
	until = time.Date(now.Year(), now.Month(), now.Day()-sinceMonday, 0, 0, 0, 0, now.Location())
	return until.AddDate(0, 0, -7), until
}

func (s *NewsletterService) renderFor(reader *domain.UserBalance, data newsletterData) (*EmailContent, error) {
	data.UserName = reader.Name
	data.DaysLeft = reader.Balance.Left()
	// How many days a colleague has left is only for the admins
	if !reader.IsAdmin() {
		data.LowBalance = nil
	}
	return newsletterEmail.render(s.emailService.appURL, data)
}

// ============================================
// Schedule
// ============================================

// RunSchedule sends the newsletter on the days the admin chose, until the context ends
func (s *NewsletterService) RunSchedule(ctx context.Context) {
	ticker := time.NewTicker(scheduleInterval)
	defer ticker.Stop()
	for {
		if err := s.sendIfDue(ctx); err != nil && ctx.Err() == nil {
			log.Printf("[NEWSLETTER ERROR] The newsletter was not sent: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *NewsletterService) sendIfDue(ctx context.Context) error {
	s.sending.Lock()
	defer s.sending.Unlock()

	today, err := withinTx(ctx, s.transactor, func(tx repository.Repositories) (*edition, error) {
		settings, err := tx.Settings.Get(ctx)
		if err != nil {
			return nil, err
		}
		now := s.now()
		if !newsletterDue(settings.Newsletter, now) {
			return nil, nil
		}
		return collectEdition(ctx, tx, settings, now)
	})
	if err != nil || today == nil {
		return err
	}
	count, err := s.send(ctx, today)
	if err != nil {
		return err
	}
	log.Printf("[NEWSLETTER] On its way to %d recipients", count)
	return nil
}

// newsletterDue tells whether the newsletter has to be sent on the day of now and was not yet
func newsletterDue(newsletter domain.NewsletterConfig, now time.Time) bool {
	if !newsletter.Enabled {
		return false
	}
	// The database keeps the time in the zone it was saved in, which is not always today's
	if sent := newsletter.LastSentAt; sent != nil && sent.In(now.Location()).Format(time.DateOnly) == now.Format(time.DateOnly) {
		return false
	}
	switch newsletter.Frequency {
	case "monthly":
		return now.Day() == newsletter.DayOfMonth
	case "weekly":
		return now.Weekday() == time.Monday
	default:
		return false
	}
}
