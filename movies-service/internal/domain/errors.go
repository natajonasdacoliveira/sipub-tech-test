package domain

import "errors"

var (
	ErrMovieNotFound        = errors.New("movie not found")
	ErrMovieAlreadyExists   = errors.New("movie already exists")
	ErrInvalidMovie         = errors.New("invalid movie")
	ErrInvalidID            = errors.New("invalid movie id")
	ErrIdempotencyConflict  = errors.New("idempotency key reused with different request")
	ErrIdempotencyNotFound  = errors.New("idempotency key not found")
	ErrJobNotFound          = errors.New("job not found")
	ErrJobAlreadyCompleted  = errors.New("job already completed")
	ErrJobInProgress        = errors.New("job is still processing")
	ErrJobNotClaimable      = errors.New("job is not available for processing")
	ErrNoPendingJobs        = errors.New("no pending jobs")
	ErrNoPendingOutboxEvent = errors.New("no pending outbox events")
	ErrTransient            = errors.New("transient failure")
)
