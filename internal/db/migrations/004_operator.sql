-- +goose Up
CREATE TABLE demo_faults(name text PRIMARY KEY,enabled boolean NOT NULL,party_id uuid REFERENCES parties(id) ON DELETE CASCADE,latency_ms int NOT NULL DEFAULT 0 CHECK(latency_ms BETWEEN 0 AND 10000),updated_at timestamptz NOT NULL DEFAULT app_now());
CREATE TABLE demo_state(id boolean PRIMARY KEY DEFAULT true CHECK(id),scenario text NOT NULL DEFAULT 'clean-start',started_at timestamptz NOT NULL DEFAULT clock_timestamp());
INSERT INTO demo_state(id) VALUES(true);
-- +goose Down
-- Sandbox control state is forward migrated; no rollback resurrects revoked authority.
