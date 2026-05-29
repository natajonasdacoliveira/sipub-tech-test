package application

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestServiceWithoutMocksMovieCRUD(t *testing.T) {
	ctx := context.Background()
	movies := newMemoryMovieRepo()
	jobs := newMemoryJobRepo()
	idem := newMemoryIdempotencyRepo()
	service := NewService(movies, jobs, idem).WithIDGenerator(sequenceIDs("job-1", "job-2"))

	created, err := service.CreateMovie(ctx, domain.Movie{ID: 1, Title: "Example Movie", Year: "2026"}, "")
	require.NoError(t, err)
	require.Equal(t, int64(1), created.ID)

	_, err = service.CreateMovie(ctx, domain.Movie{ID: 2, Title: "", Year: "2026"}, "")
	require.ErrorIs(t, err, domain.ErrInvalidMovie)

	_, err = service.CreateMovie(ctx, domain.Movie{ID: 2, Title: "Bad Year", Year: "26"}, "")
	require.ErrorIs(t, err, domain.ErrInvalidMovie)

	_, err = service.CreateMovie(ctx, domain.Movie{ID: 0, Title: "Bad ID", Year: "2026"}, "")
	require.ErrorIs(t, err, domain.ErrInvalidID)

	found, err := service.GetMovieByID(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "Example Movie", found.Title)

	_, err = service.GetMovieByID(ctx, 99)
	require.ErrorIs(t, err, domain.ErrMovieNotFound)

	require.NoError(t, service.DeleteMovie(ctx, 1, "delete-1"))
	_, err = service.GetMovieByID(ctx, 1)
	require.ErrorIs(t, err, domain.ErrMovieNotFound)
	require.ErrorIs(t, service.DeleteMovie(ctx, 1, ""), domain.ErrMovieNotFound)
}

func TestServiceIdempotencyReplayAndConflict(t *testing.T) {
	ctx := context.Background()
	service := NewService(newMemoryMovieRepo(), newMemoryJobRepo(), newMemoryIdempotencyRepo()).
		WithIDGenerator(sequenceIDs("job-1", "job-2"))

	movie := domain.Movie{ID: 10, Title: "Same Request", Year: "2026"}
	created, err := service.CreateMovie(ctx, movie, "create-10")
	require.NoError(t, err)
	require.Equal(t, movie, created)

	replayed, err := service.CreateMovie(ctx, movie, "create-10")
	require.NoError(t, err)
	require.Equal(t, movie, replayed)

	_, err = service.CreateMovie(ctx, domain.Movie{ID: 11, Title: "Different Request", Year: "2026"}, "create-10")
	require.ErrorIs(t, err, domain.ErrIdempotencyConflict)
}

func TestServiceConcurrentIdempotentRequests(t *testing.T) {
	ctx := context.Background()
	movies := newMemoryMovieRepo()
	idem := newMemoryIdempotencyRepo()
	service := NewService(movies, newMemoryJobRepo(), idem)

	var wg sync.WaitGroup
	results := make(chan error, 10)
	movie := domain.Movie{ID: 50, Title: "Concurrent", Year: "2026"}

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.CreateMovie(ctx, movie, "concurrent-50")
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	for err := range results {
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	}

	count, err := movies.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(1), count, "only one movie should be persisted despite concurrent requests")

	record, err := idem.Get(ctx, "concurrent-50")
	require.NoError(t, err)
	require.Equal(t, domain.IdempotencyStatusCompleted, record.Status)
}

func TestServiceSyncWritesDoNotEnqueueWorkerJobs(t *testing.T) {
	ctx := context.Background()
	movies := newMemoryMovieRepo()
	jobs := newMemoryJobRepo()
	service := NewService(movies, jobs, newMemoryIdempotencyRepo())

	_, err := service.CreateMovie(ctx, domain.Movie{ID: 15, Title: "Sync", Year: "2026"}, "create-sync")
	require.NoError(t, err)

	_, err = jobs.AcquireNext(ctx, time.Now().UTC(), 30*time.Second)
	require.ErrorIs(t, err, domain.ErrNoPendingJobs)
}

func TestServiceJobRetryAndFailure(t *testing.T) {
	ctx := context.Background()
	movies := newMemoryMovieRepo()
	jobs := newMemoryJobRepo()
	service := NewService(movies, jobs, newMemoryIdempotencyRepo())
	now := time.Date(2026, 5, 21, 0, 0, 0, 0, time.UTC)
	service.WithClock(func() time.Time { return now })

	movies.createErrors = []error{errors.New("temporary mongodb outage")}
	job := domain.Job{
		ID:          "job-retry",
		Type:        domain.JobTypeCreateMovie,
		Payload:     &domain.Movie{ID: 20, Title: "Retry", Year: "2026"},
		Status:      domain.JobStatusPending,
		MaxAttempts: 5,
		NextRunAt:   now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	require.NoError(t, jobs.Create(ctx, job))

	err := service.ProcessMovieJob(ctx, job)
	require.Error(t, err)
	stored, err := jobs.Get(ctx, "job-retry")
	require.NoError(t, err)
	require.Equal(t, domain.JobStatusPending, stored.Status)
	require.Equal(t, 1, stored.Attempts)

	movies.createErrors = []error{errors.New("temporary mongodb outage")}
	job.ID = "job-fail"
	job.Attempts = 4
	require.NoError(t, jobs.Create(ctx, job))
	err = service.ProcessMovieJob(ctx, job)
	require.Error(t, err)
	stored, err = jobs.Get(ctx, "job-fail")
	require.NoError(t, err)
	require.Equal(t, domain.JobStatusFailed, stored.Status)
	require.Equal(t, 5, stored.Attempts)
}

func TestJobRepositoryDoesNotAcquireLockedJobTwice(t *testing.T) {
	ctx := context.Background()
	jobs := newMemoryJobRepo()
	now := time.Date(2026, 5, 21, 0, 0, 0, 0, time.UTC)
	require.NoError(t, jobs.Create(ctx, domain.Job{
		ID:          "job-locked",
		Type:        domain.JobTypeDeleteMovie,
		MovieID:     1,
		Status:      domain.JobStatusPending,
		MaxAttempts: 5,
		NextRunAt:   now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}))

	first, err := jobs.AcquireNext(ctx, now, 30*time.Second)
	require.NoError(t, err)
	require.Equal(t, "job-locked", first.ID)

	_, err = jobs.AcquireNext(ctx, now, 30*time.Second)
	require.ErrorIs(t, err, domain.ErrNoPendingJobs)
}

func TestJobRepositoryMarkProcessingRequiresClaimableJob(t *testing.T) {
	ctx := context.Background()
	jobs := newMemoryJobRepo()
	now := time.Date(2026, 5, 21, 0, 0, 0, 0, time.UTC)
	require.NoError(t, jobs.Create(ctx, domain.Job{
		ID:        "job-future",
		Type:      domain.JobTypeCreateMovie,
		Payload:   &domain.Movie{ID: 30, Title: "Future", Year: "2026"},
		Status:    domain.JobStatusPending,
		NextRunAt: now.Add(time.Minute),
	}))

	err := jobs.MarkProcessing(ctx, "job-future", now, now.Add(30*time.Second))
	require.ErrorIs(t, err, domain.ErrJobNotClaimable)
}

func TestServiceWithMocksListAndDuplicateCreate(t *testing.T) {
	ctx := context.Background()
	movies := new(mockMovieRepository)
	jobs := new(mockJobRepository)
	idem := new(mockIdempotencyRepository)
	service := NewService(movies, jobs, idem)

	movies.On("List", mock.Anything, int64(0), 20).Return([]domain.Movie{{ID: 1, Title: "Mocked", Year: "2026"}}, int64(0), nil).Once()
	list, _, err := service.ListMovies(ctx, 0, 20)
	require.NoError(t, err)
	require.Len(t, list, 1)
	movies.AssertExpectations(t)

	movie := domain.Movie{ID: 1, Title: "Mocked", Year: "2026"}
	movies.On("Create", mock.Anything, movie).Return(domain.ErrMovieAlreadyExists).Once()

	_, err = service.CreateMovie(ctx, movie, "")
	require.ErrorIs(t, err, domain.ErrMovieAlreadyExists)
	jobs.AssertExpectations(t)
	movies.AssertExpectations(t)
}

func sequenceIDs(ids ...string) func() string {
	index := 0
	return func() string {
		if index >= len(ids) {
			return "job-extra"
		}
		id := ids[index]
		index++
		return id
	}
}

type memoryMovieRepo struct {
	mu           sync.Mutex
	movies       map[int64]domain.Movie
	createErrors []error
}

func newMemoryMovieRepo() *memoryMovieRepo {
	return &memoryMovieRepo{movies: map[int64]domain.Movie{}}
}

func (r *memoryMovieRepo) List(ctx context.Context, cursor int64, limit int) ([]domain.Movie, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	movies := make([]domain.Movie, 0, len(r.movies))
	for _, movie := range r.movies {
		movies = append(movies, movie)
	}
	return movies, 0, nil
}

func (r *memoryMovieRepo) Get(ctx context.Context, id int64) (domain.Movie, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	movie, ok := r.movies[id]
	if !ok {
		return domain.Movie{}, domain.ErrMovieNotFound
	}
	return movie, nil
}

func (r *memoryMovieRepo) Create(ctx context.Context, movie domain.Movie) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.createErrors) > 0 {
		err := r.createErrors[0]
		r.createErrors = r.createErrors[1:]
		return err
	}
	if _, exists := r.movies[movie.ID]; exists {
		return domain.ErrMovieAlreadyExists
	}
	r.movies[movie.ID] = movie
	return nil
}

func (r *memoryMovieRepo) Delete(ctx context.Context, id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.movies[id]; !exists {
		return domain.ErrMovieNotFound
	}
	delete(r.movies, id)
	return nil
}

func (r *memoryMovieRepo) Count(ctx context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.movies)), nil
}

func (r *memoryMovieRepo) BulkCreate(ctx context.Context, movies []domain.Movie) error {
	for _, movie := range movies {
		if err := r.Create(ctx, movie); err != nil && !errors.Is(err, domain.ErrMovieAlreadyExists) {
			return err
		}
	}
	return nil
}

func (r *memoryMovieRepo) Ping(ctx context.Context) error { return nil }

type memoryJobRepo struct {
	mu   sync.Mutex
	jobs map[string]domain.Job
}

func newMemoryJobRepo() *memoryJobRepo {
	return &memoryJobRepo{jobs: map[string]domain.Job{}}
}

func (r *memoryJobRepo) Create(ctx context.Context, job domain.Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs[job.ID] = job
	return nil
}

func (r *memoryJobRepo) Get(ctx context.Context, id string) (domain.Job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return domain.Job{}, domain.ErrJobNotFound
	}
	return job, nil
}

func (r *memoryJobRepo) AcquireNext(ctx context.Context, now time.Time, lockFor time.Duration) (domain.Job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, job := range r.jobs {
		if job.Status != domain.JobStatusPending || job.NextRunAt.After(now) {
			continue
		}
		if job.LockedUntil != nil && job.LockedUntil.After(now) {
			continue
		}
		lockUntil := now.Add(lockFor)
		job.Status = domain.JobStatusProcessing
		job.LockedUntil = &lockUntil
		r.jobs[id] = job
		return job, nil
	}
	return domain.Job{}, domain.ErrNoPendingJobs
}

func (r *memoryJobRepo) MarkProcessing(ctx context.Context, id string, now time.Time, lockUntil time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return domain.ErrJobNotFound
	}
	if job.Status != domain.JobStatusPending || job.NextRunAt.After(now) {
		return domain.ErrJobNotClaimable
	}
	if job.LockedUntil != nil && job.LockedUntil.After(now) {
		return domain.ErrJobNotClaimable
	}
	job.Status = domain.JobStatusProcessing
	job.LockedUntil = &lockUntil
	job.UpdatedAt = now
	r.jobs[id] = job
	return nil
}

func (r *memoryJobRepo) MarkCompleted(ctx context.Context, id string, now time.Time) error {
	return r.update(id, func(job *domain.Job) {
		job.Status = domain.JobStatusCompleted
		job.CompletedAt = &now
		job.UpdatedAt = now
		job.LockedUntil = nil
	})
}

func (r *memoryJobRepo) MarkRetry(ctx context.Context, id string, attempts int, nextRunAt time.Time, lastError string, now time.Time) error {
	return r.update(id, func(job *domain.Job) {
		job.Status = domain.JobStatusPending
		job.Attempts = attempts
		job.NextRunAt = nextRunAt
		job.LastError = lastError
		job.LockedUntil = nil
		job.UpdatedAt = now
	})
}

func (r *memoryJobRepo) MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error {
	return r.update(id, func(job *domain.Job) {
		job.Status = domain.JobStatusFailed
		job.Attempts = attempts
		job.LastError = lastError
		job.LockedUntil = nil
		job.UpdatedAt = now
	})
}

func (r *memoryJobRepo) Release(ctx context.Context, id string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return domain.ErrJobNotFound
	}
	if job.Status != domain.JobStatusProcessing {
		return domain.ErrJobNotClaimable
	}
	job.Status = domain.JobStatusPending
	job.LockedUntil = nil
	job.UpdatedAt = now
	r.jobs[id] = job
	return nil
}

func (r *memoryJobRepo) update(id string, mutate func(*domain.Job)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return domain.ErrJobNotFound
	}
	mutate(&job)
	r.jobs[id] = job
	return nil
}

type memoryIdempotencyRepo struct {
	mu      sync.Mutex
	records map[string]domain.IdempotencyRecord
}

func newMemoryIdempotencyRepo() *memoryIdempotencyRepo {
	return &memoryIdempotencyRepo{records: map[string]domain.IdempotencyRecord{}}
}

func (r *memoryIdempotencyRepo) Get(ctx context.Context, key string) (domain.IdempotencyRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	record, ok := r.records[key]
	if !ok {
		return domain.IdempotencyRecord{}, domain.ErrIdempotencyNotFound
	}
	return record, nil
}

func (r *memoryIdempotencyRepo) Create(ctx context.Context, record domain.IdempotencyRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.records[record.Key]; exists {
		return domain.ErrIdempotencyConflict
	}
	r.records[record.Key] = record
	return nil
}

func (r *memoryIdempotencyRepo) Complete(ctx context.Context, key string, statusCode int, responseMovie *domain.Movie) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	record, ok := r.records[key]
	if !ok {
		return domain.ErrIdempotencyNotFound
	}
	record.Status = domain.IdempotencyStatusCompleted
	record.ResponseStatusCode = statusCode
	record.ResponseMovie = responseMovie
	r.records[key] = record
	return nil
}

func (r *memoryIdempotencyRepo) Fail(ctx context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	record, ok := r.records[key]
	if !ok {
		return domain.ErrIdempotencyNotFound
	}
	record.Status = domain.IdempotencyStatusFailed
	r.records[key] = record
	return nil
}

type mockMovieRepository struct{ mock.Mock }

func (m *mockMovieRepository) List(ctx context.Context, cursor int64, limit int) ([]domain.Movie, int64, error) {
	args := m.Called(ctx, cursor, limit)
	return args.Get(0).([]domain.Movie), args.Get(1).(int64), args.Error(2)
}
func (m *mockMovieRepository) Get(ctx context.Context, id int64) (domain.Movie, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(domain.Movie), args.Error(1)
}
func (m *mockMovieRepository) Create(ctx context.Context, movie domain.Movie) error {
	args := m.Called(ctx, movie)
	return args.Error(0)
}
func (m *mockMovieRepository) Delete(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}
func (m *mockMovieRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}
func (m *mockMovieRepository) BulkCreate(ctx context.Context, movies []domain.Movie) error {
	args := m.Called(ctx, movies)
	return args.Error(0)
}
func (m *mockMovieRepository) Ping(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

type mockJobRepository struct{ mock.Mock }

func (m *mockJobRepository) Create(ctx context.Context, job domain.Job) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}
func (m *mockJobRepository) Get(ctx context.Context, id string) (domain.Job, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(domain.Job), args.Error(1)
}
func (m *mockJobRepository) AcquireNext(ctx context.Context, now time.Time, lockFor time.Duration) (domain.Job, error) {
	args := m.Called(ctx, now, lockFor)
	return args.Get(0).(domain.Job), args.Error(1)
}
func (m *mockJobRepository) MarkProcessing(ctx context.Context, id string, now time.Time, lockUntil time.Time) error {
	args := m.Called(ctx, id, now, lockUntil)
	return args.Error(0)
}
func (m *mockJobRepository) MarkCompleted(ctx context.Context, id string, now time.Time) error {
	args := m.Called(ctx, id, now)
	return args.Error(0)
}
func (m *mockJobRepository) MarkRetry(ctx context.Context, id string, attempts int, nextRunAt time.Time, lastError string, now time.Time) error {
	args := m.Called(ctx, id, attempts, nextRunAt, lastError, now)
	return args.Error(0)
}
func (m *mockJobRepository) MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error {
	args := m.Called(ctx, id, attempts, lastError, now)
	return args.Error(0)
}
func (m *mockJobRepository) Release(ctx context.Context, id string, now time.Time) error {
	args := m.Called(ctx, id, now)
	return args.Error(0)
}

type mockIdempotencyRepository struct{ mock.Mock }

func (m *mockIdempotencyRepository) Get(ctx context.Context, key string) (domain.IdempotencyRecord, error) {
	args := m.Called(ctx, key)
	return args.Get(0).(domain.IdempotencyRecord), args.Error(1)
}
func (m *mockIdempotencyRepository) Create(ctx context.Context, record domain.IdempotencyRecord) error {
	args := m.Called(ctx, record)
	return args.Error(0)
}
func (m *mockIdempotencyRepository) Complete(ctx context.Context, key string, statusCode int, responseMovie *domain.Movie) error {
	args := m.Called(ctx, key, statusCode, responseMovie)
	return args.Error(0)
}
func (m *mockIdempotencyRepository) Fail(ctx context.Context, key string) error {
	args := m.Called(ctx, key)
	return args.Error(0)
}
