package sqlite_test

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/migrations"
)

// newDatabaseVersion1 creates a database as it was before the vacation years
func newDatabaseVersion1(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := sqlite.New(filepath.Join(t.TempDir(), "old.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	first, err := migrations.Files.ReadFile("001_init.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(first) + `
		CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (datetime('now')));
		INSERT INTO schema_migrations (version) VALUES ('001')`)
	require.NoError(t, err)
	return db
}

// The old balance was a number that every approval reduced, whatever the year of the vacation.
// Everybody keeps the days they have left. Anna gets back the two days she has already given for
// next year's vacation, because they count in that year now.
func TestMigrateToVacationYears_KeepsWhatIsLeft(t *testing.T) {
	ctx := context.Background()
	db := newDatabaseVersion1(t)
	settings := &domain.Settings{VacationResetMonth: 4}
	today := time.Date(2027, time.February, 10, 0, 0, 0, 0, time.UTC)
	thisYear := settings.VacationYear(today)
	monday := func(year domain.VacationYear, week int) time.Time {
		day := year.First.AddDate(0, 0, 7*week)
		return day.AddDate(0, 0, (8-int(day.Weekday()))%7)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}
	exec("UPDATE settings SET vacation_reset_month = 4, default_vacation_days = 25")
	for id, balance := range map[string]int{"anna": 12, "ben": 25, "cleo": 30} {
		exec("INSERT INTO users (id, email, password_hash, name, vacation_balance) VALUES (?, ? || '@test.com', '', ?, ?)", id, id, id, balance)
	}
	request := func(id string, start time.Time, days int, status domain.VacationStatus) {
		t.Helper()
		exec("INSERT INTO vacation_requests (id, user_id, start_date, end_date, total_days, status) VALUES (?, 'anna', ?, ?, ?, ?)",
			id, start.Format(time.DateOnly), start.AddDate(0, 0, days-1).Format(time.DateOnly), days, status)
	}
	request("last year", monday(thisYear, -3), 5, domain.StatusApproved)
	request("this year", monday(thisYear, 1), 3, domain.StatusApproved)
	request("pending", monday(thisYear, 40), 4, domain.StatusPending)
	request("rejected", monday(thisYear, 41), 5, domain.StatusRejected)
	request("next year", monday(thisYear.Next(), 1), 2, domain.StatusApproved)

	require.NoError(t, db.RunMigrations(today))

	balances := sqlite.NewBalanceRepository(db)
	for _, want := range []struct {
		id                        string
		left, available, nextYear int
	}{{"anna", 14, 10, 23}, {"ben", 25, 25, 25}, {"cleo", 30, 30, 25}} {
		user, err := balances.Get(ctx, want.id, thisYear, today)
		require.NoError(t, err)
		assert.Nil(t, user.YearlyDays)
		assert.Equal(t, want.left, user.Balance.Left(), want.id)
		assert.Equal(t, want.available, user.Balance.Available(), want.id)
		user, err = balances.Get(ctx, want.id, thisYear.Next(), today)
		require.NoError(t, err)
		assert.Equal(t, want.nextYear, user.Balance.Left(), want.id)
	}
	requests, err := sqlite.NewVacationRepository(db).ListByUser(ctx, "anna", nil, nil)
	require.NoError(t, err)
	total := map[string]int{}
	for _, request := range requests {
		total[request.ID] = request.TotalDays()
	}
	assert.Equal(t, map[string]int{"last year": 5, "this year": 3, "pending": 4, "rejected": 5, "next year": 2}, total)
	require.NoError(t, db.RunMigrations(today), "it only runs once")
}

// The day of the server decides, like everywhere else. In both cases UTC is in another vacation year.
func TestMigrateToVacationYears_AtTheTurnOfTheYear(t *testing.T) {
	for name, now := range map[string]time.Time{
		"after midnight in Athens":    time.Date(2028, time.January, 1, 0, 30, 0, 0, time.FixedZone("", 2*60*60)),
		"before midnight in New York": time.Date(2027, time.December, 31, 23, 30, 0, 0, time.FixedZone("", -5*60*60)),
	} {
		t.Run(name, func(t *testing.T) {
			db := newDatabaseVersion1(t)
			_, err := db.Exec("INSERT INTO users (id, email, password_hash, name, vacation_balance) VALUES ('anna', 'anna@test.com', '', 'Anna', 12)")
			require.NoError(t, err)

			require.NoError(t, db.RunMigrations(now))

			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			settings, err := sqlite.NewSettingsRepository(db).Get(context.Background())
			require.NoError(t, err)
			user, err := sqlite.NewBalanceRepository(db).Get(context.Background(), "anna", settings.VacationYear(today), today)
			require.NoError(t, err)
			assert.Equal(t, 12, user.Balance.Left())
		})
	}
}

// Two weeks, one in each vacation year, which take the same number of days under every policy
func TestMigrateToVacationYears_AnotherWeekendPolicyBefore(t *testing.T) {
	const fiveDays, sevenDays = `{"excludeWeekends":true,"excludedDays":[0,6]}`, `{"excludeWeekends":false,"excludedDays":[0,6]}`
	for name, tt := range map[string]struct {
		policy  string
		perWeek int
	}{
		"four days a week, now five":  {fiveDays, 4},
		"six days a week, now five":   {fiveDays, 6},
		"seven days a week, now five": {fiveDays, 7},
		"five days a week, now seven": {sevenDays, 5},
	} {
		t.Run(name, func(t *testing.T) {
			db := newDatabaseVersion1(t)
			_, err := db.Exec("UPDATE settings SET weekend_policy = ?", tt.policy)
			require.NoError(t, err)
			_, err = db.Exec(`
				INSERT INTO users (id, email, password_hash, name) VALUES ('anna', 'anna@test.com', '', 'Anna');
				INSERT INTO vacation_requests (id, user_id, start_date, end_date, total_days) VALUES ('r1', 'anna', '2027-12-25', '2028-01-07', ?)`, 2*tt.perWeek)
			require.NoError(t, err)

			require.NoError(t, db.RunMigrations(time.Now()))

			request, err := sqlite.NewVacationRepository(db).GetByID(context.Background(), "r1")
			require.NoError(t, err)
			days := map[int]int{}
			for _, day := range request.Days {
				days[day.Year()]++
			}
			assert.Equal(t, map[int]int{2027: tt.perWeek, 2028: tt.perWeek}, days)
		})
	}
}

// Which days an old request took is a guess if the weekend policy has changed. How many is not.
func TestMigrateToVacationYears_KeepsTheNumberOfDays(t *testing.T) {
	db := newDatabaseVersion1(t)
	_, err := db.Exec("INSERT INTO users (id, email, password_hash, name) VALUES ('anna', 'anna@test.com', '', 'Anna')")
	require.NoError(t, err)
	const allDays = 15 // from 25 December to 8 January
	for total := 1; total <= allDays; total++ {
		_, err := db.Exec(`
			INSERT INTO vacation_requests (id, user_id, start_date, end_date, total_days)
			VALUES (?, 'anna', '2027-12-25', '2028-01-08', ?)`, strconv.Itoa(total), total)
		require.NoError(t, err)
	}

	require.NoError(t, db.RunMigrations(time.Now()))

	for total := 1; total <= allDays; total++ {
		request, err := sqlite.NewVacationRepository(db).GetByID(context.Background(), strconv.Itoa(total))
		require.NoError(t, err)
		assert.Len(t, request.Days, total)
	}
}

func TestMigrateToVacationYears_FindsTheDaysOfARequest(t *testing.T) {
	for name, tt := range map[string]struct {
		policy string
		total  int
		want   []string
	}{
		"same policy":                    {`{"excludeWeekends":true,"excludedDays":[0,6]}`, 2, []string{"2027-06-18", "2027-06-21"}},
		"weekends counted then":          {`{"excludeWeekends":true,"excludedDays":[0,6]}`, 4, []string{"2027-06-18", "2027-06-19", "2027-06-20", "2027-06-21"}},
		"weekends count now":             {`{"excludeWeekends":false,"excludedDays":[0,6]}`, 2, []string{"2027-06-18", "2027-06-21"}},
		"Friday was the weekend instead": {`{"excludeWeekends":true,"excludedDays":[0,6]}`, 3, []string{"2027-06-18", "2027-06-19", "2027-06-21"}},
	} {
		t.Run(name, func(t *testing.T) {
			db := newDatabaseVersion1(t)
			_, err := db.Exec("UPDATE settings SET weekend_policy = ?", tt.policy)
			require.NoError(t, err)
			_, err = db.Exec(`
				INSERT INTO users (id, email, password_hash, name) VALUES ('anna', 'anna@test.com', '', 'Anna');
				INSERT INTO vacation_requests (id, user_id, start_date, end_date, total_days) VALUES ('r1', 'anna', '2027-06-18', '2027-06-21', ?)`, tt.total)
			require.NoError(t, err)

			require.NoError(t, db.RunMigrations(time.Now()))

			request, err := sqlite.NewVacationRepository(db).GetByID(context.Background(), "r1")
			require.NoError(t, err)
			var days []string
			for _, day := range request.Days {
				days = append(days, day.Format(time.DateOnly))
			}
			assert.Equal(t, tt.want, days)
		})
	}
}
