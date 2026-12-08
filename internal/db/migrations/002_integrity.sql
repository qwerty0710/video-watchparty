-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION protect_playback_segment() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended(NEW.party_id::text||NEW.account_id::text,910));
 IF TG_OP='UPDATE' AND (NEW.id,NEW.party_id,NEW.account_id,NEW.device_session_id,NEW.device_epoch,NEW.connection_generation,NEW.host_epoch,NEW.content_id,NEW.content_revision,NEW.billing_class,NEW.entitlement_version,NEW.started_at) IS DISTINCT FROM (OLD.id,OLD.party_id,OLD.account_id,OLD.device_session_id,OLD.device_epoch,OLD.connection_generation,OLD.host_epoch,OLD.content_id,OLD.content_revision,OLD.billing_class,OLD.entitlement_version,OLD.started_at) THEN RAISE EXCEPTION 'immutable playback segment' USING ERRCODE='23514'; END IF;
 IF TG_OP='UPDATE' AND OLD.ended_at IS NOT NULL AND (NEW.ended_at IS NULL OR NEW.ended_at>OLD.ended_at) THEN RAISE EXCEPTION 'segment cutoff cannot extend' USING ERRCODE='23514'; END IF;
 IF EXISTS(SELECT 1 FROM playback_sessions s WHERE s.party_id=NEW.party_id AND s.account_id=NEW.account_id AND s.id<>NEW.id AND s.started_at<COALESCE(NEW.ended_at,'infinity') AND COALESCE(s.ended_at,'infinity')>NEW.started_at) THEN RAISE EXCEPTION 'overlapping playback segments' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER protect_playback_segment BEFORE INSERT OR UPDATE ON playback_sessions FOR EACH ROW EXECUTE FUNCTION protect_playback_segment();
-- +goose StatementBegin
CREATE FUNCTION protect_usage_interval() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s playback_sessions; r quota_reservations;
BEGIN
 SELECT * INTO STRICT s FROM playback_sessions WHERE id=NEW.playback_session_id FOR UPDATE;
 IF s.account_id<>NEW.account_id OR NEW.start_at<s.started_at OR (s.ended_at IS NOT NULL AND NEW.end_at>s.ended_at) THEN RAISE EXCEPTION 'interval segment bounds mismatch' USING ERRCODE='23514'; END IF;
 IF s.billing_class='PREMIUM' AND (NEW.charged_ms<>0 OR NEW.reservation_id IS NOT NULL) THEN RAISE EXCEPTION 'premium interval cannot charge quota' USING ERRCODE='23514'; END IF;
 IF s.billing_class='SPONSORED' THEN
  IF NEW.reservation_id IS NULL THEN RAISE EXCEPTION 'sponsored reservation required' USING ERRCODE='23514'; END IF;
  SELECT * INTO STRICT r FROM quota_reservations WHERE id=NEW.reservation_id;
  IF r.playback_session_id<>s.id OR r.account_id<>NEW.account_id OR NEW.start_at<r.not_before OR NEW.end_at>r.valid_until THEN RAISE EXCEPTION 'reservation identity bounds mismatch' USING ERRCODE='23514'; END IF;
 END IF;
 IF NEW.charged_ms>EXTRACT(epoch FROM(NEW.end_at-NEW.start_at))*1000 THEN RAISE EXCEPTION 'charge exceeds elapsed duration' USING ERRCODE='23514'; END IF;
 IF NEW.certainty='CONFIRMED' AND EXISTS(SELECT 1 FROM usage_intervals u WHERE u.playback_session_id=NEW.playback_session_id AND u.id<>NEW.id AND u.certainty='CONFIRMED' AND u.start_at<NEW.end_at AND u.end_at>NEW.start_at) THEN RAISE EXCEPTION 'overlapping measured duration' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER protect_usage_interval BEFORE INSERT OR UPDATE ON usage_intervals FOR EACH ROW EXECUTE FUNCTION protect_usage_interval();
-- +goose StatementBegin
CREATE FUNCTION protect_reservation_identity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.playback_session_id,NEW.content_id,NEW.content_revision,NEW.account_id,NEW.party_id,NEW.device_session_id,NEW.device_epoch,NEW.connection_generation,NEW.host_epoch,NEW.entitlement_version,NEW.billing_class,NEW.request_id,NEW.reserved_ms,NEW.issued_at,NEW.not_before,NEW.valid_until) IS DISTINCT FROM (OLD.playback_session_id,OLD.content_id,OLD.content_revision,OLD.account_id,OLD.party_id,OLD.device_session_id,OLD.device_epoch,OLD.connection_generation,OLD.host_epoch,OLD.entitlement_version,OLD.billing_class,OLD.request_id,OLD.reserved_ms,OLD.issued_at,OLD.not_before,OLD.valid_until) THEN RAISE EXCEPTION 'immutable reservation identity' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER protect_reservation_identity BEFORE UPDATE ON quota_reservations FOR EACH ROW EXECUTE FUNCTION protect_reservation_identity();
-- +goose Down
DROP TRIGGER IF EXISTS protect_reservation_identity ON quota_reservations;
DROP FUNCTION IF EXISTS protect_reservation_identity();
DROP TRIGGER IF EXISTS protect_usage_interval ON usage_intervals;
DROP FUNCTION IF EXISTS protect_usage_interval();
DROP TRIGGER IF EXISTS protect_playback_segment ON playback_sessions;
DROP FUNCTION IF EXISTS protect_playback_segment();
