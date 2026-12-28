// Package server puts the application together: its services, its routes and what runs in the
// background.
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/handler"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/service"
)

// How long a shutdown waits for what has begun. Whoever stops the program has to give it more than
// both together (stop_grace_period in docker-compose.prod.yml).
const (
	requestShutdownTimeout = 5 * time.Second
	emailShutdownTimeout   = 15 * time.Second
)

// Server is the whole application on top of a migrated database
type Server struct {
	http       *http.Server
	newsletter *service.NewsletterService
	emails     *service.EmailService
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

	if err := authService.CreateInitialAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword, cfg.AdminName); err != nil {
		return nil, fmt.Errorf("failed to create the initial admin: %w", err)
	}

	emailService := service.NewEmailService(cfg, userRepo)
	newsletterService := service.NewNewsletterService(userRepo, vacationRepo, settingsRepo, emailService)

	router, err := newRouter(cfg, authService, handlers{
		health:   handler.NewHealthHandler(),
		auth:     handler.NewAuthHandler(authService),
		vacation: handler.NewVacationHandler(vacationService, emailService),
		admin:    handler.NewAdminHandler(userService, vacationService, settingsService, emailService, newsletterService),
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
		newsletter: newsletterService,
		emails:     emailService,
	}, nil
}

// Handler answers the requests
func (s *Server) Handler() http.Handler {
	return s.http.Handler
}

// Run serves until the context is cancelled and then finishes what has begun
func (s *Server) Run(ctx context.Context) error {
	var schedule sync.WaitGroup
	scheduled, stopSchedule := context.WithCancel(context.Background())
	defer stopSchedule()
	schedule.Go(func() { s.newsletter.RunSchedule(scheduled) })

	err := s.serve(ctx)

	// The emails come last, because requests and the newsletter add to them
	stopSchedule()
	schedule.Wait()
	limited, cancel := context.WithTimeout(context.Background(), emailShutdownTimeout)
	defer cancel()
	s.emails.Close(limited)
	return err
}

// serve answers requests until the context is cancelled, and then those that have begun
func (s *Server) serve(ctx context.Context) error {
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
	limited, cancel := context.WithTimeout(context.Background(), requestShutdownTimeout)
	defer cancel()
	if err := s.http.Shutdown(limited); err != nil {
		return fmt.Errorf("requests were cut off: %w", errors.Join(err, s.http.Close()))
	}
	return nil
}
