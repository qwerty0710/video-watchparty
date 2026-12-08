package core

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func (s *Server) sendChat(q *request, p party, l lease, in commandEnvelope) (any, error) {
	var v struct {
		ID   string `json:"clientMessageId"`
		Text string `json:"text"`
	}
	if e := payload(in, &v); e != nil {
		return nil, e
	}
	v.Text = strings.TrimSpace(v.Text)
	if v.ID == "" || len(v.ID) > 128 || utf8.RuneCountInString(v.Text) < 1 || utf8.RuneCountInString(v.Text) > 2000 {
		return nil, fail(400, "INVALID_INPUT")
	}
	var id, text string
	var sent time.Time
	e := q.tx.QueryRow(q.ctx(), `SELECT id::text,body,sent_at FROM chat_messages WHERE party_id=$1 AND account_id=$2 AND client_message_id=$3`, p.ID, q.account.ID, v.ID).Scan(&id, &text, &sent)
	if e == nil {
		if text != v.Text {
			return nil, fail(409, "IDEMPOTENCY_CONFLICT")
		}
		return object{"result": object{"type": "chat.accepted", "id": id, "clientMessageId": v.ID}, "events": []object{}}, nil
	}
	if e != pgx.ErrNoRows {
		return nil, e
	}
	var count int
	if e = q.tx.QueryRow(q.ctx(), `SELECT count(*) FROM chat_messages WHERE party_id=$1 AND account_id=$2 AND sent_at>$3::timestamptz-interval '10 seconds'`, p.ID, q.account.ID, q.now).Scan(&count); e != nil {
		return nil, e
	}
	if count >= 5 {
		return nil, fail(429, "RATE_LIMITED")
	}
	id = q.uuid()
	if e = q.exec(`INSERT INTO chat_messages(id,party_id,account_id,device_epoch,client_message_id,body,sent_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, p.ID, q.account.ID, l.Epoch, v.ID, v.Text, q.now, p.Expires); e != nil {
		return nil, e
	}
	msg := object{"id": id, "clientMessageId": v.ID, "senderDisplayName": q.account.Name, "text": v.Text, "createdAt": q.now}
	event, e := s.event(q, p.ID, "chat.message", msg)
	return object{"result": object{"type": "chat.accepted", "id": id, "clientMessageId": v.ID}, "events": []object{event}}, e
}
func (s *Server) chatHistory(q *request) (any, error) {
	p, e := s.lockParty(q, chi.URLParam(q.r, "id"))
	if e != nil {
		return nil, e
	}
	if e = s.authorizeParty(q, p, true); e != nil {
		return nil, e
	}
	limit := 50
	if v := q.r.URL.Query().Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
		if limit < 1 || limit > 50 {
			return nil, fail(400, "INVALID_INPUT")
		}
	}
	before := q.now
	if v := q.r.URL.Query().Get("before"); v != "" {
		before, e = time.Parse(time.RFC3339Nano, v)
		if e != nil {
			return nil, fail(400, "INVALID_INPUT")
		}
	}
	rows, e := q.tx.Query(q.ctx(), `SELECT c.id::text,c.client_message_id,a.display_name,c.body,c.sent_at FROM chat_messages c JOIN accounts a ON a.id=c.account_id WHERE c.party_id=$1 AND c.expires_at>$2 AND c.sent_at<$3 ORDER BY c.sent_at DESC,c.id DESC LIMIT $4`, p.ID, q.now, before, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	messages := []object{}
	for rows.Next() {
		var id, clientID, name, text string
		var at time.Time
		if e = rows.Scan(&id, &clientID, &name, &text, &at); e != nil {
			return nil, e
		}
		messages = append(messages, object{"id": id, "clientMessageId": clientID, "senderDisplayName": name, "text": text, "createdAt": at})
	}
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return object{"messages": messages}, rows.Err()
}
func (s *Server) reaction(q *request, p party, in commandEnvelope) (any, error) {
	var v struct {
		Emoji string `json:"emoji"`
		ID    string `json:"clientReactionId"`
	}
	if e := payload(in, &v); e != nil {
		return nil, e
	}
	allowed := map[string]bool{"👍": true, "❤️": true, "😂": true, "🎉": true, "😮": true, "👏": true}
	if !allowed[v.Emoji] || v.ID == "" || len(v.ID) > 128 {
		return nil, fail(400, "INVALID_INPUT")
	}
	var count int
	if e := q.tx.QueryRow(q.ctx(), `SELECT count(*) FROM idempotency_keys WHERE account_id=$1 AND scope=$2 AND created_at>$3::timestamptz-interval '10 seconds'`, q.account.ID, "command:"+p.ID+":reaction.send", q.now).Scan(&count); e != nil {
		return nil, e
	}
	if count >= 10 {
		return nil, fail(429, "RATE_LIMITED")
	}
	event := object{"v": 1, "type": "reaction.batch", "eventId": q.uuid(), "partyId": p.ID, "serverTime": q.now, "payload": object{"reactions": []object{{"emoji": v.Emoji, "count": 1}}}}
	return object{"result": object{"type": "reaction.accepted"}, "events": []object{event}}, nil
}
func (s *Server) purchase(q *request) (any, error) {
	if !s.cfg.Demo {
		return nil, fail(404, "NOT_FOUND")
	}
	var v struct {
		Key string `json:"idempotencyKey"`
	}
	if e := decode(q, &v); e != nil {
		return nil, e
	}
	return s.once(q, "demo.purchase", v.Key, v, func() (any, error) {
		if e := s.lockQuota(q); e != nil {
			return nil, e
		}
		if e := q.exec(`UPDATE accounts SET premium_until=$2::timestamptz+interval '90 days',entitlement_version=entitlement_version+1 WHERE id=$1`, q.account.ID, q.now); e != nil {
			return nil, e
		}
		if e := q.exec(`UPDATE playback_sessions SET ended_at=GREATEST(started_at,$2) WHERE account_id=$1 AND ended_at IS NULL`, q.account.ID, q.now); e != nil {
			return nil, e
		}
		var purchaseID string
		if e := q.tx.QueryRow(q.ctx(), `INSERT INTO demo_purchases(account_id,idempotency_key,state,occurred_at,demo_run_id) SELECT $1,$2,'SUCCEEDED',$3,demo_run_id FROM demo_clock WHERE id=true RETURNING id::text`, q.account.ID, v.Key, q.now).Scan(&purchaseID); e != nil {
			return nil, e
		}
		if e := s.outbox(q, "premium.purchase.succeeded", q.account.ID, object{"accountId": q.account.ID, "simulated": true, "purchaseId": purchaseID, "entitlementVersion": q.account.Version + 1}); e != nil {
			return nil, e
		}
		return object{"success": true, "sandbox": true, "entitlementVersion": q.account.Version + 1}, nil
	})
}
