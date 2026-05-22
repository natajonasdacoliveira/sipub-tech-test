# Kubernetes Optional Implementation Plan

## Goal

Add Kubernetes manifests for the existing three-service system while keeping Docker Compose as the primary local startup path. The Kubernetes setup should run:

- API Gateway
- Movies Service
- MongoDB

The public API remains unchanged:

- `GET /movies/`
- `GET /movies/{id}`
- `POST /movies/`
- `DELETE /movies/{id}`
- `GET /health`
- `GET /ready`
- `GET /swagger/index.html`

## Proposed Files

Create these manifests under `k8s/`:

- `namespace.yaml`
- `configmap.yaml`
- `mongodb-statefulset.yaml`
- `mongodb-service.yaml`
- `movies-service-deployment.yaml`
- `movies-service-service.yaml`
- `api-gateway-deployment.yaml`
- `api-gateway-service.yaml`

Keep Kubernetes optional. Do not remove or weaken `docker-compose.yml`.

## Implementation Steps

1. Create `Namespace` named `sipub-tech-movies`.
2. Create a `ConfigMap` with shared environment variables:
   - `APP_ENV=local`
   - `MONGO_DATABASE=sipub_movies`
   - `MOVIES_SEED_PATH=/app/movies.json`
   - `JOB_WORKER_ENABLED=true`
   - `JOB_WORKER_POLL_INTERVAL_MS=500`
   - `MOVIES_GRPC_ADDR=movies-service:50051`
   - `GRPC_TIMEOUT_GET_MOVIE_MS=1000`
   - `GRPC_TIMEOUT_LIST_MOVIES_MS=2000`
   - `GRPC_TIMEOUT_WRITE_MS=3000`
3. Add MongoDB as a `StatefulSet`:
   - Image: `mongo:7`
   - Port: `27017`
   - Persistent volume claim for `/data/db`
   - Readiness/liveness checks using `mongosh db.adminCommand('ping')`
4. Add MongoDB `Service`:
   - Name: `mongodb`
   - ClusterIP service on port `27017`
5. Add Movies Service `Deployment`:
   - Image name placeholder: `sipub-tech-movies-movies-service:latest`
   - Port: `50051`
   - `MONGO_URI=mongodb://mongodb:27017`
   - gRPC healthcheck using existing `-healthcheck`
   - Mount or bake `movies.json` in the image as already done by Dockerfile
6. Add Movies Service `Service`:
   - Name: `movies-service`
   - ClusterIP service on port `50051`
7. Add API Gateway `Deployment`:
   - Image name placeholder: `sipub-tech-movies-api-gateway:latest`
   - Port: `8080`
   - `MOVIES_GRPC_ADDR=movies-service:50051`
   - HTTP liveness check: `/health`
   - HTTP readiness check: `/ready`
8. Add API Gateway `Service`:
   - Name: `api-gateway`
   - Type: `NodePort` for local clusters, or document changing it to `LoadBalancer` in cloud environments.

## Validation

Run:

```bash
kubectl apply --dry-run=client -f k8s/
```

For local manual validation with Docker Desktop, Kind, or Minikube:

```bash
kubectl apply -f k8s/
kubectl -n sipub-tech-movies get pods
kubectl -n sipub-tech-movies get svc
```

Then port-forward the API Gateway:

```bash
kubectl -n sipub-tech-movies port-forward svc/api-gateway 8080:8080
```

Check:

```bash
curl http://localhost:8080/ready
curl http://localhost:8080/movies/
```

## Acceptance Criteria

- All manifests apply with `kubectl apply --dry-run=client -f k8s/`.
- API Gateway reaches Movies Service through Kubernetes DNS.
- Movies Service reaches MongoDB through Kubernetes DNS.
- `GET /movies/` returns seeded data after startup.
- Docker Compose still works with `docker compose up --build`.

## Trade-offs

- This optional setup uses local-friendly manifests, not production-grade cloud infrastructure.
- MongoDB is a single replica for simplicity.
- No ingress controller is required; local access uses `NodePort` or `kubectl port-forward`.
