# LocalStack DynamoDB Optional Implementation Plan

## Goal

Add DynamoDB through LocalStack as an optional alternative storage provider while keeping MongoDB as the default required implementation.

Default behavior remains:

```text
STORAGE_PROVIDER=mongodb
```

Optional DynamoDB mode:

```text
STORAGE_PROVIDER=dynamodb
```

## Docker Compose Changes

Add a LocalStack service:

```text
localstack
```

Recommended settings:

```text
SERVICES=dynamodb
AWS_DEFAULT_REGION=us-east-1
AWS_ACCESS_KEY_ID=test
AWS_SECRET_ACCESS_KEY=test
LOCALSTACK_ENDPOINT=http://localstack:4566
```

Expose port:

```text
4566:4566
```

Keep the existing MongoDB service unchanged for the default path.

## DynamoDB Tables

Create these tables during Movies Service startup when `STORAGE_PROVIDER=dynamodb`:

### `movies`

Primary key:

```text
id HASH number
```

Attributes:

```text
id
title
year
created_at
updated_at
```

### `movie_jobs`

Primary key:

```text
id HASH string
```

Add indexes for worker queries:

```text
status-next_run_at-index
```

Attributes:

```text
id
type
idempotency_key
movie_id
payload
status
attempts
max_attempts
last_error
next_run_at
locked_until
created_at
updated_at
completed_at
```

### `idempotency_keys`

Primary key:

```text
key HASH string
```

Attributes:

```text
key
operation
request_hash
status
response_status_code
response
job_id
created_at
updated_at
```

## Code Changes

1. Add AWS SDK for Go v2 dependencies.
2. Extend Movies Service config:
   - `STORAGE_PROVIDER`
   - `AWS_REGION`
   - `AWS_ACCESS_KEY_ID`
   - `AWS_SECRET_ACCESS_KEY`
   - `DYNAMODB_ENDPOINT`
   - `DYNAMODB_TABLE_PREFIX`
3. Add DynamoDB adapters implementing the existing ports:
   - `MovieRepository`
   - `JobRepository`
   - `IdempotencyRepository`
4. Add table creation/ensure logic equivalent to MongoDB `EnsureIndexes`.
5. Update bootstrap to select repository adapters based on `STORAGE_PROVIDER`.
6. Keep seed loading unchanged at the application boundary:
   - read `movies.json`
   - validate domain movies
   - call repository `BulkCreate`

## DynamoDB Behavior Mapping

- Duplicate movie IDs use conditional put and map to `ErrMovieAlreadyExists`.
- Missing movie reads/deletes map to `ErrMovieNotFound`.
- Idempotency key creation uses conditional put and maps duplicate keys to `ErrIdempotencyConflict`.
- Job locking uses conditional update:
  - status must be `PENDING`
  - `next_run_at <= now`
  - `locked_until` is missing or expired
- Job retry/failure/completion updates remain atomic by job ID.

## Tests

Unit tests:

- DynamoDB movie repository maps duplicate conditional failures to `ErrMovieAlreadyExists`.
- DynamoDB movie repository maps missing items to `ErrMovieNotFound`.
- DynamoDB idempotency repository rejects duplicate keys.
- DynamoDB job repository does not acquire an already locked job.
- Bootstrap selects MongoDB by default.
- Bootstrap selects DynamoDB when `STORAGE_PROVIDER=dynamodb`.

Optional integration tests:

```bash
docker compose --profile dynamodb up -d localstack
go test -tags=integration ./movies-service/internal/adapters/dynamodb/...
```

Manual validation:

```bash
STORAGE_PROVIDER=dynamodb docker compose --profile dynamodb up --build
curl http://localhost:8080/movies/
```

## Acceptance Criteria

- Existing MongoDB mode still passes `go test ./...`.
- `docker compose up --build` still defaults to MongoDB.
- DynamoDB mode can be enabled with environment variables without code changes.
- Movies seed correctly into DynamoDB in LocalStack mode.
- POST, GET, DELETE, jobs, and idempotency behave the same through repository ports.

## Trade-offs

- DynamoDB is optional and should not replace MongoDB in the required submission path.
- LocalStack is for local emulation only.
- DynamoDB table design is intentionally minimal for the challenge scope.
