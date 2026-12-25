// Package config loads and validates the order service configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"time"
)

const minSecretLength = 32

// Config holds the order service settings.
type Config struct {
	Port string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	RabbitMQURL string

	// JWTSecret is shared with the auth service and used to verify access tokens.
	JWTSecret string
	// InternalAPIToken authenticates this service in calls to other services (X-Internal-Token).
	InternalAPIToken string
	// CatalogInternalURL is the base URL of the catalog service's internal API.
	CatalogInternalURL string

	// PlatformCommission is the platform's share of an order total (0.0 - 1.0).
	PlatformCommission float64

	// UnpaidOrderTTL is how long an order may wait for payment before it is cancelled.
	// It should exceed the payment service's PAYMENT_TTL_MINUTES.
	UnpaidOrderTTL time.Duration

	// SereneDBURL is optional: when set, the reports built on SereneDB (ROLLUP, window functions, PIVOT) are served.
	SereneDBURL string

	// SMTPHost is optional: when empty, emails are only logged.
	SMTPHost     string
	SMTPPort     string
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
}

// Load reads the configuration and fails fast on missing or invalid values.
func Load() (*Config, error) {
	commission, err := getEnvFloat("PLATFORM_COMMISSION", 0.10)
	if err != nil {
		return nil, err
	}

	ttlMinutes, err := getEnvInt("UNPAID_ORDER_TTL_MINUTES", 35)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Port:               getEnv("ORDER_PORT", getEnv("PORT", "8083")),
		DBHost:             getEnv("DB_HOST", "127.0.0.1"),
		DBPort:             getEnv("DB_PORT", "5432"),
		DBUser:             getEnv("DB_USER", "flower_user"),
		DBPassword:         os.Getenv("DB_PASSWORD"),
		DBName:             getEnv("DB_NAME", "flower_marketplace"),
		DBSSLMode:          os.Getenv("DB_SSLMODE"),
		RabbitMQURL:        os.Getenv("RABBITMQ_URL"),
		JWTSecret:          os.Getenv("JWT_SECRET"),
		InternalAPIToken:   os.Getenv("INTERNAL_API_TOKEN"),
		CatalogInternalURL: getEnv("CATALOG_INTERNAL_URL", "http://localhost:8082/api/v1/internal"),
		PlatformCommission: commission,
		UnpaidOrderTTL:     time.Duration(ttlMinutes) * time.Minute,
		SereneDBURL:        os.Getenv("SERENEDB_URL"),
		SMTPHost:           os.Getenv("SMTP_HOST"),
		SMTPPort:           getEnv("SMTP_PORT", "587"),
		SMTPUser:           os.Getenv("SMTP_USER"),
		SMTPPassword:       os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:           os.Getenv("SMTP_FROM"),
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// DatabaseURL returns the PostgreSQL connection string with a properly escaped password.
func (c *Config) DatabaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.DBPassword),
		Host:     net.JoinHostPort(c.DBHost, c.DBPort),
		Path:     "/" + c.DBName,
		RawQuery: "sslmode=" + url.QueryEscape(c.DBSSLMode),
	}
	return u.String()
}

func (c *Config) validate() error {
	var errs []error
	if c.DBPassword == "" {
		errs = append(errs, errors.New("DB_PASSWORD is required"))
	}
	if len(c.JWTSecret) < minSecretLength {
		errs = append(errs, fmt.Errorf("JWT_SECRET must be at least %d characters", minSecretLength))
	}
	if len(c.InternalAPIToken) < minSecretLength {
		errs = append(errs, fmt.Errorf("INTERNAL_API_TOKEN must be at least %d characters", minSecretLength))
	}
	if c.JWTSecret != "" && c.JWTSecret == c.InternalAPIToken {
		errs = append(errs, errors.New("JWT_SECRET and INTERNAL_API_TOKEN must differ"))
	}
	if c.PlatformCommission < 0 || c.PlatformCommission > 1 {
		errs = append(errs, errors.New("PLATFORM_COMMISSION must be between 0 and 1"))
	}
	if c.UnpaidOrderTTL < time.Minute || c.UnpaidOrderTTL > 24*time.Hour {
		errs = append(errs, errors.New("UNPAID_ORDER_TTL_MINUTES must be between 1 and 1440"))
	}
	if u, err := url.ParseRequestURI(c.CatalogInternalURL); err != nil || u.Host == "" {
		errs = append(errs, errors.New("CATALOG_INTERNAL_URL must be a valid URL"))
	}
	if c.DBSSLMode == "" {
		errs = append(errs, errors.New("DB_SSLMODE is required (for example disable, require or verify-full)"))
	}
	if u, err := url.Parse(c.RabbitMQURL); err != nil || (u.Scheme != "amqp" && u.Scheme != "amqps") || u.Host == "" {
		errs = append(errs, errors.New("RABBITMQ_URL must be an amqp:// or amqps:// URL"))
	}
	if c.SereneDBURL != "" {
		if u, err := url.Parse(c.SereneDBURL); err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
			errs = append(errs, errors.New("SERENEDB_URL must be a postgres:// URL"))
		}
	}
	if c.SMTPHost != "" {
		if port, err := strconv.Atoi(c.SMTPPort); err != nil || port < 1 || port > 65535 {
			errs = append(errs, errors.New("SMTP_PORT must be between 1 and 65535"))
		}
		if _, err := mail.ParseAddress(c.SMTPFrom); err != nil {
			errs = append(errs, errors.New("SMTP_FROM must be a valid email address when SMTP_HOST is set"))
		}
	}
	return errors.Join(errs...)
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) (float64, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number: %w", key, err)
	}
	return f, nil
}

func getEnvInt(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return n, nil
}
