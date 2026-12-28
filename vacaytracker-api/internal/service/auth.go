package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin/binding"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
)

const tokenIssuer = "vacaytracker"

// unknownUserHash is compared with the password if no user has the email address, so that the
// time the answer takes does not tell which addresses exist
const unknownUserHash = "$2a$10$Z8bkI..88DxEoLJLsz3GUuiGfDr/8rPOzwXoDDb/PaFBBhwSpUITS"

// TokenClaims are the claims of a login token. The subject is the user ID.
//
// The token says nothing about what the user may do: a role in it would stay valid until the
// token expires, even if the user is demoted or deleted in the meantime.
type TokenClaims struct {
	jwt.RegisteredClaims
	// PasswordKey ties the token to a password, see passwordKey
	PasswordKey string `json:"pwk"`
}

// AuthService handles authentication operations.
//
// Business rule violations are returned as *dto.AppError. Any other error is unexpected.
type AuthService struct {
	userRepo  repository.UserRepository
	jwtSecret []byte
	jwtExpiry time.Duration
}

// NewAuthService creates a new AuthService
func NewAuthService(userRepo repository.UserRepository, jwtSecret string) *AuthService {
	return &AuthService{
		userRepo:  userRepo,
		jwtSecret: []byte(jwtSecret),
		jwtExpiry: 24 * time.Hour, // 24 hour token expiry
	}
}

// HashPassword hashes a password using bcrypt
func (s *AuthService) HashPassword(password string) (string, error) {
	if utf8.RuneCountInString(password) < 8 {
		return "", dto.ErrValidationError("password must be at least 8 characters")
	}
	// bcrypt takes 72 bytes, which is fewer than 72 characters if some are not ASCII
	if len(password) > 72 {
		return "", dto.ErrValidationError("password cannot exceed 72 bytes")
	}

	// Cost of 10 is a good balance between security and performance
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(bytes), nil
}

// VerifyPassword compares a password with its hash
func (s *AuthService) VerifyPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// GenerateToken creates a JWT token for a user
func (s *AuthService) GenerateToken(user *domain.User) (string, error) {
	now := time.Now()

	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(s.jwtExpiry)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    tokenIssuer,
			Subject:   user.ID,
		},
		PasswordKey: s.passwordKey(user),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	signedToken, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return signedToken, nil
}

// passwordKey identifies the user's current password in a token, so that changing the password
// ends every session that began with the old one. It reveals nothing about the password hash.
func (s *AuthService) passwordKey(user *domain.User) string {
	mac := hmac.New(sha256.New, s.jwtSecret)
	mac.Write([]byte("password:" + user.PasswordHash))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// ParseToken checks a token's signature and expiry and returns its claims. Whether its user may
// still use it is for Authenticate to decide.
func (s *AuthService) ParseToken(tokenString string) (*TokenClaims, error) {
	claims := &TokenClaims{}
	_, err := jwt.ParseWithClaims(tokenString, claims,
		func(*jwt.Token) (any, error) { return s.jwtSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if errors.Is(err, jwt.ErrTokenExpired) {
		return nil, dto.ErrTokenExpiredError()
	}
	if err != nil {
		return nil, dto.ErrTokenInvalidError()
	}
	return claims, nil
}

// Authenticate returns the user a token belongs to, as they are in the database now. The token
// is no longer valid if the user has been deleted or has changed their password.
func (s *AuthService) Authenticate(ctx context.Context, claims *TokenClaims) (*domain.User, error) {
	user, err := s.userRepo.GetByID(ctx, claims.Subject)
	if err != nil {
		return nil, err
	}
	if user == nil || !hmac.Equal([]byte(claims.PasswordKey), []byte(s.passwordKey(user))) {
		return nil, dto.ErrTokenInvalidError()
	}
	return user, nil
}

// Login authenticates a user and returns a token
func (s *AuthService) Login(ctx context.Context, email, password string) (string, *domain.User, error) {
	// Find user by email
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return "", nil, err
	}
	if user == nil {
		s.VerifyPassword(password, unknownUserHash)
		return "", nil, dto.ErrInvalidCredentialsError()
	}

	// Verify password
	if !s.VerifyPassword(password, user.PasswordHash) {
		return "", nil, dto.ErrInvalidCredentialsError()
	}

	// Generate token
	token, err := s.GenerateToken(user)
	if err != nil {
		return "", nil, err
	}

	return token, user, nil
}

// GetUserByID retrieves a user by their ID
func (s *AuthService) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	return requireUser(ctx, s.userRepo, id)
}

// ChangePassword changes a user's password. That ends all of the user's sessions, so it returns
// a new token for the one that asked.
func (s *AuthService) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) (string, error) {
	// Get user
	user, err := requireUser(ctx, s.userRepo, userID)
	if err != nil {
		return "", err
	}

	// Verify current password
	if !s.VerifyPassword(currentPassword, user.PasswordHash) {
		return "", dto.ErrWrongPasswordError()
	}

	// Hash new password
	newHash, err := s.HashPassword(newPassword)
	if err != nil {
		return "", err
	}

	// Hashing takes long enough for another change to come first
	err = s.userRepo.UpdatePassword(ctx, userID, user.PasswordHash, newHash)
	if errors.Is(err, repository.ErrPasswordChanged) {
		return "", dto.ErrWrongPasswordError()
	}
	if err != nil {
		return "", err
	}
	user.PasswordHash = newHash
	return s.GenerateToken(user)
}

// ResetPassword gives the user with an email address a random password and returns it. It is for
// whoever runs the server: the only admin has nobody else to ask for a new password.
func (s *AuthService) ResetPassword(ctx context.Context, email string) (string, error) {
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return "", err
	}
	if user == nil {
		return "", dto.ErrUserNotFoundError()
	}

	password := rand.Text()
	hash, err := s.HashPassword(password)
	if err != nil {
		return "", err
	}
	if err := s.userRepo.UpdatePassword(ctx, user.ID, user.PasswordHash, hash); err != nil {
		return "", err
	}
	return password, nil
}

// UpdateEmailPreferences updates a user's email notification preferences
func (s *AuthService) UpdateEmailPreferences(ctx context.Context, userID string, updates *dto.UpdateEmailPreferencesRequest) (*domain.User, error) {
	// Get current user
	user, err := requireUser(ctx, s.userRepo, userID)
	if err != nil {
		return nil, err
	}

	// Apply updates (only update fields that are provided)
	if updates.VacationUpdates != nil {
		user.EmailPreferences.VacationUpdates = *updates.VacationUpdates
	}
	if updates.WeeklyDigest != nil {
		user.EmailPreferences.WeeklyDigest = *updates.WeeklyDigest
	}
	if updates.TeamNotifications != nil {
		user.EmailPreferences.TeamNotifications = *updates.TeamNotifications
	}

	// Save preferences
	if err := s.userRepo.UpdateEmailPreferences(ctx, userID, user.EmailPreferences); err != nil {
		return nil, err
	}

	// Get updated user
	return requireUser(ctx, s.userRepo, userID)
}

// CreateInitialAdmin creates an admin if there is none. An existing admin is left alone, whatever
// their email address and password: they may have changed both since they were created.
func (s *AuthService) CreateInitialAdmin(ctx context.Context, email, password, name string) error {
	admins, err := s.userRepo.CountByRole(ctx, domain.RoleAdmin)
	if err != nil {
		return fmt.Errorf("failed to count admins: %w", err)
	}
	if admins > 0 {
		return nil
	}

	// Once this admin exists, other values have no effect. So this is the time to refuse those that
	// nobody could sign in with.
	if err := binding.Validator.ValidateStruct(dto.CreateUserRequest{
		Email:    email,
		Password: password,
		Name:     name,
		Role:     string(domain.RoleAdmin),
	}); err != nil {
		return fmt.Errorf("nobody could sign in as this admin: %w", err)
	}
	hash, err := s.HashPassword(password)
	if err != nil {
		return fmt.Errorf("failed to hash admin password: %w", err)
	}

	// Create admin user
	admin := &domain.User{
		ID:               uuid.New().String(),
		Email:            email,
		PasswordHash:     hash,
		Name:             name,
		Role:             domain.RoleAdmin,
		VacationBalance:  domain.DefaultSettings().DefaultVacationDays,
		EmailPreferences: domain.DefaultEmailPreferences(),
	}

	if err := s.userRepo.Create(ctx, admin); err != nil {
		return fmt.Errorf("failed to create admin user: %w", err)
	}

	return nil
}
