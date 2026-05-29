# Architecture

```text
Client
  -> HTTP/JSON
API Gateway
  -> gRPC/Protocol Buffers
Movies Service
  -> MongoDB Go Driver
MongoDB
```

The API Gateway owns only the public REST surface, request IDs, HTTP validation, Swagger, deadlines, retries, and the gRPC circuit breaker. It does not import MongoDB packages or access the database.

The Movies Service owns movie rules, persistence, seeding, idempotency records, durable job records, job processing, MongoDB indexes, and MongoDB transaction boundaries. Domain and application packages depend only on repository ports and domain types.

POST and DELETE are synchronous by default and apply the movie mutation plus idempotency state in one service transaction. Optional async mode creates durable command jobs; RabbitMQ wakes the Movies Service, and a background worker polls pending jobs with atomic locking and retry/backoff so transient failures are retried without double-processing.
