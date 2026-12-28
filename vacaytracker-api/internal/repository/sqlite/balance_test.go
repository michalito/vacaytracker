package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/testutil"
)

func date(text string) time.Time {
	return testutil.Days(text, 1)[0]
}

var year2027 = domain.VacationYear{First: date("2027-01-01"), Last: date("2027-12-31")}

func TestBalanceGet(t *testing.T) {
	ctx := context.Background()
	db, users, requests := setupRepos(t)
	balances := sqlite.NewBalanceRepository(db)
	testutil.CreateTestUser(t, users, "anna", "anna@test.com", "Anna", domain.RoleEmployee, 20)
	testutil.CreateTestUser(t, users, "ben", "ben@test.com", "Ben", domain.RoleEmployee, 20)
	get := func(id string, year domain.VacationYear, today string) domain.Balance {
		t.Helper()
		user, err := balances.Get(ctx, id, year, date(today))
		require.NoError(t, err)
		require.NotNil(t, user)
		assert.Equal(t, id, user.ID)
		assert.Equal(t, year, user.Balance.Year)
		return user.Balance
	}

	assert.Equal(t, domain.Balance{Year: year2027, Total: 20}, get("anna", year2027, "2027-06-14"))

	// Four of these five days are in 2027
	testutil.CreateTestVacation(t, requests, "winter", "anna", "2026-12-31", "2027-01-04", 5, domain.StatusApproved)
	testutil.CreateTestVacation(t, requests, "now", "anna", "2027-06-14", "2027-06-16", 3, domain.StatusApproved)
	// One of these three days is in 2027
	testutil.CreateTestVacation(t, requests, "waiting", "anna", "2027-12-31", "2028-01-02", 3, domain.StatusPending)
	testutil.CreateTestVacation(t, requests, "refused", "anna", "2027-08-02", "2027-08-06", 5, domain.StatusRejected)
	testutil.CreateTestVacation(t, requests, "not hers", "ben", "2027-06-14", "2027-06-18", 5, domain.StatusApproved)
	for day, days := range map[string]int{"2026-12-31": 100, "2027-01-01": 1, "2027-12-31": 2, "2028-01-01": 50} {
		require.NoError(t, balances.Correct(ctx, "anna", date(day), days))
	}
	require.NoError(t, balances.Correct(ctx, "ben", date("2027-06-14"), 9))

	// Today counts as used
	assert.Equal(t, domain.Balance{Year: year2027, Total: 23, Used: 5, Upcoming: 2, Pending: 1}, get("anna", year2027, "2027-06-14"))
	assert.Equal(t, domain.Balance{Year: year2027, Total: 23, Used: 7, Pending: 1}, get("anna", year2027, "2027-06-16"))
	year2026 := domain.VacationYear{First: date("2026-01-01"), Last: date("2026-12-31")}
	assert.Equal(t, domain.Balance{Year: year2026, Total: 120, Used: 1}, get("anna", year2026, "2027-06-14"))
	assert.Equal(t, domain.Balance{Year: year2027.Next(), Total: 70, Pending: 2}, get("anna", year2027.Next(), "2027-06-14"))
	assert.Equal(t, domain.Balance{Year: year2027, Total: 29, Used: 1, Upcoming: 4}, get("ben", year2027, "2027-06-14"))

	nobody, err := balances.Get(ctx, "nobody", year2027, date("2027-06-14"))
	require.NoError(t, err)
	assert.Nil(t, nobody)
}

func TestBalanceGet_DefaultYearlyDays(t *testing.T) {
	ctx := context.Background()
	db, users, _ := setupRepos(t)
	balances := sqlite.NewBalanceRepository(db)
	require.NoError(t, users.Create(ctx, &domain.User{ID: "anna", Email: "anna@test.com", Role: domain.RoleEmployee}))
	testutil.CreateTestUser(t, users, "ben", "ben@test.com", "Ben", domain.RoleEmployee, 0)
	_, err := db.Exec("UPDATE settings SET default_vacation_days = 28")
	require.NoError(t, err)

	anna, err := balances.Get(ctx, "anna", year2027, date("2027-06-14"))
	require.NoError(t, err)
	assert.Nil(t, anna.YearlyDays)
	assert.Equal(t, 28, anna.Balance.Total)

	ben, err := balances.Get(ctx, "ben", year2027, date("2027-06-14"))
	require.NoError(t, err)
	assert.Zero(t, ben.Balance.Total, "a number of 0 is not a missing one")
}

func TestBalanceCorrect_AddsUpOnTheSameDay(t *testing.T) {
	ctx := context.Background()
	db, users, _ := setupRepos(t)
	balances := sqlite.NewBalanceRepository(db)
	testutil.CreateTestUser(t, users, "anna", "anna@test.com", "Anna", domain.RoleEmployee, 20)

	for _, days := range []int{5, -7, 1} {
		require.NoError(t, balances.Correct(ctx, "anna", date("2027-06-14"), days))
	}

	anna, err := balances.Get(ctx, "anna", year2027, date("2027-06-14"))
	require.NoError(t, err)
	assert.Equal(t, 19, anna.Balance.Total)
}

func TestBalanceList(t *testing.T) {
	ctx := context.Background()
	db, users, requests := setupRepos(t)
	balances := sqlite.NewBalanceRepository(db)
	testutil.CreateTestUser(t, users, "charlie", "charlie@example.com", "Charlie Brown", domain.RoleEmployee, 20)
	testutil.CreateTestUser(t, users, "delta", "charlie.delta@other.com", "Delta Force", domain.RoleEmployee, 21)
	testutil.CreateTestUser(t, users, "echo", "echo@example.com", "Echo Chamber", domain.RoleAdmin, 22)
	for id, created := range map[string]string{"charlie": "2027-01-01 08:00:00", "delta": "2027-01-03 08:00:00", "echo": "2027-01-02 08:00:00"} {
		_, err := db.Exec("UPDATE users SET created_at = ? WHERE id = ?", created, id)
		require.NoError(t, err)
	}
	// Two requests of the same user must not turn into two users
	testutil.CreateTestVacation(t, requests, "r1", "echo", "2027-06-14", "2027-06-16", 3, domain.StatusApproved)
	testutil.CreateTestVacation(t, requests, "r2", "echo", "2027-07-05", "2027-07-08", 4, domain.StatusPending)

	tests := []struct {
		name   string
		role   *domain.Role
		search string
		want   map[string]int
		order  []string
	}{
		{"everybody, the newest first", nil, "", map[string]int{"delta": 21, "echo": 19, "charlie": 20}, []string{"delta", "echo", "charlie"}},
		{"admins", new(domain.RoleAdmin), "", map[string]int{"echo": 19}, []string{"echo"}},
		{"part of a name", nil, "brown", map[string]int{"charlie": 20}, []string{"charlie"}},
		{"part of an email address", nil, "CHARLIE", map[string]int{"delta": 21, "charlie": 20}, []string{"delta", "charlie"}},
		{"role and text", new(domain.RoleEmployee), "example", map[string]int{"charlie": 20}, []string{"charlie"}},
		{"nobody", nil, "zzz", map[string]int{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, err := balances.List(ctx, tt.role, tt.search, year2027, date("2027-06-14"))
			require.NoError(t, err)

			var order []string
			left := map[string]int{}
			for _, user := range found {
				order = append(order, user.ID)
				left[user.ID] = user.Balance.Left()
			}
			assert.Equal(t, tt.order, order)
			assert.Equal(t, tt.want, left)
		})
	}
}

func TestUserDelete_TakesBalanceAndDaysAlong(t *testing.T) {
	ctx := context.Background()
	db, users, requests := setupRepos(t)
	testutil.CreateTestUser(t, users, "anna", "anna@test.com", "Anna", domain.RoleEmployee, 20)
	testutil.CreateTestVacation(t, requests, "r1", "anna", "2027-06-14", "2027-06-16", 3, domain.StatusPending)
	require.NoError(t, sqlite.NewBalanceRepository(db).Correct(ctx, "anna", date("2027-06-14"), 5))

	require.NoError(t, users.Delete(ctx, "anna"))

	for _, table := range []string{"vacation_requests", "vacation_days", "balance_corrections"} {
		var rows int
		require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&rows))
		assert.Zero(t, rows, table)
	}
}
