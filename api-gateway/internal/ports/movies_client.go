package ports

import (
	"context"
	"errors"

	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/domain"
)

var ErrCircuitOpen = errors.New("movies service temporarily unavailable")

type MoviesClient interface {
	ListMovies(ctx context.Context, requestID string, cursor int64, limit int) ([]domain.Movie, int64, error)
	GetMovie(ctx context.Context, id int64, requestID string) (domain.Movie, error)
	CreateMovie(ctx context.Context, movie domain.Movie, requestID string, idempotencyKey string) (domain.Movie, error)
	DeleteMovie(ctx context.Context, id int64, requestID string, idempotencyKey string) error
	SubmitCreateMovieJob(ctx context.Context, movie domain.Movie, requestID string, idempotencyKey string) (domain.Job, error)
	SubmitDeleteMovieJob(ctx context.Context, id int64, requestID string, idempotencyKey string) (domain.Job, error)
	GetJob(ctx context.Context, id string, requestID string) (domain.Job, error)
	Health(ctx context.Context) error
	Close() error
}
