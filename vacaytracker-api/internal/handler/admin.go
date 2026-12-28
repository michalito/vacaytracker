package handler

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/middleware"
	"vacaytracker-api/internal/service"
)

// AdminHandler handles admin management endpoints
type AdminHandler struct {
	userService       *service.UserService
	vacationService   *service.VacationService
	settingsService   *service.SettingsService
	emailService      *service.EmailService
	newsletterService *service.NewsletterService
}

// NewAdminHandler creates a new AdminHandler
func NewAdminHandler(
	userService *service.UserService,
	vacationService *service.VacationService,
	settingsService *service.SettingsService,
	emailService *service.EmailService,
	newsletterService *service.NewsletterService,
) *AdminHandler {
	return &AdminHandler{
		userService:       userService,
		vacationService:   vacationService,
		settingsService:   settingsService,
		emailService:      emailService,
		newsletterService: newsletterService,
	}
}

// ============================================
// User Management Endpoints
// ============================================

// ListUsers handles GET /api/admin/users
// Lists all users with optional filtering and pagination
func (h *AdminHandler) ListUsers(c *gin.Context) {
	// Parse query parameters
	var role *domain.Role
	if r := c.Query("role"); r != "" {
		if r != string(domain.RoleAdmin) && r != string(domain.RoleEmployee) {
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{
				Code:    dto.ErrValidation,
				Message: "Invalid role. Must be admin or employee",
			})
			return
		}
		roleVal := domain.Role(r)
		role = &roleVal
	}

	search := c.Query("search")

	page := 1
	if p := c.Query("page"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 {
			page = parsed
		}
	}

	limit := 20
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	result, err := h.userService.List(c.Request.Context(), role, search, page, limit)
	if err != nil {
		respondError(c, err)
		return
	}

	// Convert to response DTOs
	responses := make([]*dto.UserResponse, len(result.Users))
	for i, user := range result.Users {
		responses[i] = dto.ToUserResponse(user)
	}

	totalPages := (result.Total + limit - 1) / limit

	c.JSON(http.StatusOK, dto.UserListResponse{
		Users: responses,
		Pagination: &dto.PaginationInfo{
			Page:       page,
			Limit:      limit,
			Total:      result.Total,
			TotalPages: totalPages,
		},
		TotalBalance: result.TotalBalance,
	})
}

// CreateUser handles POST /api/admin/users
// Creates a new user
func (h *AdminHandler) CreateUser(c *gin.Context) {
	var req dto.CreateUserRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	user, err := h.userService.Create(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}

	h.emailService.UserCreated(user, req.Password)

	c.JSON(http.StatusCreated, dto.ToUserResponse(user))
}

// GetUser handles GET /api/admin/users/:id
// Gets a user by ID
func (h *AdminHandler) GetUser(c *gin.Context) {
	userID := c.Param("id")

	user, err := h.userService.GetByID(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToUserResponse(user))
}

// UpdateUser handles PUT /api/admin/users/:id
// Updates a user
func (h *AdminHandler) UpdateUser(c *gin.Context) {
	userID := c.Param("id")
	currentUserID := middleware.GetUserID(c)

	var req dto.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	user, err := h.userService.Update(c.Request.Context(), userID, req, currentUserID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToUserResponse(user))
}

// SetPassword handles PUT /api/admin/users/:id/password
// Gives another user a new password and ends their sessions
func (h *AdminHandler) SetPassword(c *gin.Context) {
	var req dto.SetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	user, err := h.userService.SetPassword(c.Request.Context(), c.Param("id"), req.Password, middleware.GetUserID(c))
	if err != nil {
		respondError(c, err)
		return
	}

	h.emailService.PasswordReset(user, req.Password)

	c.JSON(http.StatusOK, dto.MessageResponse{
		Message: "Password changed successfully",
	})
}

// DeleteUser handles DELETE /api/admin/users/:id
// Deletes a user
func (h *AdminHandler) DeleteUser(c *gin.Context) {
	userID := c.Param("id")
	currentUserID := middleware.GetUserID(c)

	err := h.userService.Delete(c.Request.Context(), userID, currentUserID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.MessageResponse{
		Message: "User deleted successfully",
	})
}

// UpdateBalance handles PUT /api/admin/users/:id/balance
// Updates a user's vacation balance
func (h *AdminHandler) UpdateBalance(c *gin.Context) {
	userID := c.Param("id")

	var req dto.UpdateVacationBalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	user, err := h.userService.UpdateBalance(c.Request.Context(), userID, *req.VacationBalance, req.ExpectedBalance)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToUserResponse(user))
}

// ============================================
// Vacation Management Endpoints
// ============================================

// ListPending handles GET /api/admin/vacation/pending
// Lists all pending vacation requests
func (h *AdminHandler) ListPending(c *gin.Context) {
	requests, err := h.vacationService.ListPending(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}

	// Convert to response DTOs
	responses := make([]*dto.VacationRequestResponse, len(requests))
	for i, req := range requests {
		responses[i] = dto.ToVacationRequestResponse(req)
	}

	c.JSON(http.StatusOK, dto.VacationListResponse{
		Requests: responses,
		Total:    len(responses),
	})
}

// Review handles PUT /api/admin/vacation/:id/review
// Approves or rejects a vacation request
func (h *AdminHandler) Review(c *gin.Context) {
	requestID := c.Param("id")
	adminID := middleware.GetUserID(c)

	var req dto.ReviewVacationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	var vacation *domain.VacationRequest
	var err error

	switch domain.VacationStatus(req.Status) {
	case domain.StatusApproved:
		vacation, err = h.vacationService.Approve(c.Request.Context(), requestID, adminID)
	case domain.StatusRejected:
		var reason *string
		if req.Reason != "" {
			reason = &req.Reason
		}
		vacation, err = h.vacationService.Reject(c.Request.Context(), requestID, adminID, reason)
	default:
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Code:    dto.ErrValidation,
			Message: "Status must be 'approved' or 'rejected'",
		})
		return
	}

	if err != nil {
		respondError(c, err)
		return
	}

	h.emailService.RequestReviewed(c.Request.Context(), vacation)

	c.JSON(http.StatusOK, dto.ToVacationRequestResponse(vacation))
}

// ============================================
// Balance Reset Endpoint
// ============================================

// ResetBalances handles POST /api/admin/users/reset-balances
// Resets all employee vacation balances to the default value from settings
func (h *AdminHandler) ResetBalances(c *gin.Context) {
	var req dto.ResetBalancesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	balance := *req.ExpectedDefault
	count, err := h.userService.ResetAllBalances(c.Request.Context(), balance)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ResetBalancesResponse{
		Success:      true,
		UsersUpdated: count,
		NewBalance:   balance,
		Message:      fmt.Sprintf("Reset vacation balance to %d days for %d employees", balance, count),
	})
}

// ============================================
// Settings Endpoints
// ============================================

// GetSettings handles GET /api/admin/settings
// Gets application settings
func (h *AdminHandler) GetSettings(c *gin.Context) {
	settings, err := h.settingsService.Get(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToSettingsResponse(settings))
}

// UpdateSettings handles PUT /api/admin/settings
// Updates application settings
func (h *AdminHandler) UpdateSettings(c *gin.Context) {
	var req dto.UpdateSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	settings, err := h.settingsService.Update(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToSettingsResponse(settings))
}

// ============================================
// Newsletter Endpoints
// ============================================

// SendNewsletter handles POST /api/admin/newsletter/send
// Sends the newsletter to everyone who subscribed to it
func (h *AdminHandler) SendNewsletter(c *gin.Context) {
	var req dto.SendNewsletterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	count, err := h.newsletterService.Send(c.Request.Context(), req.ExpectedFrequency)
	if err != nil {
		respondError(c, err)
		return
	}

	message := fmt.Sprintf("The newsletter is on its way to %d recipients", count)
	switch count {
	case 0:
		message = "Nobody has subscribed to the newsletter"
	case 1:
		message = "The newsletter is on its way to 1 recipient"
	}
	c.JSON(http.StatusOK, dto.NewsletterSendResponse{
		Success:        true,
		RecipientCount: count,
		Message:        message,
	})
}

// PreviewNewsletter handles GET /api/admin/newsletter/preview
// Returns today's newsletter and who would get it, without sending it
func (h *AdminHandler) PreviewNewsletter(c *gin.Context) {
	preview, err := h.newsletterService.Preview(c.Request.Context(), middleware.GetUserID(c))
	if err != nil {
		respondError(c, err)
		return
	}

	addresses := make([]string, len(preview.Recipients))
	for i, recipient := range preview.Recipients {
		addresses[i] = recipient.Email
	}
	c.JSON(http.StatusOK, dto.NewsletterPreviewResponse{
		Frequency:      preview.Frequency,
		Subject:        preview.Content.Subject,
		HTMLBody:       preview.Content.HTML,
		TextBody:       preview.Content.Text,
		Recipients:     addresses,
		RecipientCount: len(addresses),
	})
}

// ============================================
// Email Test Endpoints
// ============================================

// SendTestEmail handles POST /api/admin/email/test
// Sends an example of an email to the admin who asks for it, and to nobody else
func (h *AdminHandler) SendTestEmail(c *gin.Context) {
	template, address, content, ok := h.exampleEmail(c)
	if !ok {
		return
	}
	if err := h.emailService.SendTest(c.Request.Context(), template, address, content); err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.TestEmailResponse{
		Success:  true,
		Template: template,
		SentTo:   address,
		Message:  "Test email sent to " + address,
	})
}

// PreviewEmail handles POST /api/admin/email/preview
// Returns an example of an email without sending it
func (h *AdminHandler) PreviewEmail(c *gin.Context) {
	template, _, content, ok := h.exampleEmail(c)
	if !ok {
		return
	}

	c.JSON(http.StatusOK, dto.EmailPreviewResponse{
		Template: template,
		Subject:  content.Subject,
		HTMLBody: content.HTML,
		TextBody: content.Text,
	})
}

// exampleEmail renders the email the request asks for as the current admin would get it, and returns
// that admin's address with it. If it cannot, it answers the request and returns false.
func (h *AdminHandler) exampleEmail(c *gin.Context) (template, address string, content *service.EmailContent, ok bool) {
	var req dto.ExampleEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondInvalidBody(c, err)
		return
	}

	ctx, adminID := c.Request.Context(), middleware.GetUserID(c)
	if req.Template == "newsletter" {
		preview, err := h.newsletterService.Preview(ctx, adminID)
		if err != nil {
			respondError(c, err)
			return
		}
		return req.Template, preview.Admin.Email, preview.Content, true
	}

	admin, err := h.userService.GetByID(ctx, adminID)
	if err == nil {
		content, err = h.emailService.Sample(req.Template, admin)
	}
	if err != nil {
		respondError(c, err)
		return
	}
	return req.Template, admin.Email, content, true
}
