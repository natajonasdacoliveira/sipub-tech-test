package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type RateLimiter struct {
	mu       sync.Mutex
	clients  map[string]*clientBucket
	rate     int
	burst    int
	interval time.Duration
}

type clientBucket struct {
	tokens    int
	lastCheck time.Time
}

func NewRateLimiter(ratePerSec int, burst int) *RateLimiter {
	return &RateLimiter{
		clients:  make(map[string]*clientBucket),
		rate:     ratePerSec,
		burst:    burst,
		interval: time.Second,
	}
}

func (rl *RateLimiter) Cleanup(every time.Duration) {
	ticker := time.NewTicker(every)
	go func() {
		for range ticker.C {
			rl.mu.Lock()
			rl.clients = make(map[string]*clientBucket)
			rl.mu.Unlock()
		}
	}()
}

func (rl *RateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	bucket, exists := rl.clients[ip]
	now := time.Now()

	if !exists {
		rl.clients[ip] = &clientBucket{tokens: rl.burst - 1, lastCheck: now}
		return true
	}

	elapsed := now.Sub(bucket.lastCheck)
	bucket.lastCheck = now

	refill := int(elapsed / rl.interval) * rl.rate
	bucket.tokens += refill
	if bucket.tokens > rl.burst {
		bucket.tokens = rl.burst
	}

	if bucket.tokens > 0 {
		bucket.tokens--
		return true
	}

	return false
}

func RateLimit(limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		if !limiter.allow(ip) {
			c.Header("Retry-After", "1")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "too many requests",
			})
			return
		}
		c.Next()
	}
}
