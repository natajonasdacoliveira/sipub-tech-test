.PHONY: proto test test-integration smoke k8s-validate docker-up docker-down

proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/movies.proto
	mkdir -p gen/go/movies
	mv proto/movies.pb.go proto/movies_grpc.pb.go gen/go/movies/

test:
	go test ./...

test-integration:
	go test -tags=integration ./tests/integration

smoke:
	./scripts/smoke.sh

k8s-validate:
	./scripts/validate-k8s.sh

docker-up:
	docker compose up --build

docker-down:
	docker compose down
