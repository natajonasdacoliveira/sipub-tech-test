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

type OutboxRepository struct {
	client *dynamodb.Client
	table  string
}

type outboxItem struct {
	ID            string `dynamodbav:"id"`
	EventType     string `dynamodbav:"event_type"`
	AggregateType string `dynamodbav:"aggregate_type"`
	AggregateID   string `dynamodbav:"aggregate_id"`
	Payload       []byte `dynamodbav:"payload"`
	Status        string `dynamodbav:"status"`
	Attempts      int    `dynamodbav:"attempts"`
	MaxAttempts   int    `dynamodbav:"max_attempts"`
	LastError     string `dynamodbav:"last_error,omitempty"`
	NextRunAt     string `dynamodbav:"next_run_at"`
	LockedUntil   string `dynamodbav:"locked_until,omitempty"`
	CreatedAt     string `dynamodbav:"created_at"`
	UpdatedAt     string `dynamodbav:"updated_at"`
	PublishedAt   string `dynamodbav:"published_at,omitempty"`
}

func NewOutboxRepository(client *dynamodb.Client, table string) *OutboxRepository {
	return &OutboxRepository{client: client, table: table}
}

func (r *OutboxRepository) Append(ctx context.Context, event domain.OutboxEvent) error {
	item, err := attributevalue.MarshalMap(outboxToItem(event))
	if err != nil {
		return err
	}
	_, err = r.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.table),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(id)"),
	})
	return err
}

func (r *OutboxRepository) AcquireNext(ctx context.Context, now time.Time, lockFor time.Duration) (domain.OutboxEvent, error) {
	out, err := r.client.Scan(ctx, &dynamodb.ScanInput{TableName: aws.String(r.table)})
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	for _, attrs := range out.Items {
		event, err := outboxFromAttrs(attrs)
		if err != nil {
			return domain.OutboxEvent{}, err
		}
		if event.Status != domain.OutboxStatusPending || event.NextRunAt.After(now) {
			continue
		}
		if event.LockedUntil != nil && event.LockedUntil.After(now) {
			continue
		}
		lockUntil := now.Add(lockFor)
		err = r.lock(ctx, event.ID, now, lockUntil)
		if isConditionalCheck(err) {
			continue
		}
		if err != nil {
			return domain.OutboxEvent{}, err
		}
		event.LockedUntil = &lockUntil
		return event, nil
	}
	return domain.OutboxEvent{}, domain.ErrNoPendingOutboxEvent
}

func (r *OutboxRepository) MarkPublished(ctx context.Context, id string, now time.Time) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":       &types.AttributeValueMemberS{Value: string(domain.OutboxStatusPublished)},
			":updated_at":   &types.AttributeValueMemberS{Value: formatTime(now)},
			":published_at": &types.AttributeValueMemberS{Value: formatTime(now)},
		},
		UpdateExpression:    aws.String("SET #status = :status, updated_at = :updated_at, published_at = :published_at REMOVE locked_until"),
		ConditionExpression: aws.String("attribute_exists(id)"),
	})
	return err
}

func (r *OutboxRepository) MarkRetry(ctx context.Context, id string, attempts int, nextRunAt time.Time, lastError string, now time.Time) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":      &types.AttributeValueMemberS{Value: string(domain.OutboxStatusPending)},
			":attempts":    &types.AttributeValueMemberN{Value: intString(attempts)},
			":next_run_at": &types.AttributeValueMemberS{Value: formatTime(nextRunAt)},
			":last_error":  &types.AttributeValueMemberS{Value: lastError},
			":updated_at":  &types.AttributeValueMemberS{Value: formatTime(now)},
		},
		UpdateExpression:    aws.String("SET #status = :status, attempts = :attempts, next_run_at = :next_run_at, last_error = :last_error, updated_at = :updated_at REMOVE locked_until"),
		ConditionExpression: aws.String("attribute_exists(id)"),
	})
	return err
}

func (r *OutboxRepository) MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":     &types.AttributeValueMemberS{Value: string(domain.OutboxStatusFailed)},
			":attempts":   &types.AttributeValueMemberN{Value: intString(attempts)},
			":last_error": &types.AttributeValueMemberS{Value: lastError},
			":updated_at": &types.AttributeValueMemberS{Value: formatTime(now)},
		},
		UpdateExpression:    aws.String("SET #status = :status, attempts = :attempts, last_error = :last_error, updated_at = :updated_at REMOVE locked_until"),
		ConditionExpression: aws.String("attribute_exists(id)"),
	})
	return err
}

func (r *OutboxRepository) lock(ctx context.Context, id string, now time.Time, lockUntil time.Time) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":lock":    &types.AttributeValueMemberS{Value: formatTime(lockUntil)},
			":now":     &types.AttributeValueMemberS{Value: formatTime(now)},
			":pending": &types.AttributeValueMemberS{Value: string(domain.OutboxStatusPending)},
		},
		UpdateExpression:    aws.String("SET locked_until = :lock, updated_at = :now"),
		ConditionExpression: aws.String("attribute_exists(id) AND #status = :pending AND (attribute_not_exists(locked_until) OR locked_until < :now)"),
	})
	return err
}

func outboxToItem(event domain.OutboxEvent) outboxItem {
	return outboxItem{
		ID:            event.ID,
		EventType:     event.EventType,
		AggregateType: event.AggregateType,
		AggregateID:   event.AggregateID,
		Payload:       event.Payload,
		Status:        string(event.Status),
		Attempts:      event.Attempts,
		MaxAttempts:   event.MaxAttempts,
		LastError:     event.LastError,
		NextRunAt:     formatTime(event.NextRunAt),
		LockedUntil:   formatOptionalTime(event.LockedUntil),
		CreatedAt:     formatTime(event.CreatedAt),
		UpdatedAt:     formatTime(event.UpdatedAt),
		PublishedAt:   formatOptionalTime(event.PublishedAt),
	}
}

func outboxFromAttrs(attrs map[string]types.AttributeValue) (domain.OutboxEvent, error) {
	var item outboxItem
	if err := attributevalue.UnmarshalMap(attrs, &item); err != nil {
		return domain.OutboxEvent{}, err
	}
	return item.toDomain()
}

func (d outboxItem) toDomain() (domain.OutboxEvent, error) {
	nextRunAt, err := parseTime(d.NextRunAt)
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	lockedUntil, err := parseOptionalTime(d.LockedUntil)
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	createdAt, err := parseTime(d.CreatedAt)
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	updatedAt, err := parseTime(d.UpdatedAt)
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	publishedAt, err := parseOptionalTime(d.PublishedAt)
	if err != nil {
		return domain.OutboxEvent{}, err
	}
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
		NextRunAt:     nextRunAt,
		LockedUntil:   lockedUntil,
		CreatedAt:     createdAt,
		UpdatedAt:     updatedAt,
		PublishedAt:   publishedAt,
	}, nil
}
