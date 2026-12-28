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
	Email    string `json:"email" binding:"required,email,browser_email"`
	Password string `json:"password" binding:"required,min=8,max=72,excludesall=\r\n"`
	Name     string `json:"name" binding:"required,min=1,max=100"`
	Role     string `json:"role" binding:"required,oneof=admin employee"`
	// Without YearlyDays the user gets the company's default every vacation year
	YearlyDays *int `json:"yearlyDays" binding:"omitempty,min=0,max=365"`
	// DaysLeft is what is left of the current vacation year, for somebody who does not get all of the
	// yearly days in it. ExpectedFrom is the first day of the vacation year that is meant.
	DaysLeft     *int   `json:"daysLeft" binding:"omitempty,min=0,max=365"`
	ExpectedFrom string `json:"expectedFrom" binding:"required_with=DaysLeft,omitempty,datetime=2006-01-02"`
	StartDate    string `json:"startDate,omitempty" binding:"omitempty,datetime=2006-01-02"`
}

// UpdateUserRequest represents the user update request body
type UpdateUserRequest struct {
	Email string `json:"email,omitempty" binding:"omitempty,email,browser_email"`
	Name  string `json:"name,omitempty" binding:"omitempty,max=100"`
	Role  string `json:"role,omitempty" binding:"omitempty,oneof=admin employee"`
	// YearlyDays is null for the company's default
	YearlyDays Nullable[int] `json:"yearlyDays" binding:"omitempty,min=0,max=365"`
	// An empty StartDate removes the date
	StartDate *string `json:"startDate,omitempty" binding:"omitempty,len=0|datetime=2006-01-02"`
}

// SetPasswordRequest is the new password an admin gives to somebody who forgot theirs
type SetPasswordRequest struct {
	Password string `json:"password" binding:"required,min=8,max=72,excludesall=\r\n"`
}

// SetDaysLeftRequest corrects how many days a user has left in the current vacation year.
// The number is a pointer because "required" rejects a plain int that is 0.
type SetDaysLeftRequest struct {
	DaysLeft *int `json:"daysLeft" binding:"required,min=0,max=365"`
	// The balance the new number is based on: the first day of its vacation year and the days left.
	// If it is another one by now, the correction is refused.
	ExpectedFrom     string `json:"expectedFrom" binding:"required,datetime=2006-01-02"`
	ExpectedDaysLeft *int   `json:"expectedDaysLeft" binding:"required"`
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
