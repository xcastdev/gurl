// Package cache provides an in-memory response cache for the MCP server.
// It implements thread-safe storage with TTL, size limits, and automatic cleanup.
package cache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// CacheConfig holds configuration for the memory cache.
type CacheConfig struct {
	TTL        time.Duration // Time-to-live for cached responses
	MaxSize    int64         // Maximum total cache size in bytes
	MaxEntries int           // Maximum number of cached entries
}

// DefaultCacheConfig returns the default cache configuration.
// - TTL: 5 minutes
// - MaxSize: 100MB
// - MaxEntries: 100
func DefaultCacheConfig() CacheConfig {
	return CacheConfig{
		TTL:        5 * time.Minute,
		MaxSize:    100 * 1024 * 1024, // 100MB
		MaxEntries: 100,
	}
}

// CachedResponse represents a stored HTTP response in the cache.
type CachedResponse struct {
	ID          string            // Unique identifier (format: "resp_<random>")
	Body        []byte            // Response body
	ContentType string            // Content-Type header
	StatusCode  int               // HTTP status code
	Headers     map[string]string // Response headers
	URL         string            // Original request URL
	CreatedAt   time.Time         // When the response was cached
	ExpiresAt   time.Time         // When the response expires
}

// MemoryCache is a thread-safe in-memory cache for HTTP responses.
type MemoryCache struct {
	store       map[string]*CachedResponse
	mu          sync.RWMutex
	ttl         time.Duration
	maxSize     int64
	maxEntries  int
	currentSize int64
}

// NewMemoryCache creates a new in-memory cache with the given configuration.
func NewMemoryCache(config CacheConfig) *MemoryCache {
	return &MemoryCache{
		store:      make(map[string]*CachedResponse),
		ttl:        config.TTL,
		maxSize:    config.MaxSize,
		maxEntries: config.MaxEntries,
	}
}

// Store saves a response to the cache and returns its unique ID.
// Returns an error if the response is too large (>50% of max cache size).
// Automatically evicts oldest entries if cache is full.
func (c *MemoryCache) Store(resp *CachedResponse) (string, error) {
	bodySize := int64(len(resp.Body))

	// Reject if single response is too large (>50% of cache)
	if bodySize > c.maxSize/2 {
		return "", fmt.Errorf("response too large to cache: %d bytes (max %d bytes)", bodySize, c.maxSize/2)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Evict until we have space
	for c.currentSize+bodySize > c.maxSize || len(c.store) >= c.maxEntries {
		if !c.evictOldest() {
			return "", fmt.Errorf("unable to evict entries to make space")
		}
	}

	// Generate unique ID
	id := "resp_" + generateID()
	now := time.Now()

	resp.ID = id
	resp.CreatedAt = now
	resp.ExpiresAt = now.Add(c.ttl)

	c.store[id] = resp
	c.currentSize += bodySize

	return id, nil
}

// Get retrieves a cached response by ID.
// Returns an error if the response is not found or has expired.
func (c *MemoryCache) Get(id string) (*CachedResponse, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	resp, ok := c.store[id]
	if !ok {
		return nil, fmt.Errorf("response not found: %s", id)
	}

	if time.Now().After(resp.ExpiresAt) {
		return nil, fmt.Errorf("response expired: %s", id)
	}

	return resp, nil
}

// Delete removes a response from the cache by ID.
// Returns an error if the response is not found.
func (c *MemoryCache) Delete(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	resp, ok := c.store[id]
	if !ok {
		return fmt.Errorf("response not found: %s", id)
	}

	c.currentSize -= int64(len(resp.Body))
	delete(c.store, id)

	return nil
}

// evictOldest removes the oldest entry from the cache.
// Returns true if an entry was evicted, false if cache is empty.
// Must be called with lock held.
func (c *MemoryCache) evictOldest() bool {
	var oldestID string
	var oldestTime time.Time

	for id, resp := range c.store {
		if oldestID == "" || resp.CreatedAt.Before(oldestTime) {
			oldestID = id
			oldestTime = resp.CreatedAt
		}
	}

	if oldestID == "" {
		return false
	}

	c.currentSize -= int64(len(c.store[oldestID].Body))
	delete(c.store, oldestID)
	return true
}

// CleanupLoop runs a background cleanup task that removes expired entries.
// Runs every 1 minute until the context is canceled.
func (c *MemoryCache) CleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.cleanup()
		}
	}
}

// cleanup removes all expired entries from the cache.
func (c *MemoryCache) cleanup() {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	for id, resp := range c.store {
		if now.After(resp.ExpiresAt) {
			c.currentSize -= int64(len(resp.Body))
			delete(c.store, id)
		}
	}
}

// Size returns the current total size of cached data in bytes.
func (c *MemoryCache) Size() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.currentSize
}

// Count returns the current number of cached entries.
func (c *MemoryCache) Count() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.store)
}

// Clear removes all entries from the cache.
func (c *MemoryCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.store = make(map[string]*CachedResponse)
	c.currentSize = 0
}

// generateID creates a random unique identifier.
func generateID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}
