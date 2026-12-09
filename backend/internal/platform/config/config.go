// Package config loads validated process configuration without logging secrets.
package config

import (
	"errors"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Environment     string
	Version         string
	HTTPAddr        string
	DatabaseURL     string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration
	HealthTimeout   time.Duration
	WorkerInterval  time.Duration
	MigrationsDir   string
}

func Load() (Config, error) { return FromLookup(os.LookupEnv) }

func FromLookup(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, fallback string) string {
		if v, ok := lookup(key); ok {
			return strings.TrimSpace(v)
		}
		return fallback
	}
	c := Config{
		Environment: get("APP_ENV", "development"), Version: get("APP_VERSION", "dev"),
		HTTPAddr: get("HTTP_ADDR", ":8080"), DatabaseURL: get("DATABASE_URL", ""),
		MigrationsDir: get("MIGRATIONS_DIR", "../migrations"),
	}
	if c.Environment != "development" && c.Environment != "test" && c.Environment != "staging" && c.Environment != "production" {
		return Config{}, errors.New("APP_ENV must be development, test, staging or production")
	}
	if c.Version == "" || len(c.Version) > 128 {
		return Config{}, errors.New("APP_VERSION must contain 1 to 128 characters")
	}
	_, port, err := net.SplitHostPort(c.HTTPAddr)
	if err != nil {
		return Config{}, errors.New("HTTP_ADDR must be a valid host:port")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return Config{}, errors.New("HTTP_ADDR port must be between 1 and 65535")
	}
	u, err := url.Parse(c.DatabaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" || strings.Trim(u.Path, "/") == "" {
		return Config{}, errors.New("DATABASE_URL must be a PostgreSQL URL with host and database")
	}
	if u.User == nil || u.User.Username() == "" {
		return Config{}, errors.New("DATABASE_URL requires a database user")
	}
	if c.Environment == "production" {
		ssl := u.Query().Get("sslmode")
		if ssl != "verify-full" {
			return Config{}, errors.New("production DATABASE_URL requires sslmode=verify-full")
		}
	}
	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		return Config{}, errors.New("LOG_LEVEL must be debug, info, warn or error")
	}
	parseDuration := func(key, fallback string, max time.Duration) (time.Duration, error) {
		d, err := time.ParseDuration(get(key, fallback))
		if err != nil || d <= 0 || d > max {
			return 0, errors.New(key + " must be a positive duration no greater than " + max.String())
		}
		return d, nil
	}
	if c.ShutdownTimeout, err = parseDuration("SHUTDOWN_TIMEOUT", "10s", time.Minute); err != nil {
		return Config{}, err
	}
	if c.HealthTimeout, err = parseDuration("HEALTH_TIMEOUT", "2s", 30*time.Second); err != nil {
		return Config{}, err
	}
	if c.WorkerInterval, err = parseDuration("WORKER_INTERVAL", "30s", time.Hour); err != nil {
		return Config{}, err
	}
	if c.MigrationsDir == "" {
		return Config{}, errors.New("MIGRATIONS_DIR cannot be empty")
	}
	return c, nil
}
