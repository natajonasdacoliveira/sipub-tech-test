package ports

import (
	"context"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

type IdempotencyRepository interface {
	Get(ctx context.Context, key string) (domain.IdempotencyRecord, error)
	Create(ctx context.Context, record domain.IdempotencyRecord) error
	Complete(ctx context.Context, key string, statusCode int, responseMovie *domain.Movie) error
	Fail(ctx context.Context, key string) error
}
