package mongodb

import (
	"context"
	"errors"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type JobRepository struct {
	collection *mongo.Collection
}

type jobDoc struct {
	ID             string     `bson:"_id"`
	Type           string     `bson:"type"`
	IdempotencyKey string     `bson:"idempotency_key,omitempty"`
	MovieID        int64      `bson:"movie_id"`
	Payload        *movieDoc  `bson:"payload,omitempty"`
	Status         string     `bson:"status"`
	Attempts       int        `bson:"attempts"`
	MaxAttempts    int        `bson:"max_attempts"`
	LastError      string     `bson:"last_error,omitempty"`
	NextRunAt      time.Time  `bson:"next_run_at"`
	LockedUntil    *time.Time `bson:"locked_until,omitempty"`
	CreatedAt      time.Time  `bson:"created_at"`
	UpdatedAt      time.Time  `bson:"updated_at"`
	CompletedAt    *time.Time `bson:"completed_at,omitempty"`
}

func NewJobRepository(db *mongo.Database) *JobRepository {
	return &JobRepository{collection: db.Collection("movie_jobs")}
}

func (r *JobRepository) Create(ctx context.Context, job domain.Job) error {
	_, err := r.collection.InsertOne(ctx, jobToDoc(job))
	return err
}

func (r *JobRepository) Get(ctx context.Context, id string) (domain.Job, error) {
	var doc jobDoc
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.Job{}, domain.ErrJobNotFound
	}
	if err != nil {
		return domain.Job{}, err
	}
	return doc.toDomain(), nil
}

func (r *JobRepository) AcquireNext(ctx context.Context, now time.Time, lockFor time.Duration) (domain.Job, error) {
	filter := bson.M{
		"status":      string(domain.JobStatusPending),
		"next_run_at": bson.M{"$lte": now},
		"$or": []bson.M{
			{"locked_until": bson.M{"$exists": false}},
			{"locked_until": nil},
			{"locked_until": bson.M{"$lt": now}},
		},
	}
	update := bson.M{"$set": bson.M{
		"status":       string(domain.JobStatusProcessing),
		"locked_until": now.Add(lockFor),
		"updated_at":   now,
	}}
	opts := options.FindOneAndUpdate().
		SetSort(bson.D{{Key: "next_run_at", Value: 1}}).
		SetReturnDocument(options.After)

	var doc jobDoc
	err := r.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.Job{}, domain.ErrNoPendingJobs
	}
	if err != nil {
		return domain.Job{}, err
	}
	return doc.toDomain(), nil
}

func (r *JobRepository) MarkProcessing(ctx context.Context, id string, now time.Time, lockUntil time.Time) error {
	filter := bson.M{
		"_id":         id,
		"status":      string(domain.JobStatusPending),
		"next_run_at": bson.M{"$lte": now},
		"$or": []bson.M{
			{"locked_until": bson.M{"$exists": false}},
			{"locked_until": nil},
			{"locked_until": bson.M{"$lt": now}},
		},
	}
	result, err := r.collection.UpdateOne(ctx, filter, bson.M{"$set": bson.M{
		"status":       string(domain.JobStatusProcessing),
		"locked_until": lockUntil,
		"updated_at":   now,
	}})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return domain.ErrJobNotClaimable
	}
	return nil
}

func (r *JobRepository) MarkCompleted(ctx context.Context, id string, now time.Time) error {
	return r.update(ctx, id, bson.M{"$set": bson.M{
		"status":       string(domain.JobStatusCompleted),
		"locked_until": nil,
		"updated_at":   now,
		"completed_at": now,
	}})
}

func (r *JobRepository) MarkRetry(ctx context.Context, id string, attempts int, nextRunAt time.Time, lastError string, now time.Time) error {
	return r.update(ctx, id, bson.M{"$set": bson.M{
		"status":       string(domain.JobStatusPending),
		"attempts":     attempts,
		"last_error":   lastError,
		"next_run_at":  nextRunAt,
		"locked_until": nil,
		"updated_at":   now,
	}})
}

func (r *JobRepository) MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error {
	return r.update(ctx, id, bson.M{"$set": bson.M{
		"status":       string(domain.JobStatusFailed),
		"attempts":     attempts,
		"last_error":   lastError,
		"locked_until": nil,
		"updated_at":   now,
	}})
}

func (r *JobRepository) Release(ctx context.Context, id string, now time.Time) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{
		"_id":    id,
		"status": string(domain.JobStatusProcessing),
	}, bson.M{"$set": bson.M{
		"status":       string(domain.JobStatusPending),
		"locked_until": nil,
		"updated_at":   now,
	}})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return domain.ErrJobNotClaimable
	}
	return nil
}

func (r *JobRepository) update(ctx context.Context, id string, update bson.M) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": id}, update)
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return domain.ErrJobNotFound
	}
	return nil
}

func jobToDoc(job domain.Job) jobDoc {
	var payload *movieDoc
	if job.Payload != nil {
		payload = &movieDoc{ID: job.Payload.ID, Title: job.Payload.Title, Year: job.Payload.Year}
	}
	return jobDoc{
		ID:             job.ID,
		Type:           string(job.Type),
		IdempotencyKey: job.IdempotencyKey,
		MovieID:        job.MovieID,
		Payload:        payload,
		Status:         string(job.Status),
		Attempts:       job.Attempts,
		MaxAttempts:    job.MaxAttempts,
		LastError:      job.LastError,
		NextRunAt:      job.NextRunAt,
		LockedUntil:    job.LockedUntil,
		CreatedAt:      job.CreatedAt,
		UpdatedAt:      job.UpdatedAt,
		CompletedAt:    job.CompletedAt,
	}
}

func (d jobDoc) toDomain() domain.Job {
	var payload *domain.Movie
	if d.Payload != nil {
		movie := d.Payload.toDomain()
		payload = &movie
	}
	return domain.Job{
		ID:             d.ID,
		Type:           domain.JobType(d.Type),
		IdempotencyKey: d.IdempotencyKey,
		MovieID:        d.MovieID,
		Payload:        payload,
		Status:         domain.JobStatus(d.Status),
		Attempts:       d.Attempts,
		MaxAttempts:    d.MaxAttempts,
		LastError:      d.LastError,
		NextRunAt:      d.NextRunAt,
		LockedUntil:    d.LockedUntil,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
		CompletedAt:    d.CompletedAt,
	}
}
