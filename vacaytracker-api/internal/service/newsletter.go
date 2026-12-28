package service

import (
	"context"
	"log"
	"sync"
	"time"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/resend"
)

const (
	// lowBalanceThreshold is the balance in days up to which the newsletter tells admins about a user
	lowBalanceThreshold = 5
	// scheduleInterval is how often the newsletter's schedule is checked
	scheduleInterval = time.Hour
)

// NewsletterService sends a summary of the team's vacations to everyone who subscribed to it
type NewsletterService struct {
	userRepo     repository.UserRepository
	vacationRepo repository.VacationRepository
	settingsRepo repository.SettingsRepository
	emailService *EmailService
	now          func() time.Time
	// sending is held while a newsletter is sent, so that the schedule does not send another one
	// before the date of the first is saved
	sending sync.Mutex
}

// NewNewsletterService creates a new NewsletterService
func NewNewsletterService(
	userRepo repository.UserRepository,
	vacationRepo repository.VacationRepository,
	settingsRepo repository.SettingsRepository,
	emailService *EmailService,
) *NewsletterService {
	return &NewsletterService{
		userRepo:     userRepo,
		vacationRepo: vacationRepo,
		settingsRepo: settingsRepo,
		emailService: emailService,
		now:          time.Now,
	}
}

// Render returns the newsletter as it would be sent to the given reader today
func (s *NewsletterService) Render(ctx context.Context, reader *domain.User) (*EmailContent, error) {
	data, err := s.collect(ctx, s.now())
	if err != nil {
		return nil, err
	}
	return s.renderFor(reader, data)
}

// Recipients returns the users who subscribed to the newsletter
func (s *NewsletterService) Recipients(ctx context.Context) ([]*domain.User, error) {
	return s.userRepo.GetNewsletterRecipients(ctx)
}

// Send sends the newsletter to everyone who subscribed to it and returns how many they are
func (s *NewsletterService) Send(ctx context.Context) (int, error) {
	s.sending.Lock()
	defer s.sending.Unlock()
	return s.send(ctx)
}

// send does the work of Send. The caller holds the lock.
func (s *NewsletterService) send(ctx context.Context) (int, error) {
	if err := s.emailService.requireConfigured(); err != nil {
		return 0, err
	}
	recipients, err := s.Recipients(ctx)
	if err != nil || len(recipients) == 0 {
		return 0, err
	}

	now := s.now()
	data, err := s.collect(ctx, now)
	if err != nil {
		return 0, err
	}
	emails := make([]resend.Email, len(recipients))
	for i, recipient := range recipients {
		content, err := s.renderFor(recipient, data)
		if err != nil {
			return 0, err
		}
		emails[i] = s.emailService.address(newsletterEmail.name, recipient.Email, content)
	}

	// The date comes first: if it cannot be saved, the schedule would send the newsletter again
	// every hour
	if err := s.settingsRepo.UpdateLastNewsletterSent(ctx, now); err != nil {
		return 0, err
	}
	for _, email := range emails {
		s.emailService.outbox.add(email)
	}
	return len(recipients), nil
}

// collect gathers what the newsletter is about: the numbers of the last week or month, depending on
// how often it is sent, and who is on vacation until the end of the next month
func (s *NewsletterService) collect(ctx context.Context, now time.Time) (newsletterData, error) {
	settings, err := s.settingsRepo.Get(ctx)
	if err != nil {
		return newsletterData{}, err
	}

	// Counting from the first of the month: a month before 31 March would be 3 March
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	endOfNextMonth := thisMonth.AddDate(0, 2, -1)

	title, period := "Monthly Summary", thisMonth.AddDate(0, -1, 0).Format("January 2006")
	from, until := thisMonth.AddDate(0, -1, 0), thisMonth
	if settings.Newsletter.Frequency == "weekly" {
		from, until = lastWeek(now)
		title = "Weekly Summary"
		period = from.Format("2 January") + " - " + until.AddDate(0, 0, -1).Format("2 January 2006")
	}

	stats, err := s.vacationRepo.GetStats(ctx, from, until)
	if err != nil {
		return newsletterData{}, err
	}
	upcoming, err := s.vacationRepo.ListTeam(ctx, now.Format(time.DateOnly), endOfNextMonth.Format(time.DateOnly))
	if err != nil {
		return newsletterData{}, err
	}
	lowBalance, err := s.userRepo.GetLowBalanceUsers(ctx, lowBalanceThreshold)
	if err != nil {
		return newsletterData{}, err
	}

	return newsletterData{
		Title:         title,
		Period:        period,
		Stats:         stats,
		Upcoming:      upcoming,
		UpcomingUntil: endOfNextMonth.Format("2 January 2006"),
		LowBalance:    lowBalance,
	}, nil
}

// lastWeek returns when the last complete week began, on a Monday, and when it was over
func lastWeek(now time.Time) (from, until time.Time) {
	sinceMonday := (int(now.Weekday()) + 6) % 7
	until = time.Date(now.Year(), now.Month(), now.Day()-sinceMonday, 0, 0, 0, 0, now.Location())
	return until.AddDate(0, 0, -7), until
}

func (s *NewsletterService) renderFor(reader *domain.User, data newsletterData) (*EmailContent, error) {
	data.UserName = reader.Name
	data.DaysLeft = reader.VacationBalance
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

	settings, err := s.settingsRepo.Get(ctx)
	if err != nil {
		return err
	}
	if !newsletterDue(settings.Newsletter, s.now()) {
		return nil
	}
	count, err := s.send(ctx)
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
