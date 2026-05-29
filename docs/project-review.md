# Project Review

This project is a small Go microservices backend for a Movies CRUD API.

The public flow is:

```text
Client -> REST API Gateway -> gRPC Movies Service -> MongoDB/DynamoDB
```

The public REST service lives under `api-gateway/`. The internal business service
lives under `movies-service/`. The shared gRPC contract is defined in
`proto/movies.proto`, and generated Go code is committed under `gen/go/movies`.

## How The Structure Works

### API Gateway

`api-gateway/` owns the HTTP-facing concerns:

- Gin routes.
- Request parsing and transport-level validation at the HTTP boundary.
- Request ID generation and propagation.
- HTTP-to-domain DTO mapping.
- gRPC client calls to the Movies Service.
- Per-route timeouts.
- Retry behavior for transient gRPC errors.
- Circuit breaker behavior.
- Swagger registration.

The main handler flow is in:

```text
api-gateway/internal/adapters/http/handlers/movies_handler.go
```

Write behavior depends on `WRITE_MODE`:

- `sync`: REST calls wait for create/delete to finish.
- `async`: REST calls return `202 Accepted` with a durable job ID.

The gateway does not access MongoDB or DynamoDB directly. It talks to the Movies
Service through the `MoviesClient` port.

### Movies Service

`movies-service/` owns the real application behavior:

- Movie validation.
- Movie CRUD rules.
- Persistence.
- Database seeding.
- Idempotency records.
- Durable job records.
- Job processing.
- Optional outbox events.
- Optional RabbitMQ command consumption.
- MongoDB transaction boundaries for the default storage provider.

The central application service is:

```text
movies-service/internal/application/service.go
```

The service depends on repository interfaces from:

```text
movies-service/internal/ports/
```

Concrete implementations live under:

```text
movies-service/internal/adapters/mongodb/
movies-service/internal/adapters/dynamodb/
movies-service/internal/adapters/rabbitmq/
movies-service/internal/adapters/grpc/
movies-service/internal/adapters/worker/
movies-service/internal/adapters/seed/
```

At startup, `movies-service/internal/bootstrap/app.go` chooses the storage
provider. MongoDB is the default. DynamoDB is optional through LocalStack.

### Runtime Modes

Default local mode:

```text
Client -> API Gateway REST -> Movies Service gRPC -> MongoDB
```

Optional async mode:

```text
Client -> API Gateway REST
       -> Movies Service gRPC
       -> durable movie_jobs + outbox_events
       -> RabbitMQ
       -> command consumer
       -> movie write
```

Optional DynamoDB mode swaps the repository implementation while keeping the
same application service and ports.

## Main Patterns Used

### Ports And Adapters

The strongest architectural pattern is ports and adapters, also called
hexagonal architecture.

The application service depends on interfaces such as:

- `MovieRepository`
- `JobRepository`
- `IdempotencyRepository`
- `OutboxRepository`

MongoDB and DynamoDB are adapters that implement those ports. This keeps the
application layer mostly independent from infrastructure.

### API Gateway

The gateway owns the public REST API and shields clients from the internal gRPC
contract. This is a good boundary for a microservice-style system.

### Repository Pattern

Persistence details are hidden behind repository interfaces. The service does
not know whether a movie is stored in MongoDB or DynamoDB.

### DTO And Mapper Pattern

HTTP DTOs, protobuf messages, and domain models are separate. The project maps
between them at the edges.

### Idempotency Key Pattern

POST and DELETE support `Idempotency-Key`. The service hashes the operation and
request body, stores a processing/completed record, and can replay completed
responses for repeated requests.

### Durable Job Pattern

Create and delete operations are represented as durable jobs. This supports both
synchronous writes and optional asynchronous processing.

### Outbox Pattern

In async mode, the service appends an outbox event and a publisher later sends
that command to RabbitMQ. This is a common pattern for making message publishing
recoverable.

### Resilience Patterns

The gateway and service include several reliability mechanisms:

- gRPC deadlines.
- Retry with exponential backoff and jitter.
- Circuit breaker for the Movies Service client.
- Health and readiness endpoints.
- Request ID propagation.
- Graceful shutdown.

## What Is Done Well

The service boundary is clean. The API Gateway does not reach into the database,
and the Movies Service owns persistence and business behavior.

The application layer is mostly infrastructure-independent. That makes the
MongoDB and DynamoDB adapters possible without rewriting the core use cases.

The project is easy to run and review. It includes Docker Compose, `.env.example`,
smoke scripts, Kubernetes manifests, committed generated protobuf code, and a
clear README.

The reliability story is stronger than a basic CRUD implementation. Idempotency,
request IDs, timeouts, retries, circuit breaking, durable jobs, outbox events,
and readiness checks are all represented.

Tests cover useful seams:

- Movies Service application behavior.
- API Gateway HTTP handlers.
- gRPC retry behavior.
- Circuit breaker behavior.
- Optional tagged integration smoke test.

## Resolved Risks And Remaining Trade-offs

### Sync Writes No Longer Race With The Worker

Sync mode now bypasses the durable job queue. `CreateMovie` and `DeleteMovie`
apply the movie mutation and idempotency state directly in the Movies Service.

The background worker still runs, but it only sees pending async jobs. This
removes the previous split ownership where an inline sync path and the worker
could both process the same pending command.

Async job processing also uses atomic claim semantics. A job must be pending,
due, and unlocked before `MarkProcessing` can move it to `PROCESSING`.

### Default Mongo Writes Are Transactional

The default MongoDB stack now runs as a single-node replica set. The Movies
Service uses a transaction port so sync writes and async job state changes can
commit related writes together without making the application layer depend on
the MongoDB driver.

The optional DynamoDB adapter still uses best-effort conditional writes because
it is an extra local adapter, not the required storage path.

### Event-Driven Retries Are Recoverable

Event mode keeps the job worker enabled. If RabbitMQ command consumption marks a
job for retry after a transient failure, the worker later reacquires the pending
job after its `next_run_at`.

### Application Service Is Still Large

`movies-service/internal/application/service.go` contains most of the use-case
logic. Nearby files like `create_movie.go`, `delete_movie.go`, and
`process_movie_job.go` mostly contain comments.

The folder structure suggests use-case separation, but the implementation is
centralized in one large service file. This is now the main maintainability
trade-off left in the application layer.

### DynamoDB Adapter Is Demo-Level

The DynamoDB adapter uses scans for listing, counting, and job acquisition. That
is acceptable for a local optional adapter, but it will not scale well.

It also does not preserve exactly the same list ordering behavior as the MongoDB
adapter.

### Security Is Local/Dev Oriented

The system is built for a technical test or local demo, not production security.

Examples:

- gRPC uses insecure transport credentials.
- There is no API authentication.
- There is no authorization model.
- There is no rate limiting.

That may be acceptable for the project scope, but it should not be presented as
production-ready without more work.

## Verification

Native Go tests could not be run directly because Go is not installed in this
environment:

```text
go test ./...
/bin/bash: line 1: go: command not found
```

The documented Docker fallback did pass:

```bash
docker run --rm -v "$PWD":/workspace -w /workspace golang:1.23-bookworm go test ./...
```

Passing packages included:

- `api-gateway/internal/adapters/grpc`
- `api-gateway/internal/adapters/http/handlers`
- `api-gateway/internal/resilience`
- `movies-service/internal/application`

## Summary

Overall, this is a thoughtful and above-average small CRUD microservices project.
The structure shows good separation of concerns and useful reliability patterns.

The main correctness risks around sync job ownership, multi-step Mongo writes,
event-driven retry recovery, and duplicated business validation have been
addressed. The main remaining improvement would be splitting the large
application service into smaller use-case files without changing behavior.
