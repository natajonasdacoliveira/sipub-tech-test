package domain

import "time"

type IdempotencyStatus string

const (
	IdempotencyStatusProcessing IdempotencyStatus = "PROCESSING"
	IdempotencyStatusCompleted  IdempotencyStatus = "COMPLETED"
	IdempotencyStatusFailed     IdempotencyStatus = "FAILED"
)

type IdempotencyRecord struct {
	Key                string
	Operation          JobType
	RequestHash        string
	Status             IdempotencyStatus
	ResponseStatusCode int
	ResponseMovie      *Movie
	JobID              string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}
