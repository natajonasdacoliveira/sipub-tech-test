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
	jobs            ports.JobRepository
	service         *application.Service
	pollInterval    time.Duration
	concurrency     int
	logger          *slog.Logger
	wg              sync.WaitGroup
	cancel          context.CancelFunc
}

func NewMovieJobWorker(jobs ports.JobRepository, service *application.Service, pollInterval time.Duration, concurrency int, logger *slog.Logger) *MovieJobWorker {
	if concurrency < 1 {
		concurrency = 1
	}
	return &MovieJobWorker{
		jobs:         jobs,
		service:      service,
		pollInterval: pollInterval,
		concurrency:  concurrency,
		logger:       logger,
	}
}

func (w *MovieJobWorker) Start(ctx context.Context) {
	ctx, w.cancel = context.WithCancel(ctx)
	for i := 0; i < w.concurrency; i++ {
		w.wg.Add(1)
		workerID := i
		go func() {
			defer w.wg.Done()
			ticker := time.NewTicker(w.pollInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					w.logger.Info("worker shutting down", "worker_id", workerID)
					return
				case <-ticker.C:
					w.processOne(ctx, workerID)
				}
			}
		}()
	}
	w.logger.Info("worker pool started", "concurrency", w.concurrency)
}

func (w *MovieJobWorker) Wait() {
	w.wg.Wait()
}

func (w *MovieJobWorker) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
}

func (w *MovieJobWorker) processOne(ctx context.Context, workerID int) {
	job, err := w.jobs.AcquireNext(ctx, time.Now().UTC(), 30*time.Second)
	if errors.Is(err, domain.ErrNoPendingJobs) {
		return
	}
	if err != nil {
		w.logger.Warn("failed to acquire job", "worker", workerID, "error", err)
		return
	}
	if err := w.service.ProcessMovieJob(ctx, job); err != nil {
		w.logger.Warn("job processing failed", "worker", workerID, "job_id", job.ID, "error", err)
		return
	}
	w.logger.Info("job processed", "worker", workerID, "job_id", job.ID, "type", job.Type)
}
