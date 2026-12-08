-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION protect_reservation_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s playback_sessions;
BEGIN
 SELECT * INTO STRICT s FROM playback_sessions WHERE id=NEW.playback_session_id;
 IF (NEW.account_id,NEW.party_id,NEW.content_id,NEW.content_revision,NEW.billing_class,NEW.device_session_id,NEW.device_epoch,NEW.connection_generation,NEW.host_epoch,NEW.entitlement_version) IS DISTINCT FROM (s.account_id,s.party_id,s.content_id,s.content_revision,s.billing_class,s.device_session_id,s.device_epoch,s.connection_generation,s.host_epoch,s.entitlement_version) THEN RAISE EXCEPTION 'reservation segment fencing mismatch' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER protect_reservation_binding BEFORE INSERT ON quota_reservations FOR EACH ROW EXECUTE FUNCTION protect_reservation_binding();
-- +goose Down
DROP TRIGGER IF EXISTS protect_reservation_binding ON quota_reservations;
DROP FUNCTION IF EXISTS protect_reservation_binding();
