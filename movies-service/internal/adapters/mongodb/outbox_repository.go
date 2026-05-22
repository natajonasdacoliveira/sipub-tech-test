package mongodb

import "context"

type OutboxRepository struct{}

func NewOutboxRepository() *OutboxRepository {
	return &OutboxRepository{}
}

func (r *OutboxRepository) Append(ctx context.Context, eventType string, aggregateID string, payload any) error {
	return nil
}
