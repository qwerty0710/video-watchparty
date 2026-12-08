-- +goose Up
ALTER TABLE playback_states ADD COLUMN report_position_ms bigint NOT NULL DEFAULT 0,ADD COLUMN report_program_time timestamptz,ADD COLUMN report_observed_sequence bigint NOT NULL DEFAULT 0,ADD COLUMN live_generation text NOT NULL DEFAULT '';
ALTER TABLE playback_sessions ADD COLUMN entitlement_valid_until timestamptz;
CREATE INDEX usage_session_ranges ON usage_intervals(playback_session_id,start_at,end_at);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION protect_playback_segment() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended(NEW.party_id::text||NEW.account_id::text,910));
 IF TG_OP='UPDATE' AND (to_jsonb(NEW)-'ended_at') IS DISTINCT FROM (to_jsonb(OLD)-'ended_at') THEN RAISE EXCEPTION 'immutable playback segment' USING ERRCODE='23514'; END IF;
 IF TG_OP='UPDATE' AND OLD.ended_at IS NOT NULL AND (NEW.ended_at IS NULL OR NEW.ended_at>OLD.ended_at) THEN RAISE EXCEPTION 'segment cutoff cannot extend' USING ERRCODE='23514'; END IF;
 IF EXISTS(SELECT 1 FROM playback_sessions s WHERE s.party_id=NEW.party_id AND s.account_id=NEW.account_id AND s.id<>NEW.id AND s.started_at<COALESCE(NEW.ended_at,'infinity') AND COALESCE(s.ended_at,'infinity')>NEW.started_at) THEN RAISE EXCEPTION 'overlapping playback segments' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose Down
-- Forward migration only: authorization history is retained.
