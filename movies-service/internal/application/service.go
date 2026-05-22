package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/ports"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/resilience"
)

type Service struct {
	movies      ports.MovieRepository
	jobs        ports.JobRepository
	idempotency ports.IdempotencyRepository
	outbox      ports.OutboxRepository
	now         func() time.Time
	newID       func() string
}

func NewService(movies ports.MovieRepository, jobs ports.JobRepository, idempotency ports.IdempotencyRepository) *Service {
	return &Service{
		movies:      movies,
		jobs:        jobs,
		idempotency: idempotency,
		now:         func() time.Time { return time.Now().UTC() },
		newID:       func() string { return uuid.NewString() },
	}
}

func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

func (s *Service) WithIDGenerator(newID func() string) *Service {
	s.newID = newID
	return s
}

func (s *Service) WithOutbox(outbox ports.OutboxRepository) *Service {
	s.outbox = outbox
	return s
}

func (s *Service) ListMovies(ctx context.Context) ([]domain.Movie, error) {
	return s.movies.List(ctx)
}

func (s *Service) GetMovieByID(ctx context.Context, id int64) (domain.Movie, error) {
	if id <= 0 {
		return domain.Movie{}, domain.ErrInvalidID
	}
	return s.movies.Get(ctx, id)
}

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
		if err := s.idempotency.Create(ctx, record); err != nil {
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
	}

	if err := s.jobs.Create(ctx, job); err != nil {
		s.failIdempotency(ctx, idempotencyKey)
		return domain.Movie{}, err
	}
	if err := s.ProcessMovieJob(ctx, job); err != nil {
		s.failIdempotency(ctx, idempotencyKey)
		return domain.Movie{}, err
	}
	if idempotencyKey != "" {
		if err := s.idempotency.Complete(ctx, idempotencyKey, 201, &movie); err != nil {
			return domain.Movie{}, err
		}
	}
	return movie, nil
}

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
	job := domain.Job{
		ID:             s.newID(),
		Type:           domain.JobTypeDeleteMovie,
		IdempotencyKey: idempotencyKey,
		MovieID:        id,
		Status:         domain.JobStatusPending,
		MaxAttempts:    5,
		NextRunAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if idempotencyKey != "" {
		record := domain.IdempotencyRecord{
			Key:         idempotencyKey,
			Operation:   domain.JobTypeDeleteMovie,
			RequestHash: requestHash,
			Status:      domain.IdempotencyStatusProcessing,
			JobID:       job.ID,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := s.idempotency.Create(ctx, record); err != nil {
			if errors.Is(err, domain.ErrIdempotencyConflict) {
				_, handled, replayErr := s.handleExistingIdempotency(ctx, idempotencyKey, requestHash)
				if replayErr != nil || handled {
					return replayErr
				}
			}
			return err
		}
	}

	if err := s.jobs.Create(ctx, job); err != nil {
		s.failIdempotency(ctx, idempotencyKey)
		return err
	}
	if err := s.ProcessMovieJob(ctx, job); err != nil {
		s.failIdempotency(ctx, idempotencyKey)
		return err
	}
	if idempotencyKey != "" {
		if err := s.idempotency.Complete(ctx, idempotencyKey, 204, nil); err != nil {
			return err
		}
	}
	return nil
}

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
		if err := s.idempotency.Create(ctx, record); err != nil {
			if errors.Is(err, domain.ErrIdempotencyConflict) {
				existing, handled, replayErr := s.handleExistingJobIdempotency(ctx, idempotencyKey, requestHash)
				if replayErr != nil || handled {
					return existing, replayErr
				}
			}
			return domain.Job{}, err
		}
	}
	if err := s.jobs.Create(ctx, job); err != nil {
		s.failIdempotency(ctx, idempotencyKey)
		return domain.Job{}, err
	}
	if err := s.appendJobOutbox(ctx, job); err != nil {
		s.failIdempotency(ctx, idempotencyKey)
		return domain.Job{}, err
	}
	return job, nil
}

func (s *Service) SubmitDeleteMovieJob(ctx context.Context, id int64, idempotencyKey string) (domain.Job, error) {
	if id <= 0 {
		return domain.Job{}, domain.ErrInvalidID
	}
	requestHash, err := requestHash(domain.JobTypeDeleteMovie, struct {
		ID int64 `json:"id"`
	}{ID: id})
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
		Type:           domain.JobTypeDeleteMovie,
		IdempotencyKey: idempotencyKey,
		MovieID:        id,
		Status:         domain.JobStatusPending,
		MaxAttempts:    5,
		NextRunAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if idempotencyKey != "" {
		record := domain.IdempotencyRecord{
			Key:         idempotencyKey,
			Operation:   domain.JobTypeDeleteMovie,
			RequestHash: requestHash,
			Status:      domain.IdempotencyStatusProcessing,
			JobID:       job.ID,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := s.idempotency.Create(ctx, record); err != nil {
			if errors.Is(err, domain.ErrIdempotencyConflict) {
				existing, handled, replayErr := s.handleExistingJobIdempotency(ctx, idempotencyKey, requestHash)
				if replayErr != nil || handled {
					return existing, replayErr
				}
			}
			return domain.Job{}, err
		}
	}
	if err := s.jobs.Create(ctx, job); err != nil {
		s.failIdempotency(ctx, idempotencyKey)
		return domain.Job{}, err
	}
	if err := s.appendJobOutbox(ctx, job); err != nil {
		s.failIdempotency(ctx, idempotencyKey)
		return domain.Job{}, err
	}
	return job, nil
}

func (s *Service) GetJob(ctx context.Context, id string) (domain.Job, error) {
	if id == "" {
		return domain.Job{}, domain.ErrJobNotFound
	}
	return s.jobs.Get(ctx, id)
}

func (s *Service) Ready(ctx context.Context) error {
	return s.movies.Ping(ctx)
}

func (s *Service) ProcessMovieJob(ctx context.Context, job domain.Job) error {
	if job.Status == domain.JobStatusCompleted {
		return domain.ErrJobAlreadyCompleted
	}

	now := s.now()
	lockUntil := now.Add(30 * time.Second)
	if job.Status != domain.JobStatusProcessing {
		if err := s.jobs.MarkProcessing(ctx, job.ID, now, lockUntil); err != nil {
			return err
		}
	}

	var err error
	switch job.Type {
	case domain.JobTypeCreateMovie:
		if job.Payload == nil {
			err = domain.ErrInvalidMovie
		} else {
			err = s.movies.Create(ctx, *job.Payload)
		}
	case domain.JobTypeDeleteMovie:
		err = s.movies.Delete(ctx, job.MovieID)
	default:
		err = domain.ErrJobNotFound
	}

	if err == nil {
		if job.IdempotencyKey != "" {
			if job.Type == domain.JobTypeCreateMovie && job.Payload != nil {
				if completeErr := s.idempotency.Complete(ctx, job.IdempotencyKey, 201, job.Payload); completeErr != nil {
					return completeErr
				}
			}
			if job.Type == domain.JobTypeDeleteMovie {
				if completeErr := s.idempotency.Complete(ctx, job.IdempotencyKey, 204, nil); completeErr != nil {
					return completeErr
				}
			}
		}
		return s.jobs.MarkCompleted(ctx, job.ID, s.now())
	}

	attempts := job.Attempts + 1
	if isPermanentJobError(err) || attempts >= job.MaxAttempts {
		s.failIdempotency(ctx, job.IdempotencyKey)
		markErr := s.jobs.MarkFailed(ctx, job.ID, attempts, err.Error(), s.now())
		if markErr != nil {
			return markErr
		}
		return err
	}

	nextRunAt := s.now().Add(resilience.JobRetryDelay(attempts))
	markErr := s.jobs.MarkRetry(ctx, job.ID, attempts, nextRunAt, err.Error(), s.now())
	if markErr != nil {
		return markErr
	}
	return err
}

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
