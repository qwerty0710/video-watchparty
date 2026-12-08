package core

import (
	"github.com/adithya/watchparty/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"time"
)

type party struct {
	ID, Creator, Status string
	Created, Expires    time.Time
	Used                *time.Time
}

func (s *Server) lockParty(q *request, id string) (party, error) {
	var p party
	var creator string
	e := q.tx.QueryRow(q.ctx(), `SELECT COALESCE(creator_id::text,'') FROM parties WHERE id::text=$1`, id).Scan(&creator)
	if e == pgx.ErrNoRows {
		return p, fail(404, "NOT_INVITED")
	}
	if e != nil {
		return p, e
	}
	if creator != "" {
		if e = q.exec(`SELECT account_id FROM creator_guards WHERE account_id=$1 FOR UPDATE`, creator); e != nil {
			return p, e
		}
	}
	e = q.tx.QueryRow(q.ctx(), `SELECT id::text,COALESCE(creator_id::text,''),status,created_at,expires_at,used_at FROM parties WHERE id::text=$1 FOR UPDATE`, id).Scan(&p.ID, &p.Creator, &p.Status, &p.Created, &p.Expires, &p.Used)
	return p, e
}
func (s *Server) authorizeParty(q *request, p party, admitted bool) error {
	if p.Creator != q.account.ID {
		var ok bool
		e := q.tx.QueryRow(q.ctx(), `SELECT EXISTS(SELECT 1 FROM invitations WHERE party_id=$1 AND (claimed_account_id=$2 OR email_key=$3))`, p.ID, q.account.ID, s.hash("email", q.account.Email)).Scan(&ok)
		if e != nil {
			return e
		}
		if !ok {
			return fail(404, "NOT_INVITED")
		}
	}
	if !p.Expires.After(q.now) {
		return fail(410, "PARTY_EXPIRED")
	}
	if p.Status != "ACTIVE_UNUSED" && p.Status != "ACTIVE_USED" {
		return fail(410, "PARTY_ENDED")
	}
	if admitted {
		var ok bool
		e := q.tx.QueryRow(q.ctx(), `SELECT EXISTS(SELECT 1 FROM memberships WHERE party_id=$1 AND account_id=$2 AND admitted_at IS NOT NULL)`, p.ID, q.account.ID).Scan(&ok)
		if e != nil {
			return e
		}
		if !ok {
			return fail(404, "NOT_INVITED")
		}
	}
	return nil
}
func (s *Server) createParty(q *request) (any, error) {
	var in struct {
		Emails  []string `json:"inviteeEmails"`
		Content string   `json:"initialContentId,omitempty"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	if len(in.Emails) < 1 || len(in.Emails) > 99 {
		return nil, fail(400, "INVALID_INPUT")
	}
	seen := map[string]bool{}
	for i, v := range in.Emails {
		email, e := canonicalEmail(v)
		if e != nil {
			return nil, e
		}
		if seen[email] || email == q.account.Email {
			return nil, fail(400, "INVALID_INPUT")
		}
		seen[email] = true
		in.Emails[i] = email
	}
	if in.Content != "" {
		if _, ok := findContent(in.Content); !ok {
			return nil, fail(400, "INVALID_INPUT")
		}
	}
	return s.idempotent(q, "party.create", func() (any, error) {
		if q.account.PremiumUntil == nil || !q.account.PremiumUntil.After(q.now) {
			return nil, fail(403, "PREMIUM_REQUIRED")
		}
		if e := q.exec(`INSERT INTO creator_guards(account_id) VALUES($1) ON CONFLICT DO NOTHING`, q.account.ID); e != nil {
			return nil, e
		}
		var blocked *time.Time
		if e := q.tx.QueryRow(q.ctx(), `SELECT blocked_until FROM creator_guards WHERE account_id=$1 FOR UPDATE`, q.account.ID).Scan(&blocked); e != nil {
			return nil, e
		}
		if blocked != nil && blocked.After(q.now) {
			return nil, fail(409, "CREATION_COOLDOWN")
		}
		id := q.uuid()
		expires := q.now.Add(24 * time.Hour)
		if e := q.exec(`INSERT INTO parties(id,creator_id,created_at,expires_at,status) VALUES($1,$2,$3,$4,'ACTIVE_UNUSED')`, id, q.account.ID, q.now, expires); e != nil {
			return nil, e
		}
		if e := q.exec(`UPDATE creator_guards SET party_id=$2,created_at=$3,blocked_until=$3::timestamptz+interval '7 days' WHERE account_id=$1`, q.account.ID, id, q.now); e != nil {
			return nil, e
		}
		if e := q.exec(`INSERT INTO memberships(party_id,account_id,role) VALUES($1,$2,'HOST')`, id, q.account.ID); e != nil {
			return nil, e
		}
		if e := q.exec(`INSERT INTO playback_states(party_id,content_id,anchored_at,authority_valid_until) VALUES($1,NULLIF($2,''),$3,$3)`, id, in.Content, q.now); e != nil {
			return nil, e
		}
		invites := []object{}
		for _, email := range in.Emails {
			inviteID := q.uuid()
			token := randomToken(32)
			cipher, e := db.EncryptNotification([]byte(email), s.cfg.Secret)
			if e != nil {
				return nil, e
			}
			if e = q.exec(`INSERT INTO invitations(id,party_id,email_key,email_ciphertext,token_hash,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, inviteID, id, s.hash("email", email), cipher, s.hash("invite", token), expires); e != nil {
				return nil, e
			}
			url := s.cfg.Origin + "/invite/" + token
			if e = s.notify(q, "INVITATION", email, "Watch Party invitation", "You are invited to a private Watch Party: "+url, inviteID, "", 1, expires); e != nil {
				return nil, e
			}
			invites = append(invites, object{"invitationId": inviteID, "email": email, "url": url})
		}
		if e := s.outbox(q, "party.created", id, object{"partyId": id, "accountId": q.account.ID, "rosterSize": len(in.Emails) + 1}); e != nil {
			return nil, e
		}
		return object{"partyId": id, "createdAt": q.now, "expiresAt": expires, "status": "ACTIVE_UNUSED", "invitations": invites}, nil
	})
}
func (s *Server) getParty(q *request) (any, error) {
	p, e := s.lockParty(q, chi.URLParam(q.r, "id"))
	if e != nil {
		return nil, e
	}
	if e = s.authorizeParty(q, p, false); e != nil {
		return nil, e
	}
	people, e := s.currentParticipants(q, p.ID)
	if e != nil {
		return nil, e
	}
	return object{"partyId": p.ID, "createdAt": p.Created, "expiresAt": p.Expires, "status": p.Status, "usedAt": p.Used, "creator": p.Creator == q.account.ID, "participants": people}, nil
}
func (s *Server) finishParty(q *request) (any, error) {
	var in struct {
		Expected string `json:"expectedStatus,omitempty"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	id := chi.URLParam(q.r, "id")
	return s.idempotent(q, "party.finish:"+id, func() (any, error) {
		p, e := s.lockParty(q, id)
		if e != nil {
			return nil, e
		}
		if p.Creator != q.account.ID {
			return nil, fail(404, "NOT_INVITED")
		}
		if in.Expected != "" && in.Expected != p.Status {
			return nil, fail(409, "IDEMPOTENCY_CONFLICT")
		}
		status := "ENDED"
		released := p.Used == nil
		if released {
			status = "CANCELLED"
		}
		if !p.Expires.After(q.now) {
			status = "EXPIRED"
		}
		if p.Status == "CANCELLED" || p.Status == "ENDED" || p.Status == "EXPIRED" {
			status = p.Status
		}
		if e = q.exec(`UPDATE parties SET status=$2,ended_at=COALESCE(ended_at,$3) WHERE id=$1`, id, status, q.now); e != nil {
			return nil, e
		}
		if released {
			if e = q.exec(`UPDATE creator_guards SET party_id=NULL,blocked_until=NULL WHERE account_id=$1 AND party_id=$2`, q.account.ID, id); e != nil {
				return nil, e
			}
		}
		if e = s.stopParty(q, id, "PARTY_ENDED"); e != nil {
			return nil, e
		}
		if e = s.outbox(q, "party.ended", id, object{"partyId": id, "status": status, "cooldownReleased": released}); e != nil {
			return nil, e
		}
		return object{"partyId": id, "status": status, "cooldownReleased": released}, nil
	})
}
func (s *Server) redeem(q *request) (any, error) {
	var in struct {
		Token string `json:"token"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	return s.idempotent(q, "invitation.redeem", func() (any, error) {
		var id, partyID, key string
		var claimed *string
		var expires time.Time
		e := q.tx.QueryRow(q.ctx(), `SELECT id::text,party_id::text,email_key,claimed_account_id::text,expires_at FROM invitations WHERE token_hash=$1`, s.hash("invite", in.Token)).Scan(&id, &partyID, &key, &claimed, &expires)
		if e == pgx.ErrNoRows || key != s.hash("email", q.account.Email) {
			return nil, fail(404, "NOT_INVITED")
		}
		if e != nil {
			return nil, e
		}
		p, e := s.lockParty(q, partyID)
		if e != nil {
			return nil, e
		}
		if e = s.authorizeParty(q, p, false); e != nil {
			return nil, e
		}
		if !expires.After(q.now) {
			return nil, fail(410, "INVITE_EXPIRED")
		}
		if claimed != nil && *claimed != q.account.ID {
			return nil, fail(404, "NOT_INVITED")
		}
		if e = q.exec(`UPDATE invitations SET claimed_account_id=$2 WHERE id=$1`, id, q.account.ID); e != nil {
			return nil, e
		}
		if e = q.exec(`INSERT INTO memberships(party_id,account_id,role) VALUES($1,$2,'GUEST') ON CONFLICT DO NOTHING`, partyID, q.account.ID); e != nil {
			return nil, e
		}
		return object{"partyId": partyID, "invitationId": id}, nil
	})
}
func (s *Server) reissue(q *request) (any, error) {
	partyID := chi.URLParam(q.r, "id")
	inviteID := chi.URLParam(q.r, "inviteId")
	return s.idempotent(q, "invitation.reissue:"+inviteID, func() (any, error) {
		p, e := s.lockParty(q, partyID)
		if e != nil {
			return nil, e
		}
		if p.Creator != q.account.ID {
			return nil, fail(404, "NOT_INVITED")
		}
		if e = s.authorizeParty(q, p, false); e != nil {
			return nil, e
		}
		var cipher []byte
		var version int
		e = q.tx.QueryRow(q.ctx(), `SELECT email_ciphertext,version FROM invitations WHERE id::text=$1 AND party_id=$2 FOR UPDATE`, inviteID, partyID).Scan(&cipher, &version)
		if e == pgx.ErrNoRows {
			return nil, fail(404, "NOT_INVITED")
		}
		if e != nil {
			return nil, e
		}
		email, e := db.DecryptNotification(cipher, s.cfg.Secret)
		if e != nil {
			return nil, e
		}
		token := randomToken(32)
		version++
		if e = q.exec(`UPDATE invitations SET token_hash=$2,version=$3 WHERE id::text=$1`, inviteID, s.hash("invite", token), version); e != nil {
			return nil, e
		}
		url := s.cfg.Origin + "/invite/" + token
		e = s.notify(q, "INVITATION", string(email), "Watch Party invitation", url, inviteID, "", version, p.Expires)
		return object{"invitationId": inviteID, "url": url}, e
	})
}
func (s *Server) stopParty(q *request, id, reason string) error {
	if e := q.exec(`UPDATE authority_windows SET end_at=LEAST(end_at,$2) WHERE party_id=$1 AND end_at>$2`, id, q.now); e != nil {
		return e
	}
	if e := q.exec(`UPDATE playback_states SET state='PAUSED',reason=$2,sequence=sequence+1,authority_version=authority_version+1,authority_valid_until=LEAST(authority_valid_until,$3) WHERE party_id=$1`, id, reason, q.now); e != nil {
		return e
	}
	if e := q.exec(`UPDATE playback_sessions SET ended_at=$2 WHERE party_id=$1 AND ended_at IS NULL`, id, q.now); e != nil {
		return e
	}
	return q.exec(`UPDATE device_leases SET valid_until=LEAST(valid_until,$2) WHERE party_id=$1`, id, q.now)
}
