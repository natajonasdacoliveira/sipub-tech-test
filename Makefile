.PHONY: proto test docker-up docker-down

proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/movies.proto
	mkdir -p gen/go/movies
	mv proto/movies.pb.go proto/movies_grpc.pb.go gen/go/movies/

test:
	go test ./...

docker-up:
	docker compose up --build

docker-down:
	docker compose down
