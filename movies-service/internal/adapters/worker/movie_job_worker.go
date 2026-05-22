package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/application"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/ports"
)

type MovieJobWorker struct {
	jobs         ports.JobRepository
	service      *application.Service
	pollInterval time.Duration
	logger       *slog.Logger
	wg           sync.WaitGroup
}

func NewMovieJobWorker(jobs ports.JobRepository, service *application.Service, pollInterval time.Duration, logger *slog.Logger) *MovieJobWorker {
	return &MovieJobWorker{jobs: jobs, service: service, pollInterval: pollInterval, logger: logger}
}

func (w *MovieJobWorker) Start(ctx context.Context) {
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		ticker := time.NewTicker(w.pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.processOne(ctx)
			}
		}
	}()
}

func (w *MovieJobWorker) Wait() {
	w.wg.Wait()
}

func (w *MovieJobWorker) processOne(ctx context.Context) {
	job, err := w.jobs.AcquireNext(ctx, time.Now().UTC(), 30*time.Second)
	if errors.Is(err, domain.ErrNoPendingJobs) {
		return
	}
	if err != nil {
		w.logger.Warn("failed to acquire job", "error", err)
		return
	}
	if err := w.service.ProcessMovieJob(ctx, job); err != nil {
		w.logger.Warn("job processing failed", "job_id", job.ID, "error", err)
		return
	}
	w.logger.Info("job processed", "job_id", job.ID, "type", job.Type)
}
