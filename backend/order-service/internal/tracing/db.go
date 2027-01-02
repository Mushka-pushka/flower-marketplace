package tracing

import (
	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pgx attaches the OpenTelemetry query tracer to a pool config. Query parameters are not recorded.
func Pgx(cfg *pgxpool.Config) *pgxpool.Config {
	cfg.ConnConfig.Tracer = otelpgx.NewTracer()
	return cfg
}
