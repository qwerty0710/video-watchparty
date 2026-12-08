package worker

import (
	"context"
	"time"
)

// Maintain uses database domain time; expiry remains enforced synchronously by core routes.
func (w *Worker) Maintain(ctx context.Context) error {
	captured, err := captureAnalyticsClock(ctx, w.pool)
	if err != nil {
		return err
	}
	now := captured.Now
	rows, err := w.pool.Query(ctx, `SELECT id::text,creator_id::text FROM parties WHERE expires_at <= app_now() AND status IN('ACTIVE_UNUSED','ACTIVE_USED') ORDER BY expires_at LIMIT 100`)
	if err != nil {
		return err
	}
	type expired struct{ id, creator string }
	var parties []expired
	for rows.Next() {
		var p expired
		if err = rows.Scan(&p.id, &p.creator); err != nil {
			rows.Close()
			return err
		}
		parties = append(parties, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range parties {
		if err := w.expireCandidate(ctx, p.id, p.creator, captured.Generation); err != nil {
			return err
		}
	}
	paused, err := w.faultEnabled(ctx, "retention.pause")
	if err != nil {
		return err
	}
	if !paused {
		// Small batches cap deletion locks; dependency order preserves attribution until reports expire.
		for _, query := range []string{
			`UPDATE quota_reservations SET status='EXPIRED_UNCERTAIN' WHERE id IN(SELECT id FROM quota_reservations WHERE valid_until<app_now() AND status IN('ISSUED','PARTIALLY_SETTLED') LIMIT 1000)`,
			`DELETE FROM chat_messages WHERE id IN(SELECT id FROM chat_messages WHERE expires_at<=app_now() LIMIT 1000)`,
			`DELETE FROM room_events WHERE id IN(SELECT id FROM room_events WHERE expires_at<=app_now() LIMIT 1000)`,
			`DELETE FROM idempotency_keys WHERE ctid IN(SELECT ctid FROM idempotency_keys WHERE expires_at<=app_now() LIMIT 1000)`,
			`DELETE FROM analytics_events WHERE event_id IN(SELECT event_id FROM analytics_events WHERE expires_at<=app_now() LIMIT 1000)`,
			`DELETE FROM outbox_events WHERE event_id IN(SELECT event_id FROM outbox_events WHERE expires_at<=app_now() LIMIT 1000)`,
			`DELETE FROM consumer_receipts WHERE ctid IN(SELECT ctid FROM consumer_receipts WHERE processed_at<app_now()-interval '30 days' LIMIT 1000)`,
			`DELETE FROM notification_deliveries WHERE id IN(SELECT id FROM notification_deliveries WHERE expires_at<=app_now() OR delivered_at IS NOT NULL LIMIT 1000)`,
			`DELETE FROM auth_challenges WHERE id IN(SELECT id FROM auth_challenges WHERE expires_at<app_now()-interval '24 hours' AND NOT EXISTS(SELECT 1 FROM notification_deliveries d WHERE d.challenge_id=auth_challenges.id) LIMIT 1000)`,
			`DELETE FROM auth_sessions WHERE id IN(SELECT id FROM auth_sessions WHERE expires_at<=app_now() OR revoked_at IS NOT NULL LIMIT 1000)`,
			`DELETE FROM usage_intervals WHERE id IN(SELECT u.id FROM usage_intervals u JOIN playback_sessions s ON s.id=u.playback_session_id WHERE u.end_at<app_now()-interval '30 days'  LIMIT 1000)`,
			`DELETE FROM quota_reservations WHERE id IN(SELECT q.id FROM quota_reservations q WHERE q.valid_until<app_now()-interval '30 days' AND NOT EXISTS(SELECT 1 FROM usage_intervals u WHERE u.reservation_id=q.id) LIMIT 1000)`,
			`DELETE FROM playback_sessions WHERE id IN(SELECT s.id FROM playback_sessions s WHERE s.ended_at<app_now()-interval '30 days' AND NOT EXISTS(SELECT 1 FROM usage_intervals u WHERE u.playback_session_id=s.id) AND NOT EXISTS(SELECT 1 FROM quota_reservations q WHERE q.playback_session_id=s.id) LIMIT 1000)`,
			`DELETE FROM authority_windows WHERE id IN(SELECT id FROM authority_windows WHERE end_at<app_now()-interval '30 days' LIMIT 1000)`,
			`DELETE FROM invitations WHERE id IN(SELECT i.id FROM invitations i WHERE i.expires_at<=app_now() AND NOT EXISTS(SELECT 1 FROM notification_deliveries d WHERE d.invitation_id=i.id) LIMIT 1000)`,
			`DELETE FROM demo_purchases WHERE id IN(SELECT id FROM demo_purchases WHERE occurred_at<app_now()-interval '30 days' LIMIT 1000)`,
			`DELETE FROM device_leases WHERE ctid IN(SELECT d.ctid FROM device_leases d JOIN parties p ON p.id=d.party_id WHERE p.expires_at<=app_now() LIMIT 1000)`,
			`DELETE FROM memberships WHERE ctid IN(SELECT m.ctid FROM memberships m JOIN parties p ON p.id=m.party_id WHERE p.expires_at<=app_now() AND NOT EXISTS(SELECT 1 FROM device_leases d WHERE d.party_id=m.party_id AND d.account_id=m.account_id) LIMIT 1000)`,
			`DELETE FROM creator_guards WHERE account_id IN(SELECT account_id FROM creator_guards WHERE blocked_until<app_now()-interval '23 days' LIMIT 1000)`,
			`DELETE FROM notification_failures WHERE delivery_id IN(SELECT delivery_id FROM notification_failures WHERE expires_at<=app_now() LIMIT 1000)`,
			`UPDATE parties SET creator_id=NULL WHERE id IN(SELECT id FROM parties WHERE creator_id IS NOT NULL AND status IN('CANCELLED','ENDED','EXPIRED') AND created_at<=app_now()-interval '30 days' LIMIT 1000)`,
			`DELETE FROM playback_states WHERE party_id IN(SELECT id FROM parties WHERE status IN('CANCELLED','ENDED','EXPIRED') AND created_at<=app_now()-interval '30 days' LIMIT 1000)`,
			`DELETE FROM consumer_deadletters WHERE ctid IN(SELECT ctid FROM consumer_deadletters WHERE expires_at<=app_now() LIMIT 1000)`,
			`DELETE FROM parties WHERE id IN(SELECT p.id FROM parties p WHERE p.status IN('CANCELLED','ENDED','EXPIRED') AND p.expires_at<=app_now()-interval '30 days' AND NOT EXISTS(SELECT 1 FROM playback_states s WHERE s.party_id=p.id) AND NOT EXISTS(SELECT 1 FROM playback_sessions s WHERE s.party_id=p.id) AND NOT EXISTS(SELECT 1 FROM authority_windows a WHERE a.party_id=p.id) AND NOT EXISTS(SELECT 1 FROM invitations i WHERE i.party_id=p.id) AND NOT EXISTS(SELECT 1 FROM memberships m WHERE m.party_id=p.id) AND NOT EXISTS(SELECT 1 FROM chat_messages c WHERE c.party_id=p.id) AND NOT EXISTS(SELECT 1 FROM room_events r WHERE r.party_id=p.id) AND NOT EXISTS(SELECT 1 FROM creator_guards g WHERE g.party_id=p.id AND g.blocked_until>app_now()) LIMIT 1000)`,
		} {
			tag, execErr := w.pool.Exec(ctx, query)
			err = execErr
			if err != nil {
				return err
			}
			w.changed.Add(uint64(tag.RowsAffected()))
		}
	}
	analyticsContext, cancel := context.WithTimeout(ctx, 3*time.Second)
	analyticsErr := w.analytics.Ping(analyticsContext)
	if analyticsErr == nil {
		analyticsErr = w.SyncAnalyticsRuntime(analyticsContext)
	}
	if analyticsErr == nil && !paused {
		analyticsErr = w.PruneAnalytics(analyticsContext, now, captured.Generation)
	}
	cancel()
	if analyticsErr != nil {
		w.failures.Add(1)
	}
	readiness, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	w.ready.Store(w.pool.Ping(readiness) == nil && analyticsErr == nil && w.producer.Ping(readiness) == nil)
	// PostgreSQL cleanup remains independent from unavailable analytics; readiness/failure metrics expose that gap.
	return nil
}

// A queued candidate can reuse deterministic IDs after reset; fence and recheck before any mutation.
func (w *Worker) expireCandidate(ctx context.Context, partyID, creatorID, generation string) error {
	tx, e := w.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(736924102)`); e != nil {
		return e
	}
	var current string
	if e = tx.QueryRow(ctx, `SELECT generation::text FROM demo_state WHERE id`).Scan(&current); e != nil {
		return e
	}
	if current != generation {
		return nil
	}
	_, e = tx.Exec(ctx, `SELECT 1 FROM creator_guards WHERE account_id=$1 FOR UPDATE`, creatorID)
	if e == nil {
		_, e = tx.Exec(ctx, `SELECT 1 FROM parties WHERE id=$1 FOR UPDATE`, partyID)
	}
	if e == nil {
		_, e = tx.Exec(ctx, `UPDATE creator_guards SET party_id=NULL,created_at=NULL,blocked_until=NULL WHERE account_id=$1 AND party_id=$2 AND EXISTS(SELECT 1 FROM parties WHERE id=$2 AND used_at IS NULL AND expires_at<=app_now() AND status='ACTIVE_UNUSED')`, creatorID, partyID)
	}
	if e == nil {
		_, e = tx.Exec(ctx, `WITH expired AS(UPDATE parties SET status='EXPIRED',ended_at=expires_at WHERE id=$1 AND expires_at<=app_now() AND status IN('ACTIVE_UNUSED','ACTIVE_USED') RETURNING id,expires_at) INSERT INTO outbox_events(kind,aggregate_id,occurred_at,expires_at,payload) SELECT 'party.expired',id::text,app_now(),app_now()+interval '30 days',jsonb_build_object('reason','expired') FROM expired`, partyID)
	}
	if e == nil {
		_, e = tx.Exec(ctx, `UPDATE playback_states SET state='PAUSED',reason='PARTY_EXPIRED',authority_version=authority_version+1,authority_valid_until=least(authority_valid_until,app_now()) WHERE party_id=$1 AND state='PLAYING'`, partyID)
	}
	if e == nil {
		_, e = tx.Exec(ctx, `UPDATE playback_sessions SET ended_at=greatest(started_at,least(app_now(),(SELECT expires_at FROM parties WHERE id=$1))) WHERE party_id=$1 AND ended_at IS NULL`, partyID)
	}
	if e == nil {
		_, e = tx.Exec(ctx, `UPDATE device_leases SET valid_until=least(valid_until,app_now()) WHERE party_id=$1`, partyID)
	}
	if e == nil {
		e = tx.Commit(ctx)
	} else {
		_ = tx.Rollback(ctx)
	}
	if e != nil {
		return e
	}

	return nil
}
