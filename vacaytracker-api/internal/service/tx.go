package service

import (
	"context"

	"vacaytracker-api/internal/repository"
)

// withinTx runs fn in a transaction and returns its result, or the zero value if the
// transaction was rolled back
func withinTx[T any](ctx context.Context, transactor repository.Transactor, fn func(tx repository.Repositories) (T, error)) (T, error) {
	var result T
	err := transactor.WithinTx(ctx, func(tx repository.Repositories) error {
		var err error
		result, err = fn(tx)
		return err
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return result, nil
}
