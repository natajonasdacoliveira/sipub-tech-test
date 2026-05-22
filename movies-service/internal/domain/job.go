package domain

import "time"

type JobType string

const (
	JobTypeCreateMovie JobType = "CREATE_MOVIE"
	JobTypeDeleteMovie JobType = "DELETE_MOVIE"
	JobTypeSeedMovies  JobType = "SEED_MOVIES"
)

type JobStatus string

const (
	JobStatusPending    JobStatus = "PENDING"
	JobStatusProcessing JobStatus = "PROCESSING"
	JobStatusCompleted  JobStatus = "COMPLETED"
	JobStatusFailed     JobStatus = "FAILED"
	JobStatusCancelled  JobStatus = "CANCELLED"
)

type Job struct {
	ID             string
	Type           JobType
	IdempotencyKey string
	MovieID        int64
	Payload        *Movie
	Status         JobStatus
	Attempts       int
	MaxAttempts    int
	LastError      string
	NextRunAt      time.Time
	LockedUntil    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	CompletedAt    *time.Time
}
