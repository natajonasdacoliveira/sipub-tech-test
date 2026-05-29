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
	RateLimitEnabled  bool
	RateLimitPerSec   int
	RateLimitBurst    int
}

func Load() Config {
	return Config{
		AppEnv:            env("APP_ENV", "local"),
		HTTPPort:          env("HTTP_PORT", "8080"),
		MoviesGRPCAddr:    env("MOVIES_GRPC_ADDR", "localhost:50051"),
		GetMovieTimeout:   time.Duration(envInt("GRPC_TIMEOUT_GET_MOVIE_MS", 1000)) * time.Millisecond,
		ListMoviesTimeout: time.Duration(envInt("GRPC_TIMEOUT_LIST_MOVIES_MS", 2000)) * time.Millisecond,
		WriteTimeout:      time.Duration(envInt("GRPC_TIMEOUT_WRITE_MS", 3000)) * time.Millisecond,
		WriteMode:         env("WRITE_MODE", "sync"),
		LogLevel:          env("LOG_LEVEL", "info"),
		RateLimitEnabled:  envBool("RATE_LIMIT_ENABLED", false),
		RateLimitPerSec:   envInt("RATE_LIMIT_PER_SEC", 100),
		RateLimitBurst:    envInt("RATE_LIMIT_BURST", 200),
	}
}

func env(key string, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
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
