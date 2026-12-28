package sqlite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/testutil"
)

// approveInTx writes to two tables, so that a test can tell a rollback from a partial write
func approveInTx(ctx context.Context, tx repository.Repositories) error {
	if err := tx.Vacations.Review(ctx, "vac1", domain.StatusApproved, "admin1", nil); err != nil {
		return err
	}
	return tx.Balances.Correct(ctx, "user1", testutil.Days("2027-06-14", 1)[0], -5)
}

func TestWithinTx(t *testing.T) {
	errBoom := errors.New("boom")

	tests := []struct {
		name          string
		run           func(ctx context.Context, db repository.Transactor) error
		wantErr       error
		wantCommitted bool
	}{
		{
			name: "commits when the function succeeds",
			run: func(ctx context.Context, db repository.Transactor) error {
				return db.WithinTx(ctx, func(tx repository.Repositories) error {
					return approveInTx(ctx, tx)
				})
			},
			wantCommitted: true,
		},
		{
			name: "rolls back every write when the function fails",
			run: func(ctx context.Context, db repository.Transactor) error {
				return db.WithinTx(ctx, func(tx repository.Repositories) error {
					if err := approveInTx(ctx, tx); err != nil {
						return err
					}
					return errBoom
				})
			},
			wantErr: errBoom,
		},
		{
			name: "rolls back when the function panics",
			run: func(ctx context.Context, db repository.Transactor) (err error) {
				defer func() { err, _ = recover().(error) }()
				return db.WithinTx(ctx, func(tx repository.Repositories) error {
					if err := approveInTx(ctx, tx); err != nil {
						return err
					}
					panic(errBoom)
				})
			},
			wantErr: errBoom,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, userRepo, vacRepo := setupRepos(t)
			testutil.CreateTestUser(t, userRepo, "user1", "u@test.com", "User", domain.RoleEmployee, 25)
			testutil.CreateTestUser(t, userRepo, "admin1", "admin@test.com", "Admin", domain.RoleAdmin, 25)
			testutil.CreateTestVacation(t, vacRepo, "vac1", "user1", "2027-06-14", "2027-06-18", 5, domain.StatusPending)

			// The reads below would block forever if the transaction kept the only connection
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			assert.ErrorIs(t, tt.run(ctx, db), tt.wantErr)

			var corrections int
			require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM balance_corrections").Scan(&corrections))
			request, err := vacRepo.GetByID(ctx, "vac1")
			require.NoError(t, err)

			if tt.wantCommitted {
				assert.Equal(t, 1, corrections)
				assert.Equal(t, domain.StatusApproved, request.Status)
			} else {
				assert.Zero(t, corrections)
				assert.Equal(t, domain.StatusPending, request.Status)
			}
		})
	}
}
