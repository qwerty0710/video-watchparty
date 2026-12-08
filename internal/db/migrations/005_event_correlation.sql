-- +goose Up
ALTER TABLE outbox_events ADD COLUMN request_id text,ADD COLUMN trace_id text;
-- +goose Down
-- Correlation history is retained until normal event expiry.
