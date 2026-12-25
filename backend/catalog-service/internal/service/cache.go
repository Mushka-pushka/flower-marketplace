package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

const (
	searchCacheTTL   = 60 * time.Minute
	searchVersionKey = "search:version"
)

// SearchCache caches search results in Valkey. It is optional: with a nil client or
// when Valkey is unavailable every operation silently degrades to a cache miss.
// Entries are invalidated by bumping a version counter included in every key;
// stale entries simply expire.
type SearchCache struct {
	client *redis.Client
}

// NewSearchCache creates a cache; client may be nil to disable caching.
func NewSearchCache(client *redis.Client) *SearchCache {
	return &SearchCache{client: client}
}

func (c *SearchCache) enabled() bool {
	return c != nil && c.client != nil
}

// Key returns the cache key of a normalized search request.
func (c *SearchCache) Key(ctx context.Context, req *models.SearchRequest) (string, bool) {
	if !c.enabled() {
		return "", false
	}
	version, err := c.client.Get(ctx, searchVersionKey).Int64()
	if err != nil && !errors.Is(err, redis.Nil) {
		slog.Warn("search cache unavailable", "error", err)
		return "", false
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(payload)
	return fmt.Sprintf("search:v%d:%x", version, sum[:16]), true
}

// Get returns a cached response.
func (c *SearchCache) Get(ctx context.Context, key string) (*models.SearchResponse, bool) {
	data, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			slog.Warn("search cache read failed", "error", err)
		}
		return nil, false
	}
	var resp models.SearchResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, false
	}
	return &resp, true
}

// Set stores a response.
func (c *SearchCache) Set(ctx context.Context, key string, resp *models.SearchResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	if err := c.client.Set(ctx, key, data, searchCacheTTL).Err(); err != nil {
		slog.Warn("search cache write failed", "error", err)
	}
}

// Invalidate makes all cached search results obsolete.
func (c *SearchCache) Invalidate(ctx context.Context) {
	if !c.enabled() {
		return
	}
	if err := c.client.Incr(ctx, searchVersionKey).Err(); err != nil {
		slog.Warn("search cache invalidation failed", "error", err)
	}
}
