package ports

import (
	"context"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

type OutboxRepository interface {
	Append(ctx context.Context, event domain.OutboxEvent) error
	AcquireNext(ctx context.Context, now time.Time, lockFor time.Duration) (domain.OutboxEvent, error)
	MarkPublished(ctx context.Context, id string, now time.Time) error
	MarkRetry(ctx context.Context, id string, attempts int, nextRunAt time.Time, lastError string, now time.Time) error
	MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error
}
