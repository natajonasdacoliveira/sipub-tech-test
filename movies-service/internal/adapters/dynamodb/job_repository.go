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

type JobRepository struct {
	client *dynamodb.Client
	table  string
}

type jobItem struct {
	ID             string     `dynamodbav:"id"`
	Type           string     `dynamodbav:"type"`
	IdempotencyKey string     `dynamodbav:"idempotency_key,omitempty"`
	MovieID        int64      `dynamodbav:"movie_id"`
	Payload        *movieItem `dynamodbav:"payload,omitempty"`
	Status         string     `dynamodbav:"status"`
	Attempts       int        `dynamodbav:"attempts"`
	MaxAttempts    int        `dynamodbav:"max_attempts"`
	LastError      string     `dynamodbav:"last_error,omitempty"`
	NextRunAt      string     `dynamodbav:"next_run_at"`
	LockedUntil    string     `dynamodbav:"locked_until,omitempty"`
	CreatedAt      string     `dynamodbav:"created_at"`
	UpdatedAt      string     `dynamodbav:"updated_at"`
	CompletedAt    string     `dynamodbav:"completed_at,omitempty"`
}

func NewJobRepository(client *dynamodb.Client, table string) *JobRepository {
	return &JobRepository{client: client, table: table}
}

func (r *JobRepository) Create(ctx context.Context, job domain.Job) error {
	item, err := attributevalue.MarshalMap(jobToItem(job))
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

func (r *JobRepository) Get(ctx context.Context, id string) (domain.Job, error) {
	out, err := r.client.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(r.table), Key: stringKey("id", id)})
	if err != nil {
		return domain.Job{}, err
	}
	if len(out.Item) == 0 {
		return domain.Job{}, domain.ErrJobNotFound
	}
	return jobFromAttrs(out.Item)
}

func (r *JobRepository) AcquireNext(ctx context.Context, now time.Time, lockFor time.Duration) (domain.Job, error) {
	out, err := r.client.Scan(ctx, &dynamodb.ScanInput{TableName: aws.String(r.table)})
	if err != nil {
		return domain.Job{}, err
	}
	for _, item := range out.Items {
		job, err := jobFromAttrs(item)
		if err != nil {
			return domain.Job{}, err
		}
		if job.Status != domain.JobStatusPending || job.NextRunAt.After(now) {
			continue
		}
		if job.LockedUntil != nil && job.LockedUntil.After(now) {
			continue
		}
		lockUntil := now.Add(lockFor)
		err = r.MarkProcessing(ctx, job.ID, now, lockUntil)
		if isConditionalCheck(err) {
			continue
		}
		if err != nil {
			return domain.Job{}, err
		}
		job.Status = domain.JobStatusProcessing
		job.LockedUntil = &lockUntil
		job.UpdatedAt = now
		return job, nil
	}
	return domain.Job{}, domain.ErrNoPendingJobs
}

func (r *JobRepository) MarkProcessing(ctx context.Context, id string, now time.Time, lockUntil time.Time) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":processing": &types.AttributeValueMemberS{Value: string(domain.JobStatusProcessing)},
			":pending":    &types.AttributeValueMemberS{Value: string(domain.JobStatusPending)},
			":lock":       &types.AttributeValueMemberS{Value: formatTime(lockUntil)},
			":now":        &types.AttributeValueMemberS{Value: formatTime(now)},
			":empty":      &types.AttributeValueMemberS{Value: ""},
		},
		UpdateExpression:    aws.String("SET #status = :processing, locked_until = :lock, updated_at = :now"),
		ConditionExpression: aws.String("attribute_exists(id) AND #status = :pending AND next_run_at <= :now AND (attribute_not_exists(locked_until) OR locked_until = :empty OR locked_until < :now)"),
	})
	if isConditionalCheck(err) {
		return domain.ErrJobNotClaimable
	}
	return err
}

func (r *JobRepository) MarkCompleted(ctx context.Context, id string, now time.Time) error {
	return r.updateStatus(ctx, id, domain.JobStatusCompleted, now, map[string]types.AttributeValue{
		":completed_at": &types.AttributeValueMemberS{Value: formatTime(now)},
	}, "SET #status = :status, updated_at = :now, completed_at = :completed_at REMOVE locked_until")
}

func (r *JobRepository) MarkRetry(ctx context.Context, id string, attempts int, nextRunAt time.Time, lastError string, now time.Time) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":      &types.AttributeValueMemberS{Value: string(domain.JobStatusPending)},
			":attempts":    &types.AttributeValueMemberN{Value: intString(attempts)},
			":next_run_at": &types.AttributeValueMemberS{Value: formatTime(nextRunAt)},
			":last_error":  &types.AttributeValueMemberS{Value: lastError},
			":now":         &types.AttributeValueMemberS{Value: formatTime(now)},
		},
		UpdateExpression:    aws.String("SET #status = :status, attempts = :attempts, next_run_at = :next_run_at, last_error = :last_error, updated_at = :now REMOVE locked_until"),
		ConditionExpression: aws.String("attribute_exists(id)"),
	})
	return mapMissingJob(err)
}

func (r *JobRepository) MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":     &types.AttributeValueMemberS{Value: string(domain.JobStatusFailed)},
			":attempts":   &types.AttributeValueMemberN{Value: intString(attempts)},
			":last_error": &types.AttributeValueMemberS{Value: lastError},
			":now":        &types.AttributeValueMemberS{Value: formatTime(now)},
		},
		UpdateExpression:    aws.String("SET #status = :status, attempts = :attempts, last_error = :last_error, updated_at = :now REMOVE locked_until"),
		ConditionExpression: aws.String("attribute_exists(id)"),
	})
	return mapMissingJob(err)
}

func (r *JobRepository) Release(ctx context.Context, id string, now time.Time) error {
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pending":    &types.AttributeValueMemberS{Value: string(domain.JobStatusPending)},
			":processing": &types.AttributeValueMemberS{Value: string(domain.JobStatusProcessing)},
			":now":        &types.AttributeValueMemberS{Value: formatTime(now)},
		},
		UpdateExpression:    aws.String("SET #status = :pending, updated_at = :now REMOVE locked_until"),
		ConditionExpression: aws.String("attribute_exists(id) AND #status = :processing"),
	})
	if isConditionalCheck(err) {
		return domain.ErrJobNotClaimable
	}
	return err
}

func (r *JobRepository) updateStatus(ctx context.Context, id string, status domain.JobStatus, now time.Time, extra map[string]types.AttributeValue, expression string) error {
	values := map[string]types.AttributeValue{
		":status": &types.AttributeValueMemberS{Value: string(status)},
		":now":    &types.AttributeValueMemberS{Value: formatTime(now)},
	}
	for key, value := range extra {
		values[key] = value
	}
	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.table),
		Key:       stringKey("id", id),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: values,
		UpdateExpression:          aws.String(expression),
		ConditionExpression:       aws.String("attribute_exists(id)"),
	})
	return mapMissingJob(err)
}

func jobToItem(job domain.Job) jobItem {
	var payload *movieItem
	if job.Payload != nil {
		item := movieToItem(*job.Payload)
		payload = &item
	}
	return jobItem{
		ID:             job.ID,
		Type:           string(job.Type),
		IdempotencyKey: job.IdempotencyKey,
		MovieID:        job.MovieID,
		Payload:        payload,
		Status:         string(job.Status),
		Attempts:       job.Attempts,
		MaxAttempts:    job.MaxAttempts,
		LastError:      job.LastError,
		NextRunAt:      formatTime(job.NextRunAt),
		LockedUntil:    formatOptionalTime(job.LockedUntil),
		CreatedAt:      formatTime(job.CreatedAt),
		UpdatedAt:      formatTime(job.UpdatedAt),
		CompletedAt:    formatOptionalTime(job.CompletedAt),
	}
}

func jobFromAttrs(attrs map[string]types.AttributeValue) (domain.Job, error) {
	var item jobItem
	if err := attributevalue.UnmarshalMap(attrs, &item); err != nil {
		return domain.Job{}, err
	}
	return item.toDomain()
}

func (d jobItem) toDomain() (domain.Job, error) {
	var payload *domain.Movie
	if d.Payload != nil {
		movie := d.Payload.toDomain()
		payload = &movie
	}
	lockedUntil, err := parseOptionalTime(d.LockedUntil)
	if err != nil {
		return domain.Job{}, err
	}
	completedAt, err := parseOptionalTime(d.CompletedAt)
	if err != nil {
		return domain.Job{}, err
	}
	nextRunAt, err := parseTime(d.NextRunAt)
	if err != nil {
		return domain.Job{}, err
	}
	createdAt, err := parseTime(d.CreatedAt)
	if err != nil {
		return domain.Job{}, err
	}
	updatedAt, err := parseTime(d.UpdatedAt)
	if err != nil {
		return domain.Job{}, err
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
		NextRunAt:      nextRunAt,
		LockedUntil:    lockedUntil,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
		CompletedAt:    completedAt,
	}, nil
}

func mapMissingJob(err error) error {
	if isConditionalCheck(err) {
		return domain.ErrJobNotFound
	}
	return err
}
