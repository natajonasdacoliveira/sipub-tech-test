package application

import (
	"context"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/resilience"
)

func (s *Service) ProcessMovieJob(ctx context.Context, job domain.Job) error {
	if job.Status == domain.JobStatusCompleted {
		return domain.ErrJobAlreadyCompleted
	}
	if job.Status == domain.JobStatusFailed || job.Status == domain.JobStatusCancelled {
		return domain.ErrJobNotClaimable
	}

	now := s.now()
	lockUntil := now.Add(30 * time.Second)
	if job.Status != domain.JobStatusProcessing {
		if err := s.jobs.MarkProcessing(ctx, job.ID, now, lockUntil); err != nil {
			return err
		}
	}

	var jobErr error
	if err := s.withinTransaction(ctx, func(txCtx context.Context) error {
		jobErr = s.applyMovieJob(txCtx, job)
		if jobErr == nil {
			if job.IdempotencyKey != "" {
				if job.Type == domain.JobTypeCreateMovie && job.Payload != nil {
					if err := s.idempotency.Complete(txCtx, job.IdempotencyKey, 201, job.Payload); err != nil {
						return err
					}
				}
				if job.Type == domain.JobTypeDeleteMovie {
					if err := s.idempotency.Complete(txCtx, job.IdempotencyKey, 204, nil); err != nil {
						return err
					}
				}
			}
			return s.jobs.MarkCompleted(txCtx, job.ID, s.now())
		}

		attempts := job.Attempts + 1
		if isPermanentJobError(jobErr) || attempts >= job.MaxAttempts {
			s.failIdempotency(txCtx, job.IdempotencyKey)
			return s.jobs.MarkFailed(txCtx, job.ID, attempts, jobErr.Error(), s.now())
		}

		nextRunAt := s.now().Add(resilience.JobRetryDelay(attempts))
		return s.jobs.MarkRetry(txCtx, job.ID, attempts, nextRunAt, jobErr.Error(), s.now())
	}); err != nil {
		_ = s.jobs.Release(ctx, job.ID, s.now())
		return err
	}
	return jobErr
}

func (s *Service) applyMovieJob(ctx context.Context, job domain.Job) error {
	switch job.Type {
	case domain.JobTypeCreateMovie:
		if job.Payload == nil {
			return domain.ErrInvalidMovie
		}
		return s.movies.Create(ctx, *job.Payload)
	case domain.JobTypeDeleteMovie:
		return s.movies.Delete(ctx, job.MovieID)
	default:
		return domain.ErrJobNotFound
	}
}
