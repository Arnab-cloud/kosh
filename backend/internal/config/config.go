// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Config is the validated runtime configuration.
type Config struct {
	// Port is the TCP port to listen on (PORT, default 8080).
	Port string
	// DatabaseURL is the Postgres connection string (DATABASE_URL, required).
	DatabaseURL string
	// APIToken is the static bearer token the API accepts (KOSH_API_TOKEN, required).
	APIToken string
	// CORSAllowedOrigin is the exact frontend origin allowed by CORS
	// (CORS_ALLOWED_ORIGIN). Empty disables CORS headers entirely.
	CORSAllowedOrigin string
	// AutoMigrate runs embedded migrations on startup (AUTO_MIGRATE, default true).
	AutoMigrate bool
}

// Load reads and validates configuration using getenv (usually os.Getenv).
// All problems are reported together.
func Load(getenv func(string) string) (Config, error) {
	var errs []error

	cfg := Config{
		Port:        "8080",
		AutoMigrate: true,
	}

	if v := strings.TrimSpace(getenv("PORT")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			errs = append(errs, fmt.Errorf("PORT must be an integer between 1 and 65535, got %q", v))
		} else {
			cfg.Port = strconv.Itoa(n)
		}
	}

	cfg.DatabaseURL = strings.TrimSpace(getenv("DATABASE_URL"))
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	cfg.APIToken = strings.TrimSpace(getenv("KOSH_API_TOKEN"))
	if cfg.APIToken == "" {
		errs = append(errs, errors.New("KOSH_API_TOKEN is required"))
	}

	if v := strings.TrimSpace(getenv("CORS_ALLOWED_ORIGIN")); v != "" {
		if err := validateOrigin(v); err != nil {
			errs = append(errs, fmt.Errorf("CORS_ALLOWED_ORIGIN: %w", err))
		} else {
			cfg.CORSAllowedOrigin = v
		}
	}

	if v := strings.TrimSpace(getenv("AUTO_MIGRATE")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("AUTO_MIGRATE must be a boolean, got %q", v))
		} else {
			cfg.AutoMigrate = b
		}
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// validateOrigin accepts only a bare origin such as https://kosh.example.com
// or http://localhost:5173: no path, query, fragment, or trailing slash.
func validateOrigin(v string) error {
	u, err := url.Parse(v)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("must start with http:// or https://")
	}
	if u.Host == "" {
		return errors.New("must include a host")
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("must be an origin only (scheme://host[:port]) with no path, query, or trailing slash")
	}
	return nil
}
