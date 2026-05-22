package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"

	moviespb "github.com/sipub-tech/sipub-tech-movies/gen/go/movies"
	grpcadapter "github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/grpc"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/mongodb"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/seed"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/worker"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/application"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/config"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	setupCtx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	client, err := mongodb.Connect(setupCtx, cfg.MongoURI)
	if err != nil {
		return fmt.Errorf("connect mongodb: %w", err)
	}
	db := client.Database(cfg.MongoDatabase)
	if err := mongodb.EnsureIndexes(setupCtx, db); err != nil {
		_ = client.Disconnect(context.Background())
		return fmt.Errorf("ensure indexes: %w", err)
	}

	movieRepo := mongodb.NewMovieRepository(db)
	jobRepo := mongodb.NewJobRepository(db)
	idempotencyRepo := mongodb.NewIdempotencyRepository(db)

	seeder := seed.NewSeeder(db, movieRepo, seed.NewJSONLoader(cfg.MoviesSeedPath), logger)
	if err := seeder.SeedIfEmpty(setupCtx); err != nil {
		_ = client.Disconnect(context.Background())
		return fmt.Errorf("seed movies: %w", err)
	}

	service := application.NewService(movieRepo, jobRepo, idempotencyRepo)
	workerCtx, stopWorker := context.WithCancel(context.Background())
	var jobWorker *worker.MovieJobWorker
	if cfg.JobWorkerEnabled {
		jobWorker = worker.NewMovieJobWorker(jobRepo, service, cfg.JobWorkerPollEvery, logger)
		jobWorker.Start(workerCtx)
	}

	listener, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		stopWorker()
		_ = client.Disconnect(context.Background())
		return fmt.Errorf("listen grpc: %w", err)
	}

	grpcServer := grpc.NewServer()
	moviespb.RegisterMoviesServiceServer(grpcServer, grpcadapter.NewServer(service))

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("movies service listening", "port", cfg.GRPCPort)
		serveErr <- grpcServer.Serve(listener)
	}()

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		stopWorker()
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			_ = client.Disconnect(context.Background())
			return err
		}
	}

	stopWorker()
	if jobWorker != nil {
		jobWorker.Wait()
	}

	stopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		grpcServer.Stop()
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	return client.Disconnect(shutdownCtx)
}

func HealthCheck(ctx context.Context, addr string) error {
	conn, err := grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
	if err != nil {
		return err
	}
	defer conn.Close()
	client := moviespb.NewMoviesServiceClient(conn)
	_, err = client.HealthCheck(ctx, &moviespb.HealthCheckRequest{})
	return err
}
