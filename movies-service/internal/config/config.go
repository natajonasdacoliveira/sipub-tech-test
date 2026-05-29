package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	AppEnv              string
	GRPCPort            string
	MongoURI            string
	MongoDatabase       string
	StorageProvider     string
	AWSRegion           string
	AWSAccessKeyID      string
	AWSSecretAccessKey  string
	DynamoDBEndpoint    string
	DynamoDBTablePrefix string
	MoviesSeedPath      string
	JobWorkerEnabled    bool
	JobWorkerPollEvery  time.Duration
	JobWorkerConcurrency int
	RabbitMQURL         string
	MovieCommandQueue   string
	OutboxEnabled       bool
	OutboxPollEvery     time.Duration
	LogLevel            string
}

func Load() Config {
	return Config{
		AppEnv:              env("APP_ENV", "local"),
		GRPCPort:            env("GRPC_PORT", "50051"),
		MongoURI:            env("MONGO_URI", "mongodb://localhost:27017/?replicaSet=rs0"),
		MongoDatabase:       env("MONGO_DATABASE", "sipub_movies"),
		StorageProvider:     env("STORAGE_PROVIDER", "mongodb"),
		AWSRegion:           env("AWS_REGION", "us-east-1"),
		AWSAccessKeyID:      env("AWS_ACCESS_KEY_ID", "test"),
		AWSSecretAccessKey:  env("AWS_SECRET_ACCESS_KEY", "test"),
		DynamoDBEndpoint:    env("DYNAMODB_ENDPOINT", ""),
		DynamoDBTablePrefix: env("DYNAMODB_TABLE_PREFIX", ""),
		MoviesSeedPath:      env("MOVIES_SEED_PATH", "movies.json"),
		JobWorkerEnabled:     envBool("JOB_WORKER_ENABLED", true),
		JobWorkerPollEvery:   time.Duration(envInt("JOB_WORKER_POLL_INTERVAL_MS", 500)) * time.Millisecond,
		JobWorkerConcurrency: envInt("JOB_WORKER_CONCURRENCY", 3),
		RabbitMQURL:         env("RABBITMQ_URL", ""),
		MovieCommandQueue:   env("MOVIE_COMMAND_QUEUE", "movie.commands"),
		OutboxEnabled:       envBool("OUTBOX_PUBLISHER_ENABLED", false),
		OutboxPollEvery:     time.Duration(envInt("OUTBOX_PUBLISHER_POLL_INTERVAL_MS", 500)) * time.Millisecond,
		LogLevel:            env("LOG_LEVEL", "info"),
	}
}

func env(key string, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
