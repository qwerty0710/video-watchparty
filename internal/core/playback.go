package core

import (
	"encoding/json"
	"time"
)

type playback struct {
	ReportPosition                                                 int64
	ReportProgram                                                  *time.Time
	ReportObserved                                                 int64
	LiveGeneration                                                 string
	Content                                                        *string
	Revision, HostEpoch, AuthorityVersion, MediaSequence, Sequence int64
	Readiness, RequestedState, Digest, State                       string
	Position                                                       int64
	Program                                                        *time.Time
	Anchor, Until                                                  time.Time
	Reason                                                         *string
}
type mediaReport struct {
	MediaSequence    int64      `json:"mediaSequence"`
	ObservedSequence int64      `json:"observedSequence"`
	ContentID        *string    `json:"contentId"`
	Revision         int64      `json:"contentRevision"`
	Readiness        string     `json:"readiness"`
	RequestedState   string     `json:"requestedState"`
	PositionMs       int64      `json:"positionMs"`
	ProgramTime      *time.Time `json:"programTime"`
}

func applyReport(p *playback, r mediaReport, hash string, now time.Time) (bool, error) {
	if r.MediaSequence < p.MediaSequence || r.MediaSequence == p.MediaSequence && p.Digest != "" && hash != p.Digest {
		return false, fail(409, "STALE_MEDIA_REPORT")
	}
	if r.Readiness != "READY" && r.Readiness != "BUFFERING" && r.Readiness != "LOADING" && r.Readiness != "ERROR" {
		return false, fail(400, "INVALID_INPUT")
	}
	if r.RequestedState != "PLAYING" && r.RequestedState != "PAUSED" {
		return false, fail(400, "INVALID_INPUT")
	}
	safety := r.Readiness != "READY" || r.RequestedState == "PAUSED"
	if r.ObservedSequence != p.Sequence && !safety {
		return false, fail(409, "STALE_MEDIA_REPORT")
	}
	if r.ObservedSequence > p.Sequence {
		return false, fail(409, "STALE_MEDIA_REPORT")
	}
	changed := false
	if safety && p.State == "PLAYING" {
		if r.ObservedSequence == p.Sequence {
			p.Position = r.PositionMs
			p.Program = r.ProgramTime
		}
		p.State = "PAUSED"
		p.Sequence++
		p.Anchor = now
		reason := "HOST_" + r.Readiness
		p.Reason = &reason
		changed = true
	}
	p.MediaSequence = r.MediaSequence
	p.Readiness = r.Readiness
	p.RequestedState = r.RequestedState
	p.Digest = hash
	return changed, nil
}
func (s *Server) loadPlayback(q *request, id string) (playback, error) {
	var p playback
	e := q.tx.QueryRow(q.ctx(), `SELECT content_id,content_revision,host_epoch,authority_version,last_host_media_sequence,sequence,host_readiness,host_requested_state,report_digest,state,anchor_position_ms,anchor_program_time,anchored_at,authority_valid_until,reason,report_position_ms,report_program_time,report_observed_sequence,live_generation FROM playback_states WHERE party_id=$1`, id).Scan(&p.Content, &p.Revision, &p.HostEpoch, &p.AuthorityVersion, &p.MediaSequence, &p.Sequence, &p.Readiness, &p.RequestedState, &p.Digest, &p.State, &p.Position, &p.Program, &p.Anchor, &p.Until, &p.Reason, &p.ReportPosition, &p.ReportProgram, &p.ReportObserved, &p.LiveGeneration)
	return p, e
}
func (s *Server) savePlayback(q *request, id string, p playback) error {
	return q.exec(`UPDATE playback_states SET content_id=$2,content_revision=$3,host_epoch=$4,authority_version=$5,last_host_media_sequence=$6,sequence=$7,host_readiness=$8,host_requested_state=$9,report_digest=$10,state=$11,anchor_position_ms=$12,anchor_program_time=$13,anchored_at=$14,authority_valid_until=$15,reason=$16,report_position_ms=$17,report_program_time=$18,report_observed_sequence=$19,live_generation=$20 WHERE party_id=$1`, id, p.Content, p.Revision, p.HostEpoch, p.AuthorityVersion, p.MediaSequence, p.Sequence, p.Readiness, p.RequestedState, p.Digest, p.State, p.Position, p.Program, p.Anchor, p.Until, p.Reason, p.ReportPosition, p.ReportProgram, p.ReportObserved, p.LiveGeneration)
}
func positionAt(p playback, at time.Time) int64 {
	position := p.Position
	if p.State == "PLAYING" {
		elapsed := minTime(at, p.Until).Sub(p.Anchor).Milliseconds()
		if elapsed > 0 {
			position += elapsed
		}
	}
	if p.Content != nil {
		c, ok := findContent(*p.Content)
		if ok && c.Kind == "VOD" && position > c.Duration {
			position = c.Duration
		}
	}
	return position
}
func (s *Server) pauseAt(q *request, id string, at time.Time, reason string, bump bool) error {
	p, e := s.loadPlayback(q, id)
	if e != nil {
		return e
	}
	p.Position = positionAt(p, at)
	if p.Program != nil && p.State == "PLAYING" {
		v := p.Program.Add(at.Sub(p.Anchor))
		p.Program = &v
	}
	p.Anchor = at
	p.State = "PAUSED"
	p.Reason = &reason
	if bump {
		p.Sequence++
		p.AuthorityVersion++
	}
	if e = q.exec(`UPDATE authority_windows SET end_at=LEAST(end_at,$2) WHERE party_id=$1 AND end_at>$2`, id, at); e != nil {
		return e
	}
	return s.savePlayback(q, id, p)
}
func (s *Server) snapshot(q *request, party party) (object, error) {
	p, e := s.loadPlayback(q, party.ID)
	if e != nil {
		return nil, e
	}
	if p.State == "PLAYING" && (!p.Until.After(q.now) || p.Content != nil && positionAt(p, q.now) >= contentDuration(*p.Content)) {
		cutoff := minTime(q.now, p.Until)
		reason := "HOST_UNAVAILABLE"
		if p.Content != nil && positionAt(p, q.now) >= contentDuration(*p.Content) {
			reason = "CONTENT_ENDED"
		}
		if e = s.pauseAt(q, party.ID, cutoff, reason, true); e != nil {
			return nil, e
		}
		p, e = s.loadPlayback(q, party.ID)
		if e != nil {
			return nil, e
		}
	}
	return object{"partyId": party.ID, "contentId": p.Content, "contentRevision": p.Revision, "hostEpoch": p.HostEpoch, "authorityVersion": p.AuthorityVersion, "sequence": p.Sequence, "state": p.State, "lastHostMediaSequence": p.MediaSequence, "hostReadiness": p.Readiness, "anchorPositionMs": p.Position, "anchorProgramTime": p.Program, "anchoredAt": p.Anchor, "rate": 1, "reason": p.Reason, "authorityValidUntil": minTime(p.Until, party.Expires), "partyExpiresAt": party.Expires, "serverTime": q.now}, nil
}
func contentDuration(id string) int64 {
	v, _ := findContent(id)
	if v.Kind == "LIVE" {
		return 1<<63 - 1
	}
	return v.Duration
}
func (s *Server) hostMedia(q *request, party party, p *playback, report mediaReport) error {
	reportHash := digest(report)
	if report.Revision != p.Revision || !sameString(report.ContentID, p.Content) {
		return fail(409, "STALE_REVISION")
	}
	if report.PositionMs < 0 || p.Content != nil && !validPosition(*p.Content, report.PositionMs) {
		return fail(400, "INVALID_INPUT")
	}
	if p.Content != nil {
		c, _ := findContent(*p.Content)
		if c.Kind == "LIVE" {
			var realNow time.Time
			if e := q.tx.QueryRow(q.ctx(), `SELECT clock_timestamp()`).Scan(&realNow); e != nil {
				return e
			}
			if report.ProgramTime == nil {
				if report.Readiness == "READY" && report.RequestedState == "PLAYING" {
					return fail(400, "INVALID_INPUT")
				}
				report.PositionMs = positionAt(*p, q.now)
				report.ProgramTime = p.Program
				if p.State == "PLAYING" && p.Program != nil {
					program := p.Program.Add(minTime(q.now, p.Until).Sub(p.Anchor))
					report.ProgramTime = &program
				}
			} else if report.ProgramTime.Before(realNow.Add(-120*time.Second)) || report.ProgramTime.After(realNow.Add(time.Second)) {
				return fail(400, "INVALID_INPUT")
			}
		}
	}
	if report.ObservedSequence < p.Sequence && p.State == "PLAYING" {
		p.Position = positionAt(*p, q.now)
	}
	changed, e := applyReport(p, report, reportHash, q.now)
	if e != nil {
		return e
	}
	if changed {
		p.AuthorityVersion++
		if e = q.exec(`UPDATE authority_windows SET end_at=LEAST(end_at,$2) WHERE party_id=$1 AND end_at>$2`, party.ID, q.now); e != nil {
			return e
		}
	}
	p.ReportPosition = report.PositionMs
	p.ReportProgram = report.ProgramTime
	p.ReportObserved = report.ObservedSequence
	return s.savePlayback(q, party.ID, *p)
}
func sameString(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
func (s *Server) recordPlaying(q *request, partyID string, p playback) error {
	if p.State != "PLAYING" || !p.Until.After(q.now) {
		return nil
	}
	return q.exec(`INSERT INTO authority_windows(party_id,host_epoch,content_id,content_revision,authority_version,start_at,end_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, partyID, p.HostEpoch, p.Content, p.Revision, p.AuthorityVersion, q.now, p.Until)
}
func mustJSON(v any) []byte {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}
