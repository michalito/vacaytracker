package server

import (
	"fmt"
	"log"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/handler"
	"vacaytracker-api/internal/middleware"
	"vacaytracker-api/internal/service"
)

type handlers struct {
	health   *handler.HealthHandler
	auth     *handler.AuthHandler
	vacation *handler.VacationHandler
	admin    *handler.AdminHandler
	settings *handler.SettingsHandler
}

func newRouter(cfg *config.Config, authService *service.AuthService, h handlers) (*gin.Engine, error) {
	router := gin.New()

	// Decides which address the login limit and the logs use for a client
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("invalid TRUSTED_PROXIES: %w", err)
	}
	if cfg.IsProduction() && len(cfg.TrustedProxies) == 0 {
		log.Println("TRUSTED_PROXIES is not set: behind a reverse proxy, all users share one login limit")
	}

	router.Use(
		// The container's health check asks every few seconds
		gin.LoggerWithConfig(gin.LoggerConfig{SkipPaths: []string{"/health"}}),
		middleware.RecoveryMiddleware(),
		middleware.SecurityHeaders(),
		middleware.SecurityLogging(),
	)
	if cfg.IsDevelopment() {
		router.Use(middleware.DefaultCORSMiddleware())
	} else {
		router.Use(middleware.CORSMiddleware([]string{cfg.AppURL}))
	}

	router.GET("/health", h.health.Check)
	router.POST("/api/auth/login", middleware.LoginRateLimiter().FailureMiddleware(), h.auth.Login)

	// Everything else is for signed-in users
	api := router.Group("/api", middleware.AuthMiddleware(authService, middleware.APIRateLimiter()))

	auth := api.Group("/auth")
	auth.GET("/me", h.auth.Me)
	auth.PUT("/password", h.auth.ChangePassword)
	auth.PUT("/email-preferences", h.auth.UpdateEmailPreferences)

	vacation := api.Group("/vacation")
	vacation.POST("/request", h.vacation.Create)
	vacation.GET("/requests", h.vacation.List)
	vacation.GET("/requests/:id", h.vacation.Get)
	vacation.DELETE("/requests/:id", h.vacation.Cancel)
	vacation.GET("/team", h.vacation.Team)

	// The part of the settings that everyone may read
	api.GET("/settings/public", h.settings.GetPublic)

	admin := api.Group("/admin", middleware.AdminMiddleware())

	admin.GET("/users", h.admin.ListUsers)
	admin.POST("/users", h.admin.CreateUser)
	admin.GET("/users/:id", h.admin.GetUser)
	admin.PUT("/users/:id", h.admin.UpdateUser)
	admin.DELETE("/users/:id", h.admin.DeleteUser)
	admin.PUT("/users/:id/balance", h.admin.UpdateBalance)
	admin.POST("/users/reset-balances", h.admin.ResetBalances)

	admin.GET("/vacation/pending", h.admin.ListPending)
	admin.PUT("/vacation/:id/review", h.admin.Review)

	admin.GET("/settings", h.admin.GetSettings)
	admin.PUT("/settings", h.admin.UpdateSettings)

	admin.POST("/newsletter/send", h.admin.SendNewsletter)
	admin.GET("/newsletter/preview", h.admin.PreviewNewsletter)

	admin.POST("/email/test", h.admin.SendTestEmail)
	admin.POST("/email/preview", h.admin.PreviewEmail)

	return router, nil
}
