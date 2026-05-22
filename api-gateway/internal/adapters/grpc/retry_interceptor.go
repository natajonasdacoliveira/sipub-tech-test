package grpcadapter

import (
	"context"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/resilience"
)

func withRetry[T any](ctx context.Context, retryEnabled bool, operation func(context.Context) (T, error)) (T, error) {
	var zero T
	maxAttempts := 1
	if retryEnabled {
		maxAttempts = 3
	}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		result, err := operation(ctx)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if attempt == maxAttempts || !resilience.IsTransientGRPCError(err) {
			return zero, err
		}
		timer := time.NewTimer(resilience.RetryDelay(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
	return zero, lastErr
}
