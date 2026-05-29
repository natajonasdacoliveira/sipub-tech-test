package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	awssdynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	moviespb "github.com/sipub-tech/sipub-tech-movies/gen/go/movies"
	dynamodbadapter "github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/dynamodb"
	grpcadapter "github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/grpc"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/mongodb"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/rabbitmq"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/seed"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/adapters/worker"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/application"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/config"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/ports"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	setupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	repos, cleanup, err := buildRepositories(setupCtx, cfg, logger)
	if err != nil {
		return err
	}
	defer cleanup()

	service := application.NewService(repos.movies, repos.jobs, repos.idempotency).
		WithOutbox(repos.outbox).
		WithTransactor(repos.transactor)
	workerCtx, stopWorker := context.WithCancel(context.Background())
	var jobWorker *worker.MovieJobWorker
	if cfg.JobWorkerEnabled {
		jobWorker = worker.NewMovieJobWorker(repos.jobs, service, cfg.JobWorkerPollEvery, cfg.JobWorkerConcurrency, logger)
		jobWorker.Start(workerCtx)
	}

	var rabbitConn interface{ Close() error }
	var outboxPublisher interface {
		Start(context.Context)
		Wait()
	}
	var commandConsumer interface {
		Start(context.Context)
		Wait()
	}
	if cfg.RabbitMQURL != "" {
		conn, err := rabbitmq.Connect(setupCtx, cfg.RabbitMQURL)
		if err != nil {
			stopWorker()
			return fmt.Errorf("connect rabbitmq: %w", err)
		}
		rabbitConn = conn
		if cfg.OutboxEnabled {
			publisher := rabbitmq.NewOutboxPublisher(conn, repos.outbox, cfg.MovieCommandQueue, cfg.OutboxPollEvery, logger)
			publisher.Start(workerCtx)
			outboxPublisher = publisher
		}
		consumer := rabbitmq.NewCommandConsumer(conn, repos.jobs, service, cfg.MovieCommandQueue, logger)
		consumer.Start(workerCtx)
		commandConsumer = consumer
	}

	listener, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		stopWorker()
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
			return err
		}
	}

	stopWorker()
	if jobWorker != nil {
		jobWorker.Wait()
	}
	if outboxPublisher != nil {
		outboxPublisher.Wait()
	}
	if commandConsumer != nil {
		commandConsumer.Wait()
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

	if rabbitConn != nil {
		_ = rabbitConn.Close()
	}
	return nil
}

type repositorySet struct {
	movies      ports.MovieRepository
	jobs        ports.JobRepository
	idempotency ports.IdempotencyRepository
	outbox      ports.OutboxRepository
	transactor  ports.Transactor
}

func buildRepositories(ctx context.Context, cfg config.Config, logger *slog.Logger) (repositorySet, func(), error) {
	switch strings.ToLower(cfg.StorageProvider) {
	case "dynamodb":
		client, err := dynamodbadapter.Connect(ctx, cfg.AWSRegion, cfg.AWSAccessKeyID, cfg.AWSSecretAccessKey, cfg.DynamoDBEndpoint)
		if err != nil {
			return repositorySet{}, func() {}, fmt.Errorf("connect dynamodb: %w", err)
		}
		tables := dynamodbadapter.TableNames(cfg.DynamoDBTablePrefix)
		if err := ensureDynamoDBTables(ctx, client, tables); err != nil {
			return repositorySet{}, func() {}, fmt.Errorf("ensure dynamodb tables: %w", err)
		}
		movieRepo := dynamodbadapter.NewMovieRepository(client, tables.Movies)
		if err := seedRepository(ctx, movieRepo, cfg.MoviesSeedPath, logger); err != nil {
			return repositorySet{}, func() {}, fmt.Errorf("seed movies: %w", err)
		}
		return repositorySet{
			movies:      movieRepo,
			jobs:        dynamodbadapter.NewJobRepository(client, tables.Jobs),
			idempotency: dynamodbadapter.NewIdempotencyRepository(client, tables.Idempotency),
			outbox:      dynamodbadapter.NewOutboxRepository(client, tables.Outbox),
		}, func() {}, nil
	default:
		client, err := mongodb.Connect(ctx, cfg.MongoURI)
		if err != nil {
			return repositorySet{}, func() {}, fmt.Errorf("connect mongodb: %w", err)
		}
		cleanup := func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = client.Disconnect(shutdownCtx)
		}
		db := client.Database(cfg.MongoDatabase)
		if err := mongodb.EnsureIndexes(ctx, db); err != nil {
			cleanup()
			return repositorySet{}, func() {}, fmt.Errorf("ensure indexes: %w", err)
		}
		movieRepo := mongodb.NewMovieRepository(db)
		if err := seed.NewSeeder(db, movieRepo, seed.NewJSONLoader(cfg.MoviesSeedPath), logger).SeedIfEmpty(ctx); err != nil {
			cleanup()
			return repositorySet{}, func() {}, fmt.Errorf("seed movies: %w", err)
		}
		return repositorySet{
			movies:      movieRepo,
			jobs:        mongodb.NewJobRepository(db),
			idempotency: mongodb.NewIdempotencyRepository(db),
			outbox:      mongodb.NewOutboxRepository(db),
			transactor:  mongodb.NewTransactor(client),
		}, cleanup, nil
	}
}

func ensureDynamoDBTables(ctx context.Context, client *awssdynamodb.Client, tables dynamodbadapter.Tables) error {
	var lastErr error
	for attempt := 0; attempt < 30; attempt++ {
		if err := dynamodbadapter.EnsureTables(ctx, client, tables); err != nil {
			lastErr = err
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
				continue
			}
		}
		return nil
	}
	return lastErr
}

func seedRepository(ctx context.Context, movies ports.MovieRepository, seedPath string, logger *slog.Logger) error {
	count, err := movies.Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		logger.Info("seed skipped; movies repository is not empty", "count", count)
		return nil
	}
	records, err := seed.NewJSONLoader(seedPath).Load(ctx)
	if err != nil {
		return err
	}
	if err := movies.BulkCreate(ctx, records); err != nil {
		return err
	}
	logger.Info("seed completed", "count", len(records))
	return nil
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
