package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/testutil"
)

// What a balance contains is tested with its query, in repository/sqlite. These tests are about
// what the services do with vacation years.

func (f *vacationFixture) submit(userID, start, end string) error {
	_, err := f.Create(context.Background(), userID, dto.CreateVacationRequest{StartDate: start, EndDate: end})
	return err
}

func TestVacationYear_StartsWithNewDays(t *testing.T) {
	f := newVacationFixture(t)
	require.NoError(t, f.submit("admin", "14/06/2027", "25/06/2027"))
	require.Equal(t, 0, f.left(t, "admin"))
	assertAppError(t, f.submit("admin", "31/12/2027", "31/12/2027"), dto.ErrInsufficientBalance)

	// Next year's vacation can already be planned, without touching this year's days
	require.NoError(t, f.submit("admin", "03/01/2028", "07/01/2028"))
	assert.Equal(t, 0, f.left(t, "admin"))
	assert.Equal(t, domain.Balance{Year: yearOf(2028), Total: 10, Upcoming: 5}, f.balance(t, "admin", date("2028-01-01")))

	f.now = func() time.Time { return time.Date(2028, time.January, 4, 9, 0, 0, 0, time.UTC) }
	assert.Equal(t, domain.Balance{Year: yearOf(2028), Total: 10, Used: 2, Upcoming: 3}, f.balance(t, "admin", f.now()))
}

// Christmas until Epiphany: 24, 27–31 December 2027 are six days, 3–6 January 2028 are four
func TestVacationYear_RequestAcrossTheBorder(t *testing.T) {
	const start, end = "24/12/2027", "06/01/2028"
	tests := []struct {
		name               string
		thisYear, nextYear int
		wantMessage        string
	}{
		{"exactly enough", 6, 4, ""},
		{"too few this year", 5, 20, "from 1 January 2027 to 31 December 2027: 6 requested, 5 available"},
		{"too few next year", 20, 3, "from 1 January 2028 to 31 December 2028: 4 requested, 3 available"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			f := newVacationFixture(t)
			for _, userID := range []string{"emp", "admin"} {
				require.NoError(t, f.balances.Correct(ctx, userID, date("2027-01-01"), tt.thisYear-10))
				require.NoError(t, f.balances.Correct(ctx, userID, date("2028-01-01"), tt.nextYear-10))
			}

			for _, userID := range []string{"emp", "admin"} {
				err := f.submit(userID, start, end)
				if tt.wantMessage != "" {
					assertAppError(t, err, dto.ErrInsufficientBalance)
					assert.ErrorContains(t, err, tt.wantMessage)
					assert.Empty(t, f.requestsOf(t, userID))
					continue
				}
				require.NoError(t, err)
				require.Len(t, f.requestsOf(t, userID), 1)
				assert.Equal(t, 10, f.requestsOf(t, userID)[0].TotalDays())
				for _, day := range []string{"2027-06-14", "2028-06-14"} {
					assert.Zero(t, f.balance(t, userID, date(day)).Available())
				}
			}
		})
	}
}

func TestVacationYear_ApprovalChecksBothYears(t *testing.T) {
	ctx := context.Background()
	f := newVacationFixture(t)
	require.NoError(t, f.submit("emp", "24/12/2027", "06/01/2028"))
	id := f.requestsOf(t, "emp")[0].ID
	require.NoError(t, f.balances.Correct(ctx, "emp", date("2028-01-01"), -7))

	err := f.approval(id)()
	assertAppError(t, err, dto.ErrInsufficientBalance)
	assert.ErrorContains(t, err, "from 1 January 2028 to 31 December 2028: 4 requested, 3 available")

	require.NoError(t, f.balances.Correct(ctx, "emp", date("2028-01-01"), 1))
	require.NoError(t, f.approval(id)())
}

func TestVacationYear_StartsInTheMonthOfTheSettings(t *testing.T) {
	f := newVacationFixture(t)
	f.exec(t, "UPDATE settings SET vacation_reset_month = 7")

	// Wednesday 30 June is the last day of the vacation year
	require.NoError(t, f.submit("admin", "30/06/2027", "02/07/2027"))
	assert.Equal(t, 9, f.left(t, "admin"))
	assert.Equal(t, 8, f.balance(t, "admin", date("2027-07-01")).Left())

	require.NoError(t, f.submit("admin", "30/06/2028", "30/06/2028"), "the last day of the next vacation year")
	err := f.submit("admin", "30/06/2028", "03/07/2028")
	assertAppError(t, err, dto.ErrTooFarAhead)
	assert.ErrorContains(t, err, "30 June 2028")

	_, balances, err := f.ListByUser(context.Background(), "admin", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, []domain.Balance{
		{Year: domain.VacationYear{First: date("2026-07-01"), Last: date("2027-06-30")}, Total: 10, Upcoming: 1},
		{Year: domain.VacationYear{First: date("2027-07-01"), Last: date("2028-06-30")}, Total: 10, Upcoming: 3},
	}, balances)
}

// Nobody looked at the request in December. Its days are still those of the old year.
func TestVacationYear_ReviewAfterTheYearHasEnded(t *testing.T) {
	f := newVacationFixture(t)
	require.NoError(t, f.submit("emp", "20/12/2027", "31/12/2027"))
	f.now = func() time.Time { return time.Date(2028, time.January, 10, 9, 0, 0, 0, time.UTC) }
	id := f.requestsOf(t, "emp")[0].ID

	require.NoError(t, f.approval(id)())

	assert.Equal(t, 0, f.balance(t, "emp", date("2027-12-31")).Left())
	assert.Equal(t, 10, f.left(t, "emp"))
}

// The days of the old year still have to be enough, even though a new year has begun
func TestVacationYear_ReviewAfterTheYearHasEnded_NotEnoughDays(t *testing.T) {
	f := newVacationFixture(t)
	require.NoError(t, f.submit("emp", "20/12/2027", "31/12/2027"))
	id := f.requestsOf(t, "emp")[0].ID
	require.NoError(t, f.balances.Correct(context.Background(), "emp", monday14June, -1))
	f.now = func() time.Time { return time.Date(2028, time.January, 10, 9, 0, 0, 0, time.UTC) }

	err := f.approval(id)()

	assertAppError(t, err, dto.ErrInsufficientBalance)
	assert.ErrorContains(t, err, "from 1 January 2027 to 31 December 2027: 10 requested, 9 available")
	assert.Equal(t, domain.StatusPending, f.request(t, id).Status)
	assert.Equal(t, 10, f.left(t, "emp"))
}

// The days of a request are settled when it is created
func TestVacationYear_NewWeekendPolicyKeepsTheHistory(t *testing.T) {
	f := newVacationFixture(t)
	require.NoError(t, f.submit("emp", "25/06/2027", "28/06/2027"))
	f.exec(t, `UPDATE settings SET weekend_policy = '{"excludeWeekends":false,"excludedDays":[0,6]}'`)

	require.NoError(t, f.approval(f.requestsOf(t, "emp")[0].ID)())

	assert.Equal(t, 8, f.left(t, "emp"))
	assert.Equal(t, 2, f.requestsOf(t, "emp")[0].TotalDays())
}

func TestVacationYear_NewDefaultAppliesAtOnce(t *testing.T) {
	ctx := context.Background()
	f := newVacationFixture(t)
	require.NoError(t, f.users.Create(ctx, &domain.User{ID: "new", Email: "new@test.com", Role: domain.RoleEmployee}))
	require.NoError(t, f.balances.Correct(ctx, "new", monday14June, 2))
	require.Equal(t, 27, f.left(t, "new"))

	f.exec(t, "UPDATE settings SET default_vacation_days = 30")

	assert.Equal(t, 32, f.left(t, "new"), "the correction stays")
	assert.Equal(t, 10, f.left(t, "emp"), "has yearly days of their own")
}

// With fewer yearly days than already approved, the balance shows how many days are too many
func TestVacationYear_NegativeBalance(t *testing.T) {
	f := newVacationFixture(t)
	testutil.CreateTestVacation(t, f.requests, "req", "emp", "2027-07-05", "2027-07-09", 5, domain.StatusApproved)
	f.yearlyDays(t, "emp", 3)

	assert.Equal(t, -2, f.left(t, "emp"))
	err := f.submit("emp", "21/06/2027", "21/06/2027")
	assertAppError(t, err, dto.ErrInsufficientBalance)
	assert.ErrorContains(t, err, "1 requested, -2 available")
}
