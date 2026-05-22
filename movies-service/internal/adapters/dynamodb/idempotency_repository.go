package dynamodb

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

type IdempotencyRepository struct {
	client *dynamodb.Client
	table  string
}

type idempotencyItem struct {
	Key                string     `dynamodbav:"key"`
	Operation          string     `dynamodbav:"operation"`
	RequestHash        string     `dynamodbav:"request_hash"`
	Status             string     `dynamodbav:"status"`
	ResponseStatusCode int        `dynamodbav:"response_status_code,omitempty"`
	ResponseMovie      *movieItem `dynamodbav:"response,omitempty"`
	JobID              string     `dynamodbav:"job_id"`
	CreatedAt          string     `dynamodbav:"created_at"`
	UpdatedAt          string     `dynamodbav:"updated_at"`
}

func NewIdempotencyRepository(client *dynamodb.Client, table string) *IdempotencyRepository {
	return &IdempotencyRepository{client: client, table: table}
}

func (r *IdempotencyRepository) Get(ctx context.Context, key string) (domain.IdempotencyRecord, error) {
	out, err := r.client.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(r.table), Key: stringKey("key", key)})
	if err != nil {
		return domain.IdempotencyRecord{}, err
	}
	if len(out.Item) == 0 {
		return domain.IdempotencyRecord{}, domain.ErrIdempotencyNotFound
	}
	var item idempotencyItem
	if err := attributevalue.UnmarshalMap(out.Item, &item); err != nil {
		return domain.IdempotencyRecord{}, err
	}
	return item.toDomain()
}

func (r *IdempotencyRepository) Create(ctx context.Context, record domain.IdempotencyRecord) error {
	item, err := attributevalue.MarshalMap(idempotencyToItem(record))
	if err != nil {
		return err
	}
	_, err = r.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.table),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(#key)"),
		ExpressionAttributeNames: map[string]string{
			"#key": "key",
		},
	})
	if isConditionalCheck(err) {
		return domain.ErrIdempotencyConflict
	}
	return err
}

func (r *IdempotencyRepository) Complete(ctx context.Context, key string, statusCode int, responseMovie *domain.Movie) error {
	values := map[string]types.AttributeValue{
		":status":      &types.AttributeValueMemberS{Value: string(domain.IdempotencyStatusCompleted)},
		":status_code": &types.AttributeValueMemberN{Value: intString(statusCode)},
		":updated_at":  &types.AttributeValueMemberS{Value: formatTime(time.Now().UTC())},
	}
	if responseMovie == nil {
		values[":response"] = &types.AttributeValueMemberNULL{Value: true}
	} else {
		attrs, err := attributevalue.Marshal(movieToItem(*responseMovie))
		if err != nil {
			return err
		}
		values[":response"] = attrs
	}
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("key", key),
		ExpressionAttributeNames: map[string]string{
			"#key":      "key",
			"#response": "response",
			"#status":   "status",
		},
		ExpressionAttributeValues: values,
		UpdateExpression:          aws.String("SET #status = :status, response_status_code = :status_code, #response = :response, updated_at = :updated_at"),
		ConditionExpression:       aws.String("attribute_exists(#key)"),
	})
	if isConditionalCheck(err) {
		return domain.ErrIdempotencyNotFound
	}
	return err
}

func (r *IdempotencyRepository) Fail(ctx context.Context, key string) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("key", key),
		ExpressionAttributeNames: map[string]string{
			"#key":    "key",
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":     &types.AttributeValueMemberS{Value: string(domain.IdempotencyStatusFailed)},
			":updated_at": &types.AttributeValueMemberS{Value: formatTime(time.Now().UTC())},
		},
		UpdateExpression:    aws.String("SET #status = :status, updated_at = :updated_at"),
		ConditionExpression: aws.String("attribute_exists(#key)"),
	})
	if isConditionalCheck(err) {
		return domain.ErrIdempotencyNotFound
	}
	return err
}

func idempotencyToItem(record domain.IdempotencyRecord) idempotencyItem {
	var response *movieItem
	if record.ResponseMovie != nil {
		item := movieToItem(*record.ResponseMovie)
		response = &item
	}
	return idempotencyItem{
		Key:                record.Key,
		Operation:          string(record.Operation),
		RequestHash:        record.RequestHash,
		Status:             string(record.Status),
		ResponseStatusCode: record.ResponseStatusCode,
		ResponseMovie:      response,
		JobID:              record.JobID,
		CreatedAt:          formatTime(record.CreatedAt),
		UpdatedAt:          formatTime(record.UpdatedAt),
	}
}

func (d idempotencyItem) toDomain() (domain.IdempotencyRecord, error) {
	var response *domain.Movie
	if d.ResponseMovie != nil {
		movie := d.ResponseMovie.toDomain()
		response = &movie
	}
	createdAt, err := parseTime(d.CreatedAt)
	if err != nil {
		return domain.IdempotencyRecord{}, err
	}
	updatedAt, err := parseTime(d.UpdatedAt)
	if err != nil {
		return domain.IdempotencyRecord{}, err
	}
	return domain.IdempotencyRecord{
		Key:                d.Key,
		Operation:          domain.JobType(d.Operation),
		RequestHash:        d.RequestHash,
		Status:             domain.IdempotencyStatus(d.Status),
		ResponseStatusCode: d.ResponseStatusCode,
		ResponseMovie:      response,
		JobID:              d.JobID,
		CreatedAt:          createdAt,
		UpdatedAt:          updatedAt,
	}, nil
}
