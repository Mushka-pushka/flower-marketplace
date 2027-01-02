package tracing

import (
	"log/slog"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// Redis traces Valkey commands of the client.
func Redis(c *redis.Client) {
	if err := redisotel.InstrumentTracing(c); err != nil {
		slog.Warn("instrument valkey tracing", "error", err)
	}
}
