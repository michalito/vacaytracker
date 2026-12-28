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
	SELECT vr.id, vr.user_id, u.name, u.email, vr.start_date, vr.end_date,
	       (SELECT group_concat(day, ' ' ORDER BY day) FROM vacation_days WHERE request_id = vr.id),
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

// Create creates a new vacation request and stores the days it takes
func (r *VacationRepository) Create(ctx context.Context, req *domain.VacationRequest) error {
	query := `
		INSERT INTO vacation_requests (id, user_id, start_date, end_date, reason, status)
		VALUES (?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, query,
		req.ID,
		req.UserID,
		req.StartDate,
		req.EndDate,
		req.Reason,
		req.Status,
	)
	if err != nil {
		return fmt.Errorf("failed to create vacation request: %w", err)
	}

	for _, day := range req.Days {
		_, err := r.db.ExecContext(ctx, "INSERT INTO vacation_days (request_id, day) VALUES (?, ?)",
			req.ID, day.Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("failed to store a day of a vacation request: %w", err)
		}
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

// ListTeam retrieves the approved vacations that touch the given range
func (r *VacationRepository) ListTeam(ctx context.Context, from, to string) ([]*domain.TeamVacation, error) {
	query := `
		SELECT vr.id, vr.user_id, u.name, vr.start_date, vr.end_date,
		       (SELECT COUNT(*) FROM vacation_days WHERE request_id = vr.id)
		FROM vacation_requests vr
		JOIN users u ON vr.user_id = u.id
		WHERE vr.status = 'approved' AND vr.start_date <= ? AND vr.end_date >= ?
		ORDER BY vr.start_date ASC, u.name ASC, vr.id ASC
	`

	rows, err := r.db.QueryContext(ctx, query, to, from)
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

// GetStats counts the requests that were submitted from one time until just before another
func (r *VacationRepository) GetStats(ctx context.Context, from, until time.Time) (*repository.RequestStats, error) {
	query := `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status = 'approved'),
			COUNT(*) FILTER (WHERE status = 'rejected'),
			COUNT(*) FILTER (WHERE status = 'pending'),
			COALESCE(SUM((SELECT COUNT(*) FROM vacation_days WHERE request_id = vacation_requests.id)) FILTER (WHERE status = 'approved'), 0)
		FROM vacation_requests
		WHERE created_at >= ? AND created_at < ?
	`

	var stats repository.RequestStats
	err := r.db.QueryRowContext(ctx, query,
		from.UTC().Format(time.DateTime),
		until.UTC().Format(time.DateTime),
	).Scan(
		&stats.TotalSubmitted,
		&stats.TotalApproved,
		&stats.TotalRejected,
		&stats.TotalPending,
		&stats.DaysApproved,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to count the requests of a period: %w", err)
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
	var days sql.NullString
	var reviewedAt sql.Null[timestamp]
	var createdAt, updatedAt timestamp

	err := row.Scan(
		&req.ID,
		&req.UserID,
		&req.UserName,
		&req.UserEmail,
		&req.StartDate,
		&req.EndDate,
		&days,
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

	for _, text := range strings.Fields(days.String) {
		day, err := time.Parse(time.DateOnly, text)
		if err != nil {
			return nil, fmt.Errorf("failed to read a day of a vacation request: %w", err)
		}
		req.Days = append(req.Days, day)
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
