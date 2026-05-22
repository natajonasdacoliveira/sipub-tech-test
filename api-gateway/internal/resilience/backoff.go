package resilience

import (
	"math/rand"
	"time"
)

func RetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	delay := 100 * time.Millisecond
	for i := 1; i < attempt; i++ {
		delay *= 2
	}
	if delay > time.Second {
		delay = time.Second
	}
	jitter := time.Duration(rand.Int63n(int64(delay / 3)))
	return delay + jitter
}
