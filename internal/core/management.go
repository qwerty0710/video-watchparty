package core

import (
	"github.com/adithya/watchparty/internal/db"
	"github.com/go-chi/chi/v5"
	"time"
)

// listMyParties is account scoped; there is no public room search.
func (s *Server) listMyParties(q *request) (any, error) {
	rows, err := q.tx.Query(q.ctx(), `SELECT p.id::text,p.status,p.used_at,p.created_at,p.expires_at,m.role,b.content_id FROM memberships m JOIN parties p ON p.id=m.party_id LEFT JOIN playback_states b ON b.party_id=p.id WHERE m.account_id=$1 AND p.status IN('ACTIVE_UNUSED','ACTIVE_USED') AND p.expires_at>$2 ORDER BY p.created_at DESC LIMIT 50`, q.account.ID, q.now)
	if err != nil {
		return nil, err
	}
	items := []object{}
	for rows.Next() {
		var id, status, role string
		var used *time.Time
		var created, expires time.Time
		var content *string
		if err = rows.Scan(&id, &status, &used, &created, &expires, &role, &content); err != nil {
			rows.Close()
			return nil, err
		}
		title := "Watch party"
		if content != nil {
			if entry, ok := findContent(*content); ok {
				title = entry.Title
			}
		}
		items = append(items, object{"partyId": id, "status": status, "usedAt": used, "createdAt": created, "expiresAt": expires, "role": role, "contentId": content, "title": title})
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	var blocked *time.Time
	if err = q.tx.QueryRow(q.ctx(), `SELECT max(blocked_until) FROM creator_guards WHERE account_id=$1 AND blocked_until>$2`, q.account.ID, q.now).Scan(&blocked); err != nil {
		return nil, err
	}
	return object{"items": items, "creationBlockedUntil": blocked, "serverTime": q.now}, nil
}
func (s *Server) listInvitations(q *request) (any, error) {
	p, err := s.lockParty(q, chi.URLParam(q.r, "id"))
	if err != nil {
		return nil, err
	}
	if p.Creator != q.account.ID {
		return nil, fail(404, "NOT_INVITED")
	}
	if err = s.authorizeParty(q, p, false); err != nil {
		return nil, err
	}
	rows, err := q.tx.Query(q.ctx(), `SELECT id::text,email_ciphertext,claimed_account_id IS NOT NULL,expires_at,version FROM invitations WHERE party_id=$1 ORDER BY id LIMIT 99`, p.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []object{}
	for rows.Next() {
		var id string
		var cipher []byte
		var claimed bool
		var expires time.Time
		var version int
		if err = rows.Scan(&id, &cipher, &claimed, &expires, &version); err != nil {
			return nil, err
		}
		email, e := db.DecryptNotification(cipher, s.cfg.Secret)
		if e != nil {
			return nil, e
		}
		items = append(items, object{"invitationId": id, "email": string(email), "claimed": claimed, "expiresAt": expires, "version": version})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return object{"partyId": p.ID, "status": p.Status, "usedAt": p.Used, "expiresAt": p.Expires, "items": items}, nil
}
