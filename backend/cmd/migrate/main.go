package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"aluraya/backend/internal/platform/config"
	"aluraya/backend/internal/platform/database"
	"aluraya/backend/internal/platform/migrate"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "reason", err.Error())
		os.Exit(1)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(signalCtx, 30*time.Minute)
	defer cancel()
	_, db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Error("migration connection configuration failed")
		os.Exit(1)
	}
	defer db.Close()
	count, err := migrate.Run(ctx, db, cfg.MigrationsDir)
	if err != nil {
		log.Error("migration failed", "reason", err.Error())
		os.Exit(1)
	}
	log.Info("migrations completed", "applied_count", count)
}
