package config

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all application configuration
type Config struct {
	// Server
	Port   string
	Env    string
	AppURL string

	// Addresses or CIDR ranges of the reverse proxies whose X-Forwarded-For header is believed.
	// Anyone can send that header, so by default nobody's is.
	TrustedProxies []string

	// Database
	DBPath string

	// Authentication
	JWTSecret     string
	AdminPassword string
	AdminEmail    string
	AdminName     string

	// Email (Resend)
	ResendAPIKey     string
	ResendBaseURL    string
	EmailFromAddress string
	EmailFromName    string
}

// Load reads the configuration from environment variables, and from a .env file in the working
// directory if there is one. It ends the program if a required setting is missing.
func Load() *Config {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalf("Failed to read .env: %v", err)
	}

	cfg := &Config{
		// Server defaults
		Port:   getEnv("PORT", "3000"),
		Env:    getEnv("ENV", "development"),
		AppURL: strings.TrimSuffix(getEnv("APP_URL", "http://localhost:5173"), "/"),

		TrustedProxies: getEnvList("TRUSTED_PROXIES"),

		// Database defaults
		DBPath: getEnv("DB_PATH", "./data/vacaytracker.db"),

		// Authentication (required)
		JWTSecret:     mustGetEnv("JWT_SECRET"),
		AdminPassword: mustGetEnv("ADMIN_PASSWORD"),
		AdminEmail:    getEnv("ADMIN_EMAIL", "admin@company.com"),
		AdminName:     getEnv("ADMIN_NAME", "Captain Admin"),

		// Email (optional)
		ResendAPIKey:     getEnv("RESEND_API_KEY", ""),
		ResendBaseURL:    getEnv("RESEND_BASE_URL", "https://api.resend.com"),
		EmailFromAddress: getEnv("EMAIL_FROM_ADDRESS", ""),
		EmailFromName:    getEnv("EMAIL_FROM_NAME", "VacayTracker"),
	}

	// Validate JWT secret length
	if len(cfg.JWTSecret) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 characters long")
	}

	return cfg
}

// IsProduction returns true if running in production mode
func (c *Config) IsProduction() bool {
	return c.Env == "production"
}

// EmailEnabled returns true if email configuration is complete
func (c *Config) EmailEnabled() bool {
	return c.ResendAPIKey != "" && c.EmailFromAddress != ""
}

// getEnv retrieves an environment variable with a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvList retrieves a comma-separated environment variable, without empty entries
func getEnvList(key string) []string {
	var values []string
	for _, value := range strings.Split(os.Getenv(key), ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

// mustGetEnv retrieves a required environment variable
// It logs a fatal error if the variable is not set
func mustGetEnv(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("Required environment variable %s is not set", key)
	}
	return value
}
