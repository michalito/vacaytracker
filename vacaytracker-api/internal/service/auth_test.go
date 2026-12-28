package service_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/service"
	"vacaytracker-api/internal/testutil"
)

const testJWTSecret = "test-secret-key-that-is-long-enough"

// newTestAuthService creates an AuthService with a mock repo and the default test secret.
func newTestAuthService(repo *testutil.MockUserRepository) *service.AuthService {
	return service.NewAuthService(repo, testJWTSecret)
}

// testUser returns a sample domain.User for testing.
func testUser() *domain.User {
	return &domain.User{
		ID:              "usr_test001",
		Email:           "employee@example.com",
		PasswordHash:    "", // populated as needed per test
		Name:            "Test Employee",
		Role:            domain.RoleEmployee,
		VacationBalance: 25,
		EmailPreferences: domain.EmailPreferences{
			VacationUpdates:   true,
			WeeklyDigest:      false,
			TeamNotifications: true,
		},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// boolPtr is a helper to get a pointer to a bool value.
func boolPtr(b bool) *bool {
	return &b
}

// assertAppError checks that err is an *dto.AppError with the expected code.
func assertAppError(t *testing.T, err error, expectedCode string) {
	t.Helper()
	require.Error(t, err)
	var appErr *dto.AppError
	require.True(t, errors.As(err, &appErr), "expected *dto.AppError, got %T: %v", err, err)
	assert.Equal(t, expectedCode, appErr.Code)
}

// assertUnexpectedError checks that a failure is passed on as it is. As an *dto.AppError it
// would look like a mistake of the user, and the handler would not log it.
func assertUnexpectedError(t *testing.T, err error, message string) {
	t.Helper()
	var appErr *dto.AppError
	assert.NotErrorAs(t, err, &appErr)
	assert.EqualError(t, err, message)
}

// --------------------------------------------------------------------------
// HashPassword
// --------------------------------------------------------------------------

func TestHashPassword(t *testing.T) {
	svc := newTestAuthService(&testutil.MockUserRepository{})

	t.Run("success", func(t *testing.T) {
		hash, err := svc.HashPassword("validPassword123")
		require.NoError(t, err)
		assert.NotEmpty(t, hash)
		// bcrypt hashes always start with "$2"
		assert.True(t, strings.HasPrefix(hash, "$2"), "expected bcrypt hash prefix")
	})

	t.Run("minimum valid length (8 chars)", func(t *testing.T) {
		hash, err := svc.HashPassword("abcdefgh")
		require.NoError(t, err)
		assert.NotEmpty(t, hash)
	})

	t.Run("maximum valid length (72 chars)", func(t *testing.T) {
		password := strings.Repeat("a", 72)
		hash, err := svc.HashPassword(password)
		require.NoError(t, err)
		assert.NotEmpty(t, hash)
	})

	t.Run("too short", func(t *testing.T) {
		hash, err := svc.HashPassword("abcdefg")
		assert.Error(t, err)
		assert.Empty(t, hash)
		assert.Contains(t, err.Error(), "at least 8 characters")
	})

	t.Run("empty password", func(t *testing.T) {
		hash, err := svc.HashPassword("")
		assert.Error(t, err)
		assert.Empty(t, hash)
		assert.Contains(t, err.Error(), "at least 8 characters")
	})

	t.Run("too long (>72 chars)", func(t *testing.T) {
		password := strings.Repeat("x", 73)
		hash, err := svc.HashPassword(password)
		assert.Error(t, err)
		assert.Empty(t, hash)
		assert.Contains(t, err.Error(), "cannot exceed 72 bytes")
	})

	t.Run("too short in characters, not in bytes", func(t *testing.T) {
		_, err := svc.HashPassword("ééééééé")
		assertAppError(t, err, dto.ErrValidation)
	})

	t.Run("too long in bytes, not in characters", func(t *testing.T) {
		_, err := svc.HashPassword(strings.Repeat("é", 37))
		assertAppError(t, err, dto.ErrValidation)
	})

	t.Run("different hashes for same password", func(t *testing.T) {
		hash1, err1 := svc.HashPassword("samePassword")
		require.NoError(t, err1)
		hash2, err2 := svc.HashPassword("samePassword")
		require.NoError(t, err2)
		assert.NotEqual(t, hash1, hash2, "bcrypt should produce different hashes due to random salt")
	})
}

// --------------------------------------------------------------------------
// VerifyPassword
// --------------------------------------------------------------------------

func TestVerifyPassword(t *testing.T) {
	svc := newTestAuthService(&testutil.MockUserRepository{})

	hash, err := svc.HashPassword("correctPassword")
	require.NoError(t, err)

	t.Run("correct password", func(t *testing.T) {
		assert.True(t, svc.VerifyPassword("correctPassword", hash))
	})

	t.Run("wrong password", func(t *testing.T) {
		assert.False(t, svc.VerifyPassword("wrongPassword", hash))
	})

	t.Run("empty password against hash", func(t *testing.T) {
		assert.False(t, svc.VerifyPassword("", hash))
	})

	t.Run("password against invalid hash", func(t *testing.T) {
		assert.False(t, svc.VerifyPassword("correctPassword", "not-a-bcrypt-hash"))
	})
}

// --------------------------------------------------------------------------
// Tokens
// --------------------------------------------------------------------------

func TestParseToken(t *testing.T) {
	svc := newTestAuthService(&testutil.MockUserRepository{})
	user := testUser()

	claims := func(change func(*service.TokenClaims)) service.TokenClaims {
		c := service.TokenClaims{RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    "vacaytracker",
			Subject:   user.ID,
		}}
		change(&c)
		return c
	}
	sign := func(t *testing.T, method jwt.SigningMethod, key any, c service.TokenClaims) string {
		t.Helper()
		token, err := jwt.NewWithClaims(method, c).SignedString(key)
		require.NoError(t, err)
		return token
	}
	unchanged := func(*service.TokenClaims) {}

	t.Run("a generated token names its user and expires", func(t *testing.T) {
		token, err := svc.GenerateToken(user)
		require.NoError(t, err)

		parsed, err := svc.ParseToken(token)
		require.NoError(t, err)
		assert.Equal(t, user.ID, parsed.Subject)
		assert.WithinDuration(t, time.Now().Add(24*time.Hour), parsed.ExpiresAt.Time, time.Minute)
	})

	t.Run("a generated token holds no personal data", func(t *testing.T) {
		token, err := svc.GenerateToken(user)
		require.NoError(t, err)

		payload, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[1])
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal(payload, &fields))
		assert.ElementsMatch(t, []string{"iss", "sub", "exp", "iat", "nbf", "pwk"}, slices.Collect(maps.Keys(fields)))
	})

	tests := []struct {
		name  string
		token string
		want  string
	}{
		{"expired", sign(t, jwt.SigningMethodHS256, []byte(testJWTSecret), claims(func(c *service.TokenClaims) {
			c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
		})), dto.ErrAuthTokenExpired},
		{"without an expiry", sign(t, jwt.SigningMethodHS256, []byte(testJWTSecret), claims(func(c *service.TokenClaims) {
			c.ExpiresAt = nil
		})), dto.ErrAuthTokenInvalid},
		{"from another issuer", sign(t, jwt.SigningMethodHS256, []byte(testJWTSecret), claims(func(c *service.TokenClaims) {
			c.Issuer = "someone-else"
		})), dto.ErrAuthTokenInvalid},
		{"another key", sign(t, jwt.SigningMethodHS256, []byte("completely-different-secret-key!!"), claims(unchanged)), dto.ErrAuthTokenInvalid},
		{"another algorithm", sign(t, jwt.SigningMethodHS384, []byte(testJWTSecret), claims(unchanged)), dto.ErrAuthTokenInvalid},
		{"unsigned", sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, claims(unchanged)), dto.ErrAuthTokenInvalid},
		{"empty", "", dto.ErrAuthTokenInvalid},
		{"malformed", "aaaaaaa.bbbbbbb.ccccccc", dto.ErrAuthTokenInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := svc.ParseToken(tt.token)
			assert.Nil(t, parsed)
			assertAppError(t, err, tt.want)
		})
	}
}

func TestAuthenticate(t *testing.T) {
	ctx := context.Background()

	// session signs a user in and returns what the token says
	session := func(t *testing.T) (*sqlite.UserRepository, *service.AuthService, *domain.User, *service.TokenClaims) {
		t.Helper()
		users := sqlite.NewUserRepository(testutil.SetupTestDB(t))
		svc := service.NewAuthService(users, testJWTSecret)
		user := testutil.CreateTestUser(t, users, "usr_1", "anna@example.com", "Anna", domain.RoleAdmin, 20)

		token, err := svc.GenerateToken(user)
		require.NoError(t, err)
		claims, err := svc.ParseToken(token)
		require.NoError(t, err)
		return users, svc, user, claims
	}

	t.Run("returns the user as they are now", func(t *testing.T) {
		users, svc, user, claims := session(t)
		user.Role = domain.RoleEmployee
		require.NoError(t, users.UpdateProfile(ctx, user))

		got, err := svc.Authenticate(ctx, claims)
		require.NoError(t, err)
		assert.Equal(t, user.ID, got.ID)
		assert.Equal(t, domain.RoleEmployee, got.Role)
	})

	t.Run("a deleted user", func(t *testing.T) {
		users, svc, user, claims := session(t)
		require.NoError(t, users.Delete(ctx, user.ID))

		_, err := svc.Authenticate(ctx, claims)
		assertAppError(t, err, dto.ErrAuthTokenInvalid)
	})

	t.Run("a password change ends other sessions but not the one that made it", func(t *testing.T) {
		_, svc, user, claims := session(t)

		token, err := svc.ChangePassword(ctx, user.ID, "password123", "newPassword456")
		require.NoError(t, err)

		_, err = svc.Authenticate(ctx, claims)
		assertAppError(t, err, dto.ErrAuthTokenInvalid)

		renewed, err := svc.ParseToken(token)
		require.NoError(t, err)
		_, err = svc.Authenticate(ctx, renewed)
		assert.NoError(t, err)
	})

	t.Run("a database error does not look like a bad token", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{
			GetByIDFn: func(context.Context, string) (*domain.User, error) {
				return nil, errors.New("database error")
			},
		})
		_, err := svc.Authenticate(ctx, &service.TokenClaims{})
		assertUnexpectedError(t, err, "database error")
	})
}

// --------------------------------------------------------------------------
// Login
// --------------------------------------------------------------------------

func TestLogin(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{})
		password := "securePassword123"
		hash, err := svc.HashPassword(password)
		require.NoError(t, err)

		user := testUser()
		user.PasswordHash = hash

		repo := &testutil.MockUserRepository{
			GetByEmailFn: func(_ context.Context, email string) (*domain.User, error) {
				if email == user.Email {
					return user, nil
				}
				return nil, nil
			},
		}
		svc = newTestAuthService(repo)

		token, returnedUser, err := svc.Login(ctx, user.Email, password)
		require.NoError(t, err)
		assert.NotEmpty(t, token)
		require.NotNil(t, returnedUser)
		assert.Equal(t, user.ID, returnedUser.ID)
		assert.Equal(t, user.Email, returnedUser.Email)

		// Verify the returned token is valid
		claims, err := svc.ParseToken(token)
		require.NoError(t, err)
		assert.Equal(t, user.ID, claims.Subject)
	})

	t.Run("wrong email - user not found", func(t *testing.T) {
		repo := &testutil.MockUserRepository{
			GetByEmailFn: func(_ context.Context, email string) (*domain.User, error) {
				return nil, nil // user not found
			},
		}
		svc := newTestAuthService(repo)

		token, user, err := svc.Login(ctx, "nonexistent@example.com", "anypassword")
		assert.Empty(t, token)
		assert.Nil(t, user)
		assertAppError(t, err, dto.ErrInvalidCredentials)
	})

	t.Run("wrong password", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{})
		hash, err := svc.HashPassword("correctPassword")
		require.NoError(t, err)

		user := testUser()
		user.PasswordHash = hash

		repo := &testutil.MockUserRepository{
			GetByEmailFn: func(_ context.Context, email string) (*domain.User, error) {
				return user, nil
			},
		}
		svc = newTestAuthService(repo)

		token, returnedUser, err := svc.Login(ctx, user.Email, "wrongPassword")
		assert.Empty(t, token)
		assert.Nil(t, returnedUser)
		assertAppError(t, err, dto.ErrInvalidCredentials)
	})

	t.Run("repository error", func(t *testing.T) {
		repo := &testutil.MockUserRepository{
			GetByEmailFn: func(_ context.Context, email string) (*domain.User, error) {
				return nil, errors.New("database connection lost")
			},
		}
		svc := newTestAuthService(repo)

		token, user, err := svc.Login(ctx, "test@example.com", "password")
		assert.Empty(t, token)
		assert.Nil(t, user)
		assertUnexpectedError(t, err, "database connection lost")
	})
}

// --------------------------------------------------------------------------
// GetUserByID
// --------------------------------------------------------------------------

func TestGetUserByID(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		user := testUser()
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				if id == user.ID {
					return user, nil
				}
				return nil, nil
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.GetUserByID(ctx, user.ID)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, user.ID, result.ID)
		assert.Equal(t, user.Email, result.Email)
		assert.Equal(t, user.Name, result.Name)
	})

	t.Run("user not found - returns nil from repo", func(t *testing.T) {
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return nil, nil
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.GetUserByID(ctx, "usr_nonexistent")
		assert.Nil(t, result)
		assertAppError(t, err, dto.ErrUserNotFound)
	})

	t.Run("repository error", func(t *testing.T) {
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return nil, errors.New("database error")
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.GetUserByID(ctx, "usr_test001")
		assert.Nil(t, result)
		assertUnexpectedError(t, err, "database error")
	})
}

// --------------------------------------------------------------------------
// ChangePassword
// --------------------------------------------------------------------------

func TestChangePassword(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{})
		currentPassword := "oldPassword123"
		hash, err := svc.HashPassword(currentPassword)
		require.NoError(t, err)

		user := testUser()
		user.PasswordHash = hash

		var updatedHash string
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				if id == user.ID {
					return user, nil
				}
				return nil, nil
			},
			UpdatePasswordFn: func(_ context.Context, id, currentHash, newHash string) error {
				assert.Equal(t, hash, currentHash)
				updatedHash = newHash
				return nil
			},
		}
		svc = newTestAuthService(repo)

		_, err = svc.ChangePassword(ctx, user.ID, currentPassword, "newPassword456")
		require.NoError(t, err)
		assert.NotEmpty(t, updatedHash)
		assert.NotEqual(t, hash, updatedHash, "new hash should differ from old hash")

		// The new hash should verify against the new password
		assert.True(t, svc.VerifyPassword("newPassword456", updatedHash))
	})

	t.Run("wrong current password", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{})
		hash, err := svc.HashPassword("correctOldPassword")
		require.NoError(t, err)

		user := testUser()
		user.PasswordHash = hash

		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return user, nil
			},
		}
		svc = newTestAuthService(repo)

		_, err = svc.ChangePassword(ctx, user.ID, "wrongOldPassword", "newPassword456")
		assertAppError(t, err, dto.ErrWrongPassword)
	})

	t.Run("user not found", func(t *testing.T) {
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return nil, nil
			},
		}
		svc := newTestAuthService(repo)

		_, err := svc.ChangePassword(ctx, "usr_nonexistent", "anyPassword", "newPassword456")
		assertAppError(t, err, dto.ErrUserNotFound)
	})

	t.Run("new password too short", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{})
		currentPassword := "oldPassword123"
		hash, err := svc.HashPassword(currentPassword)
		require.NoError(t, err)

		user := testUser()
		user.PasswordHash = hash

		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return user, nil
			},
		}
		svc = newTestAuthService(repo)

		_, err = svc.ChangePassword(ctx, user.ID, currentPassword, "short")
		assertAppError(t, err, dto.ErrValidation)
	})

	t.Run("new password too long", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{})
		currentPassword := "oldPassword123"
		hash, err := svc.HashPassword(currentPassword)
		require.NoError(t, err)

		user := testUser()
		user.PasswordHash = hash

		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return user, nil
			},
		}
		svc = newTestAuthService(repo)

		_, err = svc.ChangePassword(ctx, user.ID, currentPassword, strings.Repeat("a", 73))
		assertAppError(t, err, dto.ErrValidation)
	})

	t.Run("repo UpdatePassword error", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{})
		currentPassword := "oldPassword123"
		hash, err := svc.HashPassword(currentPassword)
		require.NoError(t, err)

		user := testUser()
		user.PasswordHash = hash

		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return user, nil
			},
			UpdatePasswordFn: func(_ context.Context, id, currentHash, newHash string) error {
				return errors.New("write failed")
			},
		}
		svc = newTestAuthService(repo)

		_, err = svc.ChangePassword(ctx, user.ID, currentPassword, "newValidPassword")
		assertUnexpectedError(t, err, "write failed")
	})
}

// Both know the current password when they begin, but only one can be the next
func TestChangePassword_TwiceAtOnce(t *testing.T) {
	ctx := context.Background()
	users := sqlite.NewUserRepository(testutil.SetupTestDB(t))
	auth := service.NewAuthService(users, testJWTSecret)
	require.NoError(t, auth.CreateInitialAdmin(ctx, "admin@test.com", "the old password", "Admin"))
	admin, err := users.GetByEmail(ctx, "admin@test.com")
	require.NoError(t, err)

	passwords := []string{"one new password", "another new password"}
	tokens, errs := make([]string, 2), make([]error, 2)
	var changes sync.WaitGroup
	for i, password := range passwords {
		changes.Go(func() { tokens[i], errs[i] = auth.ChangePassword(ctx, admin.ID, "the old password", password) })
	}
	changes.Wait()

	winner, loser := 0, 1
	if errs[winner] != nil {
		winner, loser = loser, winner
	}
	require.NoError(t, errs[winner])
	assertAppError(t, errs[loser], dto.ErrWrongPassword)
	_, _, err = auth.Login(ctx, "admin@test.com", passwords[winner])
	require.NoError(t, err)
	claims, err := auth.ParseToken(tokens[winner])
	require.NoError(t, err)
	_, err = auth.Authenticate(ctx, claims)
	assert.NoError(t, err)
}

// --------------------------------------------------------------------------
// UpdateEmailPreferences
// --------------------------------------------------------------------------

func TestUpdateEmailPreferences(t *testing.T) {
	ctx := context.Background()

	t.Run("update single field - VacationUpdates", func(t *testing.T) {
		user := testUser()
		user.EmailPreferences = domain.EmailPreferences{
			VacationUpdates:   true,
			WeeklyDigest:      false,
			TeamNotifications: true,
		}

		var savedPrefs domain.EmailPreferences
		updatedUser := *user // copy for the second GetByID call
		updatedUser.EmailPreferences.VacationUpdates = false

		callCount := 0
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				callCount++
				if callCount == 1 {
					return user, nil
				}
				return &updatedUser, nil
			},
			UpdateEmailPreferencesFn: func(_ context.Context, id string, prefs domain.EmailPreferences) error {
				savedPrefs = prefs
				return nil
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.UpdateEmailPreferences(ctx, user.ID, &dto.UpdateEmailPreferencesRequest{
			VacationUpdates: boolPtr(false),
		})
		require.NoError(t, err)
		require.NotNil(t, result)

		// Check that only VacationUpdates was changed in saved prefs
		assert.False(t, savedPrefs.VacationUpdates)
		assert.False(t, savedPrefs.WeeklyDigest)     // unchanged
		assert.True(t, savedPrefs.TeamNotifications) // unchanged
	})

	t.Run("update multiple fields", func(t *testing.T) {
		user := testUser()
		user.EmailPreferences = domain.EmailPreferences{
			VacationUpdates:   true,
			WeeklyDigest:      false,
			TeamNotifications: true,
		}

		var savedPrefs domain.EmailPreferences
		updatedUser := *user
		updatedUser.EmailPreferences = domain.EmailPreferences{
			VacationUpdates:   false,
			WeeklyDigest:      true,
			TeamNotifications: false,
		}

		callCount := 0
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				callCount++
				if callCount == 1 {
					return user, nil
				}
				return &updatedUser, nil
			},
			UpdateEmailPreferencesFn: func(_ context.Context, id string, prefs domain.EmailPreferences) error {
				savedPrefs = prefs
				return nil
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.UpdateEmailPreferences(ctx, user.ID, &dto.UpdateEmailPreferencesRequest{
			VacationUpdates:   boolPtr(false),
			WeeklyDigest:      boolPtr(true),
			TeamNotifications: boolPtr(false),
		})
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.False(t, savedPrefs.VacationUpdates)
		assert.True(t, savedPrefs.WeeklyDigest)
		assert.False(t, savedPrefs.TeamNotifications)
	})

	t.Run("update no fields - keeps existing values", func(t *testing.T) {
		user := testUser()
		user.EmailPreferences = domain.EmailPreferences{
			VacationUpdates:   true,
			WeeklyDigest:      false,
			TeamNotifications: true,
		}

		var savedPrefs domain.EmailPreferences
		callCount := 0
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				callCount++
				return user, nil
			},
			UpdateEmailPreferencesFn: func(_ context.Context, id string, prefs domain.EmailPreferences) error {
				savedPrefs = prefs
				return nil
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.UpdateEmailPreferences(ctx, user.ID, &dto.UpdateEmailPreferencesRequest{})
		require.NoError(t, err)
		require.NotNil(t, result)

		// All values should be preserved
		assert.True(t, savedPrefs.VacationUpdates)
		assert.False(t, savedPrefs.WeeklyDigest)
		assert.True(t, savedPrefs.TeamNotifications)
	})

	t.Run("user not found", func(t *testing.T) {
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return nil, nil
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.UpdateEmailPreferences(ctx, "usr_nonexistent", &dto.UpdateEmailPreferencesRequest{
			VacationUpdates: boolPtr(true),
		})
		assert.Nil(t, result)
		assertAppError(t, err, dto.ErrUserNotFound)
	})

	t.Run("repo GetByID error", func(t *testing.T) {
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				return nil, errors.New("database error")
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.UpdateEmailPreferences(ctx, "usr_test001", &dto.UpdateEmailPreferencesRequest{
			VacationUpdates: boolPtr(true),
		})
		assert.Nil(t, result)
		assertUnexpectedError(t, err, "database error")
	})

	t.Run("repo UpdateEmailPreferences error", func(t *testing.T) {
		user := testUser()
		callCount := 0
		repo := &testutil.MockUserRepository{
			GetByIDFn: func(_ context.Context, id string) (*domain.User, error) {
				callCount++
				return user, nil
			},
			UpdateEmailPreferencesFn: func(_ context.Context, id string, prefs domain.EmailPreferences) error {
				return errors.New("write failed")
			},
		}
		svc := newTestAuthService(repo)

		result, err := svc.UpdateEmailPreferences(ctx, user.ID, &dto.UpdateEmailPreferencesRequest{
			VacationUpdates: boolPtr(false),
		})
		assert.Nil(t, result)
		assertUnexpectedError(t, err, "write failed")
	})
}

// --------------------------------------------------------------------------
// CreateInitialAdmin
// --------------------------------------------------------------------------

func TestCreateInitialAdmin(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) (*sqlite.UserRepository, *service.AuthService) {
		t.Helper()
		users := sqlite.NewUserRepository(testutil.SetupTestDB(t))
		return users, service.NewAuthService(users, testJWTSecret)
	}
	start := func(svc *service.AuthService) error {
		return svc.CreateInitialAdmin(ctx, "admin@example.com", "adminPassword123", "Captain Admin")
	}

	t.Run("the first start creates an admin who can sign in", func(t *testing.T) {
		_, svc := setup(t)
		require.NoError(t, start(svc))

		_, admin, err := svc.Login(ctx, "admin@example.com", "adminPassword123")
		require.NoError(t, err)
		assert.Equal(t, "Captain Admin", admin.Name)
		assert.Equal(t, domain.RoleAdmin, admin.Role)
		assert.Equal(t, 25, admin.VacationBalance)
		assert.Equal(t, domain.DefaultEmailPreferences(), admin.EmailPreferences)
	})

	t.Run("a restart after the admin changed their email address changes nothing", func(t *testing.T) {
		users, svc := setup(t)
		require.NoError(t, start(svc))
		admin, err := users.GetByEmail(ctx, "admin@example.com")
		require.NoError(t, err)
		admin.Email = "anna@example.com"
		require.NoError(t, users.UpdateProfile(ctx, admin))

		require.NoError(t, start(svc))

		page, err := users.GetAll(ctx, nil, "", 10, 0)
		require.NoError(t, err)
		require.Len(t, page.Users, 1)
		assert.Equal(t, "anna@example.com", page.Users[0].Email)
	})

	t.Run("a deleted initial admin stays deleted", func(t *testing.T) {
		users, svc := setup(t)
		require.NoError(t, start(svc))
		admin, err := users.GetByEmail(ctx, "admin@example.com")
		require.NoError(t, err)
		testutil.CreateTestUser(t, users, "usr_2", "anna@example.com", "Anna", domain.RoleAdmin, 20)
		require.NoError(t, users.Delete(ctx, admin.ID))

		require.NoError(t, start(svc))

		exists, err := users.EmailExists(ctx, "admin@example.com")
		require.NoError(t, err)
		assert.False(t, exists)
	})

	t.Run("refuses an admin who could not sign in, until the settings are corrected", func(t *testing.T) {
		_, svc := setup(t)
		for _, tt := range []struct{ email, password string }{
			{"admin@example", "adminPassword123"},
			{"admin", "adminPassword123"},
			{"andré@example.com", "adminPassword123"},
			{`"admin"@example.com`, "adminPassword123"},
			{"admin@exam~ple.com", "adminPassword123"},
			{"admin@example.com", "short"},
			{"admin@example.com", "adminPassword123\n"},
			{"admin@example.com", "admin\rPassword123"},
			{"admin@example.com", strings.Repeat("a", 73)},
			{"admin@example.com", strings.Repeat("ä", 40)}, // 80 bytes
		} {
			assert.Error(t, svc.CreateInitialAdmin(ctx, tt.email, tt.password, "Captain Admin"), tt)
		}

		require.NoError(t, start(svc))
		_, _, err := svc.Login(ctx, "admin@example.com", "adminPassword123")
		assert.NoError(t, err)
	})

	t.Run("passes database errors on", func(t *testing.T) {
		svc := newTestAuthService(&testutil.MockUserRepository{
			CountByRoleFn: func(context.Context, domain.Role) (int, error) {
				return 0, errors.New("database error")
			},
		})
		assert.ErrorContains(t, start(svc), "database error")
	})
}
