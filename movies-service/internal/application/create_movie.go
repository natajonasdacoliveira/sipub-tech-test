package application

import (
	"context"
	"errors"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

func (s *Service) CreateMovie(ctx context.Context, movie domain.Movie, idempotencyKey string) (domain.Movie, error) {
	if err := movie.Validate(); err != nil {
		return domain.Movie{}, err
	}

	requestHash, err := requestHash(domain.JobTypeCreateMovie, struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
		Year  string `json:"year"`
	}{ID: movie.ID, Title: movie.Title, Year: movie.Year})
	if err != nil {
		return domain.Movie{}, err
	}

	if idempotencyKey != "" {
		replayed, handled, err := s.handleExistingIdempotency(ctx, idempotencyKey, requestHash)
		if err != nil || handled {
			if replayed != nil {
				return *replayed, nil
			}
			return domain.Movie{}, err
		}
	}

	now := s.now()
	if err := s.withinTransaction(ctx, func(txCtx context.Context) error {
		if idempotencyKey != "" {
			record := domain.IdempotencyRecord{
				Key:         idempotencyKey,
				Operation:   domain.JobTypeCreateMovie,
				RequestHash: requestHash,
				Status:      domain.IdempotencyStatusProcessing,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			if err := s.idempotency.Create(txCtx, record); err != nil {
				return err
			}
		}
		if err := s.movies.Create(txCtx, movie); err != nil {
			s.failIdempotency(txCtx, idempotencyKey)
			return err
		}
		if idempotencyKey != "" {
			return s.idempotency.Complete(txCtx, idempotencyKey, 201, &movie)
		}
		return nil
	}); err != nil {
		if errors.Is(err, domain.ErrIdempotencyConflict) {
			replayed, handled, replayErr := s.handleExistingIdempotency(ctx, idempotencyKey, requestHash)
			if replayErr != nil || handled {
				if replayed != nil {
					return *replayed, nil
				}
				return domain.Movie{}, replayErr
			}
		}
		return domain.Movie{}, err
	}
	return movie, nil
}
