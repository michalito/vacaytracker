package config

import (
	"os"
	"slices"
	"testing"
)

func TestGetEnv(t *testing.T) {
	// Test with existing env var
	os.Setenv("TEST_VAR", "test_value")
	defer os.Unsetenv("TEST_VAR")

	if got := getEnv("TEST_VAR", "default"); got != "test_value" {
		t.Errorf("getEnv() = %v, want %v", got, "test_value")
	}

	// Test with non-existing env var
	if got := getEnv("NON_EXISTING_VAR", "default"); got != "default" {
		t.Errorf("getEnv() = %v, want %v", got, "default")
	}
}

func TestGetEnvList(t *testing.T) {
	tests := []struct {
		value string
		want  []string
	}{
		{"", nil},
		{" , ", nil},
		{"127.0.0.1", []string{"127.0.0.1"}},
		{"127.0.0.1, 172.16.0.0/12,", []string{"127.0.0.1", "172.16.0.0/12"}},
	}

	for _, tt := range tests {
		t.Setenv("TEST_LIST", tt.value)

		if got := getEnvList("TEST_LIST"); !slices.Equal(got, tt.want) {
			t.Errorf("getEnvList() with %q = %q, want %q", tt.value, got, tt.want)
		}
	}
}

func TestIsProduction(t *testing.T) {
	for env, want := range map[string]bool{"production": true, "development": false, "": false} {
		cfg := &Config{Env: env}
		if got := cfg.IsProduction(); got != want {
			t.Errorf("IsProduction() with ENV=%q = %v, want %v", env, got, want)
		}
	}
}

func TestEmailEnabled(t *testing.T) {
	// Both set - should be enabled
	cfg := &Config{
		ResendAPIKey:     "re_test_key",
		EmailFromAddress: "test@example.com",
	}
	if !cfg.EmailEnabled() {
		t.Error("EmailEnabled() should return true when both API key and from address are set")
	}

	// Only API key set - should be disabled
	cfg = &Config{
		ResendAPIKey:     "re_test_key",
		EmailFromAddress: "",
	}
	if cfg.EmailEnabled() {
		t.Error("EmailEnabled() should return false when from address is empty")
	}

	// Only from address set - should be disabled
	cfg = &Config{
		ResendAPIKey:     "",
		EmailFromAddress: "test@example.com",
	}
	if cfg.EmailEnabled() {
		t.Error("EmailEnabled() should return false when API key is empty")
	}

	// Neither set - should be disabled
	cfg = &Config{
		ResendAPIKey:     "",
		EmailFromAddress: "",
	}
	if cfg.EmailEnabled() {
		t.Error("EmailEnabled() should return false when both are empty")
	}
}
