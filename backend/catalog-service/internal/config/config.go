// Package config loads and validates the catalog service configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
)

const minSecretLength = 32

// Config holds the catalog service settings.
type Config struct {
	Port string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	// JWTSecret is shared with the auth service and used to verify access tokens.
	JWTSecret string
	// InternalAPIToken authenticates calls from other services (X-Internal-Token).
	InternalAPIToken string

	ValkeyHost              string
	ValkeyPort              string
	ValkeyDB                int
	ValkeyPassword          string
	SearchDatabaseURL       string
	EmbedderURL             string
	SearchVectorMaxDistance float64
	AssistantMaxDistance    float64
	AssistantSecret         string
}

// Load reads the configuration and fails fast if required secrets are missing or weak.
func Load() (*Config, error) {
	valkeyDB, err := getEnvInt("VALKEY_DB", 0)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Port:                    getEnv("CATALOG_PORT", getEnv("PORT", "8082")),
		DBHost:                  getEnv("DB_HOST", "127.0.0.1"),
		DBPort:                  getEnv("DB_PORT", "5432"),
		DBUser:                  getEnv("DB_USER", "flower_user"),
		DBPassword:              os.Getenv("DB_PASSWORD"),
		DBName:                  getEnv("DB_NAME", "flower_marketplace"),
		DBSSLMode:               os.Getenv("DB_SSLMODE"),
		JWTSecret:               os.Getenv("JWT_SECRET"),
		InternalAPIToken:        os.Getenv("INTERNAL_API_TOKEN"),
		ValkeyHost:              getEnv("VALKEY_HOST", "localhost"),
		ValkeyPort:              getEnv("VALKEY_PORT", "6379"),
		ValkeyDB:                valkeyDB,
		ValkeyPassword:          os.Getenv("VALKEY_PASSWORD"),
		SearchDatabaseURL:       os.Getenv("SERENEDB_URL"),
		EmbedderURL:             os.Getenv("EMBEDDER_URL"),
		SearchVectorMaxDistance: mustFloat(getEnv("SEARCH_VECTOR_MAX_DISTANCE", "0.19")),
		AssistantMaxDistance:    mustFloat(getEnv("ASSISTANT_MAX_DISTANCE", "0.17")),
		AssistantSecret:         getEnv("ASSISTANT_LLM_SECRET", "llm"),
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

// ValkeyAddr returns the Valkey host:port address.
func (c *Config) ValkeyAddr() string {
	return net.JoinHostPort(c.ValkeyHost, c.ValkeyPort)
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
	if c.DBSSLMode == "" {
		errs = append(errs, errors.New("DB_SSLMODE is required (for example disable, require or verify-full)"))
	}
	return errors.Join(errs...)
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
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

func mustFloat(raw string) float64 {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0.19
	}
	return v
}
