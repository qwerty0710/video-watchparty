package core

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"strconv"
	"time"
)

type proof struct {
	Device     string `json:"deviceSessionId"`
	Epoch      int64  `json:"deviceEpoch"`
	Generation int64  `json:"connectionGeneration"`
}
type lease struct {
	PartyID    string    `json:"partyId"`
	AccountID  string    `json:"accountId"`
	Device     string    `json:"deviceSessionId"`
	Epoch      int64     `json:"epoch"`
	Generation int64     `json:"connectionGeneration"`
	Until      time.Time `json:"validUntil"`
}

func (s *Server) lease(q *request, partyID string) (lease, error) {
	var l lease
	e := q.tx.QueryRow(q.ctx(), `SELECT party_id::text,account_id::text,device_session_id,epoch,connection_generation,valid_until FROM device_leases WHERE party_id=$1 AND account_id=$2`, partyID, q.account.ID).Scan(&l.PartyID, &l.AccountID, &l.Device, &l.Epoch, &l.Generation, &l.Until)
	return l, e
}
func (s *Server) checkProof(q *request, partyID string, p proof) (lease, error) {
	l, e := s.lease(q, partyID)
	if e == pgx.ErrNoRows {
		return l, fail(403, "STALE_DEVICE")
	}
	if e != nil {
		return l, e
	}
	if l.Device != p.Device || l.Epoch != p.Epoch || l.Generation != p.Generation || !l.Until.After(q.now) {
		return l, fail(403, "STALE_DEVICE")
	}
	return l, nil
}
func (s *Server) admit(q *request) (any, error) {
	var in struct {
		Device string `json:"deviceSessionId"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	if len(in.Device) < 8 || len(in.Device) > 128 {
		return nil, fail(400, "INVALID_INPUT")
	}
	id := chi.URLParam(q.r, "id")
	return s.idempotent(q, "admit:"+id, func() (any, error) {
		p, e := s.lockParty(q, id)
		if e != nil {
			return nil, e
		}
		if e = s.authorizeParty(q, p, false); e != nil {
			return nil, e
		}
		if p.Creator != q.account.ID {
			var claimed bool
			if e = q.tx.QueryRow(q.ctx(), `SELECT EXISTS(SELECT 1 FROM invitations WHERE party_id=$1 AND claimed_account_id=$2)`, id, q.account.ID).Scan(&claimed); e != nil {
				return nil, e
			}
			if !claimed {
				return nil, fail(404, "NOT_INVITED")
			}
		}
		l, e := s.lease(q, id)
		epoch, generation := int64(1), int64(1)
		if e == nil {
			if l.Device != in.Device && l.Until.After(q.now) {
				return nil, &failure{Status: 409, Code: "DEVICE_IN_USE", Message: "device in use", CurrentEpoch: l.Epoch}
			}
			epoch = l.Epoch
			generation = l.Generation + 1
			if l.Device != in.Device {
				epoch++
			}
			if e = s.closeSegments(q, id, q.account.ID); e != nil {
				return nil, e
			}
		} else if e != pgx.ErrNoRows {
			return nil, e
		}
		duration := 30 * time.Second
		if p.Creator == q.account.ID {
			duration = 5 * time.Second
		}
		until := minTime(q.now.Add(duration), p.Expires)
		if p.Creator == q.account.ID && q.account.PremiumUntil != nil {
			until = minTime(until, *q.account.PremiumUntil)
		}
		if e = q.exec(`UPDATE memberships SET admitted_at=COALESCE(admitted_at,$3) WHERE party_id=$1 AND account_id=$2`, id, q.account.ID, q.now); e != nil {
			return nil, e
		}
		if p.Creator != q.account.ID {
			if e = q.exec(`UPDATE parties SET status='ACTIVE_USED',used_at=COALESCE(used_at,$2) WHERE id=$1`, id, q.now); e != nil {
				return nil, e
			}
		}
		if e = q.exec(`INSERT INTO device_leases(party_id,account_id,device_session_id,epoch,connection_generation,valid_until) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(party_id,account_id) DO UPDATE SET device_session_id=$3,epoch=$4,connection_generation=$5,valid_until=$6`, id, q.account.ID, in.Device, epoch, generation, until); e != nil {
			return nil, e
		}
		if p.Creator == q.account.ID {
			if e = s.pauseAt(q, id, q.now, "HOST_RECONNECTED", true); e != nil {
				return nil, e
			}
			if e = q.exec(`UPDATE playback_states SET authority_valid_until=$2,host_readiness='LOADING',host_requested_state='PAUSED',last_host_media_sequence=0,report_digest='' WHERE party_id=$1`, id, until); e != nil {
				return nil, e
			}
		}
		return s.admission(q, p)
	})
}
func (s *Server) admission(q *request, p party) (any, error) {
	snapshot, e := s.snapshot(q, p)
	if e != nil {
		return nil, e
	}
	l, e := s.lease(q, p.ID)
	if e != nil {
		return nil, e
	}
	people, e := s.currentParticipants(q, p.ID)
	if e != nil {
		return nil, e
	}
	quota, e := s.quota(q)
	if e != nil {
		return nil, e
	}
	role := "GUEST"
	if p.Creator == q.account.ID {
		role = "HOST"
	}
	event, e := s.event(q, p.ID, "participant.changed", object{"participants": people})
	if e != nil {
		return nil, e
	}
	return object{"role": role, "deviceLease": l, "snapshot": snapshot, "participants": people, "quota": quota, "serverTime": q.now, "socketUrl": "/ws?partyId=" + p.ID, "events": []object{event}}, nil
}
func (s *Server) transfer(q *request) (any, error) {
	var in struct {
		Device   string `json:"deviceSessionId"`
		Expected int64  `json:"expectedEpoch"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	if len(in.Device) < 8 || len(in.Device) > 128 {
		return nil, fail(400, "INVALID_INPUT")
	}
	id := chi.URLParam(q.r, "id")
	return s.idempotent(q, "transfer:"+id, func() (any, error) {
		p, e := s.lockParty(q, id)
		if e != nil {
			return nil, e
		}
		if e = s.authorizeParty(q, p, true); e != nil {
			return nil, e
		}
		l, e := s.lease(q, id)
		if e != nil {
			return nil, e
		}
		if l.Epoch != in.Expected {
			return nil, fail(403, "STALE_DEVICE")
		}
		duration := 30 * time.Second
		if p.Creator == q.account.ID {
			duration = 5 * time.Second
		}
		until := minTime(q.now.Add(duration), p.Expires)
		if e = q.exec(`UPDATE device_leases SET device_session_id=$3,epoch=epoch+1,connection_generation=connection_generation+1,valid_until=$4 WHERE party_id=$1 AND account_id=$2`, id, q.account.ID, in.Device, until); e != nil {
			return nil, e
		}
		closeAccount := q.account.ID
		if p.Creator == q.account.ID {
			closeAccount = ""
		}
		if e = s.closeSegments(q, id, closeAccount); e != nil {
			return nil, e
		}
		if p.Creator == q.account.ID {
			if e = s.pauseAt(q, id, q.now, "HOST_TRANSFERRED", true); e != nil {
				return nil, e
			}
			if e = q.exec(`UPDATE playback_states SET host_epoch=host_epoch+1,authority_valid_until=$2,last_host_media_sequence=0,report_digest='',host_readiness='LOADING' WHERE party_id=$1`, id, until); e != nil {
				return nil, e
			}
		}
		if e = s.outbox(q, "device.transferred", id, object{"partyId": id, "accountId": q.account.ID, "deviceEpoch": l.Epoch + 1}); e != nil {
			return nil, e
		}
		return s.admission(q, p)
	})
}
func (s *Server) leave(q *request) (any, error) {
	var in struct {
		Device string `json:"deviceSessionId"`
		Epoch  int64  `json:"deviceEpoch"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	id := chi.URLParam(q.r, "id")
	return s.idempotent(q, "leave:"+id, func() (any, error) {
		p, e := s.lockParty(q, id)
		if e != nil {
			return nil, e
		}
		l, e := s.lease(q, id)
		if e != nil {
			return nil, e
		}
		if l.Device != in.Device || l.Epoch != in.Epoch {
			return nil, fail(403, "STALE_DEVICE")
		}
		if e = q.exec(`UPDATE device_leases SET valid_until=$3 WHERE party_id=$1 AND account_id=$2`, id, q.account.ID, q.now); e != nil {
			return nil, e
		}
		closeAccount := q.account.ID
		if p.Creator == q.account.ID {
			closeAccount = ""
		}
		if e = s.closeSegments(q, id, closeAccount); e != nil {
			return nil, e
		}
		if p.Creator == q.account.ID {
			e = s.pauseAt(q, id, q.now, "HOST_LEFT", true)
		}
		return object{}, e
	})
}
func (s *Server) closeSegments(q *request, partyID, accountID string) error {
	return q.exec(`UPDATE playback_sessions SET ended_at=GREATEST(started_at,$3) WHERE party_id=$1 AND ($2='' OR account_id::text=$2) AND ended_at IS NULL`, partyID, accountID, q.now)
}
func queryProof(q *request) proof {
	v := q.r.URL.Query()
	epoch, _ := strconv.ParseInt(v.Get("deviceEpoch"), 10, 64)
	generation, _ := strconv.ParseInt(v.Get("connectionGeneration"), 10, 64)
	return proof{v.Get("deviceSessionId"), epoch, generation}
}
func (s *Server) getSnapshot(q *request) (any, error) {
	p, e := s.lockParty(q, chi.URLParam(q.r, "id"))
	if e != nil {
		return nil, e
	}
	if e = s.authorizeParty(q, p, true); e != nil {
		return nil, e
	}
	l, e := s.checkProof(q, p.ID, queryProof(q))
	if e != nil {
		return nil, e
	}
	snapshot, e := s.snapshot(q, p)
	return object{"snapshot": snapshot, "deviceLease": l}, e
}

func (s *Server) currentParticipants(q *request, partyID string) ([]object, error) {
	rows, e := q.tx.Query(q.ctx(), `SELECT a.id::text,a.display_name,m.role FROM memberships m JOIN accounts a ON a.id=m.account_id JOIN device_leases d ON d.party_id=m.party_id AND d.account_id=m.account_id WHERE m.party_id=$1 AND m.admitted_at IS NOT NULL AND d.valid_until>$2 ORDER BY m.admitted_at`, partyID, q.now)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	people := []object{}
	for rows.Next() {
		var id, name, role string
		if e = rows.Scan(&id, &name, &role); e != nil {
			return nil, e
		}
		people = append(people, object{"accountId": id, "displayName": name, "role": role})
	}
	return people, rows.Err()
}
