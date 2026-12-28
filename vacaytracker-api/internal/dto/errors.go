package dto

import (
	"fmt"
	"net/http"
	"time"

	"vacaytracker-api/internal/domain"
)

// dayLayout is how messages write a day
const dayLayout = "2 January 2006"

// Error codes
const (
	// Authentication errors
	ErrInvalidCredentials = "INVALID_CREDENTIALS"
	ErrWrongPassword      = "WRONG_PASSWORD"
	ErrAuthTokenMissing   = "AUTH_TOKEN_MISSING"
	ErrAuthTokenInvalid   = "AUTH_TOKEN_INVALID"
	ErrAuthTokenExpired   = "AUTH_TOKEN_EXPIRED"

	// Authorization errors
	ErrAdminRequired = "ADMIN_REQUIRED"
	ErrForbidden     = "FORBIDDEN"

	// Validation errors
	ErrValidation       = "VALIDATION_ERROR"
	ErrInvalidDateRange = "INVALID_DATE_RANGE"
	ErrDateInPast       = "DATE_IN_PAST"
	ErrTooFarAhead      = "TOO_FAR_AHEAD"

	// Resource errors
	ErrUserNotFound    = "USER_NOT_FOUND"
	ErrRequestNotFound = "REQUEST_NOT_FOUND"
	ErrAlreadyExists   = "ALREADY_EXISTS"

	// Business logic errors
	ErrInsufficientBalance     = "INSUFFICIENT_BALANCE"
	ErrBalanceChanged          = "BALANCE_CHANGED"
	ErrFrequencyChanged        = "FREQUENCY_CHANGED"
	ErrPasswordChanged         = "PASSWORD_CHANGED"
	ErrCannotCancelApproved    = "CANNOT_CANCEL_APPROVED"
	ErrCannotCancelRejected    = "CANNOT_CANCEL_REJECTED"
	ErrOverlappingRequest      = "OVERLAPPING_REQUEST"
	ErrRequestAlreadyProcessed = "REQUEST_ALREADY_PROCESSED"

	// Rate limiting errors
	ErrRateLimitExceeded = "RATE_LIMIT_EXCEEDED"

	// Email errors
	ErrEmailNotConfigured = "EMAIL_NOT_CONFIGURED"
	ErrEmailFailed        = "EMAIL_FAILED"

	// Server errors
	ErrInternal = "INTERNAL_ERROR"
)

// ErrorResponse represents an API error response
type ErrorResponse struct {
	Code    string                 `json:"code"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

// AppError represents an application error with HTTP status
type AppError struct {
	Code       string
	Message    string
	HTTPStatus int
	Details    map[string]interface{}
}

// Error implements the error interface
func (e *AppError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// ToResponse converts AppError to ErrorResponse for API output
func (e *AppError) ToResponse() ErrorResponse {
	return ErrorResponse{
		Code:    e.Code,
		Message: e.Message,
		Details: e.Details,
	}
}

// NewAppError creates a new AppError
func NewAppError(code, message string, httpStatus int) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		HTTPStatus: httpStatus,
	}
}

// WithDetails adds details to an AppError
func (e *AppError) WithDetails(details map[string]interface{}) *AppError {
	e.Details = details
	return e
}

// ============================================
// Error Constructors
// ============================================

// ErrInvalidCredentialsError returns an invalid credentials error
func ErrInvalidCredentialsError() *AppError {
	return NewAppError(ErrInvalidCredentials, "Invalid email or password", http.StatusUnauthorized)
}

// ErrWrongPasswordError returns the error for changing a password without knowing it. The user is
// signed in, so unlike a failed login this is not a 401.
func ErrWrongPasswordError() *AppError {
	return NewAppError(ErrWrongPassword, "Current password is incorrect", http.StatusUnprocessableEntity)
}

// ErrTokenMissingError returns a token missing error
func ErrTokenMissingError() *AppError {
	return NewAppError(ErrAuthTokenMissing, "Authorization token is required", http.StatusUnauthorized)
}

// ErrTokenInvalidError returns a token invalid error
func ErrTokenInvalidError() *AppError {
	return NewAppError(ErrAuthTokenInvalid, "Invalid or malformed token", http.StatusUnauthorized)
}

// ErrTokenExpiredError returns a token expired error
func ErrTokenExpiredError() *AppError {
	return NewAppError(ErrAuthTokenExpired, "Token has expired", http.StatusUnauthorized)
}

// ErrAdminRequiredError returns an admin required error
func ErrAdminRequiredError() *AppError {
	return NewAppError(ErrAdminRequired, "Admin privileges required", http.StatusForbidden)
}

// ErrForbiddenError returns a forbidden error
func ErrForbiddenError(message string) *AppError {
	return NewAppError(ErrForbidden, message, http.StatusForbidden)
}

// ErrValidationError returns a validation error
func ErrValidationError(message string) *AppError {
	return NewAppError(ErrValidation, message, http.StatusBadRequest)
}

// ErrInvalidDateRangeError returns an invalid date range error
func ErrInvalidDateRangeError() *AppError {
	return NewAppError(ErrInvalidDateRange, "End date cannot be before the start date", http.StatusBadRequest)
}

// ErrDateInPastError returns a date in past error
func ErrDateInPastError() *AppError {
	return NewAppError(ErrDateInPast, "Start date cannot be in the past", http.StatusBadRequest)
}

// ErrTooFarAheadError returns the error for a vacation that ends after the last day that can be
// requested
func ErrTooFarAheadError(limit time.Time) *AppError {
	return NewAppError(
		ErrTooFarAhead,
		"Vacation can only be requested until "+limit.Format(dayLayout),
		http.StatusUnprocessableEntity,
	)
}

// ErrUserNotFoundError returns a user not found error
func ErrUserNotFoundError() *AppError {
	return NewAppError(ErrUserNotFound, "User not found", http.StatusNotFound)
}

// ErrRequestNotFoundError returns a request not found error
func ErrRequestNotFoundError() *AppError {
	return NewAppError(ErrRequestNotFound, "Vacation request not found", http.StatusNotFound)
}

// ErrInsufficientBalanceError returns the error for a request that takes more days from a vacation
// year than there are
func ErrInsufficientBalanceError(requested, available int, year domain.VacationYear) *AppError {
	return NewAppError(
		ErrInsufficientBalance,
		fmt.Sprintf("Not enough vacation days from %s to %s: %d requested, %d available",
			year.First.Format(dayLayout), year.Last.Format(dayLayout), requested, available),
		http.StatusUnprocessableEntity,
	).WithDetails(map[string]interface{}{
		"requested": requested,
		"available": available,
		"from":      year.First.Format(time.DateOnly),
		"to":        year.Last.Format(time.DateOnly),
	})
}

// ErrBalanceChangedError returns the error for replacing a balance that is no longer the
// expected one
func ErrBalanceChangedError(current domain.Balance) *AppError {
	return NewAppError(
		ErrBalanceChanged,
		fmt.Sprintf("The balance has changed in the meantime. Days left from %s to %s: %d",
			current.Year.First.Format(dayLayout), current.Year.Last.Format(dayLayout), current.Left()),
		http.StatusConflict,
	).WithDetails(map[string]interface{}{
		"from": current.Year.First.Format(time.DateOnly),
		"left": current.Left(),
	})
}

// ErrFrequencyChangedError returns the error for sending a newsletter that does not have the
// expected frequency
func ErrFrequencyChangedError(current string) *AppError {
	return NewAppError(
		ErrFrequencyChanged,
		fmt.Sprintf("The newsletter has been changed to a %s one in the meantime", current),
		http.StatusConflict,
	).WithDetails(map[string]interface{}{
		"current": current,
	})
}

// ErrPasswordChangedError returns the error for replacing a password that somebody else has just
// replaced
func ErrPasswordChangedError() *AppError {
	return NewAppError(ErrPasswordChanged, "The password was changed by somebody else at the same time", http.StatusConflict)
}

// ErrCannotCancelApprovedError returns the error for cancelling an approved request
func ErrCannotCancelApprovedError() *AppError {
	return NewAppError(ErrCannotCancelApproved, "Approved requests cannot be cancelled", http.StatusConflict)
}

// ErrCannotCancelRejectedError returns the error for cancelling a rejected request
func ErrCannotCancelRejectedError() *AppError {
	return NewAppError(ErrCannotCancelRejected, "Rejected requests cannot be cancelled", http.StatusConflict)
}

// ErrRequestAlreadyProcessedError returns the error for reviewing a request twice
func ErrRequestAlreadyProcessedError() *AppError {
	return NewAppError(ErrRequestAlreadyProcessed, "This request has already been processed", http.StatusConflict)
}

// ErrOverlappingRequestError returns an overlapping request error
func ErrOverlappingRequestError() *AppError {
	return NewAppError(ErrOverlappingRequest, "Request overlaps with an existing vacation", http.StatusConflict)
}

// ErrRateLimitExceededError returns the error for sending too many requests
func ErrRateLimitExceededError() *AppError {
	return NewAppError(ErrRateLimitExceeded, "Too many requests. Please try again later.", http.StatusTooManyRequests)
}

// ErrEmailNotConfiguredError returns the error for sending an email without an email service
func ErrEmailNotConfiguredError() *AppError {
	return NewAppError(ErrEmailNotConfigured, "Email is not configured on the server", http.StatusUnprocessableEntity)
}

// ErrEmailFailedError returns the error for an email that the email service did not take
func ErrEmailFailedError(message string) *AppError {
	return NewAppError(ErrEmailFailed, message, http.StatusBadGateway)
}

// ErrInternalError returns an internal server error
func ErrInternalError() *AppError {
	return NewAppError(ErrInternal, "An internal error occurred", http.StatusInternalServerError)
}

// ErrConflictError returns a conflict error (e.g., duplicate resource)
func ErrConflictError(message string) *AppError {
	return NewAppError(ErrAlreadyExists, message, http.StatusConflict)
}
