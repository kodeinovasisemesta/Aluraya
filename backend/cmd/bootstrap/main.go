// Bootstrap creates the first administrator only. It never seeds a default
// credential and never accepts a password in command-line arguments.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/platform/config"
	"aluraya/backend/internal/platform/database"
	"golang.org/x/term"
)

func password() (string, error) {
	if path := os.Getenv("BOOTSTRAP_PASSWORD_FILE"); path != "" {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("password file must be a readable regular file")
		}
		if info.Mode().Perm()&0077 != 0 {
			return "", errors.New("password file permissions must restrict access to its owner")
		}
		if info.Size() > 1024 {
			return "", errors.New("password file exceeds maximum length")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", errors.New("read password file failed")
		}
		return strings.TrimRight(string(data), "\r\n"), nil
	}
	if value := os.Getenv("BOOTSTRAP_PASSWORD"); value != "" {
		return value, nil
	}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprint(os.Stderr, "Administrator password (input hidden): ")
		data, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", errors.New("read password from terminal failed")
		}
		return string(data), nil
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 1025))
	if err != nil || len(data) > 1024 {
		return "", errors.New("read password from stdin failed or exceeded limit")
	}
	value := strings.TrimRight(string(data), "\r\n")
	if value == "" {
		return "", errors.New("provide password using hidden terminal input, stdin, or BOOTSTRAP_PASSWORD_FILE")
	}
	return value, nil
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "reason", err.Error())
		os.Exit(1)
	}
	identityConfig, err := identity.ConfigFromEnv()
	if err != nil {
		slog.Error("invalid identity configuration", "reason", err.Error())
		os.Exit(1)
	}
	secret, err := password()
	if err != nil {
		slog.Error("read bootstrap password failed", "reason", err.Error())
		os.Exit(1)
	}
	gdb, db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		slog.Error("bootstrap database unavailable")
		os.Exit(1)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Ready(ctx, db, 2); err != nil {
		slog.Error("identity schema is not ready; run migrations first")
		os.Exit(1)
	}
	svc, err := identity.New(gdb, identityConfig)
	if err != nil {
		slog.Error("initialize identity failed")
		os.Exit(1)
	}
	err = svc.Bootstrap(ctx, os.Getenv("BOOTSTRAP_EMAIL"), secret, os.Getenv("BOOTSTRAP_NAME"), os.Getenv("BOOTSTRAP_FACILITY_ID"), os.Getenv("BOOTSTRAP_UNIT_ID"))
	secret = ""
	if err != nil {
		slog.Error("administrator bootstrap rejected; check password policy, metadata and whether an account already exists")
		os.Exit(1)
	}
	slog.Info("administrator created; no default account was seeded")
}
