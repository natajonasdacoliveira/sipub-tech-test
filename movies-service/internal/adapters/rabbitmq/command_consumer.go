package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/application"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/ports"
)

type CommandConsumer struct {
	conn    *amqp.Connection
	jobs    ports.JobRepository
	service *application.Service
	queue   string
	logger  *slog.Logger
	wg      sync.WaitGroup
}

func NewCommandConsumer(conn *amqp.Connection, jobs ports.JobRepository, service *application.Service, queue string, logger *slog.Logger) *CommandConsumer {
	return &CommandConsumer{conn: conn, jobs: jobs, service: service, queue: queue, logger: logger}
}

func (c *CommandConsumer) Start(ctx context.Context) {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		if err := c.consume(ctx); err != nil && !errors.Is(err, context.Canceled) {
			c.logger.Warn("movie command consumer stopped", "error", err)
		}
	}()
}

func (c *CommandConsumer) Wait() {
	c.wg.Wait()
}

func (c *CommandConsumer) consume(ctx context.Context) error {
	ch, err := c.conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	if _, err := ch.QueueDeclare(c.queue, true, false, false, false, nil); err != nil {
		return err
	}
	if err := ch.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.Consume(c.queue, "movies-service", false, false, false, false, nil)
	if err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case delivery, ok := <-deliveries:
			if !ok {
				return nil
			}
			c.handleDelivery(ctx, delivery)
		}
	}
}

func (c *CommandConsumer) handleDelivery(ctx context.Context, delivery amqp.Delivery) {
	var command MovieCommand
	if err := json.Unmarshal(delivery.Body, &command); err != nil {
		_ = delivery.Ack(false)
		c.logger.Warn("invalid movie command", "error", err)
		return
	}
	job, err := c.jobs.Get(ctx, command.JobID)
	if errors.Is(err, domain.ErrJobNotFound) {
		_ = delivery.Ack(false)
		c.logger.Warn("movie command references missing job", "job_id", command.JobID)
		return
	}
	if err != nil {
		_ = delivery.Nack(false, true)
		c.logger.Warn("failed to load movie job", "job_id", command.JobID, "error", err)
		return
	}
	if job.Status == domain.JobStatusCompleted || job.Status == domain.JobStatusFailed || job.Status == domain.JobStatusCancelled {
		_ = delivery.Ack(false)
		return
	}
	if err := c.service.ProcessMovieJob(ctx, job); err != nil {
		_ = delivery.Ack(false)
		c.logger.Warn("movie command processing failed", "job_id", command.JobID, "error", err)
		return
	}
	_ = delivery.Ack(false)
	c.logger.Info("movie command processed", "job_id", command.JobID)
}
