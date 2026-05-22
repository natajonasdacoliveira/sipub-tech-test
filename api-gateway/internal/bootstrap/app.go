package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	grpcadapter "github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/adapters/grpc"
	httpadapter "github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/adapters/http"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/config"
)

func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	client, err := connectMoviesClient(ctx, cfg.MoviesGRPCAddr)
	if err != nil {
		return fmt.Errorf("connect movies service: %w", err)
	}
	defer client.Close()

	router := httpadapter.NewRouter(cfg, client, logger)
	server := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("api gateway listening", "port", cfg.HTTPPort)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

func connectMoviesClient(ctx context.Context, addr string) (*grpcadapter.MoviesClient, error) {
	var lastErr error
	for attempt := 0; attempt < 30; attempt++ {
		client, err := grpcadapter.NewMoviesClient(ctx, addr)
		if err == nil {
			return client, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, lastErr
}
