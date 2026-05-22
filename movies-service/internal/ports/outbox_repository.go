package ports

import "context"

type OutboxRepository interface {
	Append(ctx context.Context, eventType string, aggregateID string, payload any) error
}
