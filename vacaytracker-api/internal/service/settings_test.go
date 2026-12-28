package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/testutil"
)

func ptr[T any](v T) *T { return &v }

func newTestSettingsService(t *testing.T) *SettingsService {
	t.Helper()
	db := testutil.SetupTestDB(t)
	return NewSettingsService(sqlite.NewSettingsRepository(db), db)
}

func TestSettingsUpdate(t *testing.T) {
	ctx := context.Background()
	s := newTestSettingsService(t)

	updated, err := s.Update(ctx, dto.UpdateSettingsRequest{
		WeekendPolicy:       &dto.WeekendPolicyRequest{ExcludeWeekends: ptr(true), ExcludedDays: &[]int{5}},
		Newsletter:          &dto.NewsletterConfigRequest{Enabled: ptr(true), Frequency: ptr("weekly"), DayOfMonth: ptr(15)},
		DefaultVacationDays: ptr(0),
		VacationResetMonth:  ptr(4),
	})

	require.NoError(t, err)
	assert.True(t, updated.WeekendPolicy.ExcludeWeekends)
	assert.Equal(t, []int{5}, updated.WeekendPolicy.ExcludedDays)
	assert.True(t, updated.Newsletter.Enabled)
	assert.Equal(t, "weekly", updated.Newsletter.Frequency)
	assert.Equal(t, 15, updated.Newsletter.DayOfMonth)
	assert.Equal(t, 0, updated.DefaultVacationDays)
	assert.Equal(t, 4, updated.VacationResetMonth)

	stored, err := s.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, stored, updated, "returns the settings as stored")
}

func TestSettingsUpdate_KeepsAbsentFields(t *testing.T) {
	ctx := context.Background()
	s := newTestSettingsService(t)
	want, err := s.Get(ctx)
	require.NoError(t, err)

	updated, err := s.Update(ctx, dto.UpdateSettingsRequest{
		WeekendPolicy: &dto.WeekendPolicyRequest{ExcludeWeekends: ptr(false)},
		Newsletter:    &dto.NewsletterConfigRequest{DayOfMonth: ptr(20)},
	})

	require.NoError(t, err)
	want.WeekendPolicy.ExcludeWeekends = false
	want.Newsletter.DayOfMonth = 20
	want.UpdatedAt = updated.UpdatedAt
	assert.Equal(t, want, updated)
}

// Two admins who change different settings at the same time must not undo each other
func TestSettingsUpdate_ConcurrentChangesBothSurvive(t *testing.T) {
	ctx := context.Background()
	s := newTestSettingsService(t)

	for round := range raceRounds {
		days, month := 20+round%10, 1+round%12

		_, failures := splitErrors(race(
			func() error {
				_, err := s.Update(ctx, dto.UpdateSettingsRequest{DefaultVacationDays: &days})
				return err
			},
			func() error {
				_, err := s.Update(ctx, dto.UpdateSettingsRequest{VacationResetMonth: &month})
				return err
			},
		))

		require.Empty(t, failures)
		settings, err := s.Get(ctx)
		require.NoError(t, err)
		require.Equal(t, days, settings.DefaultVacationDays)
		require.Equal(t, month, settings.VacationResetMonth)
	}
}
