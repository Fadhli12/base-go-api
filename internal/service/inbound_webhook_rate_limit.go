package service

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	InboundWebhookRateLimitKeyPrefix = "ratelimit:inbound:"
	DefaultRateLimitWindow           = 60 * time.Second // 1-minute sliding window
)

// InboundWebhookRateLimiter provides per-IP rate limiting for public ingestion endpoint.
// HIGH-1: Per-IP rate limiting on public endpoint to prevent abuse.
type InboundWebhookRateLimiter struct {
	client    *redis.Client
	rateLimit int           // max requests per window
	window    time.Duration // sliding window duration
}

// NewInboundWebhookRateLimiter creates a new InboundWebhookRateLimiter instance.
func NewInboundWebhookRateLimiter(client *redis.Client, rateLimit int, window time.Duration) *InboundWebhookRateLimiter {
	return &InboundWebhookRateLimiter{
		client:    client,
		rateLimit: rateLimit,
		window:    window,
	}
}

// Allow checks whether a request from the given IP is allowed.
// Returns: allowed, retryAfter (seconds to wait if rate limited), error
// Fails open on Redis errors - allows request if Redis is unavailable.
func (r *InboundWebhookRateLimiter) Allow(ctx context.Context, ip string) (bool, int64, error) {
	if r.client == nil {
		// No Redis client - fail open
		return true, 0, nil
	}

	key := fmt.Sprintf("%s%s", InboundWebhookRateLimitKeyPrefix, ip)
	now := time.Now()
	windowStart := now.Add(-r.window)

	// Use Lua script for atomic sliding window operation
	script := `
local key = KEYS[1]
local now = tonumber(ARGV[1])
local windowStart = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local windowSeconds = tonumber(ARGV[4])

-- Remove expired entries outside the sliding window
redis.call('ZREMRANGEBYSCORE', key, '-inf', windowStart)

-- Count current requests in window
local count = redis.call('ZCARD', key)
if count >= limit then
	-- Get oldest entry to calculate retry-after
	local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
	if #oldest >= 2 then
		local oldestScore = tonumber(oldest[2])
		local retryAfter = math.ceil((oldestScore + windowSeconds * 1000 - now) / 1000)
		if retryAfter < 0 then
			retryAfter = 0
		end
		return {0, retryAfter}
	end
	return {0, windowSeconds}
end

-- Add current request with unique member ID
local memberID = now .. '-' .. math.random(10000)
redis.call('ZADD', key, now, memberID)
redis.call('EXPIRE', key, windowSeconds)

return {1, 0}
`

	result, err := r.client.Eval(ctx, script, []string{key},
		now.UnixMilli(),
		windowStart.UnixMilli(),
		r.rateLimit,
		int(r.window.Seconds()),
	).Result()

	if err != nil {
		// HIGH-1: Fail open on Redis errors - don't block legitimate traffic
		return true, 0, nil
	}

	resultArr, ok := result.([]interface{})
	if !ok || len(resultArr) < 2 {
		// Unexpected result format - fail open
		return true, 0, nil
	}

	allowed := false
	if v, ok := resultArr[0].(int64); ok {
		allowed = v == 1
	}

	retryAfter := int64(0)
	if v, ok := resultArr[1].(int64); ok {
		retryAfter = v
	}

	return allowed, retryAfter, nil
}

// GetKeyPrefix returns the Redis key prefix for testing purposes.
func (r *InboundWebhookRateLimiter) GetKeyPrefix() string {
	return InboundWebhookRateLimitKeyPrefix
}
