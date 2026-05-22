package seed

import (
	"context"
	"log/slog"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/ports"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type Seeder struct {
	db     *mongo.Database
	movies ports.MovieRepository
	loader *JSONLoader
	logger *slog.Logger
}

func NewSeeder(db *mongo.Database, movies ports.MovieRepository, loader *JSONLoader, logger *slog.Logger) *Seeder {
	return &Seeder{db: db, movies: movies, loader: loader, logger: logger}
}

func (s *Seeder) SeedIfEmpty(ctx context.Context) error {
	count, err := s.movies.Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		s.logger.Info("seed skipped; movies collection is not empty", "count", count)
		return nil
	}

	_, err = s.db.Collection("seed_locks").InsertOne(ctx, bson.M{
		"key":        "movies_initial_seed",
		"created_at": time.Now().UTC(),
	})
	if mongo.IsDuplicateKeyError(err) {
		s.logger.Info("seed skipped; another process owns seed lock")
		return nil
	}
	if err != nil {
		return err
	}

	movies, err := s.loader.Load(ctx)
	if err != nil {
		return err
	}
	if err := s.movies.BulkCreate(ctx, movies); err != nil {
		return err
	}
	s.logger.Info("seed completed", "count", len(movies))
	return nil
}
