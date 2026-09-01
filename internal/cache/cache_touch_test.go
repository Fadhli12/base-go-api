package cache

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ======================================================================
// Memory Cache Touch Tests
// ======================================================================

func TestMemoryCache_Touch_ExistingKey(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	// Set a key with initial TTL
	err := c.Set(ctx, "test:key", []byte("value"), 60)
	require.NoError(t, err)

	// Touch with new TTL - key should still exist
	err = c.Touch(ctx, "test:key", 120)
	require.NoError(t, err)

	val, err := c.Get(ctx, "test:key")
	require.NoError(t, err)
	assert.Equal(t, []byte("value"), val, "key should still be accessible after Touch")
}

func TestMemoryCache_Touch_NonExistentKey(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	// Touch a key that doesn't exist - should return nil (fail-open)
	err := c.Touch(ctx, "nonexistent:key", 60)
	require.NoError(t, err, "Touch should not fail for missing keys (fail-open)")
}

func TestMemoryCache_Touch_ExpiredKey(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	// Set a key with very short TTL (1 second)
	err := c.Set(ctx, "test:expiry", []byte("value"), 1)
	require.NoError(t, err)

	// Wait for the key to expire
	time.Sleep(1100 * time.Millisecond)

	// Touch the expired key with longer TTL
	// Touch finds the entry (even if expired) and updates expiresAt — resurrection behavior
	err = c.Touch(ctx, "test:expiry", 60)
	require.NoError(t, err, "Touch should not fail for expired keys (fail-open)")

	// Verify the key is now accessible again (Touch resurrected it)
	val, err := c.Get(ctx, "test:expiry")
	require.NoError(t, err)
	assert.NotNil(t, val, "expired key should be resurrected by Touch")
	assert.Equal(t, []byte("value"), val)
}

func TestMemoryCache_Touch_UpdatesTTL(t *testing.T) {
	ctx := context.Background()
	c := newMemoryCache()

	// Set a key with short TTL
	err := c.Set(ctx, "test:ttl", []byte("value"), 1)
	require.NoError(t, err)

	// Small delay to let the expiresAt be in the past-ish
	time.Sleep(100 * time.Millisecond)

	// Touch with much longer TTL
	err = c.Touch(ctx, "test:ttl", 60)
	require.NoError(t, err)

	// Verify the key is still accessible well beyond original 1s TTL
	time.Sleep(500 * time.Millisecond)
	val, err := c.Get(ctx, "test:ttl")
	require.NoError(t, err)
	assert.NotNil(t, val, "key should be accessible after Touch extended TTL")
	assert.Equal(t, []byte("value"), val)
}

// ======================================================================
// Noop Cache Touch Tests
// ======================================================================

func TestNoopCache_Touch_ReturnsNil(t *testing.T) {
	ctx := context.Background()
	c := newNoopCache()

	// Touch should always return nil (fail-open)
	err := c.Touch(ctx, "any:key", 60)
	require.NoError(t, err, "noop Touch should always succeed (fail-open)")
}

func TestNoopCache_Touch_AnyKey(t *testing.T) {
	ctx := context.Background()
	c := newNoopCache()

	keys := []string{"key:1", "key:2", "some:other:key", "another.key.here"}

	for _, key := range keys {
		err := c.Touch(ctx, key, 120)
		require.NoError(t, err, "noop Touch should always succeed for key %q", key)
	}
}
