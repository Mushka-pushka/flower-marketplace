#!/usr/bin/env bash
# One-time setup after `docker compose up -d` and the PostgreSQL migrations, before the first start of the services:
# the language model, the read-only PostgreSQL role for analytics and the SereneDB objects
# (search schema, foreign server, LLM secret, agent role). Safe to run repeatedly.
# The defaults below are for local development; override them through the environment.
set -uo pipefail
cd "$(dirname "$0")/.."

PG_USER="${DB_USER:-flower_user}"
PG_DB="${DB_NAME:-flower_marketplace}"
SERENE_PASSWORD="${SERENEDB_PASSWORD:-change_me}"
ANALYTICS_PASSWORD="${ANALYTICS_DB_PASSWORD:-analytics_secret}"
AGENT_PASSWORD="${AGENT_DB_PASSWORD:-agent_secret}"
LLM_MODEL="${ASSISTANT_LLM_MODEL:-qwen2.5:3b}"
LLM_URL="${ASSISTANT_LLM_URL:-http://ollama:11434}"
SEARCH_SCHEMA="backend/catalog-service/internal/searchindex/schema.sql"

pg()     { docker compose exec -T postgres psql -U "$PG_USER" -d "$PG_DB" -v ON_ERROR_STOP=1 "$@"; }
serene() { docker compose exec -T -e PGPASSWORD="$SERENE_PASSWORD" postgres psql -h serenedb -p 7890 -U postgres "$@"; }
quiet()  { grep -v "already exists" >&2 || true; }

echo "1/6 Waiting for SereneDB..."
for i in $(seq 1 30); do
  serene -c "SELECT 1" >/dev/null 2>&1 && break
  [ "$i" = 30 ] && { echo "SereneDB is not reachable"; exit 1; }
  sleep 2
done

echo "2/6 Pulling the language model $LLM_MODEL (the first run downloads about 2 GB)..."
docker compose exec -T ollama ollama pull "$LLM_MODEL" || echo "WARNING: model was not pulled, the assistant will return the found text only"

echo "3/6 PostgreSQL: read-only role for analytics..."
pg <<SQL || { echo "PostgreSQL step failed: are the migrations applied (docker compose logs migrate)?"; exit 1; }
DO \$\$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'analytics_reader') THEN
    CREATE ROLE analytics_reader LOGIN PASSWORD '$ANALYTICS_PASSWORD';
  END IF;
END
\$\$;
ALTER ROLE analytics_reader PASSWORD '$ANALYTICS_PASSWORD';
GRANT CONNECT ON DATABASE "$PG_DB" TO analytics_reader;
GRANT USAGE ON SCHEMA public TO analytics_reader;
GRANT SELECT ON orders, order_items, products, shops, categories TO analytics_reader;
SQL

echo "4/6 SereneDB: search index schema..."
if serene -c "SELECT 1 FROM products_search LIMIT 0" >/dev/null 2>&1; then
  serene -c "SELECT city, emb FROM products_search LIMIT 0" >/dev/null 2>&1 || {
    echo "products_search has an outdated schema (no city/emb). Drop the table in SereneDB and run this script again."
    exit 1
  }
  echo "already exists"
else
  serene 2> >(quiet) < "$SEARCH_SCHEMA"
  serene -c "SELECT city, emb FROM products_search LIMIT 0" >/dev/null 2>&1 || { echo "search schema failed"; exit 1; }
fi

echo "5/6 SereneDB: foreign server and LLM secret..."
serene 2> >(quiet) <<SQL
CREATE SERVER shop FOREIGN DATA WRAPPER postgres_fdw
  OPTIONS (host 'postgres', port '5432', database '$PG_DB', user 'analytics_reader', password '$ANALYTICS_PASSWORD');
CREATE OR REPLACE SECRET llm (TYPE openai, base_url '$LLM_URL', model '$LLM_MODEL');
SQL

echo "6/6 SereneDB: read-only role for AI agents..."
serene 2> >(quiet) <<SQL
CREATE ROLE agent_catalog LOGIN PASSWORD '$AGENT_PASSWORD';
GRANT SELECT ON products_search TO agent_catalog;
SQL

echo "Check: orders visible from SereneDB"
serene -c "SELECT count(*) AS orders FROM shop.public.orders" || true
echo "Done."