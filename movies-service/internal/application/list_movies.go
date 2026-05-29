package application

import (
	"context"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

func (s *Service) ListMovies(ctx context.Context, cursor int64, limit int) ([]domain.Movie, int64, error) {
	return s.movies.List(ctx, cursor, limit)
}

func (s *Service) GetMovieByID(ctx context.Context, id int64) (domain.Movie, error) {
	if id <= 0 {
		return domain.Movie{}, domain.ErrInvalidID
	}
	return s.movies.Get(ctx, id)
}

func (s *Service) GetJob(ctx context.Context, id string) (domain.Job, error) {
	if id == "" {
		return domain.Job{}, domain.ErrJobNotFound
	}
	return s.jobs.Get(ctx, id)
}

func (s *Service) Ready(ctx context.Context) error {
	return s.movies.Ping(ctx)
}
