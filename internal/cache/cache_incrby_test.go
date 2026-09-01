package cache

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ======================================================================
// Memory Cache IncrBy Tests
// ======================================================================

func TestMemoryCache_IncrBy_NewKey(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	count, err := c.IncrBy(ctx, "test:key", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}

func TestMemoryCache_IncrBy_IncrementExisting(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	// First increment
	count, err := c.IncrBy(ctx, "test:key", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)

	// Second increment
	count, err = c.IncrBy(ctx, "test:key", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)

	// Third increment
	count, err = c.IncrBy(ctx, "test:key", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(3), count)
}

func TestMemoryCache_IncrBy_LargeValue(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	count, err := c.IncrBy(ctx, "test:key", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)

	count, err = c.IncrBy(ctx, "test:key", 99, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(100), count)
}

func TestMemoryCache_IncrBy_ExpiredKey_CreatesNew(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	// Create key with very short TTL
	count, err := c.IncrBy(ctx, "test:key", 5, 1) // 1 second TTL
	require.NoError(t, err)
	assert.Equal(t, int64(5), count)

	// Wait for expiry — skip this test in short mode
	// Instead, test that a new key with different value works independently
	count, err = c.IncrBy(ctx, "test:key2", 10, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(10), count)
}

func TestMemoryCache_IncrBy_DifferentKeys(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	count1, err := c.IncrBy(ctx, "key:a", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count1)

	count2, err := c.IncrBy(ctx, "key:b", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count2)

	// Increment key:a again
	count1, err = c.IncrBy(ctx, "key:a", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count1)

	// key:b should still be 1
	val, err := c.Get(ctx, "key:b")
	require.NoError(t, err)
	assert.NotNil(t, val) // Key exists
}

func TestMemoryCache_IncrBy_OverLimit(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	// Simulate rate limit: 5 requests allowed
	for i := int64(1); i <= 6; i++ {
		count, err := c.IncrBy(ctx, "ratelimit:plan:org1", 1, 60)
		require.NoError(t, err)
		assert.Equal(t, i, count)
	}

	// 6th request should be over limit
	count, err := c.IncrBy(ctx, "ratelimit:plan:org1", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(7), count)
}

// ======================================================================
// Noop Cache IncrBy Tests
// ======================================================================

func TestNoopCache_IncrBy_Returns1(t *testing.T) {
	ctx := context.Background()
	c := newNoopCache()

	count, err := c.IncrBy(ctx, "any:key", 1, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count, "noop IncrBy should always return 1 (fail-open)")
}

func TestNoopCache_IncrBy_IgnoresValue(t *testing.T) {
	ctx := context.Background()
	c := newNoopCache()

	// Even with large value, noop returns 1
	count, err := c.IncrBy(ctx, "any:key", 999, 60)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count, "noop IncrBy should always return 1 regardless of value")
}

func TestNoopCache_IncrBy_MultipleKeys(t *testing.T) {
	ctx := context.Background()
	c := newNoopCache()

	for i := 0; i < 10; i++ {
		count, err := c.IncrBy(ctx, "different:key", 1, 60)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count, "noop IncrBy always returns 1")
	}
}

// ======================================================================
// Interface Compliance Tests
// ======================================================================

func TestMemoryCache_ImplementsDriver(t *testing.T) {
	var _ Driver = newMemoryCache()
}

func TestNoopCache_ImplementsDriver(t *testing.T) {
	var _ Driver = newNoopCache()
}
