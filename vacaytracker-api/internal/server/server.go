// Package server puts the application together: its services, its routes and what runs in the
// background.
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/handler"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/service"
)

// Server is the whole application on top of a migrated database
type Server struct {
	http      *http.Server
	scheduler *service.Scheduler
}

// New creates the application. The first start creates the initial admin.
func New(ctx context.Context, cfg *config.Config, db *sqlite.DB) (*Server, error) {
	userRepo := sqlite.NewUserRepository(db)
	vacationRepo := sqlite.NewVacationRepository(db)
	settingsRepo := sqlite.NewSettingsRepository(db)

	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	vacationService := service.NewVacationService(vacationRepo, db)
	settingsService := service.NewSettingsService(settingsRepo, db)
	userService := service.NewUserService(userRepo, db, authService)
	emailService := service.NewEmailService(cfg)
	newsletterService := service.NewNewsletterService(cfg, userRepo, vacationRepo, settingsRepo, emailService)

	if err := authService.CreateInitialAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword, cfg.AdminName); err != nil {
		return nil, fmt.Errorf("failed to create the initial admin: %w", err)
	}

	router, err := newRouter(cfg, authService, handlers{
		health:   handler.NewHealthHandler(),
		auth:     handler.NewAuthHandler(authService),
		vacation: handler.NewVacationHandler(vacationService, userRepo, emailService),
		admin:    handler.NewAdminHandler(cfg, userService, userRepo, vacationService, settingsService, emailService, newsletterService),
		settings: handler.NewSettingsHandler(settingsRepo),
	})
	if err != nil {
		return nil, err
	}

	return &Server{
		http: &http.Server{
			Addr:         ":" + cfg.Port,
			Handler:      router,
			ReadTimeout:  10 * time.Second,
			WriteTimeout: 10 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
		scheduler: service.NewScheduler(newsletterService, settingsRepo),
	}, nil
}

// Handler answers the requests
func (s *Server) Handler() http.Handler {
	return s.http.Handler
}

// Run serves until the context is cancelled and then finishes what has begun
func (s *Server) Run(ctx context.Context) error {
	s.scheduler.Start()
	defer s.scheduler.Stop()

	failed := make(chan error, 1)
	go func() {
		log.Printf("VacayTracker API listens on port %s", s.http.Addr[1:])
		failed <- s.http.ListenAndServe()
	}()

	select {
	case err := <-failed:
		return fmt.Errorf("failed to serve: %w", err)
	case <-ctx.Done():
	}

	log.Println("Shutting down...")
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.http.Shutdown(timeout); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("requests were cut off: %w", err)
	}
	return nil
}
