package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/resend"
)

// testEmailTimeout is how long an admin waits for the result of a test email. It must be shorter
// than the server's time limit for an answer.
const testEmailTimeout = 8 * time.Second

// EmailService tells people by email what happened. The emails are sent in the background, so a
// failure is logged but does not reach the person whose action caused the email.
type EmailService struct {
	appURL   string
	from     string
	userRepo repository.UserRepository
	outbox   *outbox // nil if email is not configured
}

// NewEmailService creates a new EmailService, which must be closed
func NewEmailService(cfg *config.Config, userRepo repository.UserRepository) *EmailService {
	s := &EmailService{
		appURL:   cfg.AppURL,
		from:     fmt.Sprintf("%s <%s>", cfg.EmailFromName, cfg.EmailFromAddress),
		userRepo: userRepo,
	}
	if cfg.EmailEnabled() {
		s.outbox = newOutbox(newResendClient(cfg.ResendBaseURL, cfg.ResendAPIKey))
	}
	return s
}

// Close sends what is still waiting, until the context ends. What does not make it is logged.
func (s *EmailService) Close(ctx context.Context) {
	if s.outbox != nil {
		s.outbox.close(ctx)
	}
}

// requireConfigured returns an error for the admin if no email can be sent
func (s *EmailService) requireConfigured() error {
	if s.outbox == nil {
		return dto.ErrEmailNotConfiguredError()
	}
	return nil
}

// UserCreated welcomes a new user and tells them the password to sign in with
func (s *EmailService) UserCreated(user *domain.User, password string) {
	s.notify(welcomeEmail, user.Email, "", credentialsEmailData{user.Name, user.Email, password})
}

// PasswordReset tells a user the new password that an admin gave them
func (s *EmailService) PasswordReset(user *domain.User, password string) {
	s.notify(passwordResetEmail, user.Email, "", credentialsEmailData{user.Name, user.Email, password})
}

// RequestCreated confirms a new request to its owner and asks the admins to review it, unless it
// is approved already.
func (s *EmailService) RequestCreated(ctx context.Context, request *domain.VacationRequest) {
	// The request exists, whether or not anyone still waits for the answer
	ctx = context.WithoutCancel(ctx)

	owner := s.requestOwner(ctx, request)
	if owner == nil {
		return
	}
	if request.IsApproved() {
		s.notifyOwner(requestApprovedEmail, owner, request)
		return
	}
	s.notifyOwner(requestSubmittedEmail, owner, request)

	admins, err := s.userRepo.GetByRole(ctx, domain.RoleAdmin)
	if err != nil {
		log.Printf("[EMAIL ERROR] The admins were not told about request %s: %v", request.ID, err)
		return
	}
	for _, admin := range admins {
		if admin.EmailPreferences.TeamNotifications {
			// A reply goes to the person who wants the vacation
			s.notify(adminNotificationEmail, admin.Email, owner.Email, newRequestEmailData(owner, request, request.Reason))
		}
	}
}

// RequestReviewed tells the owner of a request whether it was approved or rejected
func (s *EmailService) RequestReviewed(ctx context.Context, request *domain.VacationRequest) {
	owner := s.requestOwner(context.WithoutCancel(ctx), request)
	if owner == nil {
		return
	}
	if request.IsApproved() {
		s.notifyOwner(requestApprovedEmail, owner, request)
	} else {
		s.notifyOwner(requestRejectedEmail, owner, request)
	}
}

// requestOwner loads the owner of a request, or returns nil if there is nobody to tell
func (s *EmailService) requestOwner(ctx context.Context, request *domain.VacationRequest) *domain.User {
	if s.outbox == nil {
		return nil
	}
	owner, err := s.userRepo.GetByID(ctx, request.UserID)
	if err != nil {
		log.Printf("[EMAIL ERROR] Nobody was told about request %s: %v", request.ID, err)
		return nil
	}
	return owner
}

func (s *EmailService) notifyOwner(template *emailTemplate, owner *domain.User, request *domain.VacationRequest) {
	if owner.EmailPreferences.VacationUpdates {
		s.notify(template, owner.Email, "", newRequestEmailData(owner, request, request.RejectionReason))
	}
}

// notify renders an email and sends it in the background
func (s *EmailService) notify(template *emailTemplate, to, replyTo string, data any) {
	if s.outbox == nil {
		return
	}
	content, err := template.render(s.appURL, data)
	if err != nil {
		log.Printf("[EMAIL ERROR] %s was not told: %v", to, err)
		return
	}
	email := s.address(template.name, to, content)
	email.ReplyTo = replyTo
	s.outbox.add(email)
}

// address turns content into an email to someone. The kind is the name of its template.
func (s *EmailService) address(kind, to string, content *EmailContent) resend.Email {
	return resend.Email{
		From:    s.from,
		To:      to,
		Subject: content.Subject,
		HTML:    content.HTML,
		Text:    content.Text,
		Tags:    []resend.Tag{{Name: "type", Value: kind}},
	}
}

func newRequestEmailData(owner *domain.User, request *domain.VacationRequest, reason *string) requestEmailData {
	data := requestEmailData{
		UserName:  owner.Name,
		StartDate: request.StartDate,
		EndDate:   request.EndDate,
		TotalDays: request.TotalDays(),
	}
	if reason != nil {
		data.Reason = *reason
	}
	return data
}

// ============================================
// Previews and test emails
// ============================================

// Sample renders the email with the given template name with made-up data. The newsletter has
// real data and comes from the NewsletterService.
func (s *EmailService) Sample(name string, reader *domain.User) (*EmailContent, error) {
	request := requestEmailData{UserName: reader.Name, StartDate: "2025-01-15", EndDate: "2025-01-22", TotalDays: 6}

	switch name {
	case welcomeEmail.name:
		return welcomeEmail.render(s.appURL, credentialsEmailData{reader.Name, reader.Email, "TestPassword123!"})
	case passwordResetEmail.name:
		return passwordResetEmail.render(s.appURL, credentialsEmailData{reader.Name, reader.Email, "TestPassword123!"})
	case requestSubmittedEmail.name:
		return requestSubmittedEmail.render(s.appURL, request)
	case requestApprovedEmail.name:
		return requestApprovedEmail.render(s.appURL, request)
	case requestRejectedEmail.name:
		request.Reason = "This is a test rejection reason for demonstration purposes."
		return requestRejectedEmail.render(s.appURL, request)
	case adminNotificationEmail.name:
		request.UserName = "Test Employee"
		request.Reason = "Beach vacation with family"
		return adminNotificationEmail.render(s.appURL, request)
	default:
		return nil, dto.ErrValidationError("Unknown email template")
	}
}

// SendTest sends an email right away and tells whether Resend took it, so that an admin can check
// the configuration
func (s *EmailService) SendTest(ctx context.Context, name, to string, content *EmailContent) error {
	if err := s.requireConfigured(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, testEmailTimeout)
	defer cancel()

	err := s.outbox.sendOnce(ctx, s.address(name, to, content))
	if err == nil {
		return nil
	}
	log.Printf("[EMAIL ERROR] The test email to %s was not sent: %v", to, err)
	var refusal *resend.Error
	if errors.As(err, &refusal) {
		return dto.ErrEmailFailedError("Resend refused the email: " + refusal.Message)
	}
	return dto.ErrEmailFailedError("Resend could not be reached")
}
