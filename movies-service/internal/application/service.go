package application

import (
	"time"

	"github.com/google/uuid"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/ports"
)

type Service struct {
	movies      ports.MovieRepository
	jobs        ports.JobRepository
	idempotency ports.IdempotencyRepository
	outbox      ports.OutboxRepository
	transactor  ports.Transactor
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

func (s *Service) WithTransactor(transactor ports.Transactor) *Service {
	s.transactor = transactor
	return s
}


