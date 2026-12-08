package core

import (
	"bytes"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/adithya/watchparty/internal/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func (s *Server) operator(q *request) error {
	if !s.cfg.Demo || s.cfg.OperatorKey == "" || subtle.ConstantTimeCompare([]byte(q.r.Header.Get("X-Demo-Operator-Key")), []byte(s.cfg.OperatorKey)) != 1 {
		return fail(404, "NOT_FOUND")
	}
	host, _, err := net.SplitHostPort(q.r.RemoteAddr)
	if err != nil {
		host = q.r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fail(403, "OPERATOR_LOCAL_ONLY")
	}
	if origin := q.r.Header.Get("Origin"); origin != "" && origin != s.cfg.Origin {
		return fail(403, "INVALID_ORIGIN")
	}
	return nil
}

func (s *Server) operatorState(q *request) (any, error) {
	if err := s.operator(q); err != nil {
		return nil, err
	}
	state := object{"sandbox": true, "serverTime": q.now, "domainTime": q.now}
	var run, scenario string
	var elapsed int64
	if err := q.tx.QueryRow(q.ctx(), `SELECT demo_run_id::text,scenario,greatest(0,EXTRACT(epoch FROM(clock_timestamp()-started_at))*1000)::bigint FROM demo_clock CROSS JOIN demo_state WHERE demo_clock.id AND demo_state.id`).Scan(&run, &scenario, &elapsed); err != nil {
		return nil, err
	}
	state["demoRunId"], state["scenario"], state["realElapsedMs"] = run, scenario, elapsed
	var generation string
	if err := q.tx.QueryRow(q.ctx(), `SELECT app_generation()::text`).Scan(&generation); err != nil {
		return nil, err
	}
	state["generation"] = generation
	rows, err := q.tx.Query(q.ctx(), `SELECT id::text,display_name,premium_until,entitlement_version FROM accounts ORDER BY display_name LIMIT 250`)
	if err != nil {
		return nil, err
	}
	accounts := []object{}
	for rows.Next() {
		var id, alias string
		var premium *time.Time
		var version int64
		if err = rows.Scan(&id, &alias, &premium, &version); err != nil {
			rows.Close()
			return nil, err
		}
		accounts = append(accounts, object{"id": id, "alias": alias, "displayName": alias, "premium": premium != nil && premium.After(q.now), "entitlementVersion": version})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	state["accounts"] = accounts
	rows, err = q.tx.Query(q.ctx(), `SELECT p.id::text,a.display_name,p.creator_id::text,p.status,p.used_at,p.created_at,p.expires_at,g.blocked_until,b.content_id,b.content_revision,b.host_epoch,b.authority_version,b.sequence,b.state,b.host_readiness,b.authority_valid_until,(SELECT count(*) FROM invitations WHERE party_id=p.id)+1 FROM parties p JOIN accounts a ON a.id=p.creator_id LEFT JOIN creator_guards g ON g.account_id=p.creator_id LEFT JOIN playback_states b ON b.party_id=p.id ORDER BY p.created_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	parties := []object{}
	for rows.Next() {
		var id, alias, creator, status string
		var used, blocked, until *time.Time
		var created, expires time.Time
		var content, state, readiness *string
		var revision, epoch, authority, sequence *int64
		var roster int64
		if err = rows.Scan(&id, &alias, &creator, &status, &used, &created, &expires, &blocked, &content, &revision, &epoch, &authority, &sequence, &state, &readiness, &until, &roster); err != nil {
			rows.Close()
			return nil, err
		}
		parties = append(parties, object{"partyId": id, "creatorAlias": alias, "creatorId": creator, "status": status, "usedAt": used, "createdAt": created, "expiresAt": expires, "blockedUntil": blocked, "contentId": content, "contentRevision": revision, "hostEpoch": epoch, "authorityVersion": authority, "sequence": sequence, "state": state, "hostReadiness": readiness, "authorityValidUntil": until, "rosterSize": roster})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	state["parties"] = parties
	rows, err = q.tx.Query(q.ctx(), `SELECT d.party_id::text,a.display_name,m.role,d.epoch,d.connection_generation,d.valid_until FROM device_leases d JOIN accounts a ON a.id=d.account_id JOIN memberships m ON m.party_id=d.party_id AND m.account_id=d.account_id ORDER BY a.display_name LIMIT 250`)
	if err != nil {
		return nil, err
	}
	devices := []object{}
	for rows.Next() {
		var party, alias, role string
		var epoch, generation int64
		var until time.Time
		if err = rows.Scan(&party, &alias, &role, &epoch, &generation, &until); err != nil {
			rows.Close()
			return nil, err
		}
		devices = append(devices, object{"partyId": party, "accountAlias": alias, "role": role, "epoch": epoch, "connectionGeneration": generation, "validUntil": until})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	state["devices"] = devices
	rows, err = q.tx.Query(q.ctx(), `SELECT a.display_name,COALESCE(sum(u.charged_ms*greatest(0,EXTRACT(epoch FROM(least(u.end_at,$1::timestamptz)-greatest(u.start_at,$1::timestamptz-interval '30 days')))*1000)/nullif(EXTRACT(epoch FROM(u.end_at-u.start_at))*1000,0)) FILTER(WHERE u.certainty='CONFIRMED'),0)::bigint,COALESCE(sum(u.charged_ms*greatest(0,EXTRACT(epoch FROM(least(u.end_at,$1::timestamptz)-greatest(u.start_at,$1::timestamptz-interval '30 days')))*1000)/nullif(EXTRACT(epoch FROM(u.end_at-u.start_at))*1000,0)) FILTER(WHERE u.certainty='UNCERTAIN'),0)::bigint,(SELECT COALESCE(sum(reserved_ms-settled_ms),0)::bigint FROM quota_reservations r WHERE r.account_id=a.id AND status IN('ISSUED','PARTIALLY_SETTLED','EXPIRED_UNCERTAIN')) FROM accounts a LEFT JOIN usage_intervals u ON u.account_id=a.id AND u.end_at>$1::timestamptz-interval '30 days' WHERE a.display_name NOT LIKE 'full%' AND a.display_name NOT LIKE 'ledger-%' GROUP BY a.id,a.display_name ORDER BY a.display_name LIMIT 50`, q.now)
	if err != nil {
		return nil, err
	}
	quota := []object{}
	for rows.Next() {
		var alias string
		var confirmed, uncertain, reserved int64
		if err = rows.Scan(&alias, &confirmed, &uncertain, &reserved); err != nil {
			rows.Close()
			return nil, err
		}
		available := quotaLimit - confirmed - uncertain - reserved
		if available < 0 {
			available = 0
		}
		quota = append(quota, object{"accountAlias": alias, "confirmedMs": confirmed, "uncertainMs": uncertain, "reservedMs": reserved, "availableMs": available})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	state["quota"] = quota
	rows, err = q.tx.Query(q.ctx(), `SELECT s.id::text,s.party_id::text,a.display_name,s.content_id,s.content_revision,s.billing_class,s.started_at,s.ended_at,COALESCE((SELECT sum(EXTRACT(epoch FROM(u.end_at-u.start_at))*1000)::bigint FROM usage_intervals u WHERE u.playback_session_id=s.id AND u.certainty='CONFIRMED'),0),COALESCE((SELECT sum(charged_ms)::bigint FROM usage_intervals u WHERE u.playback_session_id=s.id),0) FROM playback_sessions s JOIN accounts a ON a.id=s.account_id ORDER BY s.started_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	sessions := []object{}
	for rows.Next() {
		var id, party, alias, content, billing string
		var revision, measured, charged int64
		var start time.Time
		var end *time.Time
		if err = rows.Scan(&id, &party, &alias, &content, &revision, &billing, &start, &end, &measured, &charged); err != nil {
			rows.Close()
			return nil, err
		}
		sessions = append(sessions, object{"playbackSessionId": id, "partyId": party, "accountAlias": alias, "contentId": content, "contentRevision": revision, "billingClass": billing, "startedAt": start, "endedAt": end, "measuredMs": measured, "chargedMs": charged})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	state["playbackSessions"] = sessions
	rows, err = q.tx.Query(q.ctx(), `SELECT event_id::text,kind,occurred_at,delivered_at,attempts FROM outbox_events ORDER BY occurred_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	events := []object{}
	for rows.Next() {
		var id, kind string
		var occurred time.Time
		var delivered *time.Time
		var attempts int
		if err = rows.Scan(&id, &kind, &occurred, &delivered, &attempts); err != nil {
			rows.Close()
			return nil, err
		}
		events = append(events, object{"eventId": id, "kind": kind, "occurredAt": occurred, "deliveredAt": delivered, "attempts": attempts})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	state["events"] = events
	faults, err := s.readFaults(q, "")
	if err != nil {
		return nil, err
	}
	state["faults"] = faults
	var pending, failed int64
	var lag float64
	if err = q.tx.QueryRow(q.ctx(), `SELECT count(*),COALESCE(EXTRACT(epoch FROM($1::timestamptz-min(occurred_at))),0) FROM outbox_events WHERE delivered_at IS NULL AND expires_at>$1`, q.now).Scan(&pending, &lag); err != nil {
		return nil, err
	}
	if err = q.tx.QueryRow(q.ctx(), `SELECT count(*) FROM outbox_failures`).Scan(&failed); err != nil {
		return nil, err
	}
	state["outbox"] = object{"pending": pending, "oldestLagSeconds": lag, "failed": failed}
	state["health"] = object{"postgres": true, "otherDependencies": "inspect worker readiness and operations dashboard"}
	return state, nil
}

func (s *Server) advanceClock(q *request) (any, error) {
	if err := s.operator(q); err != nil {
		return nil, err
	}
	var v struct {
		Milliseconds int64  `json:"milliseconds"`
		Reason       string `json:"reason"`
	}
	if err := decode(q, &v); err != nil {
		return nil, err
	}
	if v.Milliseconds <= 0 || v.Milliseconds > 90*24*3600000 || len(v.Reason) < 1 || len(v.Reason) > 200 {
		return nil, fail(400, "INVALID_INPUT")
	}
	for _, query := range []string{`UPDATE playback_states SET state='PAUSED',reason='DEMO_CLOCK_ADVANCE',authority_valid_until=$1,sequence=sequence+1,authority_version=authority_version+1`, `UPDATE authority_windows SET end_at=LEAST(end_at,$1) WHERE end_at>$1`, `UPDATE playback_sessions SET ended_at=GREATEST(started_at,$1) WHERE ended_at IS NULL`, `UPDATE device_leases SET valid_until=LEAST(valid_until,$1),epoch=epoch+1,connection_generation=connection_generation+1`} {
		if err := q.exec(query, q.now); err != nil {
			return nil, err
		}
	}
	if err := q.exec(`UPDATE demo_clock SET offset_ms=offset_ms+$1,demo_run_id=gen_random_uuid() WHERE id`, v.Milliseconds); err != nil {
		return nil, err
	}
	var now time.Time
	var run string
	err := q.tx.QueryRow(q.ctx(), `SELECT app_now(),demo_run_id::text FROM demo_clock WHERE id`).Scan(&now, &run)
	return object{"serverTime": now, "demoRunId": run, "invalidatedAuthority": true}, err
}
func fixtureID(alias string) string {
	sum := sha1.Sum([]byte("watch-party-demo-v1:" + alias))
	b := sum[:16]
	b[6] = (b[6] & 15) | 80
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

var fixtureEmails = map[string]string{"hostA": "host.a@example.test", "hostB": "host.b@example.test", "guestA": "guest.a@example.test", "guestB": "guest.b@example.test", "nearLimit": "near.limit@example.test", "exhausted": "exhausted@example.test", "outsider": "outsider@example.test", "pending": "pending@example.test", "premiumGuest": "premium.guest@example.test"}

func init() {
	for i := 1; i <= 99; i++ {
		alias := fmt.Sprintf("full%03d", i)
		fixtureEmails[alias] = alias + "@example.test"
	}
}

var scenarioNames = map[string]bool{"clean-start": true, "welcome": true, "concurrent": true, "near-quota": true, "exhausted": true, "capacity": true, "unused": true, "used": true, "expiry": true, "rolling": true, "live": true, "steady-authority": true, "lost-buffer-pause": true, "premium-metrics": true, "title-switch-late": true}

func (s *Server) seedDemo(q *request) (any, error) {
	if err := s.operator(q); err != nil {
		return nil, err
	}
	var v struct {
		Name    string `json:"name"`
		Confirm bool   `json:"confirmReset"`
	}
	if err := decode(q, &v); err != nil {
		return nil, err
	}
	if !scenarioNames[v.Name] || !v.Confirm {
		return nil, fail(400, "INVALID_INPUT")
	}
	var database string
	if err := q.tx.QueryRow(q.ctx(), `SELECT current_database()`).Scan(&database); err != nil {
		return nil, err
	}
	if database != "watch_party_demo" && database != "watch_party_test" && database != "watchparty_demo" && database != "watchparty_test" {
		return nil, fail(403, "DEMO_DATABASE_REQUIRED")
	}
	if err := q.exec(`SELECT pg_advisory_xact_lock(736924102)`); err != nil {
		return nil, err
	}
	if err := q.exec(`TRUNCATE notification_failures,demo_faults,room_events,consumer_receipts,analytics_events,outbox_failures,outbox_events,notification_deliveries,chat_messages,usage_intervals,quota_reservations,authority_windows,playback_sessions,device_leases,memberships,invitations,playback_states,parties,creator_guards,idempotency_keys,demo_purchases,quota_accounts,auth_sessions,auth_challenges,email_identities,accounts RESTART IDENTITY CASCADE`); err != nil {
		return nil, err
	}
	if err := q.exec(`UPDATE demo_clock SET offset_ms=(EXTRACT(epoch FROM ('2026-12-07T12:00:00Z'::timestamptz-clock_timestamp()))*1000)::bigint,demo_run_id=gen_random_uuid() WHERE id`); err != nil {
		return nil, err
	}
	if err := q.tx.QueryRow(q.ctx(), `SELECT app_now()`).Scan(&q.now); err != nil {
		return nil, err
	}
	if err := q.exec(`UPDATE demo_state SET scenario=$1,started_at=clock_timestamp(),generation=gen_random_uuid() WHERE id`, v.Name); err != nil {
		return nil, err
	}
	for alias, email := range fixtureEmails {
		if strings.HasPrefix(alias, "full") && v.Name != "capacity" {
			continue
		}
		var until *time.Time
		if alias == "hostA" || alias == "hostB" || alias == "premiumGuest" {
			t := q.now.Add(90 * 24 * time.Hour)
			until = &t
		}
		id := fixtureID(alias)
		if err := q.exec(`INSERT INTO accounts(id,display_name,premium_until,created_at) VALUES($1,$2,$3,$4)`, id, alias, until, q.now); err != nil {
			return nil, err
		}
		cipher, err := db.EncryptNotification([]byte(email), s.cfg.Secret)
		if err != nil {
			return nil, err
		}
		var verified *time.Time
		if alias != "pending" {
			verified = &q.now
		}
		if err = q.exec(`INSERT INTO email_identities(account_id,email_key,email_ciphertext,verified_at) VALUES($1,$2,$3,$4)`, id, s.hash("email", email), cipher, verified); err != nil {
			return nil, err
		}
	}
	result := object{"sandbox": true, "scenario": v.Name, "serverTime": q.now, "message": "Synthetic identities seeded; Mailpit verification remains available."}
	var run string
	if err := q.tx.QueryRow(q.ctx(), `SELECT demo_run_id::text FROM demo_clock WHERE id`).Scan(&run); err != nil {
		return nil, err
	}
	result["demoRunId"] = run
	if v.Name == "clean-start" {
		return result, nil
	}
	guests := []string{"guestA", "guestB", "pending", "premiumGuest"}
	if v.Name == "premium-metrics" {
		guests = []string{"premiumGuest"}
	}
	if v.Name == "exhausted" {
		guests = []string{"exhausted", "guestA"}
	}
	if v.Name == "capacity" {
		guests = nil
		for i := 1; i <= 99; i++ {
			guests = append(guests, fmt.Sprintf("full%03d", i))
		}
	}
	created := q.now
	used := false
	content := "sample-vod-1"
	if v.Name == "expiry" {
		created = q.now.Add(-24*time.Hour + 10*time.Second)
	}
	if v.Name == "used" {
		created = q.now.Add(-7*24*time.Hour + time.Minute)
		used = true
	}
	if v.Name == "live" {
		content = "sample-live-1"
	}
	party, err := s.seedParty(q, v.Name+":A", "hostA", guests, created, used, content)
	if err != nil {
		return nil, err
	}
	result["partyId"] = party
	if v.Name == "concurrent" || v.Name == "near-quota" {
		second, err := s.seedParty(q, v.Name+":B", "hostB", []string{"guestA"}, q.now, false, "sample-vod-2")
		if err != nil {
			return nil, err
		}
		result["secondPartyId"] = second
	}
	if v.Name == "near-quota" {
		if err = s.seedQuotaUsage(q, "guestA", q.now.Add(-48*time.Hour), q.now.Add(-48*time.Hour).Add(time.Duration(quotaLimit-10000)*time.Millisecond)); err != nil {
			return nil, err
		}
	}
	if v.Name == "exhausted" {
		if err = s.seedQuotaUsage(q, "exhausted", q.now.Add(-48*time.Hour), q.now.Add(-24*time.Hour)); err != nil {
			return nil, err
		}
	}
	if v.Name == "rolling" {
		if err = s.seedQuotaUsage(q, "guestA", q.now.Add(-30*24*time.Hour-time.Minute), q.now.Add(-30*24*time.Hour+time.Minute)); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *Server) seedParty(q *request, label, host string, guests []string, created time.Time, used bool, content string) (string, error) {
	id := fixtureID("party:" + label)
	expires := created.Add(24 * time.Hour)
	status := "ACTIVE_UNUSED"
	var usedAt, ended *time.Time
	if used {
		status = "ACTIVE_USED"
		t := created.Add(time.Minute)
		usedAt = &t
	}
	if !expires.After(q.now) {
		status = "ENDED"
		ended = &expires
	}
	if err := q.exec(`INSERT INTO parties(id,creator_id,created_at,expires_at,status,used_at,ended_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, fixtureID(host), created, expires, status, usedAt, ended); err != nil {
		return "", err
	}
	if err := q.exec(`INSERT INTO creator_guards(account_id,party_id,created_at,blocked_until) VALUES($1,$2,$3,$4)`, fixtureID(host), id, created, created.Add(7*24*time.Hour)); err != nil {
		return "", err
	}
	if err := q.exec(`INSERT INTO memberships(party_id,account_id,role,admitted_at) VALUES($1,$2,'HOST',$3)`, id, fixtureID(host), created); err != nil {
		return "", err
	}
	if err := q.exec(`INSERT INTO playback_states(party_id,content_id,anchored_at,authority_valid_until,reason) VALUES($1,$2,$3,$3,'FIXTURE_PAUSED')`, id, content, q.now); err != nil {
		return "", err
	}
	for _, alias := range guests {
		email := fixtureEmails[alias]
		cipher, err := db.EncryptNotification([]byte(email), s.cfg.Secret)
		if err != nil {
			return "", err
		}
		invite := fixtureID("invite:" + label + ":" + alias)
		token := randomToken(32)
		var claimed *string
		if alias != "pending" {
			value := fixtureID(alias)
			claimed = &value
		}
		if err = q.exec(`INSERT INTO invitations(id,party_id,email_key,email_ciphertext,token_hash,claimed_account_id,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, invite, id, s.hash("email", email), cipher, s.hash("invite", token), claimed, expires); err != nil {
			return "", err
		}
		if claimed != nil {
			if err = q.exec(`INSERT INTO memberships(party_id,account_id,role) VALUES($1,$2,'GUEST')`, id, *claimed); err != nil {
				return "", err
			}
		}
		if expires.After(q.now) {
			if err = s.notify(q, "INVITATION", email, "Watch Party invitation", "Synthetic invitation: "+s.cfg.Origin+"/invite/"+token, invite, "", 1, expires); err != nil {
				return "", err
			}
		}
	}
	return id, nil
}

// Build valid historical 5s reservations and matching intervals; never invent an aggregate quota credit.
func (s *Server) seedQuotaUsage(q *request, alias string, start, end time.Time) error {
	if !end.After(start) {
		return nil
	}
	account := fixtureID(alias)
	host := fixtureID("ledger-host:" + alias)
	party := fixtureID("ledger-party:" + alias)
	session := fixtureID("ledger-session:" + alias)
	if err := q.exec(`INSERT INTO accounts(id,display_name,premium_until,created_at) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, host, "ledger-"+alias, q.now.Add(90*24*time.Hour), start); err != nil {
		return err
	}
	if err := q.exec(`INSERT INTO parties(id,creator_id,created_at,expires_at,status,used_at,ended_at) VALUES($1,$2,$3,$4,'EXPIRED',$3,$4) ON CONFLICT(id) DO UPDATE SET created_at=$3,expires_at=$4,used_at=$3,ended_at=$4`, party, host, start, start.Add(24*time.Hour)); err != nil {
		return err
	}
	if err := q.exec(`INSERT INTO playback_sessions(id,party_id,account_id,device_session_id,device_epoch,connection_generation,host_epoch,content_id,content_revision,billing_class,entitlement_version,started_at,ended_at) VALUES($1,$2,$3,'fixture-ledger',1,1,1,'sample-vod-1',1,'SPONSORED',1,$4,$5)`, session, party, account, start, end); err != nil {
		return err
	}
	duration := end.Sub(start).Milliseconds()
	if err := q.exec(`INSERT INTO quota_reservations(playback_session_id,content_id,content_revision,account_id,party_id,device_session_id,device_epoch,connection_generation,host_epoch,entitlement_version,request_id,reserved_ms,settled_ms,issued_at,not_before,valid_until,status) SELECT $1,'sample-vod-1',1,$2,$3,'fixture-ledger',1,1,1,1,'fixture-'||n,least(5000,$6::bigint-n*5000),least(5000,$6::bigint-n*5000),$4::timestamptz+make_interval(secs=>n*5),$4::timestamptz+make_interval(secs=>n*5),least($5::timestamptz,$4::timestamptz+make_interval(secs=>(n+1)*5)),'SETTLED' FROM generate_series(0,($6::bigint-1)/5000) n`, session, account, party, start, end, duration); err != nil {
		return err
	}
	return q.exec(`INSERT INTO usage_intervals(playback_session_id,reservation_id,ordinal,account_id,start_at,end_at,charged_ms,certainty,received_at,request_hash) SELECT playback_session_id,id,substring(request_id FROM 9)::bigint,account_id,not_before,valid_until,reserved_ms,'CONFIRMED',$2,'fixture-'||id::text FROM quota_reservations WHERE playback_session_id=$1`, session, q.now)
}

var allowedFaults = map[string]bool{"host.transport.drop": true, "host.pause.drop": true, "authority.delivery.reorder": true, "measurement.delivery.delay": true, "playback.delivery.delay": true, "playback.delivery.reorder": true, "quota.renewal.fail": true, "quota.ack.drop": true, "outbox.pause": true, "retention.pause": true, "media.unavailable": true, "live.discontinuity": true}

func (s *Server) operatorFault(q *request) (any, error) {
	if err := s.operator(q); err != nil {
		return nil, err
	}
	var v struct {
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
		Party   string `json:"partyId,omitempty"`
		Latency int    `json:"latencyMs,omitempty"`
	}
	if err := decode(q, &v); err != nil {
		return nil, err
	}
	if !allowedFaults[v.Name] || v.Latency < 0 || v.Latency > 10000 {
		return nil, fail(400, "INVALID_INPUT")
	}
	if v.Party != "" {
		if _, err := uuid.Parse(v.Party); err != nil {
			return nil, fail(400, "INVALID_INPUT")
		}
	}
	if v.Name == "live.discontinuity" && v.Enabled {
		if v.Party == "" {
			return nil, fail(400, "INVALID_INPUT")
		}
		if _, err := s.lockParty(q, v.Party); err != nil {
			return nil, err
		}
		if err := s.pauseAt(q, v.Party, q.now, "DEMO_TIMELINE_DISCONTINUITY", true); err != nil {
			return nil, err
		}
		if err := s.closeSegments(q, v.Party, ""); err != nil {
			return nil, err
		}
		if err := q.exec(`UPDATE playback_states SET content_revision=content_revision+1,sequence=sequence+1,authority_version=authority_version+1,host_readiness='LOADING',host_requested_state='PAUSED',live_generation='' WHERE party_id=$1`, v.Party); err != nil {
			return nil, err
		}
	}
	if err := q.exec(`INSERT INTO demo_faults(name,enabled,party_id,latency_ms,updated_at) VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5) ON CONFLICT(name) DO UPDATE SET enabled=EXCLUDED.enabled,party_id=EXCLUDED.party_id,latency_ms=EXCLUDED.latency_ms,updated_at=EXCLUDED.updated_at`, v.Name, v.Enabled, v.Party, v.Latency, q.now); err != nil {
		return nil, err
	}
	return object{"name": v.Name, "enabled": v.Enabled, "partyId": v.Party, "latencyMs": v.Latency, "sandbox": true}, nil
}
func (s *Server) readFaults(q *request, party string) ([]object, error) {
	rows, err := q.tx.Query(q.ctx(), `SELECT name,enabled,party_id::text,latency_ms FROM demo_faults WHERE enabled AND ($1='' OR party_id IS NULL OR party_id::text=$1) ORDER BY name`, party)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	faults := []object{}
	for rows.Next() {
		var name string
		var enabled bool
		var party *string
		var latency int
		if err = rows.Scan(&name, &enabled, &party, &latency); err != nil {
			return nil, err
		}
		faults = append(faults, object{"name": name, "enabled": enabled, "partyId": party, "latencyMs": latency})
	}
	return faults, rows.Err()
}
func (s *Server) internalFaults(q *request) (any, error) {
	if !s.cfg.Demo || s.cfg.OperatorKey == "" || subtle.ConstantTimeCompare([]byte(q.r.Header.Get("X-Demo-Operator-Key")), []byte(s.cfg.OperatorKey)) != 1 {
		return nil, fail(404, "NOT_FOUND")
	}
	faults, err := s.readFaults(q, q.r.URL.Query().Get("partyId"))
	return object{"faults": faults}, err
}
func (s *Server) operatorEntitlement(q *request) (any, error) {
	if err := s.operator(q); err != nil {
		return nil, err
	}
	var v struct {
		Alias   string `json:"accountAlias"`
		Email   string `json:"email"`
		Premium bool   `json:"premium"`
	}
	if err := decode(q, &v); err != nil {
		return nil, err
	}

	var id, email string
	switch {
	case v.Alias != "" && v.Email == "":
		var ok bool
		email, ok = fixtureEmails[v.Alias]
		if !ok || v.Alias == "pending" {
			return nil, fail(400, "INVALID_INPUT")
		}
		id = fixtureID(v.Alias)
	case v.Email != "" && v.Alias == "":
		var err error
		email, err = canonicalEmail(v.Email)
		if err != nil {
			return nil, err
		}
		err = q.tx.QueryRow(q.ctx(), `SELECT account_id::text FROM email_identities WHERE email_key=$1 AND verified_at IS NOT NULL`, s.hash("email", email)).Scan(&id)
		if err == pgx.ErrNoRows {
			return nil, fail(404, "ACCOUNT_NOT_FOUND")
		}
		if err != nil {
			return nil, err
		}
	default:
		return nil, fail(400, "INVALID_INPUT")
	}
	q.account.ID = id
	if err := s.lockQuota(q); err != nil {
		return nil, err
	}
	var old *time.Time
	var version int64
	if err := q.tx.QueryRow(q.ctx(), `SELECT premium_until,entitlement_version FROM accounts WHERE id=$1 FOR UPDATE`, id).Scan(&old, &version); err != nil {
		return nil, err
	}
	current := old != nil && old.After(q.now)
	if current == v.Premium {
		return object{"accountAlias": v.Alias, "email": email, "premium": current, "entitlementVersion": version, "sandbox": true}, nil
	}
	if err := q.exec(`UPDATE playback_sessions SET ended_at=greatest(started_at,$2) WHERE account_id=$1 AND ended_at IS NULL`, id, q.now); err != nil {
		return nil, err
	}
	var until *time.Time
	if v.Premium {
		value := q.now.Add(90 * 24 * time.Hour)
		until = &value
	}
	if err := q.exec(`UPDATE accounts SET premium_until=$2,entitlement_version=entitlement_version+1 WHERE id=$1`, id, until); err != nil {
		return nil, err
	}
	if !v.Premium {
		if err := q.exec(`UPDATE playback_states SET state='PAUSED',host_requested_state='PAUSED',authority_valid_until=$2,authority_version=authority_version+1,sequence=sequence+1,reason='ENTITLEMENT_CHANGED' WHERE party_id IN(SELECT id FROM parties WHERE creator_id=$1)`, id, q.now); err != nil {
			return nil, err
		}
		if err := q.exec(`UPDATE authority_windows SET end_at=least(end_at,$2) WHERE party_id IN(SELECT id FROM parties WHERE creator_id=$1) AND end_at>$2`, id, q.now); err != nil {
			return nil, err
		}
	}
	if err := s.outbox(q, "entitlement.changed", id, object{"accountId": id, "simulated": true, "premium": v.Premium, "entitlementVersion": version + 1}); err != nil {
		return nil, err
	}
	return object{"accountAlias": v.Alias, "email": email, "premium": v.Premium, "entitlementVersion": version + 1, "sandbox": true}, nil
}
func (s *Server) operatorQuotaFixture(q *request) (any, error) {
	if err := s.operator(q); err != nil {
		return nil, err
	}
	var v struct {
		Alias     string `json:"accountAlias"`
		Remaining int64  `json:"remainingMs"`
		Confirm   bool   `json:"confirmPaused"`
	}
	if err := decode(q, &v); err != nil {
		return nil, err
	}
	if _, ok := fixtureEmails[v.Alias]; !ok || !v.Confirm || v.Remaining < 0 || v.Remaining > quotaLimit || v.Alias == "pending" {
		return nil, fail(400, "INVALID_INPUT")
	}
	id := fixtureID(v.Alias)
	q.account.ID = id
	if err := s.lockQuota(q); err != nil {
		return nil, err
	}
	var active bool
	if err := q.tx.QueryRow(q.ctx(), `SELECT EXISTS(SELECT 1 FROM memberships m JOIN playback_states p ON p.party_id=m.party_id WHERE m.account_id=$1 AND p.state='PLAYING') OR EXISTS(SELECT 1 FROM quota_reservations WHERE account_id=$1 AND status IN('ISSUED','PARTIALLY_SETTLED') AND valid_until>$2)`, id, q.now).Scan(&active); err != nil {
		return nil, err
	}
	if active {
		return nil, fail(409, "DEMO_PLAYBACK_MUST_BE_PAUSED")
	}
	for _, query := range []string{`DELETE FROM usage_intervals WHERE account_id=$1 AND playback_session_id IN(SELECT id FROM playback_sessions WHERE account_id=$1 AND billing_class='SPONSORED')`, `DELETE FROM quota_reservations WHERE account_id=$1`, `DELETE FROM playback_sessions WHERE account_id=$1 AND billing_class='SPONSORED'`} {
		if err := q.exec(query, id); err != nil {
			return nil, err
		}
	}
	used := quotaLimit - v.Remaining
	if used > 0 {
		start := q.now.Add(-48 * time.Hour)
		if err := s.seedQuotaUsage(q, v.Alias, start, start.Add(time.Duration(used)*time.Millisecond)); err != nil {
			return nil, err
		}
	}
	result, err := s.quota(q)
	if err != nil {
		return nil, err
	}
	result["sandbox"], result["accountAlias"] = true, v.Alias
	return result, nil
}
func (s *Server) operatorRunWorker(q *request) (any, error) {
	if err := s.operator(q); err != nil {
		return nil, err
	}
	var v struct {
		Worker string `json:"worker"`
	}
	if err := decode(q, &v); err != nil {
		return nil, err
	}
	if v.Worker != "outbox" && v.Worker != "expiry" && v.Worker != "retention" {
		return nil, fail(400, "INVALID_INPUT")
	}
	base := os.Getenv("WORKER_CONTROL_URL")
	if base == "" {
		base = "http://worker:9092/run"
	}
	body, _ := json.Marshal(v)
	r, err := http.NewRequestWithContext(q.ctx(), "POST", base, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("X-Demo-Operator-Key", s.cfg.OperatorKey)
	r.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(r)
	if err != nil {
		return nil, fail(503, "WORKER_UNAVAILABLE")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fail(503, "WORKER_UNAVAILABLE")
	}
	var result object
	if err = json.NewDecoder(io.LimitReader(response.Body, 16384)).Decode(&result); err != nil {
		return nil, fail(503, "WORKER_UNAVAILABLE")
	}
	return result, nil
}
func (s *Server) operatorSession(q *request) (any, error) {
	if e := s.operator(q); e != nil {
		return nil, e
	}
	var v struct {
		Alias string `json:"accountAlias"`
		Role  string `json:"role,omitempty"`
	}
	if e := decode(q, &v); e != nil {
		return nil, e
	}
	email, ok := fixtureEmails[v.Alias]
	if !ok || v.Alias == "pending" {
		return nil, fail(400, "INVALID_INPUT")
	}
	var a account
	if e := q.tx.QueryRow(q.ctx(), `SELECT id::text,display_name,premium_until,entitlement_version FROM accounts WHERE id=$1`, fixtureID(v.Alias)).Scan(&a.ID, &a.Name, &a.PremiumUntil, &a.Version); e != nil {
		return nil, e
	}
	a.Email = email
	q.account = a
	token := randomToken(32)
	if e := q.exec(`INSERT INTO auth_sessions(account_id,token_hash,expires_at) VALUES($1,$2,$3)`, a.ID, s.hash("session", token), q.now.Add(24*time.Hour)); e != nil {
		return nil, e
	}
	return object{"account": s.accountView(q), "sandbox": true, "emailBypass": true, "_cookie": &http.Cookie{Name: "wp_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 86400, Secure: strings.HasPrefix(s.cfg.Origin, "https://")}}, nil
}
