package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

func (s *Service) appendJobOutbox(ctx context.Context, job domain.Job) error {
	if s.outbox == nil {
		return nil
	}
	payload, err := json.Marshal(struct {
		JobID string `json:"job_id"`
	}{JobID: job.ID})
	if err != nil {
		return err
	}
	now := s.now()
	return s.outbox.Append(ctx, domain.OutboxEvent{
		ID:            s.newID(),
		EventType:     "MOVIE_JOB_SUBMITTED",
		AggregateType: "MOVIE_JOB",
		AggregateID:   job.ID,
		Payload:       payload,
		Status:        domain.OutboxStatusPending,
		MaxAttempts:   5,
		NextRunAt:     now,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
}

func (s *Service) withinTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transactor == nil {
		return fn(ctx)
	}
	return s.transactor.WithinTransaction(ctx, fn)
}

func requestHash(operation domain.JobType, body any) (string, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%s", operation, string(payload))))
	return hex.EncodeToString(sum[:]), nil
}

func isPermanentJobError(err error) bool {
	return errors.Is(err, domain.ErrMovieNotFound) ||
		errors.Is(err, domain.ErrMovieAlreadyExists) ||
		errors.Is(err, domain.ErrInvalidMovie) ||
		errors.Is(err, domain.ErrInvalidID)
}
