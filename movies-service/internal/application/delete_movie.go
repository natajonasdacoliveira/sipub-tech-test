package application

import (
	"context"
	"errors"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

func (s *Service) DeleteMovie(ctx context.Context, id int64, idempotencyKey string) error {
	if id <= 0 {
		return domain.ErrInvalidID
	}

	requestHash, err := requestHash(domain.JobTypeDeleteMovie, struct {
		ID int64 `json:"id"`
	}{ID: id})
	if err != nil {
		return err
	}

	if idempotencyKey != "" {
		_, handled, err := s.handleExistingIdempotency(ctx, idempotencyKey, requestHash)
		if err != nil || handled {
			return err
		}
	}

	now := s.now()
	if err := s.withinTransaction(ctx, func(txCtx context.Context) error {
		if idempotencyKey != "" {
			record := domain.IdempotencyRecord{
				Key:         idempotencyKey,
				Operation:   domain.JobTypeDeleteMovie,
				RequestHash: requestHash,
				Status:      domain.IdempotencyStatusProcessing,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			if err := s.idempotency.Create(txCtx, record); err != nil {
				return err
			}
		}
		if err := s.movies.Delete(txCtx, id); err != nil {
			s.failIdempotency(txCtx, idempotencyKey)
			return err
		}
		if idempotencyKey != "" {
			return s.idempotency.Complete(txCtx, idempotencyKey, 204, nil)
		}
		return nil
	}); err != nil {
		if errors.Is(err, domain.ErrIdempotencyConflict) {
			_, handled, replayErr := s.handleExistingIdempotency(ctx, idempotencyKey, requestHash)
			if replayErr != nil || handled {
				return replayErr
			}
		}
		return err
	}
	return nil
}
