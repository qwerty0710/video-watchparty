package core

import (
	"github.com/adithya/watchparty/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"strconv"
	"strings"
	"time"
)

const quotaLimit int64 = 86400000

func (s *Server) lockQuota(q *request) error {
	if e := q.exec(`INSERT INTO quota_accounts(account_id) VALUES($1) ON CONFLICT DO NOTHING`, q.account.ID); e != nil {
		return e
	}
	return q.exec(`UPDATE quota_accounts SET version=version+1 WHERE account_id=$1`, q.account.ID)
}
func (s *Server) reconcile(q *request) error {
	// A lost client remains charged conservatively until an authenticated original-bound report corrects it.
	rows, e := q.tx.Query(q.ctx(), `SELECT r.id::text,r.playback_session_id::text,r.not_before,LEAST(r.valid_until,COALESCE(s.ended_at,r.valid_until)),r.reserved_ms,r.settled_ms FROM quota_reservations r JOIN playback_sessions s ON s.id=r.playback_session_id WHERE r.account_id=$1 AND r.valid_until<=$2::timestamptz-interval '1 second' AND r.status IN('ISSUED','PARTIALLY_SETTLED','EXPIRED_UNCERTAIN') AND NOT EXISTS(SELECT 1 FROM usage_intervals u WHERE u.reservation_id=r.id AND u.certainty='UNCERTAIN') FOR UPDATE OF r`, q.account.ID, q.now)
	if e != nil {
		return e
	}
	type lost struct {
		id, session       string
		start, end        time.Time
		reserved, settled int64
	}
	items := []lost{}
	for rows.Next() {
		var v lost
		if e = rows.Scan(&v.id, &v.session, &v.start, &v.end, &v.reserved, &v.settled); e != nil {
			rows.Close()
			return e
		}
		items = append(items, v)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return e
	}
	for _, v := range items {
		var covered int64
		if e = q.tx.QueryRow(q.ctx(), `SELECT COALESCE(sum(EXTRACT(epoch FROM(end_at-start_at))*1000),0)::bigint FROM usage_intervals WHERE reservation_id=$1 AND certainty='CONFIRMED'`, v.id).Scan(&covered); e != nil {
			return e
		}
		duration := int64(0)
		if v.end.After(v.start) {
			gaps, e := q.tx.Query(q.ctx(), `SELECT lower(piece),upper(piece) FROM unnest((COALESCE((SELECT range_agg(tstzrange(w.start_at,w.end_at,'[)')) FROM authority_windows w JOIN quota_reservations r ON r.id=$1 WHERE w.party_id=r.party_id AND w.host_epoch=r.host_epoch AND w.content_id=r.content_id AND w.content_revision=r.content_revision),'{}'::tstzmultirange)*tstzmultirange(tstzrange($2,$3,'[)')))-COALESCE((SELECT range_agg(tstzrange(start_at,end_at,'[)')) FROM usage_intervals WHERE reservation_id=$1 AND certainty='CONFIRMED'),'{}'::tstzmultirange)) AS piece`, v.id, v.start, v.end)
			if e != nil {
				return e
			}
			type gap struct{ start, end time.Time }
			ranges := []gap{}
			for gaps.Next() {
				var g gap
				if e = gaps.Scan(&g.start, &g.end); e != nil {
					gaps.Close()
					return e
				}
				ranges = append(ranges, g)
			}
			gaps.Close()
			if e = gaps.Err(); e != nil {
				return e
			}
			var ordinal int64
			if e = q.tx.QueryRow(q.ctx(), `SELECT COALESCE(min(ordinal),0)-1 FROM usage_intervals WHERE playback_session_id=$1`, v.session).Scan(&ordinal); e != nil {
				return e
			}
			for _, g := range ranges {
				ms := g.end.Sub(g.start).Milliseconds()
				if ms <= 0 {
					continue
				}
				if e = q.exec(`INSERT INTO usage_intervals(playback_session_id,reservation_id,ordinal,account_id,start_at,end_at,charged_ms,certainty,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,'UNCERTAIN',$8)`, v.session, v.id, ordinal, q.account.ID, g.start, g.end, ms, v.id); e != nil {
					return e
				}
				ordinal--
				duration += ms
			}
		}
		if e = q.exec(`UPDATE quota_reservations SET status='RECONCILED',settled_ms=LEAST(reserved_ms,$2) WHERE id=$1`, v.id, covered+duration); e != nil {
			return e
		}
	}
	return nil
}
func (s *Server) quota(q *request) (object, error) {
	if e := s.lockQuota(q); e != nil {
		return nil, e
	}
	if e := s.reconcile(q); e != nil {
		return nil, e
	}
	var confirmed, uncertain, reserved int64
	var accountID pgtype.UUID
	if e := accountID.Scan(q.account.ID); e != nil {
		return nil, e
	}
	totals, e := db.New(q.tx).RollingUsage(q.ctx(), db.RollingUsageParams{Column1: accountID, Column2: pgtype.Timestamptz{Time: q.now, Valid: true}})
	if e != nil {
		return nil, e
	}
	confirmed = totals.ConfirmedMs
	uncertain = totals.UncertainMs
	e = q.tx.QueryRow(q.ctx(), `SELECT COALESCE(sum(reserved_ms-settled_ms),0)::bigint FROM quota_reservations WHERE account_id=$1 AND status IN('ISSUED','PARTIALLY_SETTLED','EXPIRED_UNCERTAIN')`, q.account.ID).Scan(&reserved)
	if e != nil {
		return nil, e
	}
	available := quotaLimit - confirmed - uncertain - reserved
	if available < 0 {
		available = 0
	}
	return object{"limitMs": quotaLimit, "consumedMs": confirmed + uncertain, "confirmedMs": confirmed, "uncertainMs": uncertain, "reservedMs": reserved, "availableMs": available, "windowStart": q.now.Add(-30 * 24 * time.Hour), "serverTime": q.now}, nil
}
func (s *Server) getQuota(q *request) (any, error) { return s.quota(q) }

type permitInput struct {
	RequestID  string `json:"requestId"`
	SessionID  string `json:"playbackSessionId"`
	Device     string `json:"deviceSessionId"`
	Epoch      int64  `json:"deviceEpoch"`
	Generation int64  `json:"connectionGeneration"`
	Revision   int64  `json:"contentRevision"`
	Requested  int64  `json:"requestedMs"`
}

func (s *Server) reserve(q *request) (any, error) {
	var in permitInput
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	if in.Requested <= 0 || in.Requested > 5000 {
		return nil, fail(400, "INVALID_INPUT")
	}
	partyID := chi.URLParam(q.r, "id")
	if enabled, e := s.demoFault(q, "quota.renewal.fail", partyID); e != nil {
		return nil, e
	} else if enabled {
		return nil, fail(503, "QUOTA_UNAVAILABLE")
	}
	return s.once(q, "permit:"+partyID, in.RequestID, in, func() (any, error) {
		if e := s.lockQuota(q); e != nil {
			return nil, e
		}
		segment, e := s.loadSession(q, in.SessionID)
		if e != nil {
			return nil, e
		}
		if segment.Party != partyID || segment.Billing != "SPONSORED" || segment.End != nil {
			return nil, fail(403, "STALE_DEVICE")
		}
		p, e := s.authorityRead(q, partyID, proof{in.Device, in.Epoch, in.Generation})
		if e != nil {
			return nil, e
		}
		if segment.HostEpoch != p.HostEpoch || segment.Device != in.Device || segment.Epoch != in.Epoch || segment.Generation != in.Generation {
			return nil, fail(403, "STALE_DEVICE")
		}
		if in.Revision != p.Revision || segment.Revision != p.Revision || p.Content == nil || *p.Content != segment.Content {
			return nil, fail(409, "STALE_REVISION")
		}
		if segment.Entitlement != q.account.Version || q.account.PremiumUntil != nil && q.account.PremiumUntil.After(q.now) {
			return nil, fail(409, "STALE_REVISION")
		}
		if p.State != "PLAYING" {
			return nil, fail(423, "HOST_NOT_READY")
		}
		quota, e := s.quota(q)
		if e != nil {
			return nil, e
		}
		available := quota["availableMs"].(int64)
		if available <= 0 {
			return nil, fail(403, "ALLOWANCE_EXHAUSTED")
		}
		var next *time.Time
		var future int
		e = q.tx.QueryRow(q.ctx(), `SELECT max(valid_until),count(*) FILTER(WHERE not_before>$2) FROM quota_reservations WHERE playback_session_id=$1 AND status IN('ISSUED','PARTIALLY_SETTLED') AND valid_until>$2`, segment.ID, q.now).Scan(&next, &future)
		if e != nil {
			return nil, e
		}
		if future >= 1 {
			return nil, fail(429, "RATE_LIMITED")
		}
		start := q.now
		if next != nil && next.After(start) {
			start = *next
		}
		grant := in.Requested
		if grant > available {
			grant = available
		}
		if max := p.Until.Sub(start).Milliseconds(); grant > max {
			grant = max
		}
		if grant <= 0 {
			return nil, fail(423, "HOST_UNAVAILABLE")
		}
		end := start.Add(time.Duration(grant) * time.Millisecond)
		id := q.uuid()
		e = q.exec(`INSERT INTO quota_reservations(id,playback_session_id,content_id,content_revision,account_id,party_id,device_session_id,device_epoch,connection_generation,host_epoch,entitlement_version,request_id,reserved_ms,issued_at,not_before,valid_until) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, segment.ID, segment.Content, segment.Revision, q.account.ID, partyID, in.Device, in.Epoch, in.Generation, p.HostEpoch, segment.Entitlement, in.RequestID, grant, q.now, start, end)
		if e != nil {
			return nil, e
		}
		if e = s.outbox(q, "quota.reserved", id, object{"reservationId": id, "playbackSessionId": segment.ID, "accountId": q.account.ID, "partyId": partyID, "reservedMs": grant}); e != nil {
			return nil, e
		}
		claims := object{"reservationId": id, "playbackSessionId": segment.ID, "accountId": q.account.ID, "partyId": partyID, "contentId": segment.Content, "contentRevision": segment.Revision, "hostEpoch": p.HostEpoch, "deviceEpoch": in.Epoch, "connectionGeneration": in.Generation, "reservedMs": grant, "notBefore": start, "validUntil": end}
		claims["token"] = s.hash("permit", string(mustJSON(claims)))
		return claims, nil
	})
}

// Read-only authority proof participates in the serializable transaction's conflict validation.
func (s *Server) authorityRead(q *request, partyID string, proof proof) (playback, error) {
	var p playback
	var creator, status string
	var expiry time.Time
	var premium *time.Time
	e := q.tx.QueryRow(q.ctx(), `SELECT p.creator_id::text,p.status,p.expires_at,a.premium_until FROM parties p JOIN accounts a ON a.id=p.creator_id JOIN memberships m ON m.party_id=p.id AND m.account_id=$2 WHERE p.id::text=$1 AND m.admitted_at IS NOT NULL`, partyID, q.account.ID).Scan(&creator, &status, &expiry, &premium)
	if e == pgx.ErrNoRows {
		return p, fail(404, "NOT_INVITED")
	}
	if e != nil {
		return p, e
	}
	if !expiry.After(q.now) {
		return p, fail(410, "PARTY_EXPIRED")
	}
	if status != "ACTIVE_UNUSED" && status != "ACTIVE_USED" {
		return p, fail(410, "PARTY_ENDED")
	}
	l, e := s.checkProof(q, partyID, proof)
	if e != nil {
		return p, e
	}
	p, e = s.loadPlayback(q, partyID)
	if e != nil {
		return p, e
	}
	p.Until = minTime(p.Until, minTime(expiry, l.Until))
	if premium == nil || !premium.After(q.now) {
		return p, fail(403, "PREMIUM_REQUIRED")
	}
	p.Until = minTime(p.Until, *premium)
	if !p.Until.After(q.now) {
		return p, fail(423, "HOST_UNAVAILABLE")
	}
	return p, nil
}
func (s *Server) mediaAuthorize(q *request) (any, error) {
	v := q.r.URL.Query()
	partyID := v.Get("partyId")
	p, e := s.authorityRead(q, partyID, queryProof(q))
	if e != nil {
		return nil, e
	}
	segment, e := s.loadSession(q, v.Get("playbackSessionId"))
	if e != nil {
		return nil, e
	}
	if segment.HostEpoch != p.HostEpoch || segment.Party != partyID || segment.End != nil || segment.Epoch != queryProof(q).Epoch || segment.Generation != queryProof(q).Generation || segment.Revision != p.Revision || p.Content == nil || segment.Content != *p.Content {
		return nil, fail(403, "STALE_DEVICE")
	}
	if segment.Content == "sample-live-1" && v.Get("liveGeneration") != "" {
		generation := v.Get("liveGeneration")
		var creator string
		if e = q.tx.QueryRow(q.ctx(), `SELECT COALESCE(creator_id::text,'') FROM parties WHERE id=$1`, partyID).Scan(&creator); e != nil {
			return nil, e
		}
		if creator != q.account.ID {
			if p.LiveGeneration != "" && p.LiveGeneration != generation {
				return nil, fail(409, "STALE_REVISION")
			}
		} else if p.LiveGeneration == "" {
			p.LiveGeneration = generation
			if e = s.savePlayback(q, partyID, p); e != nil {
				return nil, e
			}
		} else if p.LiveGeneration != generation {
			party, e := s.lockParty(q, partyID)
			if e != nil {
				return nil, e
			}
			if e = s.pauseAt(q, partyID, q.now, "LIVE_DISCONTINUITY", true); e != nil {
				return nil, e
			}
			p, e = s.loadPlayback(q, party.ID)
			if e != nil {
				return nil, e
			}
			p.LiveGeneration = generation
			p.Revision++
			p.Readiness = "LOADING"
			p.MediaSequence = 0
			p.Digest = ""
			p.Program = nil
			p.ReportProgram = nil
			if e = s.savePlayback(q, partyID, p); e != nil {
				return nil, e
			}
			if e = s.closeSegments(q, partyID, ""); e != nil {
				return nil, e
			}
			return nil, &failure{Status: 409, Code: "STALE_REVISION", Message: "live source changed; reload current snapshot", Commit: true}
		}
	}
	if segment.Billing == "PREMIUM" && (q.account.PremiumUntil == nil || !q.account.PremiumUntil.After(q.now) || segment.Entitlement != q.account.Version) {
		return nil, fail(409, "STALE_REVISION")
	}
	if v.Get("contentId") != segment.Content {
		return nil, fail(403, "STALE_REVISION")
	}
	until := p.Until
	if p.State != "PLAYING" {
		var creator string
		if e = q.tx.QueryRow(q.ctx(), `SELECT creator_id::text FROM parties WHERE id=$1`, partyID).Scan(&creator); e != nil {
			return nil, e
		}
		if creator != q.account.ID || segment.Billing != "PREMIUM" || v.Get("bootstrap") != "true" {
			return nil, fail(423, "HOST_NOT_READY")
		}
		allowed := strings.HasSuffix(v.Get("file"), ".m3u8") || v.Get("bootstrapMetadataProbe") == "true"
		if segment.Content == "sample-live-1" {
			allowed = allowed || v.Get("bootstrapMetadataProbe") == "true"
			if p.Program == nil {
				allowed = allowed || v.Get("bootstrapLiveEdge") == "true"
			} else {
				start, se := time.Parse(time.RFC3339Nano, v.Get("segmentProgramStart"))
				end, ee := time.Parse(time.RFC3339Nano, v.Get("segmentProgramEnd"))
				allowed = allowed || se == nil && ee == nil && !p.Program.Before(start.Add(-2*time.Second)) && !p.Program.After(end.Add(2*time.Second))
			}
		} else {
			start, se := strconv.ParseInt(v.Get("segmentStartMs"), 10, 64)
			end, ee := strconv.ParseInt(v.Get("segmentEndMs"), 10, 64)
			allowed = allowed || se == nil && ee == nil && end > start && p.Position >= start-2000 && p.Position <= end+2000
		}
		if !allowed {
			return nil, fail(423, "HOST_NOT_READY")
		}
		return object{"authorized": true, "contentId": segment.Content, "validUntil": until, "preview": true}, nil
	}
	if segment.Billing == "SPONSORED" {
		var start, end time.Time
		e = q.tx.QueryRow(q.ctx(), `SELECT not_before,valid_until FROM quota_reservations WHERE id::text=$1 AND playback_session_id=$2 AND account_id=$3 AND status IN('ISSUED','PARTIALLY_SETTLED')`, v.Get("reservationId"), segment.ID, q.account.ID).Scan(&start, &end)
		if e == pgx.ErrNoRows {
			return nil, fail(403, "ALLOWANCE_EXHAUSTED")
		}
		if e != nil {
			return nil, e
		}
		if q.now.Before(start) || !end.After(q.now) {
			return nil, fail(403, "ALLOWANCE_EXHAUSTED")
		}
		until = minTime(until, end)
	}
	return object{"authorized": true, "contentId": segment.Content, "validUntil": until}, nil
}
