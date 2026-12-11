-- +goose Up
ALTER TABLE payments ADD COLUMN IF NOT EXISTS order_notified_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE payments DROP COLUMN IF EXISTS order_notified_at;