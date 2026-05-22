package grpcadapter

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRetryableErrorSucceedsOnSecondAttempt(t *testing.T) {
	attempts := 0
	result, err := withRetry(context.Background(), true, func(ctx context.Context) (string, error) {
		attempts++
		if attempts == 1 {
			return "", status.Error(codes.Unavailable, "temporary")
		}
		return "ok", nil
	})
	require.NoError(t, err)
	require.Equal(t, "ok", result)
	require.Equal(t, 2, attempts)
}

func TestNonRetryableErrorDoesNotRetry(t *testing.T) {
	attempts := 0
	_, err := withRetry(context.Background(), true, func(ctx context.Context) (string, error) {
		attempts++
		return "", status.Error(codes.NotFound, "movie not found")
	})
	require.Error(t, err)
	require.Equal(t, 1, attempts)
}
