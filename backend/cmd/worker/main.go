package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"aluraya/backend/internal/app"
	"aluraya/backend/internal/platform/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "reason", err.Error())
		os.Exit(1)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := app.RunWorker(ctx, cfg, log); err != nil {
		log.Error("worker stopped unexpectedly", "reason", err.Error())
		os.Exit(1)
	}
}
