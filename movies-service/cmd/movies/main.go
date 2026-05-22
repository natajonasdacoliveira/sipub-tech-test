package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/bootstrap"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/config"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "run a local gRPC health check and exit")
	flag.Parse()

	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	if *healthcheck {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := bootstrap.HealthCheck(ctx, "127.0.0.1:"+cfg.GRPCPort); err != nil {
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := bootstrap.Run(ctx, cfg, logger); err != nil {
		logger.Error("movies service stopped with error", "error", err)
		os.Exit(1)
	}
}
