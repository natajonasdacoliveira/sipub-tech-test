package dynamodb

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

type MovieRepository struct {
	client *dynamodb.Client
	table  string
}

type movieItem struct {
	ID        int64  `dynamodbav:"id"`
	Title     string `dynamodbav:"title"`
	Year      string `dynamodbav:"year"`
	CreatedAt string `dynamodbav:"created_at"`
	UpdatedAt string `dynamodbav:"updated_at"`
}

func NewMovieRepository(client *dynamodb.Client, table string) *MovieRepository {
	return &MovieRepository{client: client, table: table}
}

func (r *MovieRepository) List(ctx context.Context) ([]domain.Movie, error) {
	out, err := r.client.Scan(ctx, &dynamodb.ScanInput{TableName: aws.String(r.table)})
	if err != nil {
		return nil, err
	}
	movies := make([]domain.Movie, 0, len(out.Items))
	for _, item := range out.Items {
		var doc movieItem
		if err := attributevalue.UnmarshalMap(item, &doc); err != nil {
			return nil, err
		}
		movies = append(movies, doc.toDomain())
	}
	return movies, nil
}

func (r *MovieRepository) Get(ctx context.Context, id int64) (domain.Movie, error) {
	out, err := r.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.table),
		Key:       movieKey(id),
	})
	if err != nil {
		return domain.Movie{}, err
	}
	if len(out.Item) == 0 {
		return domain.Movie{}, domain.ErrMovieNotFound
	}
	var doc movieItem
	if err := attributevalue.UnmarshalMap(out.Item, &doc); err != nil {
		return domain.Movie{}, err
	}
	return doc.toDomain(), nil
}

func (r *MovieRepository) Create(ctx context.Context, movie domain.Movie) error {
	item, err := attributevalue.MarshalMap(movieToItem(movie))
	if err != nil {
		return err
	}
	_, err = r.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.table),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(id)"),
	})
	if isConditionalCheck(err) {
		return domain.ErrMovieAlreadyExists
	}
	return err
}

func (r *MovieRepository) Delete(ctx context.Context, id int64) error {
	_, err := r.client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:           aws.String(r.table),
		Key:                 movieKey(id),
		ConditionExpression: aws.String("attribute_exists(id)"),
	})
	if isConditionalCheck(err) {
		return domain.ErrMovieNotFound
	}
	return err
}

func (r *MovieRepository) Count(ctx context.Context) (int64, error) {
	out, err := r.client.Scan(ctx, &dynamodb.ScanInput{
		TableName: aws.String(r.table),
		Select:    types.SelectCount,
	})
	if err != nil {
		return 0, err
	}
	return int64(out.Count), nil
}

func (r *MovieRepository) BulkCreate(ctx context.Context, movies []domain.Movie) error {
	for _, movie := range movies {
		err := r.Create(ctx, movie)
		if err != nil && !errors.Is(err, domain.ErrMovieAlreadyExists) {
			return err
		}
	}
	return nil
}

func (r *MovieRepository) Ping(ctx context.Context) error {
	_, err := r.client.ListTables(ctx, &dynamodb.ListTablesInput{Limit: aws.Int32(1)})
	return err
}

func movieToItem(movie domain.Movie) movieItem {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return movieItem{ID: movie.ID, Title: movie.Title, Year: movie.Year, CreatedAt: now, UpdatedAt: now}
}

func (d movieItem) toDomain() domain.Movie {
	return domain.Movie{ID: d.ID, Title: d.Title, Year: d.Year}
}

func movieKey(id int64) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{"id": &types.AttributeValueMemberN{Value: strconv.FormatInt(id, 10)}}
}

func isConditionalCheck(err error) bool {
	var conditional *types.ConditionalCheckFailedException
	return errors.As(err, &conditional)
}
