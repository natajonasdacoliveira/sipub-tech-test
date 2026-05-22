package rabbitmq

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/ports"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/resilience"
)

type OutboxPublisher struct {
	conn         *amqp.Connection
	outbox       ports.OutboxRepository
	queue        string
	pollInterval time.Duration
	logger       *slog.Logger
	wg           sync.WaitGroup
}

func NewOutboxPublisher(conn *amqp.Connection, outbox ports.OutboxRepository, queue string, pollInterval time.Duration, logger *slog.Logger) *OutboxPublisher {
	return &OutboxPublisher{conn: conn, outbox: outbox, queue: queue, pollInterval: pollInterval, logger: logger}
}

func (p *OutboxPublisher) Start(ctx context.Context) {
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		ticker := time.NewTicker(p.pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				p.publishOne(ctx)
			}
		}
	}()
}

func (p *OutboxPublisher) Wait() {
	p.wg.Wait()
}

func (p *OutboxPublisher) publishOne(ctx context.Context) {
	now := time.Now().UTC()
	event, err := p.outbox.AcquireNext(ctx, now, 30*time.Second)
	if errors.Is(err, domain.ErrNoPendingOutboxEvent) {
		return
	}
	if err != nil {
		p.logger.Warn("failed to acquire outbox event", "error", err)
		return
	}

	if err := p.publish(ctx, event.Payload); err != nil {
		attempts := event.Attempts + 1
		if attempts >= event.MaxAttempts {
			_ = p.outbox.MarkFailed(ctx, event.ID, attempts, err.Error(), time.Now().UTC())
			p.logger.Warn("outbox event failed permanently", "event_id", event.ID, "error", err)
			return
		}
		nextRunAt := time.Now().UTC().Add(resilience.JobRetryDelay(attempts))
		_ = p.outbox.MarkRetry(ctx, event.ID, attempts, nextRunAt, err.Error(), time.Now().UTC())
		p.logger.Warn("outbox publish failed", "event_id", event.ID, "error", err)
		return
	}

	if err := p.outbox.MarkPublished(ctx, event.ID, time.Now().UTC()); err != nil {
		p.logger.Warn("failed to mark outbox published", "event_id", event.ID, "error", err)
		return
	}
	p.logger.Info("outbox event published", "event_id", event.ID)
}

func (p *OutboxPublisher) publish(ctx context.Context, body []byte) error {
	ch, err := p.conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	if _, err := ch.QueueDeclare(p.queue, true, false, false, false, nil); err != nil {
		return err
	}
	return ch.PublishWithContext(ctx, "", p.queue, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Body:         body,
		Timestamp:    time.Now().UTC(),
	})
}
