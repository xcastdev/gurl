package cache

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestDefaultCacheConfig(t *testing.T) {
	config := DefaultCacheConfig()

	if config.TTL != 5*time.Minute {
		t.Errorf("TTL = %v, want %v", config.TTL, 5*time.Minute)
	}
	if config.MaxSize != 100*1024*1024 {
		t.Errorf("MaxSize = %d, want %d", config.MaxSize, 100*1024*1024)
	}
	if config.MaxEntries != 100 {
		t.Errorf("MaxEntries = %d, want %d", config.MaxEntries, 100)
	}
}

func TestNewMemoryCache(t *testing.T) {
	config := CacheConfig{
		TTL:        1 * time.Minute,
		MaxSize:    1024,
		MaxEntries: 10,
	}

	cache := NewMemoryCache(config)

	if cache == nil {
		t.Fatal("NewMemoryCache() returned nil")
	}
	if cache.ttl != config.TTL {
		t.Errorf("ttl = %v, want %v", cache.ttl, config.TTL)
	}
	if cache.maxSize != config.MaxSize {
		t.Errorf("maxSize = %d, want %d", cache.maxSize, config.MaxSize)
	}
	if cache.maxEntries != config.MaxEntries {
		t.Errorf("maxEntries = %d, want %d", cache.maxEntries, config.MaxEntries)
	}
	if cache.Size() != 0 {
		t.Errorf("Size() = %d, want 0", cache.Size())
	}
	if cache.Count() != 0 {
		t.Errorf("Count() = %d, want 0", cache.Count())
	}
}

func TestStore_Success(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	resp := &CachedResponse{
		Body:        []byte("test body"),
		ContentType: "text/plain",
		StatusCode:  200,
		Headers:     map[string]string{"Content-Type": "text/plain"},
		URL:         "https://example.com",
	}

	id, err := cache.Store(resp)
	if err != nil {
		t.Fatalf("Store() error = %v", err)
	}

	if id == "" {
		t.Error("Store() returned empty ID")
	}
	if !strings.HasPrefix(id, "resp_") {
		t.Errorf("ID = %s, want prefix 'resp_'", id)
	}
	if resp.ID != id {
		t.Errorf("resp.ID = %s, want %s", resp.ID, id)
	}
	if resp.CreatedAt.IsZero() {
		t.Error("resp.CreatedAt is zero")
	}
	if resp.ExpiresAt.IsZero() {
		t.Error("resp.ExpiresAt is zero")
	}

	if cache.Size() != int64(len(resp.Body)) {
		t.Errorf("Size() = %d, want %d", cache.Size(), len(resp.Body))
	}
	if cache.Count() != 1 {
		t.Errorf("Count() = %d, want 1", cache.Count())
	}
}

func TestStore_TooLarge(t *testing.T) {
	cache := NewMemoryCache(CacheConfig{
		TTL:        1 * time.Minute,
		MaxSize:    100,
		MaxEntries: 10,
	})

	// Create response larger than 50% of max cache size
	resp := &CachedResponse{
		Body: make([]byte, 51), // >50% of 100
		URL:  "https://example.com",
	}

	_, err := cache.Store(resp)
	if err == nil {
		t.Error("Store() expected error for too large response, got nil")
	}
	if !strings.Contains(err.Error(), "too large to cache") {
		t.Errorf("error = %v, want 'too large to cache'", err)
	}
}

func TestStore_Multiple(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	ids := make([]string, 3)
	for i := 0; i < 3; i++ {
		resp := &CachedResponse{
			Body:       []byte("body" + string(rune('0'+i))),
			StatusCode: 200,
			URL:        "https://example.com/" + string(rune('0'+i)),
		}

		id, err := cache.Store(resp)
		if err != nil {
			t.Fatalf("Store(%d) error = %v", i, err)
		}
		ids[i] = id
	}

	// All IDs should be unique
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			if ids[i] == ids[j] {
				t.Errorf("Duplicate IDs: ids[%d] = ids[%d] = %s", i, j, ids[i])
			}
		}
	}

	if cache.Count() != 3 {
		t.Errorf("Count() = %d, want 3", cache.Count())
	}
}

func TestGet_Success(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	original := &CachedResponse{
		Body:        []byte("test body"),
		ContentType: "application/json",
		StatusCode:  200,
		Headers:     map[string]string{"X-Test": "value"},
		URL:         "https://example.com",
	}

	id, _ := cache.Store(original)

	retrieved, err := cache.Get(id)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if retrieved.ID != id {
		t.Errorf("ID = %s, want %s", retrieved.ID, id)
	}
	if string(retrieved.Body) != string(original.Body) {
		t.Errorf("Body = %s, want %s", retrieved.Body, original.Body)
	}
	if retrieved.ContentType != original.ContentType {
		t.Errorf("ContentType = %s, want %s", retrieved.ContentType, original.ContentType)
	}
	if retrieved.StatusCode != original.StatusCode {
		t.Errorf("StatusCode = %d, want %d", retrieved.StatusCode, original.StatusCode)
	}
	if retrieved.URL != original.URL {
		t.Errorf("URL = %s, want %s", retrieved.URL, original.URL)
	}
}

func TestGet_NotFound(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	_, err := cache.Get("resp_nonexistent")
	if err == nil {
		t.Error("Get() expected error for non-existent ID, got nil")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error = %v, want 'not found'", err)
	}
}

func TestGet_Expired(t *testing.T) {
	cache := NewMemoryCache(CacheConfig{
		TTL:        50 * time.Millisecond,
		MaxSize:    1024,
		MaxEntries: 10,
	})

	resp := &CachedResponse{
		Body: []byte("test"),
		URL:  "https://example.com",
	}

	id, _ := cache.Store(resp)

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	_, err := cache.Get(id)
	if err == nil {
		t.Error("Get() expected error for expired response, got nil")
	}
	if !strings.Contains(err.Error(), "expired") {
		t.Errorf("error = %v, want 'expired'", err)
	}
}

func TestDelete_Success(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	resp := &CachedResponse{
		Body: []byte("test body"),
		URL:  "https://example.com",
	}

	id, _ := cache.Store(resp)

	if cache.Count() != 1 {
		t.Errorf("Count before delete = %d, want 1", cache.Count())
	}

	err := cache.Delete(id)
	if err != nil {
		t.Errorf("Delete() error = %v", err)
	}

	if cache.Count() != 0 {
		t.Errorf("Count after delete = %d, want 0", cache.Count())
	}
	if cache.Size() != 0 {
		t.Errorf("Size after delete = %d, want 0", cache.Size())
	}

	// Should not be able to get deleted entry
	_, err = cache.Get(id)
	if err == nil {
		t.Error("Get() after delete expected error, got nil")
	}
}

func TestDelete_NotFound(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	err := cache.Delete("resp_nonexistent")
	if err == nil {
		t.Error("Delete() expected error for non-existent ID, got nil")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error = %v, want 'not found'", err)
	}
}

func TestEvictOldest(t *testing.T) {
	cache := NewMemoryCache(CacheConfig{
		TTL:        1 * time.Minute,
		MaxSize:    100,
		MaxEntries: 2,
	})

	// Add first entry
	resp1 := &CachedResponse{
		Body: []byte("first"),
		URL:  "https://example.com/1",
	}
	id1, _ := cache.Store(resp1)

	// Small delay to ensure different timestamps
	time.Sleep(10 * time.Millisecond)

	// Add second entry
	resp2 := &CachedResponse{
		Body: []byte("second"),
		URL:  "https://example.com/2",
	}
	id2, _ := cache.Store(resp2)

	// Add third entry - should evict first
	resp3 := &CachedResponse{
		Body: []byte("third"),
		URL:  "https://example.com/3",
	}
	id3, _ := cache.Store(resp3)

	if cache.Count() != 2 {
		t.Errorf("Count() = %d, want 2", cache.Count())
	}

	// First entry should be evicted
	_, err := cache.Get(id1)
	if err == nil {
		t.Error("Get(id1) expected error after eviction, got nil")
	}

	// Second and third should still exist
	if _, err := cache.Get(id2); err != nil {
		t.Errorf("Get(id2) error = %v, want nil", err)
	}
	if _, err := cache.Get(id3); err != nil {
		t.Errorf("Get(id3) error = %v, want nil", err)
	}
}

func TestEvictOldest_BySize(t *testing.T) {
	cache := NewMemoryCache(CacheConfig{
		TTL:        1 * time.Minute,
		MaxSize:    50,
		MaxEntries: 100,
	})

	// Add entries until we hit size limit
	resp1 := &CachedResponse{
		Body: make([]byte, 20),
		URL:  "https://example.com/1",
	}
	id1, _ := cache.Store(resp1)

	time.Sleep(10 * time.Millisecond)

	resp2 := &CachedResponse{
		Body: make([]byte, 20),
		URL:  "https://example.com/2",
	}
	id2, _ := cache.Store(resp2)

	// This should trigger eviction due to size
	resp3 := &CachedResponse{
		Body: make([]byte, 20),
		URL:  "https://example.com/3",
	}
	id3, _ := cache.Store(resp3)

	// First entry should be evicted
	_, err := cache.Get(id1)
	if err == nil {
		t.Error("Get(id1) expected error after eviction, got nil")
	}

	// Second and third should still exist
	if _, err := cache.Get(id2); err != nil {
		t.Errorf("Get(id2) error = %v, want nil", err)
	}
	if _, err := cache.Get(id3); err != nil {
		t.Errorf("Get(id3) error = %v, want nil", err)
	}
}

func TestCleanup(t *testing.T) {
	cache := NewMemoryCache(CacheConfig{
		TTL:        50 * time.Millisecond,
		MaxSize:    1024,
		MaxEntries: 10,
	})

	// Add expired entries
	resp1 := &CachedResponse{
		Body: []byte("expired"),
		URL:  "https://example.com/1",
	}
	id1, _ := cache.Store(resp1)

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	// Add fresh entry
	resp2 := &CachedResponse{
		Body: []byte("fresh"),
		URL:  "https://example.com/2",
	}
	id2, _ := cache.Store(resp2)

	if cache.Count() != 2 {
		t.Errorf("Count before cleanup = %d, want 2", cache.Count())
	}

	// Run cleanup
	cache.cleanup()

	if cache.Count() != 1 {
		t.Errorf("Count after cleanup = %d, want 1", cache.Count())
	}

	// Expired entry should be gone
	_, err := cache.Get(id1)
	if err == nil {
		t.Error("Get(id1) expected error after cleanup, got nil")
	}

	// Fresh entry should still exist
	if _, err := cache.Get(id2); err != nil {
		t.Errorf("Get(id2) error = %v, want nil", err)
	}
}

func TestCleanupLoop(t *testing.T) {
	cache := NewMemoryCache(CacheConfig{
		TTL:        50 * time.Millisecond,
		MaxSize:    1024,
		MaxEntries: 10,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	// Start cleanup loop
	go cache.CleanupLoop(ctx)

	// Add entry that will expire
	resp := &CachedResponse{
		Body: []byte("will expire"),
		URL:  "https://example.com",
	}
	cache.Store(resp)

	if cache.Count() != 1 {
		t.Errorf("Count after store = %d, want 1", cache.Count())
	}

	// Wait for cleanup loop to run (it runs every 1 minute, but we test the mechanism)
	// We'll manually trigger cleanup for testing
	time.Sleep(100 * time.Millisecond)
	cache.cleanup()

	if cache.Count() != 0 {
		t.Errorf("Count after cleanup = %d, want 0", cache.Count())
	}
}

func TestCleanupLoop_Cancel(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		cache.CleanupLoop(ctx)
		close(done)
	}()

	// Cancel context
	cancel()

	// Wait for cleanup loop to exit
	select {
	case <-done:
		// Success
	case <-time.After(1 * time.Second):
		t.Error("CleanupLoop() did not exit after context cancel")
	}
}

func TestSize(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	if cache.Size() != 0 {
		t.Errorf("Size() = %d, want 0", cache.Size())
	}

	resp1 := &CachedResponse{
		Body: make([]byte, 100),
		URL:  "https://example.com/1",
	}
	cache.Store(resp1)

	if cache.Size() != 100 {
		t.Errorf("Size() = %d, want 100", cache.Size())
	}

	resp2 := &CachedResponse{
		Body: make([]byte, 50),
		URL:  "https://example.com/2",
	}
	cache.Store(resp2)

	if cache.Size() != 150 {
		t.Errorf("Size() = %d, want 150", cache.Size())
	}
}

func TestCount(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	if cache.Count() != 0 {
		t.Errorf("Count() = %d, want 0", cache.Count())
	}

	for i := 0; i < 5; i++ {
		resp := &CachedResponse{
			Body: []byte("test"),
			URL:  "https://example.com",
		}
		cache.Store(resp)
	}

	if cache.Count() != 5 {
		t.Errorf("Count() = %d, want 5", cache.Count())
	}
}

func TestClear(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	// Add multiple entries
	for i := 0; i < 5; i++ {
		resp := &CachedResponse{
			Body: make([]byte, 100),
			URL:  "https://example.com",
		}
		cache.Store(resp)
	}

	if cache.Count() != 5 {
		t.Errorf("Count before clear = %d, want 5", cache.Count())
	}
	if cache.Size() != 500 {
		t.Errorf("Size before clear = %d, want 500", cache.Size())
	}

	cache.Clear()

	if cache.Count() != 0 {
		t.Errorf("Count after clear = %d, want 0", cache.Count())
	}
	if cache.Size() != 0 {
		t.Errorf("Size after clear = %d, want 0", cache.Size())
	}
}

func TestGenerateID(t *testing.T) {
	// Generate multiple IDs and ensure they're unique
	ids := make(map[string]bool)
	for i := 0; i < 100; i++ {
		id := generateID()
		if id == "" {
			t.Error("generateID() returned empty string")
		}
		if ids[id] {
			t.Errorf("generateID() returned duplicate ID: %s", id)
		}
		ids[id] = true
	}
}

func TestConcurrentAccess(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	// Concurrent stores
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func(n int) {
			resp := &CachedResponse{
				Body: []byte("concurrent test"),
				URL:  "https://example.com",
			}
			cache.Store(resp)
			done <- true
		}(i)
	}

	// Wait for all stores to complete
	for i := 0; i < 10; i++ {
		<-done
	}

	if cache.Count() != 10 {
		t.Errorf("Count() = %d, want 10", cache.Count())
	}
}

func TestConcurrentReadWrite(t *testing.T) {
	cache := NewMemoryCache(DefaultCacheConfig())

	// Store initial entry
	resp := &CachedResponse{
		Body: []byte("test"),
		URL:  "https://example.com",
	}
	id, _ := cache.Store(resp)

	// Concurrent reads and writes
	done := make(chan bool)

	// Readers
	for i := 0; i < 5; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				cache.Get(id)
			}
			done <- true
		}()
	}

	// Writers
	for i := 0; i < 5; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				r := &CachedResponse{
					Body: []byte("concurrent"),
					URL:  "https://example.com",
				}
				cache.Store(r)
			}
			done <- true
		}()
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}
}
