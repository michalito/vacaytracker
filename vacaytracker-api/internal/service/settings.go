package service

import (
	"context"

	"vacaytracker-api/internal/domain"
	"vacaytracker-api/internal/dto"
	"vacaytracker-api/internal/repository"
)

// SettingsService manages the application settings
type SettingsService struct {
	settingsRepo repository.SettingsRepository // reads only; writes go through transactor
	transactor   repository.Transactor
}

// NewSettingsService creates a new SettingsService
func NewSettingsService(settingsRepo repository.SettingsRepository, transactor repository.Transactor) *SettingsService {
	return &SettingsService{
		settingsRepo: settingsRepo,
		transactor:   transactor,
	}
}

// Get retrieves the settings
func (s *SettingsService) Get(ctx context.Context) (*domain.Settings, error) {
	return s.settingsRepo.Get(ctx)
}

// Update changes the settings that are present in the request
func (s *SettingsService) Update(ctx context.Context, req dto.UpdateSettingsRequest) (*domain.Settings, error) {
	return withinTx(ctx, s.transactor, func(tx repository.Repositories) (*domain.Settings, error) {
		return updateSettings(ctx, tx, req)
	})
}

func updateSettings(ctx context.Context, tx repository.Repositories, req dto.UpdateSettingsRequest) (*domain.Settings, error) {
	settings, err := tx.Settings.Get(ctx)
	if err != nil {
		return nil, err
	}

	if policy := req.WeekendPolicy; policy != nil {
		setIfPresent(&settings.WeekendPolicy.ExcludeWeekends, policy.ExcludeWeekends)
		setIfPresent(&settings.WeekendPolicy.ExcludedDays, policy.ExcludedDays)
	}
	if newsletter := req.Newsletter; newsletter != nil {
		setIfPresent(&settings.Newsletter.Enabled, newsletter.Enabled)
		setIfPresent(&settings.Newsletter.Frequency, newsletter.Frequency)
		setIfPresent(&settings.Newsletter.DayOfMonth, newsletter.DayOfMonth)
	}
	setIfPresent(&settings.DefaultVacationDays, req.DefaultVacationDays)
	setIfPresent(&settings.VacationResetMonth, req.VacationResetMonth)

	if err := tx.Settings.Update(ctx, settings); err != nil {
		return nil, err
	}

	return tx.Settings.Get(ctx)
}

// setIfPresent overwrites field unless value is absent from the request
func setIfPresent[T any](field *T, value *T) {
	if value != nil {
		*field = *value
	}
}
