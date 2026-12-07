package config

import (
	"strings"
	"testing"
	"time"
)

func TestValidateMinIOEndpointRequiresS3HostAndPort(t *testing.T) {
	tests := []struct {
		name        string
		endpoint    string
		wantErrText string
	}{
		{name: "valid endpoint", endpoint: "localhost:9000"},
		{name: "URL is not an endpoint", endpoint: "http://localhost:9000/", wantErrText: "host:port"},
		{name: "port is required", endpoint: "localhost", wantErrText: "host:port"},
		{name: "port must be valid", endpoint: "localhost:70000", wantErrText: "valid port"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := Config{
				AppEnv: "test", Port: 8080, RequestTimeout: time.Second,
				JWTAccessTTL: 15 * time.Minute, RefreshTokenTTL: 30 * 24 * time.Hour, OTPTTL: time.Minute,
				Database:           DBConfig{URL: "postgres://localhost/test"},
				MinIOEndpoint:      test.endpoint,
				MinIOBucket:        "skillswap",
				MinIOPublicBaseURL: "http://localhost:9000/skillswap",
				MaxImageSizeBytes:  1024,
			}

			err := cfg.Validate()
			if test.wantErrText == "" {
				if err != nil {
					t.Fatalf("Validate() error = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.wantErrText) {
				t.Fatalf("Validate() error = %v, want error containing %q", err, test.wantErrText)
			}
		})
	}
}

func TestValidateResendFromAddressWhenAPIKeyIsConfigured(t *testing.T) {
	cfg := Config{
		AppEnv: "test", Port: 8080, RequestTimeout: time.Second,
		JWTAccessTTL: 15 * time.Minute, RefreshTokenTTL: 30 * 24 * time.Hour, OTPTTL: time.Minute,
		Database:           DBConfig{URL: "postgres://localhost/test"},
		MinIOEndpoint:      "localhost:9000",
		MinIOBucket:        "skillswap",
		MinIOPublicBaseURL: "http://localhost:9000/skillswap",
		MaxImageSizeBytes:  1024,
		ResendAPIKey:       "configured",
		ResendFromEmail:    "SkillSwap",
	}

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "RESEND_FROM_EMAIL") {
		t.Fatalf("Validate() error = %v, want invalid RESEND_FROM_EMAIL error", err)
	}

	cfg.ResendFromEmail = "SkillSwap <no-reply@example.com>"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() with valid sender address error = %v, want nil", err)
	}
}

func TestValidateRequiresMinimumAccessTokenLifetime(t *testing.T) {
	cfg := Config{
		AppEnv: "test", Port: 8080, RequestTimeout: time.Second,
		JWTAccessTTL: 14 * time.Minute, RefreshTokenTTL: 30 * 24 * time.Hour, OTPTTL: time.Minute,
		Database:           DBConfig{URL: "postgres://localhost/test"},
		MinIOEndpoint:      "localhost:9000",
		MinIOBucket:        "skillswap",
		MinIOPublicBaseURL: "http://localhost:9000/skillswap",
		MaxImageSizeBytes:  1024,
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "at least 15 minutes") {
		t.Fatalf("Validate() error = %v, want minimum access-token TTL error", err)
	}

	cfg.JWTAccessTTL = 15 * time.Minute
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() with 15-minute TTL error = %v, want nil", err)
	}
}

func TestValidateRequiresMinimumRefreshTokenLifetime(t *testing.T) {
	cfg := Config{
		AppEnv: "test", Port: 8080, RequestTimeout: time.Second,
		JWTAccessTTL: 15 * time.Minute, RefreshTokenTTL: 29 * 24 * time.Hour, OTPTTL: time.Minute,
		Database:           DBConfig{URL: "postgres://localhost/test"},
		MinIOEndpoint:      "localhost:9000",
		MinIOBucket:        "skillswap",
		MinIOPublicBaseURL: "http://localhost:9000/skillswap",
		MaxImageSizeBytes:  1024,
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "at least 30 days") {
		t.Fatalf("Validate() error = %v, want minimum refresh-token TTL error", err)
	}

	cfg.RefreshTokenTTL = 30 * 24 * time.Hour
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() with 30-day refresh TTL error = %v, want nil", err)
	}
}
