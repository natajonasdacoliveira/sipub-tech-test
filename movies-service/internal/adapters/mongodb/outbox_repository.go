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

type OutboxRepository struct {
	collection *mongo.Collection
}

type outboxDoc struct {
	ID            string     `bson:"_id"`
	EventType     string     `bson:"event_type"`
	AggregateType string     `bson:"aggregate_type"`
	AggregateID   string     `bson:"aggregate_id"`
	Payload       []byte     `bson:"payload"`
	Status        string     `bson:"status"`
	Attempts      int        `bson:"attempts"`
	MaxAttempts   int        `bson:"max_attempts"`
	LastError     string     `bson:"last_error,omitempty"`
	NextRunAt     time.Time  `bson:"next_run_at"`
	LockedUntil   *time.Time `bson:"locked_until,omitempty"`
	CreatedAt     time.Time  `bson:"created_at"`
	UpdatedAt     time.Time  `bson:"updated_at"`
	PublishedAt   *time.Time `bson:"published_at,omitempty"`
}

func NewOutboxRepository(db *mongo.Database) *OutboxRepository {
	return &OutboxRepository{collection: db.Collection("outbox_events")}
}

func (r *OutboxRepository) Append(ctx context.Context, event domain.OutboxEvent) error {
	_, err := r.collection.InsertOne(ctx, outboxToDoc(event))
	return err
}

func (r *OutboxRepository) AcquireNext(ctx context.Context, now time.Time, lockFor time.Duration) (domain.OutboxEvent, error) {
	filter := bson.M{
		"status":      string(domain.OutboxStatusPending),
		"next_run_at": bson.M{"$lte": now},
		"$or": []bson.M{
			{"locked_until": bson.M{"$exists": false}},
			{"locked_until": nil},
			{"locked_until": bson.M{"$lt": now}},
		},
	}
	update := bson.M{"$set": bson.M{
		"locked_until": now.Add(lockFor),
		"updated_at":   now,
	}}
	opts := options.FindOneAndUpdate().
		SetSort(bson.D{{Key: "next_run_at", Value: 1}}).
		SetReturnDocument(options.After)

	var doc outboxDoc
	err := r.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.OutboxEvent{}, domain.ErrNoPendingOutboxEvent
	}
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	return doc.toDomain(), nil
}

func (r *OutboxRepository) MarkPublished(ctx context.Context, id string, now time.Time) error {
	return r.update(ctx, id, bson.M{"$set": bson.M{
		"status":       string(domain.OutboxStatusPublished),
		"locked_until": nil,
		"updated_at":   now,
		"published_at": now,
	}})
}

func (r *OutboxRepository) MarkRetry(ctx context.Context, id string, attempts int, nextRunAt time.Time, lastError string, now time.Time) error {
	return r.update(ctx, id, bson.M{"$set": bson.M{
		"status":       string(domain.OutboxStatusPending),
		"attempts":     attempts,
		"last_error":   lastError,
		"next_run_at":  nextRunAt,
		"locked_until": nil,
		"updated_at":   now,
	}})
}

func (r *OutboxRepository) MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error {
	return r.update(ctx, id, bson.M{"$set": bson.M{
		"status":       string(domain.OutboxStatusFailed),
		"attempts":     attempts,
		"last_error":   lastError,
		"locked_until": nil,
		"updated_at":   now,
	}})
}

func (r *OutboxRepository) update(ctx context.Context, id string, update bson.M) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": id}, update)
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return domain.ErrJobNotFound
	}
	return nil
}

func outboxToDoc(event domain.OutboxEvent) outboxDoc {
	return outboxDoc{
		ID:            event.ID,
		EventType:     event.EventType,
		AggregateType: event.AggregateType,
		AggregateID:   event.AggregateID,
		Payload:       event.Payload,
		Status:        string(event.Status),
		Attempts:      event.Attempts,
		MaxAttempts:   event.MaxAttempts,
		LastError:     event.LastError,
		NextRunAt:     event.NextRunAt,
		LockedUntil:   event.LockedUntil,
		CreatedAt:     event.CreatedAt,
		UpdatedAt:     event.UpdatedAt,
		PublishedAt:   event.PublishedAt,
	}
}

func (d outboxDoc) toDomain() domain.OutboxEvent {
	return domain.OutboxEvent{
		ID:            d.ID,
		EventType:     d.EventType,
		AggregateType: d.AggregateType,
		AggregateID:   d.AggregateID,
		Payload:       d.Payload,
		Status:        domain.OutboxStatus(d.Status),
		Attempts:      d.Attempts,
		MaxAttempts:   d.MaxAttempts,
		LastError:     d.LastError,
		NextRunAt:     d.NextRunAt,
		LockedUntil:   d.LockedUntil,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
		PublishedAt:   d.PublishedAt,
	}
}
