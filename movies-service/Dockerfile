FROM golang:1.23-bookworm AS build

WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/movies-service ./movies-service/cmd/movies

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/movies-service /app/movies-service
COPY movies.json /app/movies.json
EXPOSE 50051
ENTRYPOINT ["/app/movies-service"]
