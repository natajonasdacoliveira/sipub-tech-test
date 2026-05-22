package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	AppEnv            string
	HTTPPort          string
	MoviesGRPCAddr    string
	GetMovieTimeout   time.Duration
	ListMoviesTimeout time.Duration
	WriteTimeout      time.Duration
	WriteMode         string
	LogLevel          string
}

func Load() Config {
	return Config{
		AppEnv:            env("APP_ENV", "local"),
		HTTPPort:          env("HTTP_PORT", "8080"),
		MoviesGRPCAddr:    env("MOVIES_GRPC_ADDR", "localhost:50051"),
		GetMovieTimeout:   time.Duration(envInt("GRPC_TIMEOUT_GET_MOVIE_MS", 1000)) * time.Millisecond,
		ListMoviesTimeout: time.Duration(envInt("GRPC_TIMEOUT_LIST_MOVIES_MS", 2000)) * time.Millisecond,
		WriteTimeout:      time.Duration(envInt("GRPC_TIMEOUT_WRITE_MS", 3000)) * time.Millisecond,
		WriteMode:         env("WRITE_MODE", "async"),
		LogLevel:          env("LOG_LEVEL", "info"),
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
