-- +goose Up
-- Identity linkage expires from collection; opaque party IDs may remain for still-valid usage FKs.
ALTER TABLE parties ALTER COLUMN creator_id DROP NOT NULL;
ALTER TABLE parties ADD CONSTRAINT active_party_has_creator CHECK(creator_id IS NOT NULL OR status IN('CANCELLED','ENDED','EXPIRED'));
CREATE INDEX terminal_party_privacy_deadline ON parties(created_at) WHERE creator_id IS NOT NULL AND status IN('CANCELLED','ENDED','EXPIRED');
-- +goose Down
-- Anonymized creator identities must not be reconstructed by rollback.
