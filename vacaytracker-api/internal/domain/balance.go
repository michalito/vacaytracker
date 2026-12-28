package domain

import "time"

// VacationYear is the twelve months for which everybody gets their yearly days
type VacationYear struct {
	First, Last time.Time // days, as midnight UTC
}

// VacationYear returns the vacation year that a day is in
func (s *Settings) VacationYear(day time.Time) VacationYear {
	first := time.Date(day.Year(), time.Month(s.VacationResetMonth), 1, 0, 0, 0, 0, time.UTC)
	if first.After(day) {
		first = first.AddDate(-1, 0, 0)
	}
	return vacationYearFrom(first)
}

// Next returns the vacation year after this one
func (y VacationYear) Next() VacationYear {
	return vacationYearFrom(y.First.AddDate(1, 0, 0))
}

func vacationYearFrom(first time.Time) VacationYear {
	return VacationYear{First: first, Last: first.AddDate(1, 0, -1)}
}

// Count returns how many of the days are in the vacation year
func (y VacationYear) Count(days []time.Time) int {
	count := 0
	for _, day := range days {
		if !day.Before(y.First) && !day.After(y.Last) {
			count++
		}
	}
	return count
}

// Balance is what a user has of a vacation year, in days. Nothing stores it: it follows from the
// user's yearly days, the corrections and the requests.
type Balance struct {
	Year VacationYear
	// Total is the yearly days with the admins' corrections
	Total int
	// Used are the approved days until today, Upcoming those from tomorrow on
	Used     int
	Upcoming int
	// Pending are the days of requests that wait for a review
	Pending int
}

// Left is what approvals can still take. It is negative if the yearly days were reduced to less
// than what had been approved.
func (b Balance) Left() int {
	return b.Total - b.Used - b.Upcoming
}

// Available is what new requests can still take: pending requests reserve their days
func (b Balance) Available() int {
	return b.Left() - b.Pending
}

// UserBalance is a user with their balance of a vacation year
type UserBalance struct {
	*User
	Balance Balance
}
