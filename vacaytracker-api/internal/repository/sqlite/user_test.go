package sqlite_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/testutil"
)

// ---------------------------------------------------------------------------
// Create & GetByID
// ---------------------------------------------------------------------------

func TestUserCreate_AndGetByID(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	startDate := "2024-01-15"
	user := &domain.User{
		ID:           "test-user-1",
		Email:        "alice@example.com",
		PasswordHash: "hashed-password-abc",
		Name:         "Alice Wonderland",
		Role:         domain.RoleEmployee,
		YearlyDays:   new(25),
		StartDate:    &startDate,
		EmailPreferences: domain.EmailPreferences{
			VacationUpdates:   true,
			WeeklyDigest:      false,
			TeamNotifications: true,
		},
	}

	err := repo.Create(ctx, user)
	require.NoError(t, err)

	fetched, err := repo.GetByID(ctx, "test-user-1")
	require.NoError(t, err)
	require.NotNil(t, fetched)

	assert.Equal(t, "test-user-1", fetched.ID)
	assert.Equal(t, "alice@example.com", fetched.Email)
	assert.Equal(t, "hashed-password-abc", fetched.PasswordHash)
	assert.Equal(t, "Alice Wonderland", fetched.Name)
	assert.Equal(t, domain.RoleEmployee, fetched.Role)
	assert.Equal(t, 25, *fetched.YearlyDays)
	require.NotNil(t, fetched.StartDate)
	assert.Equal(t, "2024-01-15", *fetched.StartDate)
	assert.True(t, fetched.EmailPreferences.VacationUpdates)
	assert.False(t, fetched.EmailPreferences.WeeklyDigest)
	assert.True(t, fetched.EmailPreferences.TeamNotifications)
	assert.False(t, fetched.CreatedAt.IsZero())
	assert.False(t, fetched.UpdatedAt.IsZero())
}

// ---------------------------------------------------------------------------
// Create duplicate email
// ---------------------------------------------------------------------------

func TestUserCreate_DuplicateEmail(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	user1 := &domain.User{
		ID:               "user-dup-1",
		Email:            "same@example.com",
		PasswordHash:     "hash",
		Name:             "First User",
		Role:             domain.RoleEmployee,
		EmailPreferences: domain.DefaultEmailPreferences(),
	}
	err := repo.Create(ctx, user1)
	require.NoError(t, err)

	user2 := &domain.User{
		ID:               "user-dup-2",
		Email:            "same@example.com",
		PasswordHash:     "hash",
		Name:             "Second User",
		Role:             domain.RoleEmployee,
		EmailPreferences: domain.DefaultEmailPreferences(),
	}
	err = repo.Create(ctx, user2)
	assert.Error(t, err, "inserting a duplicate email should fail due to UNIQUE constraint")
}

// ---------------------------------------------------------------------------
// GetByEmail
// ---------------------------------------------------------------------------

func TestUserGetByEmail(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	testutil.CreateTestUser(t, repo, "usr-email-1", "bob@example.com", "Bob Builder", domain.RoleEmployee, 20)

	fetched, err := repo.GetByEmail(ctx, "bob@example.com")
	require.NoError(t, err)
	require.NotNil(t, fetched)
	assert.Equal(t, "usr-email-1", fetched.ID)
	assert.Equal(t, "bob@example.com", fetched.Email)
	assert.Equal(t, "Bob Builder", fetched.Name)
}

// The database allows it, and the API once did
func TestUserGetByEmail_AddressesThatOnlyDifferInCase(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()
	ids := map[string]string{"Bob@example.com": "usr-1", "bob@example.com": "usr-2", "BOB@example.com": "usr-3"}
	for email, id := range ids {
		testutil.CreateTestUser(t, repo, id, email, "Bob", domain.RoleEmployee, 20)
	}

	for email, id := range ids {
		fetched, err := repo.GetByEmail(ctx, email)
		require.NoError(t, err)
		require.NotNil(t, fetched)
		assert.Equal(t, id, fetched.ID, email)
	}
}

// ---------------------------------------------------------------------------
// GetByID not found
// ---------------------------------------------------------------------------

func TestUserGetByID_NotFound(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	fetched, err := repo.GetByID(ctx, "non-existent-id")
	assert.NoError(t, err)
	assert.Nil(t, fetched)
}

// ---------------------------------------------------------------------------
// GetByEmail not found
// ---------------------------------------------------------------------------

func TestUserGetByEmail_NotFound(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	fetched, err := repo.GetByEmail(ctx, "nobody@example.com")
	assert.NoError(t, err)
	assert.Nil(t, fetched)
}

// ---------------------------------------------------------------------------
// GetByRole
// ---------------------------------------------------------------------------

func TestUserGetByRole(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	// Create users with names that test ordering (ASC by name)
	testutil.CreateTestUser(t, repo, "r-emp-c", "c@example.com", "Charlie", domain.RoleEmployee, 25)
	testutil.CreateTestUser(t, repo, "r-emp-a", "a@example.com", "Alice", domain.RoleEmployee, 25)
	testutil.CreateTestUser(t, repo, "r-emp-b", "b@example.com", "Bob", domain.RoleEmployee, 25)
	testutil.CreateTestUser(t, repo, "r-admin-1", "admin@example.com", "Admin User", domain.RoleAdmin, 0)

	// Get employees — should be sorted by name ASC
	employees, err := repo.GetByRole(ctx, domain.RoleEmployee)
	require.NoError(t, err)
	require.Len(t, employees, 3)
	assert.Equal(t, "Alice", employees[0].Name)
	assert.Equal(t, "Bob", employees[1].Name)
	assert.Equal(t, "Charlie", employees[2].Name)

	// Get admins
	admins, err := repo.GetByRole(ctx, domain.RoleAdmin)
	require.NoError(t, err)
	require.Len(t, admins, 1)
	assert.Equal(t, "Admin User", admins[0].Name)
}

// ---------------------------------------------------------------------------
// CountByRole
// ---------------------------------------------------------------------------

func TestUserCountByRole(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	testutil.CreateTestUser(t, repo, "cnt-a1", "a1@example.com", "Admin A", domain.RoleAdmin, 0)
	testutil.CreateTestUser(t, repo, "cnt-a2", "a2@example.com", "Admin B", domain.RoleAdmin, 0)
	testutil.CreateTestUser(t, repo, "cnt-e1", "e1@example.com", "Emp A", domain.RoleEmployee, 25)

	adminCount, err := repo.CountByRole(ctx, domain.RoleAdmin)
	require.NoError(t, err)
	assert.Equal(t, 2, adminCount)

	empCount, err := repo.CountByRole(ctx, domain.RoleEmployee)
	require.NoError(t, err)
	assert.Equal(t, 1, empCount)
}

// ---------------------------------------------------------------------------
// UpdateProfile
// ---------------------------------------------------------------------------

func TestUserUpdateProfile(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	testutil.CreateTestUser(t, repo, "upd-1", "old@example.com", "Old Name", domain.RoleEmployee, 20)

	newStartDate := "2025-06-01"
	updated := &domain.User{
		ID:         "upd-1",
		Email:      "new@example.com",
		Name:       "New Name",
		Role:       domain.RoleAdmin,
		YearlyDays: new(30),
		StartDate:  &newStartDate,
		EmailPreferences: domain.EmailPreferences{
			VacationUpdates:   false,
			WeeklyDigest:      true,
			TeamNotifications: false,
		},
	}

	err := repo.UpdateProfile(ctx, updated)
	require.NoError(t, err)

	fetched, err := repo.GetByID(ctx, "upd-1")
	require.NoError(t, err)
	require.NotNil(t, fetched)

	assert.Equal(t, "new@example.com", fetched.Email)
	assert.Equal(t, "New Name", fetched.Name)
	assert.Equal(t, domain.RoleAdmin, fetched.Role)
	require.NotNil(t, fetched.StartDate)
	assert.Equal(t, "2025-06-01", *fetched.StartDate)

	assert.Equal(t, 30, *fetched.YearlyDays)

	// The email preferences are not part of the profile
	assert.Equal(t, domain.DefaultEmailPreferences(), fetched.EmailPreferences)
}

// ---------------------------------------------------------------------------
// UpdateProfile non-existent user
// ---------------------------------------------------------------------------

func TestUserUpdateProfile_NotFound(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	user := &domain.User{
		ID:               "ghost-user",
		Email:            "ghost@example.com",
		Name:             "Ghost",
		Role:             domain.RoleEmployee,
		EmailPreferences: domain.DefaultEmailPreferences(),
	}

	err := repo.UpdateProfile(ctx, user)
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

// ---------------------------------------------------------------------------
// UpdatePassword
// ---------------------------------------------------------------------------

func TestUserUpdatePassword(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	user := testutil.CreateTestUser(t, repo, "pwd-1", "pwd@example.com", "Password User", domain.RoleEmployee, 25)

	require.NoError(t, repo.UpdatePassword(ctx, "pwd-1", user.PasswordHash, "new-hash"))
	assert.ErrorIs(t, repo.UpdatePassword(ctx, "pwd-1", user.PasswordHash, "another-hash"), repository.ErrPasswordChanged)
	assert.ErrorIs(t, repo.UpdatePassword(ctx, "no-such-id", "new-hash", "another-hash"), repository.ErrPasswordChanged)

	fetched, err := repo.GetByID(ctx, "pwd-1")
	require.NoError(t, err)
	require.NotNil(t, fetched)
	assert.Equal(t, "new-hash", fetched.PasswordHash)
}

// ---------------------------------------------------------------------------
// UpdateEmailPreferences
// ---------------------------------------------------------------------------

func TestUserUpdateEmailPreferences(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	testutil.CreateTestUser(t, repo, "prefs-1", "prefs@example.com", "Prefs User", domain.RoleEmployee, 25)

	// Verify defaults were set by CreateTestUser
	fetched, err := repo.GetByID(ctx, "prefs-1")
	require.NoError(t, err)
	assert.True(t, fetched.EmailPreferences.VacationUpdates)
	assert.False(t, fetched.EmailPreferences.WeeklyDigest)
	assert.True(t, fetched.EmailPreferences.TeamNotifications)

	// Update to all opposite values
	newPrefs := domain.EmailPreferences{
		VacationUpdates:   false,
		WeeklyDigest:      true,
		TeamNotifications: false,
	}
	err = repo.UpdateEmailPreferences(ctx, "prefs-1", newPrefs)
	require.NoError(t, err)

	fetched, err = repo.GetByID(ctx, "prefs-1")
	require.NoError(t, err)
	require.NotNil(t, fetched)
	assert.False(t, fetched.EmailPreferences.VacationUpdates)
	assert.True(t, fetched.EmailPreferences.WeeklyDigest)
	assert.False(t, fetched.EmailPreferences.TeamNotifications)
}

func TestUserUpdateEmailPreferences_NotFound(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	err := repo.UpdateEmailPreferences(ctx, "no-such-id", domain.DefaultEmailPreferences())
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

// ---------------------------------------------------------------------------
// Delete
// ---------------------------------------------------------------------------

func TestUserDelete(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	testutil.CreateTestUser(t, repo, "del-1", "del@example.com", "Delete Me", domain.RoleEmployee, 25)

	err := repo.Delete(ctx, "del-1")
	require.NoError(t, err)

	fetched, err := repo.GetByID(ctx, "del-1")
	assert.NoError(t, err)
	assert.Nil(t, fetched, "deleted user should not be found")
}

// ---------------------------------------------------------------------------
// Delete non-existent user
// ---------------------------------------------------------------------------

func TestUserDelete_NotFound(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	err := repo.Delete(ctx, "non-existent-id")
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

// ---------------------------------------------------------------------------
// EmailExists
// ---------------------------------------------------------------------------

func TestUserEmailExists(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	testutil.CreateTestUser(t, repo, "ee-1", "exists@example.com", "Existing User", domain.RoleEmployee, 25)

	exists, err := repo.EmailExists(ctx, "exists@example.com")
	require.NoError(t, err)
	assert.True(t, exists)

	exists, err = repo.EmailExists(ctx, "noone@example.com")
	require.NoError(t, err)
	assert.False(t, exists)
}

// ---------------------------------------------------------------------------
// EmailExistsExcluding
// ---------------------------------------------------------------------------

func TestUserEmailExistsExcluding(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	testutil.CreateTestUser(t, repo, "eex-1", "user1@example.com", "User One", domain.RoleEmployee, 25)
	testutil.CreateTestUser(t, repo, "eex-2", "user2@example.com", "User Two", domain.RoleEmployee, 25)

	// user2's email exists, excluding user1 -> true (another user has it)
	exists, err := repo.EmailExistsExcluding(ctx, "user2@example.com", "eex-1")
	require.NoError(t, err)
	assert.True(t, exists)

	// user2's email exists, excluding user2 -> false (it is their own email)
	exists, err = repo.EmailExistsExcluding(ctx, "user2@example.com", "eex-2")
	require.NoError(t, err)
	assert.False(t, exists)

	// Non-existent email, excluding user1 -> false
	exists, err = repo.EmailExistsExcluding(ctx, "nobody@example.com", "eex-1")
	require.NoError(t, err)
	assert.False(t, exists)
}

// ---------------------------------------------------------------------------
// Additional edge cases
// ---------------------------------------------------------------------------

func TestUserCreate_NilStartDate(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := sqlite.NewUserRepository(db)
	ctx := context.Background()

	user := &domain.User{
		ID:               "nil-sd-1",
		Email:            "nosd@example.com",
		PasswordHash:     "hash",
		Name:             "No Start Date",
		Role:             domain.RoleEmployee,
		StartDate:        nil,
		EmailPreferences: domain.DefaultEmailPreferences(),
	}

	err := repo.Create(ctx, user)
	require.NoError(t, err)

	fetched, err := repo.GetByID(ctx, "nil-sd-1")
	require.NoError(t, err)
	require.NotNil(t, fetched)
	assert.Nil(t, fetched.StartDate)
}
