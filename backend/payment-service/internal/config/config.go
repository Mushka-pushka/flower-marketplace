// Package config loads and validates the payment service configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"
)

const minSecretLength = 32

// Config holds the payment service settings.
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
	// InternalAPIToken authenticates this service in calls to the order service.
	InternalAPIToken string
	// OrderInternalURL is the base URL of the order service's internal API.
	OrderInternalURL string

	// SuccessRate is the share of ordinary (non-test) cards the sandbox approves, 0.0 - 1.0.
	SuccessRate float64
	// SandboxLatency simulates the processing time of the gateway.
	SandboxLatency time.Duration
	// PaymentTTL is how long a payment may wait for the customer to pay.
	PaymentTTL time.Duration
}

// Load reads the configuration and fails fast on missing or invalid values.
func Load() (*Config, error) {
	var errs []error

	successRate, err := envFloat("PAYMENT_SUCCESS_RATE", 1.0)
	errs = append(errs, err)
	latencyMs, err := envInt("PAYMENT_SANDBOX_LATENCY_MS", 400)
	errs = append(errs, err)
	ttlMinutes, err := envInt("PAYMENT_TTL_MINUTES", 30)
	errs = append(errs, err)

	cfg := &Config{
		Port:             getEnv("PAYMENT_PORT", getEnv("PORT", "8084")),
		DBHost:           getEnv("DB_HOST", "127.0.0.1"),
		DBPort:           getEnv("DB_PORT", "5432"),
		DBUser:           getEnv("DB_USER", "flower_user"),
		DBPassword:       os.Getenv("DB_PASSWORD"),
		DBName:           getEnv("DB_NAME", "flower_marketplace"),
		DBSSLMode:        os.Getenv("DB_SSLMODE"),
		RabbitMQURL:      os.Getenv("RABBITMQ_URL"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		InternalAPIToken: os.Getenv("INTERNAL_API_TOKEN"),
		OrderInternalURL: getEnv("ORDER_INTERNAL_URL", "http://localhost:8083/api/v1/internal"),
		SuccessRate:      successRate,
		SandboxLatency:   time.Duration(latencyMs) * time.Millisecond,
		PaymentTTL:       time.Duration(ttlMinutes) * time.Minute,
	}
	errs = append(errs, cfg.validate())
	if err := errors.Join(errs...); err != nil {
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
	if c.SuccessRate < 0 || c.SuccessRate > 1 {
		errs = append(errs, errors.New("PAYMENT_SUCCESS_RATE must be between 0 and 1"))
	}
	if c.SandboxLatency < 0 || c.SandboxLatency > 10*time.Second {
		errs = append(errs, errors.New("PAYMENT_SANDBOX_LATENCY_MS must be between 0 and 10000"))
	}
	if c.PaymentTTL < time.Minute || c.PaymentTTL > 24*time.Hour {
		errs = append(errs, errors.New("PAYMENT_TTL_MINUTES must be between 1 and 1440"))
	}
	if u, err := url.ParseRequestURI(c.OrderInternalURL); err != nil || u.Host == "" {
		errs = append(errs, errors.New("ORDER_INTERNAL_URL must be a valid URL"))
	}
	if c.DBSSLMode == "" {
		errs = append(errs, errors.New("DB_SSLMODE is required (for example disable, require or verify-full)"))
	}
	if u, err := url.Parse(c.RabbitMQURL); err != nil || (u.Scheme != "amqp" && u.Scheme != "amqps") || u.Host == "" {
		errs = append(errs, errors.New("RABBITMQ_URL must be an amqp:// or amqps:// URL"))
	}
	return errors.Join(errs...)
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envFloat(key string, fallback float64) (float64, error) {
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

func envInt(key string, fallback int) (int, error) {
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
