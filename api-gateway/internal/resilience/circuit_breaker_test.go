package resilience

import (
	"errors"
	"testing"

	"github.com/sony/gobreaker"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCircuitBreakerOpensAfterRepeatedTransientFailures(t *testing.T) {
	breaker := NewCircuitBreaker("test")
	for i := 0; i < 5; i++ {
		_, err := breaker.Execute(func() (any, error) {
			return nil, status.Error(codes.Unavailable, "temporary")
		})
		require.Error(t, err)
	}
	_, err := breaker.Execute(func() (any, error) {
		return "should not run", nil
	})
	require.True(t, errors.Is(err, gobreaker.ErrOpenState))
}

func TestCircuitBreakerDoesNotOpenForDomainErrors(t *testing.T) {
	breaker := NewCircuitBreaker("test-domain")
	for i := 0; i < 10; i++ {
		_, err := breaker.Execute(func() (any, error) {
			return nil, status.Error(codes.NotFound, "movie not found")
		})
		require.Error(t, err)
	}
	require.Equal(t, gobreaker.StateClosed, breaker.State())
}
