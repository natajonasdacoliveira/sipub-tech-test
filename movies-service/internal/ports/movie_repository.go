package ports

import (
	"context"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

type MovieRepository interface {
	List(ctx context.Context, cursor int64, limit int) ([]domain.Movie, int64, error)
	Get(ctx context.Context, id int64) (domain.Movie, error)
	Create(ctx context.Context, movie domain.Movie) error
	Delete(ctx context.Context, id int64) error
	Count(ctx context.Context) (int64, error)
	BulkCreate(ctx context.Context, movies []domain.Movie) error
	Ping(ctx context.Context) error
}
