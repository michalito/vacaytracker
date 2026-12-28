package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
)

// VacationService handles the life of a vacation request: created, then approved, rejected
// or cancelled. A pending request reserves its days, an approved one takes them.
//
// Business rule violations are returned as *dto.AppError. Any other error is unexpected.
type VacationService struct {
	vacationRepo repository.VacationRepository // reads only; writes go through transactor
	transactor   repository.Transactor
	now          func() time.Time
}

// NewVacationService creates a new VacationService
func NewVacationService(vacationRepo repository.VacationRepository, transactor repository.Transactor) *VacationService {
	return &VacationService{
		vacationRepo: vacationRepo,
		transactor:   transactor,
		now:          time.Now,
	}
}

// Create creates a new vacation request. Requests from admins are approved immediately.
func (s *VacationService) Create(ctx context.Context, userID string, req dto.CreateVacationRequest) (*domain.VacationRequest, error) {
	// Parse dates (DD/MM/YYYY -> time.Time)
	startDate, err := parseDDMMYYYY(req.StartDate)
	if err != nil {
		return nil, dto.ErrValidationError(fmt.Sprintf("invalid start date format: %v", err))
	}

	endDate, err := parseDDMMYYYY(req.EndDate)
	if err != nil {
		return nil, dto.ErrValidationError(fmt.Sprintf("invalid end date format: %v", err))
	}

	if endDate.Before(startDate) {
		return nil, dto.ErrInvalidDateRangeError()
	}

	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.VacationRequest, error) {
		return createRequest(ctx, tx, userID, startDate, endDate, req.Reason, calendarDate(s.now()))
	})
}

// Cancel deletes a user's own pending request
func (s *VacationService) Cancel(ctx context.Context, requestID, userID string) error {
	return s.transactor.WithinTx(ctx, func(tx repository.Repositories) error {
		return cancelRequest(ctx, tx, requestID, userID)
	})
}

// Approve approves a pending request
func (s *VacationService) Approve(ctx context.Context, requestID, adminID string) (*domain.VacationRequest, error) {
	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.VacationRequest, error) {
		return approveRequest(ctx, tx, requestID, adminID, calendarDate(s.now()))
	})
}

// Reject rejects a pending request
func (s *VacationService) Reject(ctx context.Context, requestID, adminID string, reason *string) (*domain.VacationRequest, error) {
	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.VacationRequest, error) {
		return rejectRequest(ctx, tx, requestID, adminID, reason)
	})
}

// GetByID retrieves a vacation request by ID
func (s *VacationService) GetByID(ctx context.Context, requestID string) (*domain.VacationRequest, error) {
	return requireRequest(ctx, s.vacationRepo, requestID)
}

// ListByUser retrieves a user's vacation requests, and the balances of this vacation year and the
// next. An approval changes both, so they are read in one transaction.
func (s *VacationService) ListByUser(ctx context.Context, userID string, status *domain.VacationStatus, year *int) (requests []*domain.VacationRequest, balances []domain.Balance, err error) {
	err = s.transactor.WithinTx(ctx, func(tx repository.Repositories) error {
		today := calendarDate(s.now())
		settings, err := tx.Settings.Get(ctx)
		if err != nil {
			return err
		}
		thisYear := settings.VacationYear(today)
		for _, vacationYear := range []domain.VacationYear{thisYear, thisYear.Next()} {
			user, err := requireBalance(ctx, tx, userID, vacationYear, today)
			if err != nil {
				return err
			}
			balances = append(balances, user.Balance)
		}
		requests, err = tx.Vacations.ListByUser(ctx, userID, status, year)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return requests, balances, nil
}

// ListPending retrieves all pending vacation requests (for admin)
func (s *VacationService) ListPending(ctx context.Context) ([]*domain.VacationRequest, error) {
	return s.vacationRepo.ListPending(ctx)
}

// ListTeam retrieves team vacations for a given month/year
func (s *VacationService) ListTeam(ctx context.Context, month, year int) ([]*domain.TeamVacation, error) {
	if month < 1 || month > 12 {
		return nil, dto.ErrValidationError("month must be between 1 and 12")
	}
	if year < 2000 || year > 2100 {
		return nil, dto.ErrValidationError("invalid year")
	}

	firstDay := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	lastDay := firstDay.AddDate(0, 1, -1)
	return s.vacationRepo.ListTeam(ctx, firstDay.Format(time.DateOnly), lastDay.Format(time.DateOnly))
}

// ============================================
// Transaction bodies
//
// These are functions rather than methods so that the transaction's repositories are the
// only ones they can reach (see repository.Transactor).
// ============================================

func createRequest(ctx context.Context, tx repository.Repositories, userID string, startDate, endDate time.Time, reason string, today time.Time) (*domain.VacationRequest, error) {
	if startDate.Before(today) {
		return nil, dto.ErrDateInPastError()
	}
	settings, err := tx.Settings.Get(ctx)
	if err != nil {
		return nil, err
	}

	// Later, the yearly days and the vacation year itself are too likely to be different ones
	if limit := settings.VacationYear(today).Next().Last; endDate.After(limit) {
		return nil, dto.ErrTooFarAheadError(limit)
	}
	days := businessDays(startDate, endDate, settings.WeekendPolicy)
	if len(days) == 0 {
		return nil, dto.ErrValidationError("selected dates result in zero vacation days")
	}

	user, err := requireUser(ctx, tx.Users, userID)
	if err != nil {
		return nil, err
	}

	request := &domain.VacationRequest{
		ID:        uuid.New().String(),
		UserID:    userID,
		StartDate: startDate.Format(time.DateOnly),
		EndDate:   endDate.Format(time.DateOnly),
		Days:      days,
		Status:    domain.StatusPending,
	}
	if user.IsAdmin() {
		request.Status = domain.StatusApproved
	}
	if reason != "" {
		request.Reason = &reason
	}

	overlaps, err := tx.Vacations.HasOverlap(ctx, userID, request.StartDate, request.EndDate,
		domain.StatusPending, domain.StatusApproved)
	if err != nil {
		return nil, err
	}
	if overlaps {
		return nil, dto.ErrOverlappingRequestError()
	}

	if err := requireDays(ctx, tx, settings, request, today, domain.Balance.Available); err != nil {
		return nil, err
	}

	if err := tx.Vacations.Create(ctx, request); err != nil {
		return nil, err
	}

	return requireRequest(ctx, tx.Vacations, request.ID)
}

func cancelRequest(ctx context.Context, tx repository.Repositories, requestID, userID string) error {
	request, err := requireRequest(ctx, tx.Vacations, requestID)
	if err != nil {
		return err
	}
	if request.UserID != userID {
		return dto.ErrForbiddenError("you can only cancel your own requests")
	}

	switch request.Status {
	case domain.StatusApproved:
		return dto.ErrCannotCancelApprovedError()
	case domain.StatusRejected:
		return dto.ErrCannotCancelRejectedError()
	}

	return tx.Vacations.DeletePending(ctx, requestID)
}

func approveRequest(ctx context.Context, tx repository.Repositories, requestID, adminID string, today time.Time) (*domain.VacationRequest, error) {
	request, err := requirePendingRequest(ctx, tx.Vacations, requestID)
	if err != nil {
		return nil, err
	}

	// New requests cannot overlap, but older versions let some through. Approving both would
	// count the shared days twice.
	overlaps, err := tx.Vacations.HasOverlap(ctx, request.UserID, request.StartDate, request.EndDate,
		domain.StatusApproved)
	if err != nil {
		return nil, err
	}
	if overlaps {
		return nil, dto.ErrOverlappingRequestError()
	}

	// The days were free when the request was created, but an admin may have reduced them since.
	// What is left counts here: the available days are already without those of this request.
	settings, err := tx.Settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	if err := requireDays(ctx, tx, settings, request, today, domain.Balance.Left); err != nil {
		return nil, err
	}

	if err := tx.Vacations.Review(ctx, requestID, domain.StatusApproved, adminID, nil); err != nil {
		return nil, err
	}

	return requireRequest(ctx, tx.Vacations, requestID)
}

func rejectRequest(ctx context.Context, tx repository.Repositories, requestID, adminID string, reason *string) (*domain.VacationRequest, error) {
	if _, err := requirePendingRequest(ctx, tx.Vacations, requestID); err != nil {
		return nil, err
	}
	if err := tx.Vacations.Review(ctx, requestID, domain.StatusRejected, adminID, reason); err != nil {
		return nil, err
	}

	return requireRequest(ctx, tx.Vacations, requestID)
}

// requireRequest loads a vacation request that must exist
func requireRequest(ctx context.Context, vacations repository.VacationRepository, id string) (*domain.VacationRequest, error) {
	request, err := vacations.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if request == nil {
		return nil, dto.ErrRequestNotFoundError()
	}
	return request, nil
}

// requirePendingRequest loads a vacation request that must exist and still await review
func requirePendingRequest(ctx context.Context, vacations repository.VacationRepository, id string) (*domain.VacationRequest, error) {
	request, err := requireRequest(ctx, vacations, id)
	if err != nil {
		return nil, err
	}
	if !request.IsPending() {
		return nil, dto.ErrRequestAlreadyProcessedError()
	}
	return request, nil
}

// ============================================
// Date helpers
// ============================================

// calendarDate returns the date t falls on in its own timezone, as UTC midnight: the form
// parseDDMMYYYY returns, so the two can be compared. With time.Now, "today" follows the
// server's timezone (the TZ environment variable).
func calendarDate(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// parseDDMMYYYY parses DD/MM/YYYY format to time.Time
func parseDDMMYYYY(dateStr string) (time.Time, error) {
	parts := strings.Split(dateStr, "/")
	if len(parts) != 3 {
		return time.Time{}, fmt.Errorf("invalid date format, expected DD/MM/YYYY")
	}

	// Validate parts
	if len(parts[0]) < 1 || len(parts[0]) > 2 {
		return time.Time{}, fmt.Errorf("invalid day")
	}
	if len(parts[1]) < 1 || len(parts[1]) > 2 {
		return time.Time{}, fmt.Errorf("invalid month")
	}
	if len(parts[2]) != 4 {
		return time.Time{}, fmt.Errorf("invalid year")
	}

	// Pad day and month with zeros if needed
	day := parts[0]
	if len(day) == 1 {
		day = "0" + day
	}
	month := parts[1]
	if len(month) == 1 {
		month = "0" + month
	}

	// Rearrange to YYYY-MM-DD
	isoDate := fmt.Sprintf("%s-%s-%s", parts[2], month, day)
	return time.Parse("2006-01-02", isoDate)
}

// businessDays returns the days from start to end that the weekend policy counts
func businessDays(start, end time.Time, policy domain.WeekendPolicy) []time.Time {
	var days []time.Time
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		if !policy.IsDayExcluded(day.Weekday()) {
			days = append(days, day)
		}
	}
	return days
}
