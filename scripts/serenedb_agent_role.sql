-- Read-only role for AI agents: search over public product columns only.
-- Run: psql ... -v agent_password='<password>' -f serenedb_agent_role.sql
CREATE ROLE agent_catalog LOGIN PASSWORD :'agent_password';

GRANT SELECT (id, name, category_slug, tags_csv, search_text, price, stock, rating, created_at, city, emb)
  ON products_search TO agent_catalog;