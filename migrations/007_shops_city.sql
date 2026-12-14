-- +goose Up
ALTER TABLE shops ADD COLUMN IF NOT EXISTS city VARCHAR(100);
CREATE INDEX IF NOT EXISTS idx_shops_city ON shops (city);

-- +goose Down
DROP INDEX IF EXISTS idx_shops_city;
ALTER TABLE shops DROP COLUMN IF EXISTS city;
