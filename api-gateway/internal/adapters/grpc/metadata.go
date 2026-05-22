package grpcadapter

import (
	"context"

	"google.golang.org/grpc/metadata"
)

func withMetadata(ctx context.Context, requestID string, idempotencyKey string) context.Context {
	pairs := []string{"x-request-id", requestID}
	if idempotencyKey != "" {
		pairs = append(pairs, "idempotency-key", idempotencyKey)
	}
	return metadata.NewOutgoingContext(ctx, metadata.Pairs(pairs...))
}
