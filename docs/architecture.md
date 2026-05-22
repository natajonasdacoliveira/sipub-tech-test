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

The Movies Service owns movie rules, persistence, seeding, idempotency records, durable job records, job processing, and MongoDB indexes. Domain and application packages depend only on repository ports and domain types.

POST and DELETE are synchronous to the client, but internally they create durable command jobs before processing. A background worker polls pending jobs with atomic locking and retry/backoff so commands can recover after transient failures.
