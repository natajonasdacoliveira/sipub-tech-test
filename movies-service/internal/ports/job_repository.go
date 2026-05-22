package ports

import (
	"context"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

type JobRepository interface {
	Create(ctx context.Context, job domain.Job) error
	Get(ctx context.Context, id string) (domain.Job, error)
	AcquireNext(ctx context.Context, now time.Time, lockFor time.Duration) (domain.Job, error)
	MarkProcessing(ctx context.Context, id string, now time.Time, lockUntil time.Time) error
	MarkCompleted(ctx context.Context, id string, now time.Time) error
	MarkRetry(ctx context.Context, id string, attempts int, nextRunAt time.Time, lastError string, now time.Time) error
	MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error
	Release(ctx context.Context, id string, now time.Time) error
}
