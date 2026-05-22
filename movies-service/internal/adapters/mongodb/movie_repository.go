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

type MovieRepository struct {
	db         *mongo.Database
	collection *mongo.Collection
}

type movieDoc struct {
	ID        int64     `bson:"id"`
	Title     string    `bson:"title"`
	Year      string    `bson:"year"`
	CreatedAt time.Time `bson:"created_at"`
	UpdatedAt time.Time `bson:"updated_at"`
}

func NewMovieRepository(db *mongo.Database) *MovieRepository {
	return &MovieRepository{db: db, collection: db.Collection("movies")}
}

func (r *MovieRepository) List(ctx context.Context) ([]domain.Movie, error) {
	cursor, err := r.collection.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var docs []movieDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	movies := make([]domain.Movie, 0, len(docs))
	for _, doc := range docs {
		movies = append(movies, doc.toDomain())
	}
	return movies, nil
}

func (r *MovieRepository) Get(ctx context.Context, id int64) (domain.Movie, error) {
	var doc movieDoc
	err := r.collection.FindOne(ctx, bson.M{"id": id}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.Movie{}, domain.ErrMovieNotFound
	}
	if err != nil {
		return domain.Movie{}, err
	}
	return doc.toDomain(), nil
}

func (r *MovieRepository) Create(ctx context.Context, movie domain.Movie) error {
	now := time.Now().UTC()
	doc := movieDoc{
		ID:        movie.ID,
		Title:     movie.Title,
		Year:      movie.Year,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := r.collection.InsertOne(ctx, doc)
	if mongo.IsDuplicateKeyError(err) {
		return domain.ErrMovieAlreadyExists
	}
	return err
}

func (r *MovieRepository) Delete(ctx context.Context, id int64) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"id": id})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return domain.ErrMovieNotFound
	}
	return nil
}

func (r *MovieRepository) Count(ctx context.Context) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{})
}

func (r *MovieRepository) BulkCreate(ctx context.Context, movies []domain.Movie) error {
	if len(movies) == 0 {
		return nil
	}
	now := time.Now().UTC()
	docs := make([]any, 0, len(movies))
	for _, movie := range movies {
		docs = append(docs, movieDoc{
			ID:        movie.ID,
			Title:     movie.Title,
			Year:      movie.Year,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	_, err := r.collection.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}
	return err
}

func (r *MovieRepository) Ping(ctx context.Context) error {
	return r.db.Client().Ping(ctx, nil)
}

func (d movieDoc) toDomain() domain.Movie {
	return domain.Movie{ID: d.ID, Title: d.Title, Year: d.Year}
}
