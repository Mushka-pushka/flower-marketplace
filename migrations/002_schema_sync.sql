-- +goose Up
-- Columns used by the services but missing from 001_init.sql.
ALTER TABLE users   ADD COLUMN IF NOT EXISTS avatar_url VARCHAR(500);
ALTER TABLE users   ADD COLUMN IF NOT EXISTS shop_id UUID REFERENCES shops(id) ON DELETE SET NULL;
ALTER TABLE reviews ADD COLUMN IF NOT EXISTS reply TEXT;
ALTER TABLE reviews ADD COLUMN IF NOT EXISTS reply_created_at TIMESTAMP;
ALTER TABLE reviews ADD COLUMN IF NOT EXISTS reply_updated_at TIMESTAMP;
ALTER TABLE orders  ADD COLUMN IF NOT EXISTS commission DECIMAL(10,2) NOT NULL DEFAULT 0;

-- Empty phone numbers must be NULL because users.phone is UNIQUE.
UPDATE users SET phone = NULL WHERE phone = '';

-- One review per user per product (duplicates keep the oldest row).
DELETE FROM reviews a USING reviews b
WHERE a.user_id = b.user_id AND a.product_id = b.product_id AND a.ctid > b.ctid;
CREATE UNIQUE INDEX IF NOT EXISTS uq_reviews_user_product ON reviews (user_id, product_id);

CREATE INDEX IF NOT EXISTS idx_reviews_product_id ON reviews (product_id);
CREATE INDEX IF NOT EXISTS idx_delivery_addresses_user_id ON delivery_addresses (user_id);