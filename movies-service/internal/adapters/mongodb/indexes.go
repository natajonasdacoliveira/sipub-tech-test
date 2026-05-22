package mongodb

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	definitions := map[string][]mongo.IndexModel{
		"movies": {
			{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetUnique(true).SetName("movies_id_unique")},
		},
		"movie_jobs": {
			{Keys: bson.D{{Key: "status", Value: 1}}, Options: options.Index().SetName("movie_jobs_status")},
			{Keys: bson.D{{Key: "next_run_at", Value: 1}}, Options: options.Index().SetName("movie_jobs_next_run_at")},
			{Keys: bson.D{{Key: "locked_until", Value: 1}}, Options: options.Index().SetName("movie_jobs_locked_until")},
			{Keys: bson.D{{Key: "idempotency_key", Value: 1}}, Options: options.Index().SetName("movie_jobs_idempotency_key")},
			{Keys: bson.D{{Key: "type", Value: 1}, {Key: "movie_id", Value: 1}}, Options: options.Index().SetName("movie_jobs_type_movie_id")},
		},
		"idempotency_keys": {
			{Keys: bson.D{{Key: "key", Value: 1}}, Options: options.Index().SetUnique(true).SetName("idempotency_key_unique")},
			{Keys: bson.D{{Key: "created_at", Value: 1}}, Options: options.Index().SetName("idempotency_created_at")},
		},
		"outbox_events": {
			{Keys: bson.D{{Key: "status", Value: 1}}, Options: options.Index().SetName("outbox_status")},
			{Keys: bson.D{{Key: "next_run_at", Value: 1}}, Options: options.Index().SetName("outbox_next_run_at")},
			{Keys: bson.D{{Key: "locked_until", Value: 1}}, Options: options.Index().SetName("outbox_locked_until")},
		},
		"seed_locks": {
			{Keys: bson.D{{Key: "key", Value: 1}}, Options: options.Index().SetUnique(true).SetName("seed_locks_key_unique")},
		},
	}
	for collection, indexes := range definitions {
		if _, err := db.Collection(collection).Indexes().CreateMany(ctx, indexes); err != nil {
			return err
		}
	}
	return nil
}
