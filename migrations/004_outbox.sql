-- +goose Up
CREATE TABLE IF NOT EXISTS outbox_events (
    id         BIGSERIAL PRIMARY KEY,
    queue      VARCHAR(100) NOT NULL,
    payload    JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at    TIMESTAMPTZ,
    attempts   INT NOT NULL DEFAULT 0,
    last_error TEXT
);
CREATE INDEX IF NOT EXISTS idx_outbox_events_unsent ON outbox_events (id) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS outbox_events;