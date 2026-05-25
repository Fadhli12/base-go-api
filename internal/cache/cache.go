package cache

import (
	"context"
	"fmt"
)

// Driver interface for cache backends
type Driver interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttlSeconds int) error
	// SetNX sets the key only if it does not already exist (SET if Not eXists).
	// Returns true if the key was set (acquired), false if the key already existed.
	// Used for distributed locking and idempotency guards.
	SetNX(ctx context.Context, key string, value []byte, ttlSeconds int) (bool, error)
	// IncrBy atomically increments a key by the given value and sets TTL if key is new.
	// Returns the new value after increment. Used for rate limit counters.
	// For Redis: uses INCRBY + conditional EXPIRE (Lua script for atomicity).
	// For Memory: uses sync.Mutex + map with TTL tracking.
	// For Noop: returns 1 (allow request, fail-open).
	IncrBy(ctx context.Context, key string, value int64, ttlSeconds int) (int64, error)
	// Touch extends the TTL of an existing key. Returns nil if the key exists and TTL was updated.
	// Returns nil (silently succeeds) if the key does not exist (fail-open behavior for circuit breakers).
	Touch(ctx context.Context, key string, ttlSeconds int) error
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	Clear(ctx context.Context, pattern string) error // Clear all keys matching pattern
	Close() error
}

// Config holds cache driver configuration
type Config struct {
	Driver        string // redis, memory, none
	DefaultTTL    int    // seconds
	PermissionTTL int    // seconds
	RateLimitTTL  int    // seconds
}

// NewDriver creates a cache driver based on configuration
func NewDriver(cfg Config, redisClient interface{}) (Driver, error) {
	switch cfg.Driver {
	case "redis":
		if redisClient == nil {
			return nil, fmt.Errorf("redis client is required for redis driver")
		}
		return newRedisCacheFromClient(redisClient), nil
	case "memory":
		return newMemoryCache(), nil
	case "none":
		return newNoopCache(), nil
	default:
		return nil, fmt.Errorf("unsupported cache driver: %s", cfg.Driver)
	}
}
