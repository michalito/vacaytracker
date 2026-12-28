package service

import (
	"context"
	"fmt"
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

// These tests run against a real database, because the rules they check (balances and
// request statuses never disagree) depend on its transactions.

// monday14June is "now" in these tests, so that the dates in them never end up in the past
var monday14June = time.Date(2027, time.June, 14, 9, 0, 0, 0, time.UTC)

type vacationFixture struct {
	*VacationService
	db       *sqlite.DB
	users    *sqlite.UserRepository
	requests *sqlite.VacationRepository
	balances *sqlite.BalanceRepository
	added    int
}

// newVacationFixture sets up the employees "emp" and "other" and the admin "admin",
// with 10 yearly days each
func newVacationFixture(t *testing.T) *vacationFixture {
	t.Helper()
	db := testutil.SetupTestDB(t)
	f := &vacationFixture{
		db:       db,
		users:    sqlite.NewUserRepository(db),
		requests: sqlite.NewVacationRepository(db),
		balances: sqlite.NewBalanceRepository(db),
	}
	f.VacationService = NewVacationService(f.requests, db)
	f.now = func() time.Time { return monday14June }

	testutil.CreateTestUser(t, f.users, "emp", "emp@test.com", "Employee", domain.RoleEmployee, 10)
	testutil.CreateTestUser(t, f.users, "other", "other@test.com", "Other Employee", domain.RoleEmployee, 10)
	testutil.CreateTestUser(t, f.users, "admin", "admin@test.com", "Admin", domain.RoleAdmin, 10)
	return f
}

// addRequest stores a request of "emp" for the given number of days, each in a week of its own
func (f *vacationFixture) addRequest(t *testing.T, id string, days int, status domain.VacationStatus) {
	t.Helper()
	monday := monday14June.AddDate(0, 0, 7*(3+f.added))
	f.added++
	testutil.CreateTestVacation(t, f.requests, id, "emp",
		monday.Format(time.DateOnly), monday.AddDate(0, 0, 4).Format(time.DateOnly), days, status)
}

// removeRequests takes the fixture back to where nobody has requested anything
func (f *vacationFixture) removeRequests(t *testing.T) {
	t.Helper()
	f.exec(t, "DELETE FROM vacation_requests")
	f.added = 0
}

func (f *vacationFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := f.db.Exec(query, args...)
	require.NoError(t, err)
}

// yearlyDays gives a user another number of yearly days
func (f *vacationFixture) yearlyDays(t *testing.T, userID string, days int) {
	t.Helper()
	f.exec(t, "UPDATE users SET yearly_days = ? WHERE id = ?", days, userID)
}

// balance returns the balance of the vacation year of a day, as of "now"
func (f *vacationFixture) balance(t *testing.T, userID string, day time.Time) domain.Balance {
	t.Helper()
	settings, err := sqlite.NewSettingsRepository(f.db).Get(context.Background())
	require.NoError(t, err)
	user, err := f.balances.Get(context.Background(), userID, settings.VacationYear(day), calendarDate(f.now()))
	require.NoError(t, err)
	require.NotNil(t, user)
	return user.Balance
}

// left returns what a user has left of the current vacation year
func (f *vacationFixture) left(t *testing.T, userID string) int {
	t.Helper()
	return f.balance(t, userID, f.now()).Left()
}

// request returns the stored request, or nil if it no longer exists
func (f *vacationFixture) request(t *testing.T, id string) *domain.VacationRequest {
	t.Helper()
	request, err := f.requests.GetByID(context.Background(), id)
	require.NoError(t, err)
	return request
}

func (f *vacationFixture) requestsOf(t *testing.T, userID string) []*domain.VacationRequest {
	t.Helper()
	requests, err := f.requests.ListByUser(context.Background(), userID, nil, nil)
	require.NoError(t, err)
	return requests
}

func date(text string) time.Time { return testutil.Days(text, 1)[0] }

// yearOf returns the vacation year of a company that starts it in January
func yearOf(year int) domain.VacationYear {
	return domain.VacationYear{
		First: time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC),
		Last:  time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC),
	}
}

func assertAppError(t *testing.T, err error, code string) {
	t.Helper()
	var appErr *dto.AppError
	if assert.ErrorAs(t, err, &appErr) {
		assert.Equal(t, code, appErr.Code)
	}
}

// ============================================
// Create
// ============================================

func TestVacationCreate(t *testing.T) {
	tests := []struct {
		name          string
		userID        string
		start, end    string
		reason        string
		wantDays      int
		wantStatus    domain.VacationStatus
		wantLeft      int
		wantAvailable int
	}{
		{"employee request waits for review", "emp", "21/06/2027", "25/06/2027", "Beach", 5, domain.StatusPending, 10, 5},
		{"admin request is approved immediately", "admin", "21/06/2027", "25/06/2027", "", 5, domain.StatusApproved, 5, 5},
		{"weekends are free", "emp", "25/06/2027", "28/06/2027", "", 2, domain.StatusPending, 10, 8},
		{"single day, starting today", "emp", "14/06/2027", "14/06/2027", "", 1, domain.StatusPending, 10, 9},
		{"whole balance", "admin", "21/06/2027", "02/07/2027", "", 10, domain.StatusApproved, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newVacationFixture(t)

			created, err := f.Create(context.Background(), tt.userID, dto.CreateVacationRequest{
				StartDate: tt.start, EndDate: tt.end, Reason: tt.reason,
			})

			require.NoError(t, err)
			assert.Equal(t, tt.userID, created.UserID)
			assert.Equal(t, tt.wantDays, created.TotalDays())
			assert.Equal(t, tt.wantStatus, created.Status)
			if tt.reason == "" {
				assert.Nil(t, created.Reason)
			} else {
				require.NotNil(t, created.Reason)
				assert.Equal(t, tt.reason, *created.Reason)
			}
			assert.Equal(t, f.request(t, created.ID), created, "returns the request as stored")
			balance := f.balance(t, tt.userID, monday14June)
			assert.Equal(t, tt.wantLeft, balance.Left())
			assert.Equal(t, tt.wantAvailable, balance.Available())
		})
	}
}

func TestVacationCreate_FollowsWeekendPolicy(t *testing.T) {
	f := newVacationFixture(t)
	ctx := context.Background()
	settingsRepo := sqlite.NewSettingsRepository(f.db)
	settings, err := settingsRepo.Get(ctx)
	require.NoError(t, err)
	settings.WeekendPolicy.ExcludeWeekends = false
	require.NoError(t, settingsRepo.Update(ctx, settings))

	created, err := f.Create(ctx, "emp", dto.CreateVacationRequest{StartDate: "25/06/2027", EndDate: "28/06/2027"})

	require.NoError(t, err)
	assert.Equal(t, 4, created.TotalDays())
}

func TestVacationCreate_Rejections(t *testing.T) {
	tests := []struct {
		name       string
		userID     string
		start, end string
		wantCode   string
	}{
		{"start date in the wrong format", "emp", "2027-06-21", "25/06/2027", dto.ErrValidation},
		{"end date in the wrong format", "emp", "21/06/2027", "soon", dto.ErrValidation},
		{"end before start", "emp", "25/06/2027", "21/06/2027", dto.ErrInvalidDateRange},
		{"starts yesterday", "emp", "13/06/2027", "18/06/2027", dto.ErrDateInPast},
		{"only weekend days", "emp", "19/06/2027", "20/06/2027", dto.ErrValidation},
		{"more days than are left", "admin", "21/06/2027", "05/07/2027", dto.ErrInsufficientBalance},
		{"more days than a pending request leaves", "emp", "21/06/2027", "28/06/2027", dto.ErrInsufficientBalance},
		{"ends after the next vacation year", "emp", "31/12/2028", "01/01/2029", dto.ErrTooFarAhead},
		{"unknown user", "nobody", "21/06/2027", "25/06/2027", dto.ErrUserNotFound},
		{"shares its first day with another request", "emp", "09/07/2027", "12/07/2027", dto.ErrOverlappingRequest},
		{"shares its last day with another request", "emp", "02/07/2027", "05/07/2027", dto.ErrOverlappingRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newVacationFixture(t)
			f.addRequest(t, "existing", 5, domain.StatusPending)

			created, err := f.Create(context.Background(), tt.userID, dto.CreateVacationRequest{
				StartDate: tt.start, EndDate: tt.end,
			})

			assertAppError(t, err, tt.wantCode)
			assert.Nil(t, created)
			assert.Len(t, f.requestsOf(t, "emp"), 1, "nothing was stored")
			assert.Empty(t, f.requestsOf(t, "admin"))
		})
	}
}

// Just after midnight in Athens it is still the day before in UTC
func TestVacationCreate_TodayFollowsServerTimezone(t *testing.T) {
	f := newVacationFixture(t)
	athens := time.FixedZone("EEST", 3*60*60)
	f.now = func() time.Time { return time.Date(2027, time.June, 15, 0, 30, 0, 0, athens) }

	_, err := f.Create(context.Background(), "emp", dto.CreateVacationRequest{StartDate: "14/06/2027", EndDate: "14/06/2027"})
	assertAppError(t, err, dto.ErrDateInPast)

	_, err = f.Create(context.Background(), "emp", dto.CreateVacationRequest{StartDate: "15/06/2027", EndDate: "15/06/2027"})
	assert.NoError(t, err)
}

// ============================================
// Cancel
// ============================================

func TestVacationCancel(t *testing.T) {
	f := newVacationFixture(t)
	f.addRequest(t, "req", 5, domain.StatusPending)

	require.NoError(t, f.Cancel(context.Background(), "req", "emp"))

	assert.Nil(t, f.request(t, "req"))
	assert.Equal(t, 10, f.balance(t, "emp", monday14June).Available())
}

func TestVacationCancel_Rejections(t *testing.T) {
	tests := []struct {
		name      string
		status    domain.VacationStatus
		requestID string
		userID    string
		wantCode  string
	}{
		{"unknown request", domain.StatusPending, "nope", "emp", dto.ErrRequestNotFound},
		{"someone else's request", domain.StatusPending, "req", "other", dto.ErrForbidden},
		{"someone else's request, as admin", domain.StatusPending, "req", "admin", dto.ErrForbidden},
		{"approved request", domain.StatusApproved, "req", "emp", dto.ErrCannotCancelApproved},
		{"rejected request", domain.StatusRejected, "req", "emp", dto.ErrCannotCancelRejected},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newVacationFixture(t)
			f.addRequest(t, "req", 5, tt.status)

			assertAppError(t, f.Cancel(context.Background(), tt.requestID, tt.userID), tt.wantCode)
			assert.NotNil(t, f.request(t, "req"))
		})
	}
}

// ============================================
// Approve and reject
// ============================================

func TestVacationApprove(t *testing.T) {
	f := newVacationFixture(t)
	f.addRequest(t, "req", 4, domain.StatusPending)

	approved, err := f.Approve(context.Background(), "req", "admin")

	require.NoError(t, err)
	assert.Equal(t, domain.StatusApproved, approved.Status)
	require.NotNil(t, approved.ReviewedBy)
	assert.Equal(t, "admin", *approved.ReviewedBy)
	assert.NotNil(t, approved.ReviewedAt)
	assert.Equal(t, f.request(t, "req"), approved, "returns the request as stored")
	assert.Equal(t, 6, f.left(t, "emp"))
	assert.Equal(t, 10, f.left(t, "admin"), "the reviewer's own balance is untouched")
}

// The days were free when the request was created, but an admin can take them away before the review
func TestVacationApprove_ChecksWhatIsLeft(t *testing.T) {
	f := newVacationFixture(t)
	f.addRequest(t, "req", 5, domain.StatusPending)
	f.addRequest(t, "another", 5, domain.StatusPending)
	f.yearlyDays(t, "emp", 4)

	_, err := f.Approve(context.Background(), "req", "admin")

	assertAppError(t, err, dto.ErrInsufficientBalance)
	assert.Contains(t, err.Error(), "from 1 January 2027 to 31 December 2027: 5 requested, 4 available")
	assert.Equal(t, domain.StatusPending, f.request(t, "req").Status)

	// Pending requests do not get in the way of each other
	f.yearlyDays(t, "emp", 5)
	require.NoError(t, f.approval("another")())
	assertAppError(t, f.approval("req")(), dto.ErrInsufficientBalance)
}

func TestVacationReject(t *testing.T) {
	reason := "Not enough crew that week"

	for name, reason := range map[string]*string{"with a reason": &reason, "without a reason": nil} {
		t.Run(name, func(t *testing.T) {
			f := newVacationFixture(t)
			f.addRequest(t, "req", 5, domain.StatusPending)

			rejected, err := f.Reject(context.Background(), "req", "admin", reason)

			require.NoError(t, err)
			assert.Equal(t, domain.StatusRejected, rejected.Status)
			assert.Equal(t, reason, rejected.RejectionReason)
			assert.Equal(t, f.request(t, "req"), rejected, "returns the request as stored")
			assert.Equal(t, 10, f.left(t, "emp"))
		})
	}
}

// Older versions could store overlapping requests
func TestVacationApprove_RefusesDaysThatAreAlreadyApproved(t *testing.T) {
	f := newVacationFixture(t)
	testutil.CreateTestVacation(t, f.requests, "first", "emp", "2027-07-05", "2027-07-09", 5, domain.StatusPending)
	testutil.CreateTestVacation(t, f.requests, "second", "emp", "2027-07-09", "2027-07-12", 2, domain.StatusPending)
	require.NoError(t, f.approval("first")())

	assertAppError(t, f.approval("second")(), dto.ErrOverlappingRequest)

	assert.Equal(t, domain.StatusPending, f.request(t, "second").Status)
	assert.Equal(t, 5, f.left(t, "emp"))
	_, err := f.Reject(context.Background(), "second", "admin", nil)
	assert.NoError(t, err, "it can still be rejected")
}

func TestVacationReview_OnlyOnce(t *testing.T) {
	for _, status := range []domain.VacationStatus{domain.StatusApproved, domain.StatusRejected} {
		t.Run(string(status), func(t *testing.T) {
			f := newVacationFixture(t)
			f.addRequest(t, "req", 5, status)
			before := f.left(t, "emp")

			_, err := f.Approve(context.Background(), "req", "admin")
			assertAppError(t, err, dto.ErrRequestAlreadyProcessed)
			_, err = f.Reject(context.Background(), "req", "admin", nil)
			assertAppError(t, err, dto.ErrRequestAlreadyProcessed)

			assert.Equal(t, status, f.request(t, "req").Status)
			assert.Equal(t, before, f.left(t, "emp"))
		})
	}
}

func TestVacationReview_UnknownRequest(t *testing.T) {
	f := newVacationFixture(t)

	_, err := f.Approve(context.Background(), "nope", "admin")
	assertAppError(t, err, dto.ErrRequestNotFound)
	_, err = f.Reject(context.Background(), "nope", "admin", nil)
	assertAppError(t, err, dto.ErrRequestNotFound)
	_, err = f.GetByID(context.Background(), "nope")
	assertAppError(t, err, dto.ErrRequestNotFound)
}

// ============================================
// Concurrency
//
// The handlers run in parallel, so two clicks or two admins can hit the same request or the
// same balance at once. Each test repeats its race to give a bad interleaving a chance.
// ============================================

const raceRounds = 20

// race runs the functions at the same time and returns their errors in order
func race(fns ...func() error) []error {
	errs := make([]error, len(fns))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn()
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

// splitErrors counts the successes and returns the other results
func splitErrors(errs []error) (succeeded int, failures []error) {
	for _, err := range errs {
		if err == nil {
			succeeded++
		} else {
			failures = append(failures, err)
		}
	}
	return succeeded, failures
}

func (f *vacationFixture) approval(id string) func() error {
	return func() error {
		_, err := f.Approve(context.Background(), id, "admin")
		return err
	}
}

func TestVacationRace_ApprovalsOfOneUserAllCount(t *testing.T) {
	f := newVacationFixture(t)
	for round := range raceRounds {
		f.removeRequests(t)
		var approvals []func() error
		for i := range 4 {
			id := fmt.Sprintf("req-%d-%d", round, i)
			f.addRequest(t, id, 2, domain.StatusPending)
			approvals = append(approvals, f.approval(id))
		}

		succeeded, _ := splitErrors(race(approvals...))

		require.Equal(t, 4, succeeded)
		require.Equal(t, 2, f.left(t, "emp"))
	}
}

func TestVacationRace_ApprovalsCannotOverdraw(t *testing.T) {
	f := newVacationFixture(t)
	for round := range raceRounds {
		f.removeRequests(t)
		var approvals []func() error
		for i := range 4 {
			id := fmt.Sprintf("req-%d-%d", round, i)
			f.addRequest(t, id, 4, domain.StatusPending)
			approvals = append(approvals, f.approval(id))
		}

		succeeded, failures := splitErrors(race(approvals...))

		require.Equal(t, 2, succeeded)
		for _, err := range failures {
			assertAppError(t, err, dto.ErrInsufficientBalance)
		}
		require.Equal(t, 2, f.left(t, "emp"))
	}
}

func TestVacationRace_RequestIsReviewedOnce(t *testing.T) {
	f := newVacationFixture(t)
	for round := range raceRounds {
		f.removeRequests(t)
		id := fmt.Sprintf("req-%d", round)
		f.addRequest(t, id, 3, domain.StatusPending)

		succeeded, failures := splitErrors(race(
			f.approval(id),
			f.approval(id),
			func() error {
				_, err := f.Reject(context.Background(), id, "admin", nil)
				return err
			},
		))

		require.Equal(t, 1, succeeded)
		for _, err := range failures {
			assertAppError(t, err, dto.ErrRequestAlreadyProcessed)
		}
		if f.request(t, id).IsApproved() {
			require.Equal(t, 7, f.left(t, "emp"))
		} else {
			require.Equal(t, 10, f.left(t, "emp"))
		}
	}
}

func TestVacationRace_CancelAgainstApprove(t *testing.T) {
	f := newVacationFixture(t)
	for round := range raceRounds {
		f.removeRequests(t)
		id := fmt.Sprintf("req-%d", round)
		f.addRequest(t, id, 3, domain.StatusPending)

		errs := race(
			f.approval(id),
			func() error { return f.Cancel(context.Background(), id, "emp") },
		)
		approveErr, cancelErr := errs[0], errs[1]

		if approveErr == nil {
			assertAppError(t, cancelErr, dto.ErrCannotCancelApproved)
			require.NotNil(t, f.request(t, id))
			require.Equal(t, 7, f.left(t, "emp"))
		} else {
			assertAppError(t, approveErr, dto.ErrRequestNotFound)
			require.NoError(t, cancelErr)
			require.Nil(t, f.request(t, id))
			require.Equal(t, 10, f.left(t, "emp"))
		}
	}
}

// Two requests for different days, each of which would fit on its own
func TestVacationRace_RequestsCannotReserveTheSameDaysTwice(t *testing.T) {
	f := newVacationFixture(t)
	for range raceRounds {
		f.removeRequests(t)
		submit := func(start, end string) func() error {
			return func() error {
				_, err := f.Create(context.Background(), "emp", dto.CreateVacationRequest{StartDate: start, EndDate: end})
				return err
			}
		}

		succeeded, failures := splitErrors(race(submit("21/06/2027", "28/06/2027"), submit("05/07/2027", "12/07/2027")))

		require.Equal(t, 1, succeeded)
		require.Len(t, failures, 1)
		assertAppError(t, failures[0], dto.ErrInsufficientBalance)
	}
}

func TestVacationRace_DoubleSubmitCreatesOneRequest(t *testing.T) {
	f := newVacationFixture(t)
	for _, userID := range []string{"emp", "admin"} {
		submit := func() error {
			_, err := f.Create(context.Background(), userID, dto.CreateVacationRequest{
				StartDate: "21/06/2027", EndDate: "23/06/2027",
			})
			return err
		}

		succeeded, failures := splitErrors(race(submit, submit, submit, submit))

		require.Equal(t, 1, succeeded)
		for _, err := range failures {
			assertAppError(t, err, dto.ErrOverlappingRequest)
		}
		require.Len(t, f.requestsOf(t, userID), 1)
	}
	assert.Equal(t, 7, f.left(t, "admin"), "taken once")
}

// ============================================
// Lists and unexpected errors
// ============================================

// countingTransactor counts the transactions that run on the real one
type countingTransactor struct {
	repository.Transactor
	count int
}

func (c *countingTransactor) WithinTx(ctx context.Context, fn func(tx repository.Repositories) error) error {
	c.count++
	return c.Transactor.WithinTx(ctx, fn)
}

// Reading the requests and the balances apart could show an approved vacation next to a balance
// that still contains its days
func TestVacationListByUser_ReadsRequestsAndBalancesInOneTransaction(t *testing.T) {
	f := newVacationFixture(t)
	f.addRequest(t, "req", 4, domain.StatusPending)
	require.NoError(t, f.approval("req")())
	// Without a repository of its own, the service can only read through the transaction
	transactor := &countingTransactor{Transactor: f.db}
	service := NewVacationService(nil, transactor)
	service.now = f.now

	requests, balances, err := service.ListByUser(context.Background(), "emp", nil, nil)

	require.NoError(t, err)
	require.Len(t, requests, 1)
	assert.Equal(t, domain.StatusApproved, requests[0].Status)
	assert.Equal(t, []domain.Balance{
		{Year: yearOf(2027), Total: 10, Upcoming: 4},
		{Year: yearOf(2028), Total: 10},
	}, balances)
	assert.Equal(t, 1, transactor.count)

	_, _, err = service.ListByUser(context.Background(), "nope", nil, nil)
	assertAppError(t, err, dto.ErrUserNotFound)
}

func TestVacationListTeam_ValidatesMonthAndYear(t *testing.T) {
	tests := []struct {
		month, year int
		valid       bool
	}{
		{1, 2000, true}, {12, 2100, true},
		{0, 2027, false}, {13, 2027, false}, {-1, 2027, false},
		{6, 1999, false}, {6, 2101, false},
	}

	f := newVacationFixture(t)
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d/%d", tt.month, tt.year), func(t *testing.T) {
			_, err := f.ListTeam(context.Background(), tt.month, tt.year)
			if tt.valid {
				assert.NoError(t, err)
			} else {
				assertAppError(t, err, dto.ErrValidation)
			}
		})
	}
}

// Database failures must not look like business errors: the handler logs them and answers 500
func TestVacationService_UnexpectedErrorsAreNotAppErrors(t *testing.T) {
	f := newVacationFixture(t)
	require.NoError(t, f.db.Close())
	ctx := context.Background()

	calls := map[string]func() error{
		"Create": func() error {
			_, err := f.Create(ctx, "emp", dto.CreateVacationRequest{StartDate: "21/06/2027", EndDate: "23/06/2027"})
			return err
		},
		"Cancel":     func() error { return f.Cancel(ctx, "req", "emp") },
		"Approve":    f.approval("req"),
		"Reject":     func() error { _, err := f.Reject(ctx, "req", "admin", nil); return err },
		"GetByID":    func() error { _, err := f.GetByID(ctx, "req"); return err },
		"ListByUser": func() error { _, _, err := f.ListByUser(ctx, "emp", nil, nil); return err },
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call()
			require.Error(t, err)
			var appErr *dto.AppError
			assert.NotErrorAs(t, err, &appErr)
		})
	}
}

// The first write of a transaction must not survive when the second one fails
func TestVacationCreate_SavesNothingWhenTheLastWriteFails(t *testing.T) {
	f := newVacationFixture(t)
	testutil.FailWrites(t, f.db, "INSERT ON vacation_days")

	_, err := f.Create(context.Background(), "emp", dto.CreateVacationRequest{StartDate: "21/06/2027", EndDate: "23/06/2027"})

	require.ErrorContains(t, err, testutil.WriteFailure)
	var appErr *dto.AppError
	assert.NotErrorAs(t, err, &appErr)
	assert.Empty(t, f.requestsOf(t, "emp"))
}
