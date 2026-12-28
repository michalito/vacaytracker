package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/resend"
)

// withResend configures email with a stand-in for Resend that answers with the given status. The
// emails it gets are in the channel.
func withResend(t *testing.T, status int, answer string) (func(*config.Config), <-chan resend.Email) {
	t.Helper()
	emails := make(chan resend.Email, 100)
	standIn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var email resend.Email
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&email))
		emails <- email
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(standIn.Close)
	return func(cfg *config.Config) {
		cfg.ResendBaseURL = standIn.URL
		cfg.ResendAPIKey = "re_test"
		cfg.EmailFromAddress = "from@example.com"
		cfg.EmailFromName = "VacayTracker"
	}, emails
}

// run runs the application until the returned function is called, which waits for its end
func (a *app) run() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- a.server.Run(ctx) }()
	return func() {
		a.t.Helper()
		cancel()
		select {
		case err := <-ended:
			assert.NoError(a.t, err)
		case <-time.After(10 * time.Second):
			a.t.Error("the server did not stop")
		}
	}
}

var emailTemplates = []string{
	"welcome", "password_reset", "request_submitted", "request_approved", "request_rejected", "admin_notification", "newsletter",
}

func TestTestEmails_OnlyReachTheAdminWhoAsks(t *testing.T) {
	configure, emails := withResend(t, http.StatusOK, `{"id":"x"}`)
	a := newApp(t, configure)
	defer a.run()()
	// Both would get the real newsletter and the real notifications
	a.createUser("ben", domain.RoleAdmin)
	a.createUser("anna", domain.RoleEmployee)
	for _, id := range []string{"ben", "anna"} {
		require.NoError(t, a.users.UpdateEmailPreferences(context.Background(), id,
			domain.EmailPreferences{VacationUpdates: true, WeeklyDigest: true, TeamNotifications: true}))
	}
	token := a.token("admin@example.com")

	for _, template := range emailTemplates {
		preview := a.request(http.MethodPost, "/api/admin/email/preview", token, `{"template":"`+template+`"}`)
		require.Equal(t, http.StatusOK, preview.Code, preview.Body.String())
		require.Empty(t, emails, "a preview must not send anything")
		var shown dto.EmailPreviewResponse
		require.NoError(t, json.Unmarshal(preview.Body.Bytes(), &shown))

		test := a.request(http.MethodPost, "/api/admin/email/test", token, `{"template":"`+template+`"}`)
		require.Equal(t, http.StatusOK, test.Code, test.Body.String())
		require.Len(t, emails, 1)
		email := <-emails
		assert.Equal(t, "admin@example.com", email.To)
		assert.Equal(t, shown.Subject, email.Subject)
		assert.Equal(t, shown.HTMLBody, email.HTML)
		assert.Equal(t, shown.TextBody, email.Text)
	}

	unknown := a.request(http.MethodPost, "/api/admin/email/test", token, `{"template":"spam"}`)
	assert.Equal(t, http.StatusBadRequest, unknown.Code)
	assert.Empty(t, emails)
}

func TestSetPassword_TellsTheUser(t *testing.T) {
	configure, emails := withResend(t, http.StatusOK, `{"id":"x"}`)
	a := newApp(t, configure)
	stop := a.run()
	a.createUser("anna", domain.RoleEmployee)
	admin, anna := a.token("admin@example.com"), a.token("anna@example.com")

	short := a.request(http.MethodPut, "/api/admin/users/anna/password", admin, `{"password":"1234567"}`)
	require.Equal(t, http.StatusBadRequest, short.Code)
	rec := a.request(http.MethodPut, "/api/admin/users/anna/password", admin, `{"password":"12345678"}`)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "12345678")
	assert.Equal(t, http.StatusUnauthorized, a.request(http.MethodGet, "/api/auth/me", anna, "").Code)
	assert.Equal(t, http.StatusOK, a.login("anna@example.com", "12345678").Code)
	stop()
	require.Len(t, emails, 1)
	email := <-emails
	assert.Equal(t, "anna@example.com", email.To)
	assert.Equal(t, "Your New VacayTracker Password", email.Subject)
	assert.Contains(t, email.Text, "- Temporary Password: 12345678")
}

// Two admins help the same user at once. The user must not get a password that does not work.
func TestSetPassword_OnlyTellsThePasswordThatWorks(t *testing.T) {
	configure, emails := withResend(t, http.StatusOK, `{"id":"x"}`)
	a := newApp(t, configure)
	stop := a.run()
	a.createUser("anna", domain.RoleEmployee)
	admin := a.token("admin@example.com")

	passwords := []string{"the first password", "the second password"}
	codes := make([]int, len(passwords))
	var wg sync.WaitGroup
	for i, password := range passwords {
		wg.Go(func() {
			codes[i] = a.request(http.MethodPut, "/api/admin/users/anna/password", admin, `{"password":"`+password+`"}`).Code
		})
	}
	wg.Wait()

	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	working := passwords[slices.Index(codes, http.StatusOK)]
	assert.Equal(t, http.StatusOK, a.login("anna@example.com", working).Code)
	stop()
	require.Len(t, emails, 1)
	assert.Contains(t, (<-emails).Text, "- Temporary Password: "+working+"\n")
}

func TestTestEmails_TellWhatIsWrong(t *testing.T) {
	assertError := func(rec *httptest.ResponseRecorder, status int, code, message string) {
		t.Helper()
		assert.Equal(t, status, rec.Code)
		var body dto.ErrorResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, code, body.Code)
		assert.Contains(t, body.Message, message)
	}

	a := newApp(t)
	token := a.token("admin@example.com")
	assertError(a.request(http.MethodPost, "/api/admin/email/test", token, `{"template":"welcome"}`),
		http.StatusUnprocessableEntity, dto.ErrEmailNotConfigured, "not configured")
	assertError(a.request(http.MethodPost, "/api/admin/newsletter/send", token, `{"expectedFrequency":"monthly"}`),
		http.StatusUnprocessableEntity, dto.ErrEmailNotConfigured, "not configured")

	for _, body := range []string{``, `{}`, `{"expectedFrequency":"daily"}`} {
		assertError(a.request(http.MethodPost, "/api/admin/newsletter/send", token, body),
			http.StatusBadRequest, dto.ErrValidation, "")
	}

	configure, _ := withResend(t, http.StatusForbidden, `{"name":"validation_error","message":"The domain is not verified"}`)
	a = newApp(t, configure)
	defer a.run()()
	assertError(a.request(http.MethodPost, "/api/admin/email/test", a.token("admin@example.com"), `{"template":"welcome"}`),
		http.StatusBadGateway, dto.ErrEmailFailed, "The domain is not verified")
}

func TestNewsletter_PreviewAndSend(t *testing.T) {
	configure, emails := withResend(t, http.StatusOK, `{"id":"x"}`)
	a := newApp(t, configure)
	stop := a.run()
	token := a.token("admin@example.com")
	send := func() dto.NewsletterSendResponse {
		rec := a.request(http.MethodPost, "/api/admin/newsletter/send", token, `{"expectedFrequency":"monthly"}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body dto.NewsletterSendResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body
	}
	assert.Equal(t, dto.NewsletterSendResponse{Success: true, RecipientCount: 0, Message: "Nobody has subscribed to the newsletter"}, send())

	a.createUser("anna", domain.RoleEmployee)
	require.NoError(t, a.users.UpdateEmailPreferences(context.Background(), "anna", domain.EmailPreferences{WeeklyDigest: true}))
	rec := a.request(http.MethodGet, "/api/admin/newsletter/preview", token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var preview dto.NewsletterPreviewResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &preview))
	assert.Equal(t, "monthly", preview.Frequency)
	assert.Equal(t, []string{"anna@example.com"}, preview.Recipients)
	assert.Contains(t, preview.HTMLBody, "Captain")

	assert.Equal(t, dto.NewsletterSendResponse{Success: true, RecipientCount: 1, Message: "The newsletter is on its way to 1 recipient"}, send())
	stop()
	require.Len(t, emails, 1)
	assert.Equal(t, "anna@example.com", (<-emails).To)
}

// A deployment restarts the server. Whoever was created just before still gets their password.
func TestRun_SendsWaitingEmailsBeforeItEnds(t *testing.T) {
	configure, emails := withResend(t, http.StatusOK, `{"id":"x"}`)
	a := newApp(t, configure)
	stop := a.run()
	token := a.token("admin@example.com")
	for _, name := range []string{"anna", "ben", "cleo"} {
		rec := a.request(http.MethodPost, "/api/admin/users", token,
			`{"email":"`+name+`@example.com","password":"password123","name":"`+name+`","role":"employee"}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}

	stop()

	require.Len(t, emails, 3)
	assert.Contains(t, (<-emails).Text, "- Temporary Password: password123")
}
