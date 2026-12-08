package core

import (
	"encoding/json"
	"time"
)

type commandEnvelope struct {
	V          int             `json:"v"`
	Type       string          `json:"type"`
	RequestID  string          `json:"requestId"`
	PartyID    string          `json:"partyId"`
	Device     string          `json:"deviceSessionId"`
	Epoch      int64           `json:"deviceEpoch"`
	Generation int64           `json:"connectionGeneration"`
	Payload    json.RawMessage `json:"payload"`
}

func payload(in commandEnvelope, out any) error {
	q := &request{body: in.Payload}
	return decode(q, out)
}
func (s *Server) command(q *request) (any, error) {
	var in commandEnvelope
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	if in.V != 1 {
		return nil, fail(400, "INVALID_INPUT")
	}
	partyBefore, e := s.lockParty(q, in.PartyID)
	if e != nil {
		return nil, e
	}
	if e = s.authorizeParty(q, partyBefore, true); e != nil {
		return nil, e
	}
	if _, e = s.checkProof(q, in.PartyID, proof{in.Device, in.Epoch, in.Generation}); e != nil {
		return nil, e
	}
	return s.once(q, "command:"+in.PartyID+":"+in.Type, in.RequestID, in, func() (any, error) {
		party, e := s.lockParty(q, in.PartyID)
		if e != nil {
			return nil, e
		}
		if e = s.authorizeParty(q, party, true); e != nil {
			return nil, e
		}
		l, e := s.checkProof(q, party.ID, proof{in.Device, in.Epoch, in.Generation})
		if e != nil {
			return nil, e
		}
		p, e := s.loadPlayback(q, party.ID)
		if e != nil {
			return nil, e
		}
		if p.State == "PLAYING" && !p.Until.After(q.now) {
			if e = s.pauseAt(q, party.ID, p.Until, "HOST_UNAVAILABLE", true); e != nil {
				return nil, e
			}
			p, e = s.loadPlayback(q, party.ID)
			if e != nil {
				return nil, e
			}
		}
		switch in.Type {
		case "clock.ping":
			var v struct {
				ClientMono float64 `json:"clientMonoMs"`
			}
			if e = payload(in, &v); e != nil {
				return nil, e
			}
			return object{"result": object{"type": "clock.pong", "clientMonoMs": v.ClientMono, "receivedAt": q.now, "sentAt": q.now}, "events": []object{}}, nil
		case "snapshot.request":
			var v struct {
				Epoch    int64 `json:"lastEpoch"`
				Sequence int64 `json:"lastSequence"`
			}
			if e = payload(in, &v); e != nil {
				return nil, e
			}
			snapshot, e := s.snapshot(q, party)
			return object{"result": object{"type": "playback.snapshot", "snapshot": snapshot, "deviceLease": l}, "events": []object{}}, e
		case "lease.renew":
			return s.renew(q, party, p, l, in)
		case "host.media":
			if party.Creator != q.account.ID {
				return nil, fail(409, "STALE_HOST")
			}
			var report mediaReport
			if e = payload(in, &report); e != nil {
				return nil, e
			}
			if e = s.hostMedia(q, party, &p, report); e != nil {
				return nil, e
			}
			return s.authorityResult(q, party, "host.media.accepted")
		case "playback.command":
			return s.playbackCommand(q, party, p, in)
		case "chat.send":
			return s.sendChat(q, party, l, in)
		case "reaction.send":
			return s.reaction(q, party, in)
		default:
			return nil, fail(400, "INVALID_INPUT")
		}
	})
}
func (s *Server) authorityResult(q *request, party party, ack string) (any, error) {
	snapshot, e := s.snapshot(q, party)
	if e != nil {
		return nil, e
	}
	event, e := s.event(q, party.ID, "party.authority", snapshot)
	if e != nil {
		return nil, e
	}
	return object{"result": object{"type": ack, "snapshot": snapshot}, "events": []object{event}}, nil
}
func (s *Server) renew(q *request, party party, p playback, l lease, in commandEnvelope) (any, error) {
	var v struct {
		Expected int64        `json:"expectedEpoch"`
		Report   *mediaReport `json:"hostReport,omitempty"`
	}
	if e := payload(in, &v); e != nil {
		return nil, e
	}
	if v.Expected != l.Epoch {
		return nil, fail(403, "STALE_DEVICE")
	}
	duration := 30 * time.Second
	if party.Creator == q.account.ID {
		if v.Report == nil {
			return nil, fail(400, "INVALID_INPUT")
		}
		if q.account.PremiumUntil == nil || !q.account.PremiumUntil.After(q.now) {
			if e := s.pauseAt(q, party.ID, q.now, "PREMIUM_REQUIRED", true); e != nil {
				return nil, e
			}
			return nil, &failure{Status: 403, Code: "PREMIUM_REQUIRED", Message: "premium required", Commit: true}
		}
		if e := s.hostMedia(q, party, &p, *v.Report); e != nil {
			return nil, e
		}
		duration = 5 * time.Second
	} else if v.Report != nil {
		return nil, fail(400, "INVALID_INPUT")
	}
	until := minTime(q.now.Add(duration), party.Expires)
	if party.Creator == q.account.ID {
		until = minTime(until, *q.account.PremiumUntil)
	}
	if e := q.exec(`UPDATE device_leases SET valid_until=$3 WHERE party_id=$1 AND account_id=$2`, party.ID, q.account.ID, until); e != nil {
		return nil, e
	}
	l.Until = until
	if party.Creator == q.account.ID {
		p.Until = until
		p.AuthorityVersion++
		if e := s.savePlayback(q, party.ID, p); e != nil {
			return nil, e
		}
		if e := s.recordPlaying(q, party.ID, p); e != nil {
			return nil, e
		}
		result, e := s.authorityResult(q, party, "lease.renewed")
		if e != nil {
			return nil, e
		}
		result.(object)["result"].(object)["deviceLease"] = l
		return result, nil
	}
	return object{"result": object{"type": "lease.renewed", "deviceLease": l}, "events": []object{}}, nil
}
func (s *Server) playbackCommand(q *request, party party, p playback, in commandEnvelope) (any, error) {
	if party.Creator != q.account.ID {
		return nil, fail(409, "STALE_HOST")
	}
	var v struct {
		HostEpoch     int64      `json:"hostEpoch"`
		Revision      int64      `json:"contentRevision"`
		Action        string     `json:"action"`
		MediaSequence *int64     `json:"mediaSequence,omitempty"`
		Position      *int64     `json:"positionMs,omitempty"`
		Content       *string    `json:"contentId,omitempty"`
		Program       *time.Time `json:"programTime,omitempty"`
	}
	if e := payload(in, &v); e != nil {
		return nil, e
	}
	if v.HostEpoch != p.HostEpoch {
		return nil, fail(409, "STALE_HOST")
	}
	if v.Revision != p.Revision {
		return nil, fail(409, "STALE_REVISION")
	}
	if q.account.PremiumUntil == nil || !q.account.PremiumUntil.After(q.now) {
		return nil, fail(403, "PREMIUM_REQUIRED")
	}
	if !p.Until.After(q.now) {
		return nil, fail(423, "HOST_UNAVAILABLE")
	}
	p.Position = positionAt(p, q.now)
	p.Anchor = q.now
	p.Sequence++
	p.AuthorityVersion++
	p.Reason = nil
	switch v.Action {
	case "PLAY":
		if p.Content == nil || p.Readiness != "READY" || p.RequestedState != "PLAYING" || v.MediaSequence == nil || *v.MediaSequence != p.MediaSequence {
			return nil, fail(423, "HOST_NOT_READY")
		}
		if p.ReportObserved != p.Sequence-1 {
			return nil, fail(409, "STALE_MEDIA_REPORT")
		}
		p.Position = p.ReportPosition
		p.Program = p.ReportProgram
		p.State = "PLAYING"
	case "PAUSE":
		p.State = "PAUSED"
	case "SEEK":
		if p.Content == nil || v.Position == nil || !validPosition(*p.Content, *v.Position) {
			return nil, fail(400, "INVALID_INPUT")
		}
		c, _ := findContent(*p.Content)
		if c.Kind == "LIVE" {
			var realNow time.Time
			if e := q.tx.QueryRow(q.ctx(), `SELECT clock_timestamp()`).Scan(&realNow); e != nil {
				return nil, e
			}
			if v.Program == nil || v.Program.Before(realNow.Add(-120*time.Second)) || v.Program.After(realNow.Add(time.Second)) {
				return nil, fail(400, "INVALID_INPUT")
			}
			p.Program = v.Program
		}
		p.Position = *v.Position
	case "CHANGE_CONTENT":
		if v.Content == nil {
			return nil, fail(400, "INVALID_INPUT")
		}
		if _, ok := findContent(*v.Content); !ok {
			return nil, fail(400, "INVALID_INPUT")
		}
		p.Content = v.Content
		p.Revision++
		p.Position = 0
		p.Program = nil
		p.State = "PAUSED"
		p.Readiness = "LOADING"
		p.RequestedState = "PAUSED"
		p.MediaSequence = 0
		p.Digest = ""
		if e := s.closeSegments(q, party.ID, ""); e != nil {
			return nil, e
		}
	default:
		return nil, fail(400, "INVALID_INPUT")
	}
	if e := q.exec(`UPDATE authority_windows SET end_at=LEAST(end_at,$2) WHERE party_id=$1 AND end_at>$2`, party.ID, q.now); e != nil {
		return nil, e
	}
	if e := s.savePlayback(q, party.ID, p); e != nil {
		return nil, e
	}
	if e := s.recordPlaying(q, party.ID, p); e != nil {
		return nil, e
	}
	if e := s.outbox(q, "playback.changed", party.ID, object{"partyId": party.ID, "contentId": p.Content, "contentRevision": p.Revision, "hostEpoch": p.HostEpoch, "sequence": p.Sequence, "action": v.Action}); e != nil {
		return nil, e
	}
	return s.authorityResult(q, party, "command.ack")
}
