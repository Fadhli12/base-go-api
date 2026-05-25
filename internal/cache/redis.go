package cache

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// redisCache implements Driver using Redis
type redisCache struct {
	client *redis.Client
}

// newRedisCacheFromClient creates a Redis cache driver from an existing client
func newRedisCacheFromClient(client interface{}) *redisCache {
	if rc, ok := client.(*redis.Client); ok {
		return &redisCache{client: rc}
	}
	return &redisCache{client: nil}
}

// Get retrieves a value from Redis by key
func (c *redisCache) Get(ctx context.Context, key string) ([]byte, error) {
	if c.client == nil {
		return nil, errors.New("redis client not initialized")
	}

	result, err := c.client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			// Cache miss - return nil without error
			return nil, nil
		}
		return nil, err
	}

	return []byte(result), nil
}

// Set stores a value in Redis with expiration
func (c *redisCache) Set(ctx context.Context, key string, value []byte, ttlSeconds int) error {
	if c.client == nil {
		return errors.New("redis client not initialized")
	}

	expiration := time.Duration(ttlSeconds) * time.Second
	return c.client.Set(ctx, key, value, expiration).Err()
}

// SetNX sets the key only if it does not already exist (atomic SET if Not eXists).
// Returns true if the key was set (acquired), false if the key already existed.
func (c *redisCache) SetNX(ctx context.Context, key string, value []byte, ttlSeconds int) (bool, error) {
	if c.client == nil {
		return false, errors.New("redis client not initialized")
	}

	expiration := time.Duration(ttlSeconds) * time.Second
	result, err := c.client.SetNX(ctx, key, value, expiration).Result()
	if err != nil {
		return false, err
	}
	return result, nil
}

// Touch extends the TTL of an existing key in Redis.
// Silently succeeds if the key does not exist (fail-open).
func (c *redisCache) Touch(ctx context.Context, key string, ttlSeconds int) error {
	if c.client == nil {
		return errors.New("redis client not initialized")
	}
	// Use EXPIRE — if key doesn't exist, EXPIRE returns 0 but we don't treat that as error (fail-open)
	return c.client.Expire(ctx, key, time.Duration(ttlSeconds)*time.Second).Err()
}

// Delete removes a key from Redis
func (c *redisCache) Delete(ctx context.Context, key string) error {
	if c.client == nil {
		return errors.New("redis client not initialized")
	}

	return c.client.Del(ctx, key).Err()
}

// Exists checks if a key exists in Redis
func (c *redisCache) Exists(ctx context.Context, key string) (bool, error) {
	if c.client == nil {
		return false, errors.New("redis client not initialized")
	}

	count, err := c.client.Exists(ctx, key).Result()
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// Close is a no-op for Redis as the client should be managed externally
func (c *redisCache) Close() error {
	// Don't close the Redis client - it should be managed by the caller
	return nil
}

// IncrBy atomically increments a key by value and sets TTL if key is new.
// Uses a Lua script to ensure INCRBY and conditional EXPIRE are atomic.
// Fail-open: returns 1 on Redis errors to allow requests through.
func (c *redisCache) IncrBy(ctx context.Context, key string, value int64, ttlSeconds int) (int64, error) {
	if c.client == nil {
		return 1, nil // fail-open: allow request
	}

	// Lua script: INCRBY then EXPIRE only if key was just created (TTL not set)
	// This avoids resetting TTL on every increment while ensuring new keys get TTL
	luaScript := `
		local current = redis.call('INCRBY', KEYS[1], ARGV[1])
		if current == tonumber(ARGV[1]) then
			redis.call('EXPIRE', KEYS[1], ARGV[2])
		end
		return current
	`
	result, err := c.client.Eval(ctx, luaScript, []string{key}, value, ttlSeconds).Int64()
	if err != nil {
		return 1, nil // fail-open on Redis error
	}
	return result, nil
}

// Clear removes all keys matching the given pattern using SCAN
func (c *redisCache) Clear(ctx context.Context, pattern string) error {
	if c.client == nil {
		return errors.New("redis client not initialized")
	}

	var cursor uint64
	for {
		keys, nextCursor, err := c.client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return err
		}

		if len(keys) > 0 {
			if err := c.client.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return nil
}
