package service

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

// unreachableClient is a Valkey client whose connections always fail.
func unreachableClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:       "valkey.invalid:6379",
		MaxRetries: -1,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return nil, errBoom
		},
	})
}

func TestSearchCache_Disabled(t *testing.T) {
	ctx := context.Background()
	req := &models.SearchRequest{Query: "розы"}

	for name, cache := range map[string]*SearchCache{
		"nil client": NewSearchCache(nil),
		"nil cache":  nil,
	} {
		t.Run(name, func(t *testing.T) {
			if cache.enabled() {
				t.Fatal("the cache must be disabled")
			}
			if key, ok := cache.Key(ctx, req); ok || key != "" {
				t.Fatalf("Key = %q, %v", key, ok)
			}
			cache.Invalidate(ctx)
		})
	}
}

func TestSearchCache_UnavailableServer(t *testing.T) {
	client := unreachableClient()
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cache := NewSearchCache(client)
	if !cache.enabled() {
		t.Fatal("the cache must be enabled")
	}

	if key, ok := cache.Key(ctx, &models.SearchRequest{Query: "розы"}); ok || key != "" {
		t.Fatalf("Key must degrade to a miss, got %q, %v", key, ok)
	}
	if resp, ok := cache.Get(ctx, "search:v0:abc"); ok || resp != nil {
		t.Fatalf("Get must degrade to a miss, got %v, %v", resp, ok)
	}
	cache.Set(ctx, "search:v0:abc", &models.SearchResponse{Total: 1})
	cache.Invalidate(ctx)
}
