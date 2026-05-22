# Sipub Tech Movies API

## Overview

Small Go microservices system for a Movies CRUD technical test. The public API is REST, the internal service-to-service contract is gRPC/Protocol Buffers, and MongoDB is owned only by the Movies Service.

```text
Client -> API Gateway REST -> Movies Service gRPC -> MongoDB
```

## Reviewer Quick Start

```bash
docker compose up --build
```

In another terminal:

```bash
curl http://localhost:8080/ready
curl http://localhost:8080/movies/
./scripts/smoke.sh
```

## Technologies

- Go 1.23
- Gin
- gRPC and Protocol Buffers
- MongoDB official Go driver
- RabbitMQ for optional async writes
- LocalStack/DynamoDB optional storage adapter
- Docker Compose
- Swagger UI through `swaggo/gin-swagger`
- Testify for mocks/assertions
- `sony/gobreaker` circuit breaker

## How to Run

```bash
docker compose up --build
```

Then open:

```text
REST API: http://localhost:8080/movies/
API index: http://localhost:8080
Swagger:  http://localhost:8080/swagger/index.html
```

The default stack starts these containers:

- `api-gateway`
- `movies-service`
- `mongodb`

MongoDB data is persisted in the `mongodb_data` Docker volume.

Environment variables are documented in [.env.example](.env.example). The Compose files provide local defaults, so copying the file is optional.

To run the optional event-driven async write mode with RabbitMQ:

```bash
docker compose -f docker-compose.yml -f docker-compose.event.yml up --build
```

In event-driven mode, POST and DELETE return `202 Accepted` with a durable job ID and the Movies Service publishes/consumes job commands through RabbitMQ.

MongoDB is the default storage provider. To run the optional LocalStack/DynamoDB adapter:

```bash
STORAGE_PROVIDER=dynamodb docker compose --profile dynamodb up --build
```

## REST API Documentation

### `GET /movies/`

Returns all movies.

```bash
curl -X GET http://localhost:8080/movies/
```

### `GET /movies/{id}`

Returns one movie by the public numeric movie ID from `movies.json`.

```bash
curl -X GET http://localhost:8080/movies/8
```

### `POST /movies/`

Creates a movie in the default synchronous mode. Clients should send `Idempotency-Key` when they may retry externally. If missing, the Gateway generates one for the internal gRPC request.

```bash
curl -X POST http://localhost:8080/movies/ \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: create-movie-999999" \
  -d '{"id":999999,"title":"Example Movie","year":"2026"}'
```

Default response:

```json
{
  "id": 999999,
  "title": "Example Movie",
  "year": "2026"
}
```

In optional event-driven mode the response is `202 Accepted`:

```json
{
  "job_id": "uuid",
  "status": "PENDING"
}
```

### `DELETE /movies/{id}`

Deletes a movie in the default synchronous mode. Repeating the same DELETE with the same idempotency key replays the stored result.

```bash
curl -X DELETE http://localhost:8080/movies/999999 \
  -H "Idempotency-Key: delete-movie-999999"
```

### `GET /jobs/{id}`

Returns durable job status. This is most useful in optional event-driven mode.

```bash
curl -X GET http://localhost:8080/jobs/<job_id>
```

### Health Routes

```bash
curl http://localhost:8080/health
curl http://localhost:8080/ready
```

`/health` checks the Gateway process. `/ready` checks the Gateway can reach the Movies Service.

## Response Examples

Successful movie response:

```json
{
  "id": 8,
  "title": "Edison Kinetoscopic Record of a Sneeze (1894)",
  "year": "1894"
}
```

Error response:

```json
{
  "error": "movie not found"
}
```

## gRPC Contract

The protobuf contract is centralized at [proto/movies.proto](proto/movies.proto). Generated Go files are committed under [gen/go/movies](gen/go/movies), so reviewers do not need to install `protoc`.

The API Gateway sends `RequestContext` fields for:

- `request_id`
- `idempotency_key`

## Database Seeding

On Movies Service startup:

1. Connect to MongoDB.
2. Ensure indexes.
3. Check whether `movies` already has documents.
4. If empty, load [movies.json](movies.json).
5. Validate records.
6. Insert with a unique index on `movies.id`.

A `seed_locks` collection is used to avoid duplicate seeding if the service is scaled later.

## Reliability and Failure Handling

- gRPC deadlines: Gateway uses per-route timeouts: list 2s, get 1s, writes 3s.
- Retry policy: Gateway retries transient gRPC codes with exponential backoff and jitter.
- Idempotency: POST and DELETE support `Idempotency-Key`; the Movies Service stores request hashes and completed responses.
- Durable jobs: POST and DELETE create `movie_jobs`; default HTTP behavior remains synchronous, while optional async mode returns `202 Accepted` with a job ID.
- Event driven writes: optional async mode publishes outbox events to RabbitMQ and consumes them in the Movies Service.
- Worker retry/backoff: workers atomically lock pending jobs and retry transient failures.
- Circuit breaker: Gateway opens after repeated transient Movies Service failures and returns `503`.
- Request IDs: Gateway accepts or generates `X-Request-ID`, returns it to the client, and propagates it through gRPC metadata/context.
- Health/readiness: Gateway exposes `/health` and `/ready`; Movies Service exposes gRPC `HealthCheck`.
- Graceful shutdown: both services handle `SIGINT`/`SIGTERM`.

## Tests

The repository uses a single root Go module. Run tests with:

```bash
go test ./...
```

If Go is not installed locally, use Docker:

```bash
docker run --rm -v "$PWD":/workspace -w /workspace golang:1.23-bookworm go test ./...
```

Run the smoke script against a running stack:

```bash
./scripts/smoke.sh
```

Run tagged integration tests against a running stack:

```bash
go test -tags=integration ./tests/integration
```

Docker-only integration test command:

```bash
docker run --rm --network host -v "$PWD":/workspace -w /workspace golang:1.23-bookworm go test -tags=integration ./tests/integration
```

Coverage includes:

- Movies Service unit tests without mocks using in-memory repositories.
- Movies Service unit tests with `testify/mock`.
- API Gateway handler tests with a mocked `MoviesClient` port.
- Retry and circuit breaker unit tests.
- HTTP integration smoke coverage for the running Compose stack.

## Kubernetes

Optional Kubernetes manifests are under [k8s](k8s). Validate them locally with:

```bash
./scripts/validate-k8s.sh
```

The validation script uses local `kubeconform` when available and otherwise falls back to a Dockerized `kubeconform` image. If Docker is unavailable, it can fall back to `kubectl --dry-run=client`.

## Project Structure

```text
api-gateway/
  cmd/api
  internal/adapters/http
  internal/adapters/grpc
  internal/bootstrap
  internal/config
  internal/domain
  internal/ports
  internal/resilience

movies-service/
  cmd/movies
  internal/adapters/dynamodb
  internal/adapters/grpc
  internal/adapters/mongodb
  internal/adapters/rabbitmq
  internal/adapters/seed
  internal/adapters/worker
  internal/application
  internal/bootstrap
  internal/config
  internal/domain
  internal/ports
  internal/resilience

k8s/
proto/
gen/go/movies/
scripts/
tests/integration/
```

## Notes and Trade-offs

- API Gateway does not access MongoDB directly.
- Movies Service owns persistence and business logic.
- POST/DELETE are synchronous by default and still tracked as durable jobs internally.
- Optional event-driven mode switches POST/DELETE to `202 Accepted` through RabbitMQ.
- Optional LocalStack/DynamoDB mode keeps the same repository ports and swaps storage adapters.
- MongoDB transactions are not required for this local test; unique indexes and atomic updates are used.
- Kubernetes manifests are included as optional deployment examples.

## Optional Implementation Plans

The optional extras requested in the challenge are implemented and their plan notes are kept here:

- [Kubernetes](docs/plans/kubernetes-plan.md)
- [Event Driven Async Writes](docs/plans/event-driven-plan.md)
- [LocalStack DynamoDB Alternative](docs/plans/localstack-dynamodb-plan.md)
