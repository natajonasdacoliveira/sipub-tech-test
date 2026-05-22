package mongodb

import (
	"context"
	"errors"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type IdempotencyRepository struct {
	collection *mongo.Collection
}

type idempotencyDoc struct {
	Key                string    `bson:"key"`
	Operation          string    `bson:"operation"`
	RequestHash        string    `bson:"request_hash"`
	Status             string    `bson:"status"`
	ResponseStatusCode int       `bson:"response_status_code,omitempty"`
	ResponseMovie      *movieDoc `bson:"response,omitempty"`
	JobID              string    `bson:"job_id"`
	CreatedAt          time.Time `bson:"created_at"`
	UpdatedAt          time.Time `bson:"updated_at"`
}

func NewIdempotencyRepository(db *mongo.Database) *IdempotencyRepository {
	return &IdempotencyRepository{collection: db.Collection("idempotency_keys")}
}

func (r *IdempotencyRepository) Get(ctx context.Context, key string) (domain.IdempotencyRecord, error) {
	var doc idempotencyDoc
	err := r.collection.FindOne(ctx, bson.M{"key": key}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.IdempotencyRecord{}, domain.ErrIdempotencyNotFound
	}
	if err != nil {
		return domain.IdempotencyRecord{}, err
	}
	return doc.toDomain(), nil
}

func (r *IdempotencyRepository) Create(ctx context.Context, record domain.IdempotencyRecord) error {
	_, err := r.collection.InsertOne(ctx, idempotencyToDoc(record))
	if mongo.IsDuplicateKeyError(err) {
		return domain.ErrIdempotencyConflict
	}
	return err
}

func (r *IdempotencyRepository) Complete(ctx context.Context, key string, statusCode int, responseMovie *domain.Movie) error {
	var response *movieDoc
	if responseMovie != nil {
		response = &movieDoc{ID: responseMovie.ID, Title: responseMovie.Title, Year: responseMovie.Year}
	}
	result, err := r.collection.UpdateOne(ctx, bson.M{"key": key}, bson.M{"$set": bson.M{
		"status":               string(domain.IdempotencyStatusCompleted),
		"response_status_code": statusCode,
		"response":             response,
		"updated_at":           time.Now().UTC(),
	}})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return domain.ErrIdempotencyNotFound
	}
	return nil
}

func (r *IdempotencyRepository) Fail(ctx context.Context, key string) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{"key": key}, bson.M{"$set": bson.M{
		"status":     string(domain.IdempotencyStatusFailed),
		"updated_at": time.Now().UTC(),
	}})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return domain.ErrIdempotencyNotFound
	}
	return nil
}

func idempotencyToDoc(record domain.IdempotencyRecord) idempotencyDoc {
	var response *movieDoc
	if record.ResponseMovie != nil {
		response = &movieDoc{ID: record.ResponseMovie.ID, Title: record.ResponseMovie.Title, Year: record.ResponseMovie.Year}
	}
	return idempotencyDoc{
		Key:                record.Key,
		Operation:          string(record.Operation),
		RequestHash:        record.RequestHash,
		Status:             string(record.Status),
		ResponseStatusCode: record.ResponseStatusCode,
		ResponseMovie:      response,
		JobID:              record.JobID,
		CreatedAt:          record.CreatedAt,
		UpdatedAt:          record.UpdatedAt,
	}
}

func (d idempotencyDoc) toDomain() domain.IdempotencyRecord {
	var response *domain.Movie
	if d.ResponseMovie != nil {
		movie := d.ResponseMovie.toDomain()
		response = &movie
	}
	return domain.IdempotencyRecord{
		Key:                d.Key,
		Operation:          domain.JobType(d.Operation),
		RequestHash:        d.RequestHash,
		Status:             domain.IdempotencyStatus(d.Status),
		ResponseStatusCode: d.ResponseStatusCode,
		ResponseMovie:      response,
		JobID:              d.JobID,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
	}
}
