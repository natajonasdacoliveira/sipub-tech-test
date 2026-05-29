package application

import (
	"context"
	"errors"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

func (s *Service) handleExistingJobIdempotency(ctx context.Context, key string, hash string) (domain.Job, bool, error) {
	record, err := s.idempotency.Get(ctx, key)
	if errors.Is(err, domain.ErrIdempotencyNotFound) {
		return domain.Job{}, false, nil
	}
	if err != nil {
		return domain.Job{}, false, err
	}
	if record.RequestHash != hash {
		return domain.Job{}, true, domain.ErrIdempotencyConflict
	}
	job, err := s.jobs.Get(ctx, record.JobID)
	if err != nil {
		return domain.Job{}, true, err
	}
	return job, true, nil
}

func (s *Service) handleExistingIdempotency(ctx context.Context, key string, hash string) (*domain.Movie, bool, error) {
	record, err := s.idempotency.Get(ctx, key)
	if errors.Is(err, domain.ErrIdempotencyNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if record.RequestHash != hash {
		return nil, true, domain.ErrIdempotencyConflict
	}
	if record.Status == domain.IdempotencyStatusCompleted {
		return record.ResponseMovie, true, nil
	}
	return nil, true, domain.ErrJobInProgress
}

func (s *Service) failIdempotency(ctx context.Context, key string) {
	if key == "" {
		return
	}
	_ = s.idempotency.Fail(ctx, key)
}
