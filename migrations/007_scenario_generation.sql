-- +goose Up
ALTER TABLE demo_state ADD COLUMN generation uuid NOT NULL DEFAULT gen_random_uuid();
CREATE FUNCTION app_generation() RETURNS uuid LANGUAGE sql STABLE AS 'SELECT generation FROM demo_state WHERE id';
ALTER TABLE outbox_events ADD COLUMN demo_generation uuid NOT NULL DEFAULT app_generation();
ALTER TABLE analytics_events ADD COLUMN demo_generation uuid;
CREATE TABLE consumer_deadletters (
 consumer text NOT NULL, topic text NOT NULL, partition_id int NOT NULL, record_offset bigint NOT NULL,
 record_hash text NOT NULL, reason text NOT NULL, collected_at timestamptz NOT NULL DEFAULT app_now(),
 expires_at timestamptz NOT NULL DEFAULT app_now()+interval '30 days',
 PRIMARY KEY(consumer,topic,partition_id,record_offset)
);
-- +goose Down
-- Scenario history is not restored through migration rollback.
