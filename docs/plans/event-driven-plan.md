# Event Driven Optional Implementation Plan

## Goal

Add an event-driven asynchronous write mode for `POST /movies/` and `DELETE /movies/{id}`. In this optional mode, writes return `202 Accepted` with a durable job ID, and clients poll `GET /jobs/{id}` for completion.

The existing read routes remain synchronous:

- `GET /movies/`
- `GET /movies/{id}`

## Messaging Choice

Use RabbitMQ for the optional broker because it is easy to run in Docker Compose and familiar to reviewers.

Add one Docker Compose service:

- `rabbitmq`
  - Image: `rabbitmq:3-management`
  - Ports: `5672:5672` and `15672:15672`
  - Healthcheck using `rabbitmq-diagnostics ping`

## Public API Changes

In async mode:

### `POST /movies/`

Returns:

```http
202 Accepted
```

```json
{
  "job_id": "uuid",
  "status": "PENDING"
}
```

### `DELETE /movies/{id}`

Returns:

```http
202 Accepted
```

```json
{
  "job_id": "uuid",
  "status": "PENDING"
}
```

### `GET /jobs/{id}`

Returns:

```json
{
  "id": "uuid",
  "type": "CREATE_MOVIE",
  "status": "COMPLETED",
  "attempts": 1,
  "last_error": ""
}
```

## Configuration

Add environment variables:

```text
WRITE_MODE=async
RABBITMQ_URL=amqp://guest:guest@rabbitmq:5672/
MOVIE_COMMAND_QUEUE=movie.commands
OUTBOX_PUBLISHER_ENABLED=true
OUTBOX_PUBLISHER_POLL_INTERVAL_MS=500
```

The required Docker Compose path keeps `WRITE_MODE=sync`. The optional event-driven path enables these settings through `docker-compose.event.yml`.

## Data Flow

1. API Gateway validates the HTTP request.
2. API Gateway sends the create/delete request to Movies Service through gRPC.
3. Movies Service validates business rules and idempotency.
4. Movies Service creates:
   - idempotency record
   - `movie_jobs` record
   - `outbox_events` record
5. Movies Service returns `job_id` to API Gateway.
6. API Gateway returns `202 Accepted`.
7. Outbox publisher publishes the job command to RabbitMQ.
8. Worker consumes the command and processes the job.
9. Job status becomes `COMPLETED` or `FAILED`.
10. Client polls `GET /jobs/{id}`.

## Internal Implementation Changes

- Extend protobuf with async write responses:
  - `SubmitCreateMovie`
  - `SubmitDeleteMovie`
  - or adjust existing write RPCs to return job status when `WRITE_MODE=async`
- Prefer adding new RPCs to avoid breaking current generated method semantics.
- Add `JobResponse` DTO in API Gateway for `202` responses.
- Implement MongoDB `outbox_events` collection instead of the current no-op outbox adapter.
- Add a RabbitMQ publisher adapter and a command consumer adapter in Movies Service.
- Keep job processing logic in the application layer; broker adapters only publish/consume messages.

## Idempotency Rules

- Same idempotency key and same request hash returns the existing job response.
- Same idempotency key with different request hash returns `409 Conflict`.
- Completed idempotency records still replay the final successful result where available.
- Missing idempotency key is allowed, but API Gateway should continue generating one internally.

## Tests

Add unit tests for:

- POST async returns `202` with `job_id`.
- DELETE async returns `202` with `job_id`.
- Reusing the same idempotency key returns the same `job_id`.
- Reusing an idempotency key with a different body returns conflict.
- Outbox record is created with the job.
- Publisher marks outbox event published only after successful broker publish.
- Consumer processes command and marks job completed.
- Consumer retry does not double-process a locked job.

Optional integration tests:

```bash
go test -tags=integration ./...
```

Scenarios:

- RabbitMQ unavailable: job remains pending and outbox event remains pending.
- RabbitMQ returns: pending outbox events publish.
- Worker crash: locked job eventually becomes retryable.

## Acceptance Criteria

- `docker compose up --build` starts the required API Gateway, Movies Service, and MongoDB stack.
- `docker compose -f docker-compose.yml -f docker-compose.event.yml up --build` adds RabbitMQ and enables async writes.
- `POST /movies/` returns `202` with a job ID.
- `DELETE /movies/{id}` returns `202` with a job ID.
- `GET /jobs/{id}` shows status transitions.
- Existing reads still work.
- Idempotency remains correct for duplicate external retries.

## Trade-offs

- Async writes are eventually consistent.
- Clients must poll job status.
- RabbitMQ is optional and should not replace the required MongoDB persistence.
