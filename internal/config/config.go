package config

import (
	"fmt"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv              string        `env:"APP_ENV" envDefault:"production"`
	Port                int           `env:"PORT" envDefault:"8080"`
	Debug               bool          `env:"DEBUG" envDefault:"false"`
	RequestTimeout      time.Duration `env:"REQUEST_TIMEOUT" envDefault:"10s"`
	AllowedOrigins      []string      `env:"ALLOWED_ORIGINS" envSeparator:","`
	Database            DBConfig      `envPrefix:"DB_"`
	JWTAccessSecret     string        `env:"JWT_ACCESS_SECRET"`
	JWTAccessTTL        time.Duration `env:"JWT_ACCESS_TTL" envDefault:"15m"`
	JWTIssuer           string        `env:"JWT_ISSUER" envDefault:"skillswap-api"`
	RefreshTokenTTL     time.Duration `env:"REFRESH_TOKEN_TTL" envDefault:"720h"`
	OTPPepper           string        `env:"OTP_PEPPER"`
	OTPTTL              time.Duration `env:"OTP_TTL" envDefault:"10m"`
	ResendAPIKey        string        `env:"RESEND_API_KEY"`
	ResendFromEmail     string        `env:"RESEND_FROM_EMAIL" envDefault:"SkillSwap <no-reply@example.com>"`
	MinIOEndpoint       string        `env:"MINIO_ENDPOINT" envDefault:"localhost:9000"`
	MinIOAccessKey      string        `env:"MINIO_ACCESS_KEY" envDefault:"minioadmin"`
	MinIOSecretKey      string        `env:"MINIO_SECRET_KEY" envDefault:"minioadmin"`
	MinIOUseSSL         bool          `env:"MINIO_USE_SSL" envDefault:"false"`
	MinIOBucket         string        `env:"MINIO_BUCKET" envDefault:"skillswap"`
	MinIOPublicBaseURL  string        `env:"MINIO_PUBLIC_BASE_URL" envDefault:"http://localhost:9000/skillswap"`
	MaxImageSizeBytes   int64         `env:"MAX_IMAGE_SIZE_BYTES" envDefault:"5242880"`
	CronTimezone        string        `env:"CRON_TIMEZONE" envDefault:"Asia/Kathmandu"`
	CronNightlySchedule string        `env:"CRON_NIGHTLY_SCHEDULE" envDefault:"0 2 * * *"`
}

type DBConfig struct {
	Host string `env:"HOST" envDefault:"127.0.0.1"`
	Port int    `env:"PORT" envDefault:"5432"`
	URL  string `env:"URL,required"`
}

const minJWTAccessTTL = 15 * time.Minute
const minRefreshTokenTTL = 30 * 24 * time.Hour

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return nil, fmt.Errorf("parse configuration: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate configuration: %w", err)
	}
	return &cfg, nil
}

func (c Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("PORT must be between 1 and 65535")
	}
	if c.RequestTimeout <= 0 || c.JWTAccessTTL <= 0 || c.RefreshTokenTTL <= 0 || c.OTPTTL <= 0 {
		return fmt.Errorf("request, token, and OTP durations must be positive")
	}
	if c.JWTAccessTTL < minJWTAccessTTL {
		return fmt.Errorf("JWT_ACCESS_TTL must be at least 15 minutes")
	}
	if c.RefreshTokenTTL < minRefreshTokenTTL {
		return fmt.Errorf("REFRESH_TOKEN_TTL must be at least 30 days")
	}
	if c.MaxImageSizeBytes <= 0 {
		return fmt.Errorf("MAX_IMAGE_SIZE_BYTES must be positive")
	}
	if strings.TrimSpace(c.Database.URL) == "" {
		return fmt.Errorf("DB_URL is required")
	}
	if strings.TrimSpace(c.MinIOEndpoint) == "" || strings.TrimSpace(c.MinIOBucket) == "" {
		return fmt.Errorf("MINIO_ENDPOINT and MINIO_BUCKET are required")
	}
	minioHost, minioPort, err := net.SplitHostPort(strings.TrimSpace(c.MinIOEndpoint))
	if err != nil || minioHost == "" {
		return fmt.Errorf("MINIO_ENDPOINT must be a host:port for the S3 API, without a scheme or path")
	}
	port, err := strconv.Atoi(minioPort)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("MINIO_ENDPOINT must include a valid port")
	}
	if strings.TrimSpace(c.MinIOPublicBaseURL) == "" {
		return fmt.Errorf("MINIO_PUBLIC_BASE_URL is required")
	}
	if strings.TrimSpace(c.ResendAPIKey) != "" {
		if _, err := mail.ParseAddress(strings.TrimSpace(c.ResendFromEmail)); err != nil {
			return fmt.Errorf("RESEND_FROM_EMAIL must be a valid email address or display-name address: %w", err)
		}
	}

	if strings.EqualFold(c.AppEnv, "production") || strings.EqualFold(c.AppEnv, "prod") {
		if len(c.JWTAccessSecret) < 32 {
			return fmt.Errorf("JWT_ACCESS_SECRET must contain at least 32 characters in production")
		}
		if len(c.OTPPepper) < 32 {
			return fmt.Errorf("OTP_PEPPER must contain at least 32 characters in production")
		}
		if strings.TrimSpace(c.ResendAPIKey) == "" {
			return fmt.Errorf("RESEND_API_KEY is required in production")
		}
		if strings.TrimSpace(c.MinIOAccessKey) == "" || strings.TrimSpace(c.MinIOSecretKey) == "" {
			return fmt.Errorf("MINIO_ACCESS_KEY and MINIO_SECRET_KEY are required in production")
		}
		if len(c.AllowedOrigins) == 0 {
			return fmt.Errorf("ALLOWED_ORIGINS is required in production")
		}
		for _, origin := range c.AllowedOrigins {
			if strings.TrimSpace(origin) == "" || strings.TrimSpace(origin) == "*" {
				return fmt.Errorf("ALLOWED_ORIGINS must contain explicit origins in production")
			}
		}
	}
	return nil
}
