package service

import (
	"embed"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository"
)

// Every email has an HTML and a plain text version, each a file that fills in the blocks of its
// layout.
//
//go:embed emails
var emailFiles embed.FS

// The names are also the ones the API uses for previews and test emails
var (
	welcomeEmail           = parseEmailTemplate("welcome", "Welcome to VacayTracker!")
	passwordResetEmail     = parseEmailTemplate("password_reset", "Your New VacayTracker Password")
	requestSubmittedEmail  = parseEmailTemplate("request_submitted", "Vacation Request Submitted")
	requestApprovedEmail   = parseEmailTemplate("request_approved", "Vacation Request Approved!")
	requestRejectedEmail   = parseEmailTemplate("request_rejected", "Vacation Request Update")
	adminNotificationEmail = parseEmailTemplate("admin_notification", "New Vacation Request Pending")
	newsletterEmail        = parseEmailTemplate("newsletter", "VacayTracker {{.Title}}")
)

// credentialsEmailData is what a user needs to sign in
type credentialsEmailData struct {
	UserName     string
	UserEmail    string
	TempPassword string
}

// requestEmailData describes a vacation request. The user is its owner; the reason is the owner's
// for the admins and the admin's for the owner of a rejected request.
type requestEmailData struct {
	UserName  string
	StartDate string
	EndDate   string
	TotalDays int
	Reason    string
}

type newsletterData struct {
	UserName string
	// DaysLeft is what the reader has left of the vacation year
	DaysLeft int
	// Title says how often the newsletter comes
	Title string
	// Period is the month or the week of the statistics
	Period string
	Stats  *repository.RequestStats
	// Upcoming are the approved vacations from today until UpcomingUntil
	Upcoming      []*domain.TeamVacation
	UpcomingUntil string
	// LowBalance are the users with few days left, if the reader is an admin
	LowBalance []*domain.UserBalance
}

// EmailContent is an email without its recipient
type EmailContent struct {
	Subject string
	HTML    string
	Text    string
}

type emailTemplate struct {
	name    string
	subject *texttemplate.Template
	html    *htmltemplate.Template
	text    *texttemplate.Template
}

// parseEmailTemplate panics if a template is broken, so the program does not start with it
func parseEmailTemplate(name, subject string) *emailTemplate {
	return &emailTemplate{
		name:    name,
		subject: texttemplate.Must(texttemplate.New("subject").Parse(subject)),
		html:    htmltemplate.Must(htmltemplate.ParseFS(emailFiles, "emails/layout.html", "emails/"+name+".html")),
		text:    texttemplate.Must(texttemplate.ParseFS(emailFiles, "emails/layout.txt", "emails/"+name+".txt")),
	}
}

func (t *emailTemplate) render(appURL string, data any) (*EmailContent, error) {
	var subject, html, text strings.Builder
	if err := t.subject.Execute(&subject, data); err != nil {
		return nil, fmt.Errorf("failed to render the subject of the %s email: %w", t.name, err)
	}
	page := struct {
		Subject string
		AppURL  string
		Data    any
	}{subject.String(), appURL, data}

	if err := t.html.Execute(&html, page); err != nil {
		return nil, fmt.Errorf("failed to render the %s email: %w", t.name, err)
	}
	if err := t.text.Execute(&text, page); err != nil {
		return nil, fmt.Errorf("failed to render the text of the %s email: %w", t.name, err)
	}
	return &EmailContent{Subject: subject.String(), HTML: html.String(), Text: text.String()}, nil
}
