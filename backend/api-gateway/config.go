package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"gateway/internal/clientip"
)

type config struct {
	port           string
	auth           *url.URL
	catalog        *url.URL
	order          *url.URL
	payment        *url.URL
	allowedOrigins map[string]struct{}
	ips            *clientip.Resolver
}

func loadConfig() (*config, error) {
	var errs []error
	upstream := func(key, fallback string) *url.URL {
		u, err := parseUpstream(getEnv(key, fallback))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", key, err))
		}
		return u
	}

	trusted, err := clientip.ParseTrusted(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %w", err))
	}

	cfg := &config{
		port:    getEnv("GATEWAY_PORT", "8080"),
		auth:    upstream("UPSTREAM_AUTH_URL", "http://localhost:8081"),
		catalog: upstream("UPSTREAM_CATALOG_URL", "http://localhost:8082"),
		order:   upstream("UPSTREAM_ORDER_URL", "http://localhost:8083"),
		payment: upstream("UPSTREAM_PAYMENT_URL", "http://localhost:8084"),
		allowedOrigins: parseOrigins(
			getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000")),
		ips: clientip.NewResolver(trusted),
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return cfg, nil
}

// parseUpstream accepts only a scheme and a host: the request path is forwarded unchanged.
func parseUpstream(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("must be an http(s) URL with a host")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, errors.New("must not contain a path")
	}
	return u, nil
}

func parseOrigins(list string) map[string]struct{} {
	origins := make(map[string]struct{})
	for _, origin := range strings.Split(list, ",") {
		if origin = strings.TrimRight(strings.TrimSpace(origin), "/"); origin != "" {
			origins[origin] = struct{}{}
		}
	}
	return origins
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
