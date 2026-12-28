package testutil

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository/sqlite"
)

// SetupTestDB creates a temp-file SQLite database with migrations applied.
// Returns the DB and a cleanup function.
func SetupTestDB(t *testing.T) *sqlite.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.New(dbPath)
	require.NoError(t, err)

	require.NoError(t, db.RunMigrations(time.Now()))

	t.Cleanup(func() {
		db.Close()
	})

	return db
}

// WriteFailure is the message of the errors that FailWrites causes
const WriteFailure = "simulated write failure"

// FailWrites makes the database refuse a kind of write from now on, given as in a trigger:
// "INSERT ON users". It shows what is left behind when a later write of a transaction fails.
func FailWrites(t *testing.T, db *sqlite.DB, write string) {
	t.Helper()
	_, err := db.Exec("CREATE TRIGGER fail_writes BEFORE " + write + " BEGIN SELECT RAISE(ABORT, '" + WriteFailure + "'); END")
	require.NoError(t, err)
}

// CreateTestUser creates a user with a number of yearly days in the database and returns it.
func CreateTestUser(t *testing.T, repo *sqlite.UserRepository, id, email, name string, role domain.Role, yearlyDays int) *domain.User {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	require.NoError(t, err)

	user := &domain.User{
		ID:               id,
		Email:            email,
		PasswordHash:     string(hash),
		Name:             name,
		Role:             role,
		YearlyDays:       &yearlyDays,
		EmailPreferences: domain.DefaultEmailPreferences(),
	}

	err = repo.Create(context.Background(), user)
	require.NoError(t, err)

	return user
}

// Days returns a number of days in a row, the first one given as YYYY-MM-DD
func Days(first string, count int) []time.Time {
	day, err := time.Parse(time.DateOnly, first)
	if err != nil {
		panic(err)
	}
	days := make([]time.Time, count)
	for i := range days {
		days[i] = day.AddDate(0, 0, i)
	}
	return days
}

// CreateTestVacation creates a vacation request in the database. It takes the first days of its
// range, as many as given.
func CreateTestVacation(t *testing.T, repo *sqlite.VacationRepository, id, userID, startDate, endDate string, totalDays int, status domain.VacationStatus) *domain.VacationRequest {
	t.Helper()

	req := &domain.VacationRequest{
		ID:        id,
		UserID:    userID,
		StartDate: startDate,
		EndDate:   endDate,
		Days:      Days(startDate, totalDays),
		Status:    status,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	err := repo.Create(context.Background(), req)
	require.NoError(t, err)

	return req
}

// SetAuthContext signs a user in for a handler test, like middleware.AuthMiddleware does
func SetAuthContext(c *gin.Context, userID string, role domain.Role) {
	c.Set("userID", userID)
	c.Set("role", role)
}
