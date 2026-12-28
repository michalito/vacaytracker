package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func day(text string) time.Time {
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		panic(err)
	}
	return day
}

func TestVacationYear(t *testing.T) {
	tests := []struct {
		name        string
		resetMonth  int
		day         string
		first, last string
		nextLast    string
	}{
		{"calendar year, first day", 1, "2027-01-01", "2027-01-01", "2027-12-31", "2028-12-31"},
		{"calendar year, last day", 1, "2027-12-31", "2027-01-01", "2027-12-31", "2028-12-31"},
		{"from April, the day before", 4, "2027-03-31", "2026-04-01", "2027-03-31", "2028-03-31"},
		{"from April, first day", 4, "2027-04-01", "2027-04-01", "2028-03-31", "2029-03-31"},
		{"from December", 12, "2027-11-30", "2026-12-01", "2027-11-30", "2028-11-30"},
		{"the next one ends in a leap year", 3, "2026-03-01", "2026-03-01", "2027-02-28", "2028-02-29"},
		{"ends in a leap year", 3, "2028-02-29", "2027-03-01", "2028-02-29", "2029-02-28"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := &Settings{VacationResetMonth: tt.resetMonth}

			year := settings.VacationYear(day(tt.day))

			assert.Equal(t, VacationYear{First: day(tt.first), Last: day(tt.last)}, year)
			assert.Equal(t, VacationYear{First: day(tt.last).AddDate(0, 0, 1), Last: day(tt.nextLast)}, year.Next())
		})
	}
}

func TestVacationYear_Count(t *testing.T) {
	year := VacationYear{First: day("2027-04-01"), Last: day("2028-03-31")}

	assert.Equal(t, 2, year.Count([]time.Time{
		day("2027-03-31"), day("2027-04-01"), day("2028-03-31"), day("2028-04-01"),
	}))
	assert.Zero(t, year.Count(nil))
}

func TestBalance(t *testing.T) {
	balance := Balance{Total: 25, Used: 5, Upcoming: 7, Pending: 3}
	assert.Equal(t, 13, balance.Left())
	assert.Equal(t, 10, balance.Available())

	// Somebody's yearly days were reduced after more had been approved
	assert.Equal(t, -2, Balance{Total: 10, Used: 12}.Left())
}
