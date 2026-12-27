package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/repository"
)

// selectRequests reads vacation requests with the requester's name and email, in the
// column order scanRequest expects
const selectRequests = `
	SELECT vr.id, vr.user_id, u.name, u.email, vr.start_date, vr.end_date, vr.total_days,
	       vr.reason, vr.status, vr.reviewed_by, vr.reviewed_at, vr.rejection_reason,
	       vr.created_at, vr.updated_at
	FROM vacation_requests vr
	JOIN users u ON vr.user_id = u.id
`

// VacationRepository handles vacation request database operations
type VacationRepository struct {
	db querier
}

// NewVacationRepository creates a new VacationRepository
func NewVacationRepository(db querier) *VacationRepository {
	return &VacationRepository{db: db}
}

// Create creates a new vacation request
func (r *VacationRepository) Create(ctx context.Context, req *domain.VacationRequest) error {
	query := `
		INSERT INTO vacation_requests (id, user_id, start_date, end_date, total_days, reason, status)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, query,
		req.ID,
		req.UserID,
		req.StartDate,
		req.EndDate,
		req.TotalDays,
		req.Reason,
		req.Status,
	)
	if err != nil {
		return fmt.Errorf("failed to create vacation request: %w", err)
	}
	return nil
}

// GetByID retrieves a vacation request by ID with user info
func (r *VacationRepository) GetByID(ctx context.Context, id string) (*domain.VacationRequest, error) {
	req, err := scanRequest(r.db.QueryRowContext(ctx, selectRequests+" WHERE vr.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return req, err
}

// ListByUser retrieves vacation requests for a specific user
func (r *VacationRepository) ListByUser(ctx context.Context, userID string, status *domain.VacationStatus, year *int) ([]*domain.VacationRequest, error) {
	query := selectRequests + " WHERE vr.user_id = ?"
	args := []any{userID}

	if status != nil {
		query += " AND vr.status = ?"
		args = append(args, *status)
	}

	if year != nil {
		query += " AND strftime('%Y', vr.start_date) = ?"
		args = append(args, fmt.Sprintf("%d", *year))
	}

	return r.queryRequests(ctx, query+" ORDER BY vr.created_at DESC", args...)
}

// ListPending retrieves all pending vacation requests
func (r *VacationRepository) ListPending(ctx context.Context) ([]*domain.VacationRequest, error) {
	return r.queryRequests(ctx, selectRequests+" WHERE vr.status = 'pending' ORDER BY vr.created_at ASC")
}

// ListTeam retrieves the approved vacations that touch the given month
func (r *VacationRepository) ListTeam(ctx context.Context, month, year int) ([]*domain.TeamVacation, error) {
	// Dates are compared as text, so day 31 is a valid upper bound for every month
	startOfMonth := fmt.Sprintf("%d-%02d-01", year, month)
	endOfMonth := fmt.Sprintf("%d-%02d-31", year, month)

	query := `
		SELECT vr.id, vr.user_id, u.name, vr.start_date, vr.end_date, vr.total_days
		FROM vacation_requests vr
		JOIN users u ON vr.user_id = u.id
		WHERE vr.status = 'approved' AND vr.start_date <= ? AND vr.end_date >= ?
		ORDER BY vr.start_date ASC
	`

	rows, err := r.db.QueryContext(ctx, query, endOfMonth, startOfMonth)
	if err != nil {
		return nil, fmt.Errorf("failed to list team vacations: %w", err)
	}
	defer rows.Close()

	var vacations []*domain.TeamVacation
	for rows.Next() {
		var v domain.TeamVacation
		if err := rows.Scan(&v.ID, &v.UserID, &v.UserName, &v.StartDate, &v.EndDate, &v.TotalDays); err != nil {
			return nil, fmt.Errorf("failed to scan team vacation: %w", err)
		}
		vacations = append(vacations, &v)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating team vacations: %w", err)
	}

	return vacations, nil
}

// Review records the decision on a pending request
func (r *VacationRepository) Review(ctx context.Context, id string, status domain.VacationStatus, reviewedBy string, rejectionReason *string) error {
	query := `
		UPDATE vacation_requests
		SET status = ?, reviewed_by = ?, reviewed_at = ?, rejection_reason = ?
		WHERE id = ? AND status = 'pending'
	`
	reviewedAt := time.Now().UTC().Format(time.RFC3339)
	result, err := r.db.ExecContext(ctx, query, status, reviewedBy, reviewedAt, rejectionReason, id)
	if err != nil {
		return fmt.Errorf("failed to review vacation request: %w", err)
	}
	return requireRow(result, repository.ErrNotPending)
}

// DeletePending deletes a pending vacation request
func (r *VacationRepository) DeletePending(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM vacation_requests WHERE id = ? AND status = 'pending'", id)
	if err != nil {
		return fmt.Errorf("failed to delete vacation request: %w", err)
	}
	return requireRow(result, repository.ErrNotPending)
}

// GetMonthlyStats returns aggregated statistics for vacation requests in a specific month
func (r *VacationRepository) GetMonthlyStats(ctx context.Context, year, month int) (*repository.MonthlyStats, error) {
	yearStr := fmt.Sprintf("%d", year)
	monthStr := fmt.Sprintf("%02d", month)

	query := `
		SELECT
			COUNT(*) as total,
			COALESCE(SUM(CASE WHEN status = 'approved' THEN 1 ELSE 0 END), 0) as approved,
			COALESCE(SUM(CASE WHEN status = 'rejected' THEN 1 ELSE 0 END), 0) as rejected,
			COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0) as pending,
			COALESCE(SUM(CASE WHEN status = 'approved' THEN total_days ELSE 0 END), 0) as days_used
		FROM vacation_requests
		WHERE strftime('%Y', created_at) = ? AND strftime('%m', created_at) = ?
	`

	var stats repository.MonthlyStats
	err := r.db.QueryRowContext(ctx, query, yearStr, monthStr).Scan(
		&stats.TotalSubmitted,
		&stats.TotalApproved,
		&stats.TotalRejected,
		&stats.TotalPending,
		&stats.TotalDaysUsed,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get monthly stats: %w", err)
	}

	return &stats, nil
}

// HasOverlap checks if a user has a request with one of the statuses that shares at least one
// day with the given range
func (r *VacationRepository) HasOverlap(ctx context.Context, userID, startDate, endDate string, statuses ...domain.VacationStatus) (bool, error) {
	args := []any{userID, endDate, startDate}
	for _, status := range statuses {
		args = append(args, string(status))
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(statuses)), ", ")
	query := `
		SELECT EXISTS (
			SELECT 1 FROM vacation_requests
			WHERE user_id = ? AND start_date <= ? AND end_date >= ?
			  AND status IN (` + placeholders + `)
		)
	`
	var overlaps bool
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&overlaps); err != nil {
		return false, fmt.Errorf("failed to check for overlapping requests: %w", err)
	}
	return overlaps, nil
}

// scanRequest scans one row of selectRequests
func scanRequest(row scanner) (*domain.VacationRequest, error) {
	var req domain.VacationRequest
	var reviewedAt sql.Null[timestamp]
	var createdAt, updatedAt timestamp

	err := row.Scan(
		&req.ID,
		&req.UserID,
		&req.UserName,
		&req.UserEmail,
		&req.StartDate,
		&req.EndDate,
		&req.TotalDays,
		&req.Reason,
		&req.Status,
		&req.ReviewedBy,
		&reviewedAt,
		&req.RejectionReason,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to scan vacation request: %w", err)
	}

	if reviewedAt.Valid {
		req.ReviewedAt = &reviewedAt.V.Time
	}
	req.CreatedAt = createdAt.Time
	req.UpdatedAt = updatedAt.Time

	return &req, nil
}

// queryRequests executes a query and returns multiple VacationRequests
func (r *VacationRepository) queryRequests(ctx context.Context, query string, args ...any) ([]*domain.VacationRequest, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query vacation requests: %w", err)
	}
	defer rows.Close()

	var requests []*domain.VacationRequest
	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, req)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating vacation requests: %w", err)
	}

	return requests, nil
}
