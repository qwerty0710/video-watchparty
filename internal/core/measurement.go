package core

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"time"
)

type segment struct {
	EntitlementUntil *time.Time `json:"-"`
	NextOrdinal      int64      `json:"nextOrdinal"`
	ID               string     `json:"id"`
	Party            string     `json:"partyId"`
	Account          string     `json:"accountId"`
	Device           string     `json:"deviceSessionId"`
	Epoch            int64      `json:"deviceEpoch"`
	Generation       int64      `json:"connectionGeneration"`
	HostEpoch        int64      `json:"hostEpoch"`
	Content          string     `json:"contentId"`
	Revision         int64      `json:"contentRevision"`
	Billing          string     `json:"billingClass"`
	Entitlement      int64      `json:"entitlementVersion"`
	Start            time.Time  `json:"startedAt"`
	End              *time.Time `json:"endedAt"`
}

func (s *Server) loadSession(q *request, id string) (segment, error) {
	var v segment
	e := q.tx.QueryRow(q.ctx(), `SELECT id::text,party_id::text,account_id::text,device_session_id,device_epoch,connection_generation,host_epoch,content_id,content_revision,billing_class,entitlement_version,started_at,ended_at,entitlement_valid_until,COALESCE((SELECT max(ordinal)+1 FROM usage_intervals WHERE playback_session_id=playback_sessions.id AND ordinal>=0),0) FROM playback_sessions WHERE id::text=$1 AND account_id=$2`, id, q.account.ID).Scan(&v.ID, &v.Party, &v.Account, &v.Device, &v.Epoch, &v.Generation, &v.HostEpoch, &v.Content, &v.Revision, &v.Billing, &v.Entitlement, &v.Start, &v.End, &v.EntitlementUntil, &v.NextOrdinal)
	if e == pgx.ErrNoRows {
		return v, fail(404, "NOT_INVITED")
	}
	return v, e
}
func (s *Server) openSession(q *request) (any, error) {
	var in struct {
		Party      string `json:"partyId"`
		Device     string `json:"deviceSessionId"`
		Epoch      int64  `json:"deviceEpoch"`
		Generation int64  `json:"connectionGeneration"`
		Revision   int64  `json:"contentRevision"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	return s.idempotent(q, "session.open:"+in.Party, func() (any, error) {
		party, e := s.lockParty(q, in.Party)
		if e != nil {
			return nil, e
		}
		if e = s.authorizeParty(q, party, true); e != nil {
			return nil, e
		}
		if _, e = s.checkProof(q, party.ID, proof{in.Device, in.Epoch, in.Generation}); e != nil {
			return nil, e
		}
		p, e := s.loadPlayback(q, party.ID)
		if e != nil {
			return nil, e
		}
		if p.Content == nil || p.Revision != in.Revision {
			return nil, fail(409, "STALE_REVISION")
		}
		billing := "SPONSORED"
		if q.account.PremiumUntil != nil && q.account.PremiumUntil.After(q.now) {
			billing = "PREMIUM"
		}
		var existing string
		e = q.tx.QueryRow(q.ctx(), `SELECT id::text FROM playback_sessions WHERE party_id=$1 AND account_id=$2 AND ended_at IS NULL FOR UPDATE`, party.ID, q.account.ID).Scan(&existing)
		if e != nil && e != pgx.ErrNoRows {
			return nil, e
		}
		if e == nil {
			old, e := s.loadSession(q, existing)
			if e != nil {
				return nil, e
			}
			if old.Content == *p.Content && old.Revision == p.Revision && old.Billing == billing && old.HostEpoch == p.HostEpoch && old.Entitlement == q.account.Version && old.Device == in.Device && old.Epoch == in.Epoch && old.Generation == in.Generation {
				return old, nil
			}
			if e = s.closeSegments(q, party.ID, q.account.ID); e != nil {
				return nil, e
			}
		}
		id := q.uuid()
		e = q.exec(`INSERT INTO playback_sessions(id,party_id,account_id,device_session_id,device_epoch,connection_generation,host_epoch,content_id,content_revision,billing_class,entitlement_version,started_at,entitlement_valid_until) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT(party_id,account_id) WHERE ended_at IS NULL DO NOTHING`, id, party.ID, q.account.ID, in.Device, in.Epoch, in.Generation, p.HostEpoch, *p.Content, p.Revision, billing, q.account.Version, q.now, q.account.PremiumUntil)
		if e != nil {
			return nil, e
		}
		return s.loadSession(q, id)
	})
}

type intervalInput struct {
	RequestID        string          `json:"requestId"`
	Session          string          `json:"playbackSessionId,omitempty"`
	Ordinal          int64           `json:"ordinal"`
	AuthorityVersion int64           `json:"authorityVersion"`
	Epoch            int64           `json:"deviceEpoch"`
	Generation       int64           `json:"connectionGeneration"`
	Intervals        []intervalRange `json:"intervals"`
	Final            bool            `json:"final"`
}
type intervalRange struct {
	Start       time.Time `json:"startAt"`
	End         time.Time `json:"endAt"`
	Reservation string    `json:"reservationId,omitempty"`
}

func (s *Server) ingest(q *request) (any, error) {
	var in intervalInput
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	if in.Ordinal < 0 || in.Ordinal > 1<<63-101 || len(in.Intervals) > 100 || in.RequestID == "" || len(in.RequestID) > 128 {
		return nil, fail(400, "INVALID_INPUT")
	}
	adapter := chi.RouteContext(q.r.Context()).RoutePattern() == "/api/v1/permits/{id}/settle"
	id := chi.URLParam(q.r, "id")
	reservationID := ""
	sessionID := id
	if adapter {
		reservationID = id
		var sid string
		e := q.tx.QueryRow(q.ctx(), `SELECT playback_session_id::text FROM quota_reservations WHERE id::text=$1 AND account_id=$2`, id, q.account.ID).Scan(&sid)
		if e == pgx.ErrNoRows {
			return nil, fail(404, "NOT_INVITED")
		}
		if e != nil {
			return nil, e
		}
		sessionID = sid
		if in.Session != "" && in.Session != sid {
			return nil, fail(400, "INVALID_INPUT")
		}
	}
	if e := s.lockQuota(q); e != nil {
		return nil, e
	}
	seg, e := s.loadSession(q, sessionID)
	if e != nil {
		return nil, e
	}
	if enabled, e := s.demoFault(q, "measurement.delivery.delay", seg.Party); e != nil {
		return nil, e
	} else if enabled {
		var current *string
		if e = q.tx.QueryRow(q.ctx(), `SELECT content_id FROM playback_states WHERE party_id=$1`, seg.Party).Scan(&current); e != nil {
			return nil, e
		}
		if current != nil && *current == seg.Content {
			return nil, fail(503, "MEASUREMENT_DELAYED")
		}
	}
	if q.now.Sub(seg.Start) > 30*24*time.Hour {
		return nil, fail(410, "PARTY_EXPIRED")
	}
	if in.Epoch != seg.Epoch || in.Generation != seg.Generation {
		return nil, fail(403, "STALE_DEVICE")
	}
	if e = q.exec(`SELECT id FROM playback_sessions WHERE id=$1 FOR UPDATE`, seg.ID); e != nil {
		return nil, e
	}
	if len(in.Intervals) == 0 && !in.Final {
		return nil, fail(400, "INVALID_INPUT")
	}
	bound := q.now
	if seg.Billing == "PREMIUM" && seg.EntitlementUntil != nil {
		bound = minTime(bound, *seg.EntitlementUntil)
	}
	if seg.End != nil {
		bound = minTime(bound, *seg.End)
	}
	if in.Session != "" && in.Session != seg.ID {
		return nil, fail(400, "INVALID_INPUT")
	}
	normalized := make([]intervalRange, len(in.Intervals))
	copy(normalized, in.Intervals)
	for i := range normalized {
		if adapter {
			if normalized[i].Reservation != "" && normalized[i].Reservation != reservationID {
				return nil, fail(400, "INVALID_INPUT")
			}
			normalized[i].Reservation = reservationID
		}
	}
	fingerprint := object{"playbackSessionId": seg.ID, "ordinal": in.Ordinal, "authorityVersion": in.AuthorityVersion, "deviceEpoch": in.Epoch, "connectionGeneration": in.Generation, "intervals": normalized, "final": in.Final}
	if in.Final {
		kind, target := "session", seg.ID
		if adapter {
			kind, target = "permit", reservationID
		}
		fingerprint["finalizationTarget"] = object{"kind": kind, "id": target}
	}
	requestHash := digest(fingerprint)
	requestScope := "measurement:" + seg.ID
	var priorHash string
	err := q.tx.QueryRow(q.ctx(), `SELECT request_hash FROM idempotency_keys WHERE account_id=$1 AND scope=$2 AND key=$3`, q.account.ID, requestScope, in.RequestID).Scan(&priorHash)
	if err == nil && priorHash != requestHash {
		return nil, fail(409, "IDEMPOTENCY_CONFLICT")
	}
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if err == pgx.ErrNoRows {
		if e = q.exec(`INSERT INTO idempotency_keys(account_id,scope,key,request_hash,result_reference,created_at,expires_at) VALUES($1,$2,$3,$4,'{}',$5,$5::timestamptz+interval '24 hours')`, q.account.ID, requestScope, in.RequestID, requestHash, q.now); e != nil {
			return nil, e
		}
	}
	var sessionFinalized bool
	if e = q.tx.QueryRow(q.ctx(), `SELECT EXISTS(SELECT 1 FROM idempotency_keys WHERE account_id=$1 AND scope='measurement.closed' AND key=$2)`, q.account.ID, seg.ID).Scan(&sessionFinalized); e != nil {
		return nil, e
	}
	batchReservation := ""
	accepted := int64(0)
	for i, v := range in.Intervals {
		if adapter {
			if v.Reservation != "" && v.Reservation != reservationID {
				return nil, fail(400, "INVALID_INPUT")
			}
			v.Reservation = reservationID
		}
		if seg.Billing == "SPONSORED" {
			if v.Reservation == "" {
				return nil, fail(400, "INVALID_INPUT")
			}
			if batchReservation != "" && batchReservation != v.Reservation {
				return nil, fail(400, "INVALID_INPUT")
			}
			batchReservation = v.Reservation
		} else if v.Reservation != "" {
			return nil, fail(400, "INVALID_INPUT")
		}
		if !v.End.After(v.Start) || v.Start.Before(seg.Start) || v.End.After(bound) || v.Start.After(q.now) {
			return nil, fail(400, "INVALID_INPUT")
		}
		hash := digest(object{"session": seg.ID, "ordinal": in.Ordinal + int64(i), "start": v.Start, "end": v.End, "reservation": v.Reservation, "epoch": in.Epoch, "generation": in.Generation})
		var old string
		e = q.tx.QueryRow(q.ctx(), `SELECT request_hash FROM usage_intervals WHERE playback_session_id=$1 AND ordinal=$2`, seg.ID, in.Ordinal+int64(i)).Scan(&old)
		if e == nil {
			if old != hash {
				return nil, fail(409, "IDEMPOTENCY_CONFLICT")
			}
			accepted += v.End.Sub(v.Start).Milliseconds()
			continue
		}
		if e != pgx.ErrNoRows {
			return nil, e
		}
		if sessionFinalized {
			return nil, fail(409, "IDEMPOTENCY_CONFLICT")
		}
		var overlaps bool
		e = q.tx.QueryRow(q.ctx(), `SELECT EXISTS(SELECT 1 FROM usage_intervals WHERE playback_session_id=$1 AND certainty='CONFIRMED' AND start_at<$3 AND end_at>$2)`, seg.ID, v.Start, v.End).Scan(&overlaps)
		if e != nil {
			return nil, e
		}
		if overlaps {
			return nil, fail(409, "IDEMPOTENCY_CONFLICT")
		}
		// Coverage is the union of recorded server PLAYING authority windows, never the current title/anchor.
		var covered bool
		e = q.tx.QueryRow(q.ctx(), `SELECT COALESCE(range_agg(tstzrange(start_at,end_at,'[)')) @> tstzrange($4,$5,'[)'),false) FROM authority_windows WHERE party_id=$1 AND content_id=$2 AND content_revision=$3 AND authority_version<=$6 AND host_epoch=$7 AND end_at>$4 AND start_at<$5`, seg.Party, seg.Content, seg.Revision, v.Start, v.End, in.AuthorityVersion, seg.HostEpoch).Scan(&covered)
		if e != nil {
			return nil, e
		}
		if !covered {
			return nil, fail(400, "INVALID_INPUT")
		}
		duration := v.End.Sub(v.Start).Milliseconds()
		charged := int64(0)
		if seg.Billing == "SPONSORED" {
			var start, end time.Time
			var settled, reserved int64
			var status string
			e = q.tx.QueryRow(q.ctx(), `SELECT not_before,valid_until,settled_ms,reserved_ms,status FROM quota_reservations WHERE id::text=$1 AND playback_session_id=$2 AND account_id=$3 FOR UPDATE`, v.Reservation, seg.ID, q.account.ID).Scan(&start, &end, &settled, &reserved, &status)
			if e == pgx.ErrNoRows {
				return nil, fail(400, "INVALID_INPUT")
			}
			if e != nil {
				return nil, e
			}
			if status == "SETTLED" {
				return nil, fail(409, "IDEMPOTENCY_CONFLICT")
			}
			if v.Start.Before(start) || v.End.After(end) {
				return nil, fail(400, "INVALID_INPUT")
			}
			if status == "EXPIRED_UNCERTAIN" || status == "RECONCILED" {
				if e = q.exec(`DELETE FROM usage_intervals WHERE reservation_id=$1 AND certainty='UNCERTAIN'`, v.Reservation); e != nil {
					return nil, e
				}
				if e = q.tx.QueryRow(q.ctx(), `SELECT COALESCE(sum(charged_ms),0)::bigint FROM usage_intervals WHERE reservation_id=$1`, v.Reservation).Scan(&settled); e != nil {
					return nil, e
				}
			}
			if duration+settled > reserved {
				return nil, fail(400, "INVALID_INPUT")
			}
			charged = duration
			if e = q.exec(`UPDATE quota_reservations SET settled_ms=$2,status='PARTIALLY_SETTLED' WHERE id::text=$1`, v.Reservation, settled+charged); e != nil {
				return nil, e
			}
		}
		intervalID := q.uuid()
		e = q.exec(`INSERT INTO usage_intervals(playback_session_id,reservation_id,ordinal,account_id,start_at,end_at,charged_ms,certainty,request_hash,received_at,id) VALUES($1,NULLIF($2,'')::uuid,$3,$4,$5,$6,$7,'CONFIRMED',$8,$9,$10)`, seg.ID, v.Reservation, in.Ordinal+int64(i), q.account.ID, v.Start, v.End, charged, hash, q.now, intervalID)
		if e != nil {
			return nil, e
		}
		if e = s.outbox(q, "playback.interval", seg.ID, object{"intervalId": intervalID, "ordinal": in.Ordinal + int64(i), "correctionVersion": 0, "playbackSessionId": seg.ID, "partyId": seg.Party, "accountId": seg.Account, "contentId": seg.Content, "contentRevision": seg.Revision, "billingClass": seg.Billing, "startAt": v.Start, "endAt": v.End, "durationMs": duration, "chargedMs": charged, "certainty": "CONFIRMED"}); e != nil {
			return nil, e
		}
		accepted += duration
	}
	if in.Final {
		if adapter {
			if e = s.finalizeReservation(q, reservationID); e != nil {
				return nil, e
			}
		} else {
			if e = q.exec(`INSERT INTO idempotency_keys(account_id,scope,key,request_hash,result_reference,created_at,expires_at) VALUES($1,'measurement.closed',$2,'finalized','{}',$3,$3::timestamptz+interval '30 days') ON CONFLICT DO NOTHING`, q.account.ID, seg.ID, q.now); e != nil {
				return nil, e
			}
			if seg.End == nil {
				if e = q.exec(`UPDATE playback_sessions SET ended_at=$2 WHERE id=$1`, seg.ID, q.now); e != nil {
					return nil, e
				}
			}
			if e = q.exec(`DELETE FROM usage_intervals WHERE playback_session_id=$1 AND certainty='UNCERTAIN'`, seg.ID); e != nil {
				return nil, e
			}
			if e = q.exec(`UPDATE quota_reservations SET status='SETTLED' WHERE playback_session_id=$1 AND status IN('ISSUED','PARTIALLY_SETTLED','EXPIRED_UNCERTAIN','RECONCILED')`, seg.ID); e != nil {
				return nil, e
			}
		}
	}
	quota, e := s.quota(q)
	return object{"playbackSessionId": seg.ID, "acceptedMs": accepted, "quota": quota, "final": in.Final}, e
}
func (s *Server) finalizeReservation(q *request, id string) error {
	if e := q.exec(`DELETE FROM usage_intervals WHERE reservation_id::text=$1 AND account_id=$2 AND certainty='UNCERTAIN'`, id, q.account.ID); e != nil {
		return e
	}
	return q.exec(`UPDATE quota_reservations SET status='SETTLED' WHERE id::text=$1 AND account_id=$2`, id, q.account.ID)
}
