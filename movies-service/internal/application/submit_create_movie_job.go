package application

import (
	"context"
	"errors"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

func (s *Service) SubmitCreateMovieJob(ctx context.Context, movie domain.Movie, idempotencyKey string) (domain.Job, error) {
	if err := movie.Validate(); err != nil {
		return domain.Job{}, err
	}
	requestHash, err := requestHash(domain.JobTypeCreateMovie, struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
		Year  string `json:"year"`
	}{ID: movie.ID, Title: movie.Title, Year: movie.Year})
	if err != nil {
		return domain.Job{}, err
	}
	if idempotencyKey != "" {
		existing, handled, err := s.handleExistingJobIdempotency(ctx, idempotencyKey, requestHash)
		if err != nil || handled {
			return existing, err
		}
	}

	now := s.now()
	job := domain.Job{
		ID:             s.newID(),
		Type:           domain.JobTypeCreateMovie,
		IdempotencyKey: idempotencyKey,
		MovieID:        movie.ID,
		Payload:        &movie,
		Status:         domain.JobStatusPending,
		MaxAttempts:    5,
		NextRunAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.withinTransaction(ctx, func(txCtx context.Context) error {
		if idempotencyKey != "" {
			record := domain.IdempotencyRecord{
				Key:         idempotencyKey,
				Operation:   domain.JobTypeCreateMovie,
				RequestHash: requestHash,
				Status:      domain.IdempotencyStatusProcessing,
				JobID:       job.ID,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			if err := s.idempotency.Create(txCtx, record); err != nil {
				return err
			}
		}
		if err := s.jobs.Create(txCtx, job); err != nil {
			s.failIdempotency(txCtx, idempotencyKey)
			return err
		}
		if err := s.appendJobOutbox(txCtx, job); err != nil {
			s.failIdempotency(txCtx, idempotencyKey)
			return err
		}
		return nil
	}); err != nil {
		if errors.Is(err, domain.ErrIdempotencyConflict) {
			existing, handled, replayErr := s.handleExistingJobIdempotency(ctx, idempotencyKey, requestHash)
			if replayErr != nil || handled {
				return existing, replayErr
			}
		}
		return domain.Job{}, err
	}
	return job, nil
}
