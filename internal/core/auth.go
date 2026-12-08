package core

import (
	"crypto/rand"
	"fmt"
	"github.com/adithya/watchparty/internal/db"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"time"
)

func (s *Server) authenticate(q *request) (account, error) {
	var a account
	c, e := q.r.Cookie("wp_session")
	if e != nil {
		return a, fail(401, "AUTH_REQUIRED")
	}
	var cipher []byte
	e = q.tx.QueryRow(q.ctx(), `SELECT a.id::text,a.display_name,a.premium_until,a.entitlement_version,e.email_ciphertext FROM auth_sessions s JOIN accounts a ON a.id=s.account_id JOIN email_identities e ON e.account_id=a.id WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>$2 AND e.verified_at IS NOT NULL`, s.hash("session", c.Value), q.now).Scan(&a.ID, &a.Name, &a.PremiumUntil, &a.Version, &cipher)
	if e == pgx.ErrNoRows {
		return a, fail(401, "AUTH_REQUIRED")
	}
	if e != nil {
		return a, e
	}
	email, e := db.DecryptNotification(cipher, s.cfg.Secret)
	a.Email = string(email)
	return a, e
}
func (s *Server) notify(q *request, kind, email, subject, body, inviteID, challengeID string, version int, expires time.Time) error {
	recipient, e := db.EncryptNotification([]byte(email), s.cfg.Secret)
	if e != nil {
		return e
	}
	secret, e := db.EncryptNotification(mustJSON(object{"subject": subject, "body": body}), s.cfg.Secret)
	if e != nil {
		return e
	}
	var id string
	e = q.tx.QueryRow(q.ctx(), `INSERT INTO notification_deliveries(kind,invitation_id,challenge_id,recipient_ciphertext,secret_payload_ciphertext,expires_at,version) VALUES($1,NULLIF($2,'')::uuid,NULLIF($3,'')::uuid,$4,$5,$6,$7) RETURNING id::text`, kind, inviteID, challengeID, recipient, secret, expires, version).Scan(&id)
	if e != nil {
		return e
	}
	return s.outbox(q, "notification.requested", id, object{"deliveryId": id})
}
func (s *Server) startEmail(q *request) (any, error) {
	var in struct {
		Email           string `json:"email"`
		InvitationToken string `json:"invitationToken,omitempty"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	email, e := canonicalEmail(in.Email)
	if e != nil {
		return nil, e
	}
	key := s.hash("email", email)
	if e = q.exec(`SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
		return nil, e
	}
	var recent, hour int
	e = q.tx.QueryRow(q.ctx(), `SELECT count(*) FILTER(WHERE created_at>$2::timestamptz-interval '1 minute'),count(*) FROM auth_challenges WHERE email_key=$1 AND created_at>$2::timestamptz-interval '1 hour'`, key, q.now).Scan(&recent, &hour)
	if e != nil {
		return nil, e
	}
	if recent > 0 || hour >= 5 {
		return nil, fail(429, "RATE_LIMITED")
	}
	bytes := make([]byte, 4)
	if _, e = rand.Read(bytes); e != nil {
		return nil, e
	}
	number := (int(bytes[0])<<16 | int(bytes[1])<<8 | int(bytes[2])) % 1000000
	code := fmt.Sprintf("%06d", number)
	id := q.uuid()
	expires := q.now.Add(10 * time.Minute)
	cipher, e := db.EncryptNotification([]byte(email), s.cfg.Secret)
	if e != nil {
		return nil, e
	}
	e = q.exec(`INSERT INTO auth_challenges(id,email_key,email_ciphertext,code_hash,expires_at,created_at) VALUES($1,$2,$3,$4,$5,$6)`, id, key, cipher, s.hash("code", id+code), expires, q.now)
	if e != nil {
		return nil, e
	}
	e = s.notify(q, "VERIFICATION", email, "Your Watch Party verification code", "Verification code: "+code+"\nExpires in 10 minutes.", "", id, 1, expires)
	return object{"challengeId": id, "expiresAt": expires}, e
}
func (s *Server) verifyEmail(q *request) (any, error) {
	var in struct {
		ChallengeID string `json:"challengeId"`
		Code        string `json:"code"`
	}
	if e := decode(q, &in); e != nil {
		return nil, e
	}
	var key, hash string
	var cipher []byte
	var expires time.Time
	var attempts int
	var consumed *time.Time
	e := q.tx.QueryRow(q.ctx(), `SELECT email_key,email_ciphertext,code_hash,expires_at,attempts,consumed_at FROM auth_challenges WHERE id::text=$1 FOR UPDATE`, in.ChallengeID).Scan(&key, &cipher, &hash, &expires, &attempts, &consumed)
	if e == pgx.ErrNoRows {
		return nil, fail(401, "CHALLENGE_INVALID")
	}
	if e != nil {
		return nil, e
	}
	if attempts >= 5 || consumed != nil || !expires.After(q.now) {
		return nil, fail(401, "CHALLENGE_INVALID")
	}
	if hash != s.hash("code", in.ChallengeID+in.Code) {
		if e = q.exec(`UPDATE auth_challenges SET attempts=attempts+1 WHERE id::text=$1`, in.ChallengeID); e != nil {
			return nil, e
		}
		return nil, &failure{Status: 401, Code: "CHALLENGE_INVALID", Message: "challenge invalid", Commit: true}
	}
	if e = q.exec(`UPDATE auth_challenges SET consumed_at=$2 WHERE id::text=$1`, in.ChallengeID, q.now); e != nil {
		return nil, e
	}
	var a account
	e = q.tx.QueryRow(q.ctx(), `SELECT a.id::text,a.display_name,a.premium_until,a.entitlement_version FROM email_identities e JOIN accounts a ON a.id=e.account_id WHERE e.email_key=$1`, key).Scan(&a.ID, &a.Name, &a.PremiumUntil, &a.Version)
	if e == pgx.ErrNoRows {
		plain, err := db.DecryptNotification(cipher, s.cfg.Secret)
		if err != nil {
			return nil, err
		}
		a.Email = string(plain)
		a.Name = strings.Split(a.Email, "@")[0]
		a.ID = q.uuid()
		a.Version = 1
		if e = q.exec(`INSERT INTO accounts(id,display_name,created_at) VALUES($1,$2,$3)`, a.ID, a.Name, q.now); e != nil {
			return nil, e
		}
		if e = q.exec(`INSERT INTO email_identities(account_id,email_key,email_ciphertext,verified_at) VALUES($1,$2,$3,$4)`, a.ID, key, cipher, q.now); e != nil {
			return nil, e
		}
	} else if e != nil {
		return nil, e
	}
	if a.Email == "" {
		plain, err := db.DecryptNotification(cipher, s.cfg.Secret)
		if err != nil {
			return nil, err
		}
		a.Email = string(plain)
	}
	if e = q.exec(`UPDATE email_identities SET verified_at=COALESCE(verified_at,$2) WHERE account_id=$1`, a.ID, q.now); e != nil {
		return nil, e
	}
	token := randomToken(32)
	if e = q.exec(`INSERT INTO auth_sessions(account_id,token_hash,expires_at) VALUES($1,$2,$3)`, a.ID, s.hash("session", token), q.now.Add(24*time.Hour)); e != nil {
		return nil, e
	}
	q.account = a
	return object{"account": s.accountView(q), "_cookie": &http.Cookie{Name: "wp_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(s.cfg.Origin, "https://"), MaxAge: 86400}}, nil
}
func (s *Server) accountView(q *request) object {
	return object{"id": q.account.ID, "displayName": q.account.Name, "email": q.account.Email, "premium": q.account.PremiumUntil != nil && q.account.PremiumUntil.After(q.now), "premiumUntil": q.account.PremiumUntil, "entitlementVersion": q.account.Version}
}
func (s *Server) me(q *request) (any, error) { return object{"account": s.accountView(q)}, nil }
func (s *Server) logout(q *request) (any, error) {
	cookie, _ := q.r.Cookie("wp_session")
	e := q.exec(`UPDATE auth_sessions SET revoked_at=$2 WHERE token_hash=$1`, s.hash("session", cookie.Value), q.now)
	return object{"_cookie": &http.Cookie{Name: "wp_session", Path: "/", Value: "", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode}}, e
}
