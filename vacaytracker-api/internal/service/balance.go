package service

import (
	"context"
	"time"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
)

// Balances are computed from the yearly days, the corrections and the requests, so everything here
// belongs into the transaction that changes one of them.

// currentBalance loads a user that must exist, with the balance of the current vacation year
func currentBalance(ctx context.Context, tx repository.Repositories, userID string, today time.Time) (*domain.UserBalance, error) {
	settings, err := tx.Settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	return requireBalance(ctx, tx, userID, settings.VacationYear(today), today)
}

// requireBalance loads a user that must exist, with the balance of a vacation year
func requireBalance(ctx context.Context, tx repository.Repositories, userID string, year domain.VacationYear, today time.Time) (*domain.UserBalance, error) {
	user, err := tx.Balances.Get(ctx, userID, year, today)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, dto.ErrUserNotFoundError()
	}
	return user, nil
}

// requireDays refuses a request that takes more days from a vacation year than are free in it.
// What is free depends on whether the request is already part of the balance as a pending one.
func requireDays(ctx context.Context, tx repository.Repositories, settings *domain.Settings, request *domain.VacationRequest, today time.Time, free func(domain.Balance) int) error {
	for days := request.Days; len(days) > 0; {
		year := settings.VacationYear(days[0])
		user, err := requireBalance(ctx, tx, request.UserID, year, today)
		if err != nil {
			return err
		}
		requested := year.Count(days)
		if available := free(user.Balance); requested > available {
			return dto.ErrInsufficientBalanceError(requested, available, year)
		}
		days = days[requested:]
	}
	return nil
}

// setDaysLeft corrects a user's balance so that the given number of days is left in the current
// vacation year. The new number takes back every approval since the admin looked at the balance, so
// a caller that says which balance it expected is refused if the user has another one.
func setDaysLeft(ctx context.Context, tx repository.Repositories, userID string, days int, expected *int, today time.Time) error {
	user, err := currentBalance(ctx, tx, userID, today)
	if err != nil {
		return err
	}
	left := user.Balance.Left()
	if expected != nil && *expected != left {
		return dto.ErrBalanceChangedError(left)
	}
	return tx.Balances.Correct(ctx, userID, today, days-left)
}
