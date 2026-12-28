package dto

// ============================================
// Authentication Requests
// ============================================

// LoginRequest represents the login request body. It has no minimum length for the password: a
// rule for new passwords must not lock out those who have an older one.
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,max=72"`
}

// ChangePasswordRequest represents the password change request body. A new password has no line
// breaks, because browsers leave them out of password fields.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword" binding:"required"`
	NewPassword     string `json:"newPassword" binding:"required,min=8,max=72,excludesall=\r\n"`
}

// UpdateEmailPreferencesRequest represents the email preferences update request
type UpdateEmailPreferencesRequest struct {
	VacationUpdates   *bool `json:"vacationUpdates"`
	WeeklyDigest      *bool `json:"weeklyDigest"`
	TeamNotifications *bool `json:"teamNotifications"`
}

// ============================================
// User Management Requests (Admin)
// ============================================

// CreateUserRequest represents the user creation request body
type CreateUserRequest struct {
	Email           string `json:"email" binding:"required,email,browser_email"`
	Password        string `json:"password" binding:"required,min=8,max=72,excludesall=\r\n"`
	Name            string `json:"name" binding:"required,min=1,max=100"`
	Role            string `json:"role" binding:"required,oneof=admin employee"`
	VacationBalance *int   `json:"vacationBalance" binding:"omitempty,min=0,max=365"`
	StartDate       string `json:"startDate,omitempty" binding:"omitempty,datetime=2006-01-02"`
}

// UpdateUserRequest represents the user update request body
type UpdateUserRequest struct {
	Email           string `json:"email,omitempty" binding:"omitempty,email,browser_email"`
	Name            string `json:"name,omitempty" binding:"omitempty,max=100"`
	Role            string `json:"role,omitempty" binding:"omitempty,oneof=admin employee"`
	VacationBalance *int   `json:"vacationBalance,omitempty" binding:"omitempty,min=0,max=365"`
	// ExpectedBalance works as in UpdateVacationBalanceRequest
	ExpectedBalance *int `json:"expectedBalance,omitempty" binding:"excluded_without=VacationBalance"`
	// An empty StartDate removes the date
	StartDate *string `json:"startDate,omitempty" binding:"omitempty,len=0|datetime=2006-01-02"`
}

// SetPasswordRequest is the new password an admin gives to somebody who forgot theirs
type SetPasswordRequest struct {
	Password string `json:"password" binding:"required,min=8,max=72,excludesall=\r\n"`
}

// UpdateVacationBalanceRequest represents the balance update request.
// The balance is a pointer because "required" rejects a plain int that is 0.
type UpdateVacationBalanceRequest struct {
	VacationBalance *int `json:"vacationBalance" binding:"required,min=0,max=365"`
	// ExpectedBalance is the balance the new one is based on. If the user has another one by
	// now, the update is refused instead of taking back what happened in between.
	ExpectedBalance *int `json:"expectedBalance"`
}

// ResetBalancesRequest confirms the number of days that every employee will have
type ResetBalancesRequest struct {
	ExpectedDefault *int `json:"expectedDefault" binding:"required"`
}

// SendNewsletterRequest confirms which newsletter is sent: its frequency decides what it is about
type SendNewsletterRequest struct {
	ExpectedFrequency string `json:"expectedFrequency" binding:"required,oneof=weekly monthly"`
}

// ============================================
// Vacation Requests
// ============================================

// CreateVacationRequest represents the vacation request creation body
// Dates should be in DD/MM/YYYY format (EU format)
type CreateVacationRequest struct {
	StartDate string `json:"startDate" binding:"required"`
	EndDate   string `json:"endDate" binding:"required"`
	Reason    string `json:"reason,omitempty" binding:"max=200"`
}

// ReviewVacationRequest represents the approval/rejection request
type ReviewVacationRequest struct {
	Status string `json:"status" binding:"required,oneof=approved rejected"`
	Reason string `json:"reason,omitempty" binding:"max=200"`
}

// ============================================
// Settings Requests (Admin)
// ============================================

// UpdateSettingsRequest represents the settings update request
type UpdateSettingsRequest struct {
	WeekendPolicy       *WeekendPolicyRequest    `json:"weekendPolicy,omitempty"`
	Newsletter          *NewsletterConfigRequest `json:"newsletter,omitempty"`
	DefaultVacationDays *int                     `json:"defaultVacationDays,omitempty" binding:"omitempty,min=0,max=365"`
	VacationResetMonth  *int                     `json:"vacationResetMonth,omitempty" binding:"omitempty,min=1,max=12"`
}

// WeekendPolicyRequest represents weekend policy settings
type WeekendPolicyRequest struct {
	ExcludeWeekends *bool  `json:"excludeWeekends,omitempty"`
	ExcludedDays    *[]int `json:"excludedDays,omitempty" binding:"omitempty,max=6,unique,dive,min=0,max=6"`
}

// NewsletterConfigRequest represents newsletter settings
type NewsletterConfigRequest struct {
	Enabled    *bool   `json:"enabled,omitempty"`
	Frequency  *string `json:"frequency,omitempty" binding:"omitempty,oneof=weekly monthly"`
	DayOfMonth *int    `json:"dayOfMonth,omitempty" binding:"omitempty,min=1,max=28"`
}

// ============================================
// Email Example Requests (Admin)
// ============================================

// ExampleEmailRequest names the email to preview or to send as a test
type ExampleEmailRequest struct {
	Template string `json:"template" binding:"required,oneof=welcome password_reset request_submitted request_approved request_rejected admin_notification newsletter"`
}
