-- +goose Up
CREATE TABLE notification_failures(
 delivery_id uuid PRIMARY KEY,
 reason text NOT NULL CHECK(char_length(reason) BETWEEN 1 AND 80),
 failed_at timestamptz NOT NULL DEFAULT app_now(),
 expires_at timestamptz NOT NULL DEFAULT app_now()+interval '30 days'
);
CREATE INDEX notification_failure_expiry ON notification_failures(expires_at);
-- +goose Down
-- Failure metadata contains only delivery IDs and bounded safe categories; prune by expiry.
