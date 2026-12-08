package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/adithya/watchparty/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

type coreFixture struct {
	t           *testing.T
	pool        *pgxpool.Pool
	server      *Server
	party       string
	host, guest lease
	snapshot    object
}

func newCoreFixture(t *testing.T) *coreFixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required for real transactional tests")
	}
	ctx := context.Background()
	base, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	schema := "test_core_" + fmt.Sprint(time.Now().UnixNano())
	if _, e = base.Exec(ctx, `CREATE SCHEMA `+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { pool.Close(); base.Exec(ctx, `DROP SCHEMA `+schema+` CASCADE`); base.Close() })
	if e = db.Migrate(ctx, pool); e != nil {
		t.Fatal(e)
	}
	f := &coreFixture{t: t, pool: pool, server: New(pool, Config{Secret: "test-secret", Origin: "http://localhost:8080", Demo: true, OperatorKey: "test-key"})}
	f.call("", "POST", "/api/v1/demo/operator/scenario", object{"name": "clean-start", "confirmReset": true}, "", 200)
	for _, alias := range []string{"hostA", "guestA"} {
		if _, e = pool.Exec(ctx, `INSERT INTO auth_sessions(account_id,token_hash,expires_at) VALUES($1,$2,app_now()+interval '24 hours')`, fixtureID(alias), f.server.hash("session", alias)); e != nil {
			t.Fatal(e)
		}
	}
	created := f.call("hostA", "POST", "/api/v1/parties", object{"inviteeEmails": []string{"guest.a@example.test"}, "initialContentId": "sample-vod-1"}, "create", 201)
	f.party = created["partyId"].(string)
	invites := created["invitations"].([]any)
	url := invites[0].(map[string]any)["url"].(string)
	token := url[len("http://localhost:8080/invite/"):]
	f.call("guestA", "POST", "/api/v1/invitations/redeem", object{"token": token}, "redeem", 200)
	host := f.call("hostA", "POST", "/api/v1/parties/"+f.party+"/admissions", object{"deviceSessionId": "host-device-0001"}, "admit-host", 200)
	f.host = parseLease(host["deviceLease"])
	f.snapshot = host["snapshot"].(map[string]any)
	guest := f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/admissions", object{"deviceSessionId": "guest-device-001"}, "admit-guest", 200)
	f.guest = parseLease(guest["deviceLease"])
	return f
}
func parseLease(v any) lease { b, _ := json.Marshal(v); var l lease; json.Unmarshal(b, &l); return l }
func (f *coreFixture) call(alias, method, path string, body any, key string, status int) object {
	f.t.Helper()
	result, got := f.request(alias, method, path, body, key)
	if got != status {
		f.t.Fatalf("%s %s got %d want %d: %+v", method, path, got, status, result)
	}
	return result
}
func (f *coreFixture) request(alias, method, path string, body any, key string) (object, int) {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://localhost:8080")
	r.Header.Set("X-Demo-Operator-Key", "test-key")
	if alias != "" {
		r.Header.Set("Cookie", "wp_session="+alias)
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	f.server.Handler().ServeHTTP(w, r)
	var result object
	json.Unmarshal(w.Body.Bytes(), &result)
	return result, w.Code
}
func (f *coreFixture) hostCommand(kind, id string, body any, status int) object {
	return f.call("hostA", "POST", "/internal/command", object{"v": 1, "type": kind, "requestId": id, "partyId": f.party, "deviceSessionId": f.host.Device, "deviceEpoch": f.host.Epoch, "connectionGeneration": f.host.Generation, "payload": body}, "", status)
}
func (f *coreFixture) readyAndPlay() {
	result := f.hostCommand("lease.renew", "ready", object{"expectedEpoch": f.host.Epoch, "hostReport": object{"mediaSequence": 1, "observedSequence": f.snapshot["sequence"], "contentId": "sample-vod-1", "contentRevision": 1, "readiness": "READY", "requestedState": "PLAYING", "positionMs": 0, "programTime": nil}}, 200)
	f.snapshot = result["result"].(map[string]any)["snapshot"].(map[string]any)
	result = f.hostCommand("playback.command", "play", object{"hostEpoch": f.snapshot["hostEpoch"], "contentRevision": 1, "action": "PLAY", "mediaSequence": 1}, 200)
	f.snapshot = result["result"].(map[string]any)["snapshot"].(map[string]any)
}
func (f *coreFixture) openGuest(key string) object {
	return f.call("guestA", "POST", "/api/v1/playback-sessions", object{"partyId": f.party, "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1}, key, 200)
}
func TestPostgresReadinessRenewalAndDeviceFence(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seq := f.snapshot["sequence"]
	report := object{"mediaSequence": 2, "observedSequence": seq, "contentId": "sample-vod-1", "contentRevision": 1, "readiness": "BUFFERING", "requestedState": "PLAYING", "positionMs": 0, "programTime": nil}
	paused := f.hostCommand("lease.renew", "buffer", object{"expectedEpoch": f.host.Epoch, "hostReport": report}, 200)
	snap := paused["result"].(map[string]any)["snapshot"].(map[string]any)
	if snap["state"] != "PAUSED" {
		t.Fatal("buffering renewal did not pause")
	}
	if len(paused["events"].([]any)) != 1 {
		t.Fatal("renewal authority snapshot not broadcast")
	}
	replay := f.hostCommand("lease.renew", "buffer", object{"expectedEpoch": f.host.Epoch, "hostReport": report}, 200)
	if replay["result"].(map[string]any)["snapshot"].(map[string]any)["authorityVersion"] != snap["authorityVersion"] {
		t.Fatal("retry extended authority twice")
	}
	report["mediaSequence"] = 3
	report["observedSequence"] = snap["sequence"]
	report["readiness"] = "READY"
	ready := f.hostCommand("lease.renew", "recover", object{"expectedEpoch": f.host.Epoch, "hostReport": report}, 200)
	if ready["result"].(map[string]any)["snapshot"].(map[string]any)["state"] != "PAUSED" {
		t.Fatal("READY auto-resumed")
	}
	f.call("hostA", "POST", "/api/v1/parties/"+f.party+"/device/transfer", object{"deviceSessionId": "host-device-0002", "expectedEpoch": f.host.Epoch}, "transfer", 200)
	f.hostCommand("playback.command", "stale", object{"hostEpoch": 1, "contentRevision": 1, "action": "PLAY", "mediaSequence": 3}, 403)
}
func TestPostgresConcurrentSessionOpenReturnsOneSegment(t *testing.T) {
	f := newCoreFixture(t)
	var wg sync.WaitGroup
	ids := make(chan string, 20)
	statuses := make(chan int, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			v, status := f.request("guestA", "POST", "/api/v1/playback-sessions", object{"partyId": f.party, "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1}, fmt.Sprint("session-", n))
			statuses <- status
			if id, ok := v["id"].(string); ok {
				ids <- id
			}
		}(i)
	}
	wg.Wait()
	close(ids)
	close(statuses)
	var first string
	for id := range ids {
		if first == "" {
			first = id
		}
		if id != first {
			t.Fatal("multiple open segments")
		}
	}
	for status := range statuses {
		if status != 200 {
			t.Fatalf("concurrent open failed status %d", status)
		}
	}
	var count int
	if e := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM playback_sessions WHERE party_id=$1 AND account_id=$2 AND ended_at IS NULL`, f.party, fixtureID("guestA")).Scan(&count); e != nil || count != 1 {
		t.Fatalf("open segments %d %v", count, e)
	}
}
func TestPostgresQuotaReservationAndCrossAdapterDedupe(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("open")
	id := seg["id"].(string)
	permit := f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/permits", object{"requestId": "permit-1", "playbackSessionId": id, "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1, "requestedMs": 1000}, "", 200)
	start, _ := time.Parse(time.RFC3339Nano, permit["notBefore"].(string))
	end := start.Add(10 * time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	body := object{"requestId": "interval-1", "ordinal": 0, "authorityVersion": f.snapshot["authorityVersion"], "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "intervals": []object{{"startAt": start, "endAt": end, "reservationId": permit["reservationId"]}}, "final": false}
	f.call("guestA", "POST", "/api/v1/playback-sessions/"+id+"/intervals", body, "", 200)
	body["playbackSessionId"] = id
	f.call("guestA", "POST", "/api/v1/permits/"+permit["reservationId"].(string)+"/settle", body, "", 200)
	var count int
	var charged int64
	if e := f.pool.QueryRow(context.Background(), `SELECT count(*),COALESCE(sum(charged_ms),0)::bigint FROM usage_intervals WHERE playback_session_id=$1`, id).Scan(&count, &charged); e != nil || count != 1 || charged != 10 {
		t.Fatalf("dedupe rows=%d charged=%d err=%v", count, charged, e)
	}
	body["intervals"] = []object{{"startAt": start, "endAt": end.Add(time.Millisecond), "reservationId": permit["reservationId"]}}
	f.call("guestA", "POST", "/api/v1/playback-sessions/"+id+"/intervals", body, "", 409)
}

func TestPostgresDelayedReportKeepsOriginalTitleAndConstraints(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("open-old")
	id := seg["id"].(string)
	permit := f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/permits", object{"requestId": "old-title-permit", "playbackSessionId": id, "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1, "requestedMs": 1000}, "", 200)
	start, _ := time.Parse(time.RFC3339Nano, permit["notBefore"].(string))
	end := start.Add(10 * time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	authority := f.snapshot["authorityVersion"]
	f.hostCommand("playback.command", "switch", object{"hostEpoch": f.snapshot["hostEpoch"], "contentRevision": 1, "action": "CHANGE_CONTENT", "contentId": "sample-vod-2"}, 200)
	body := object{"requestId": "late-old-title", "ordinal": 0, "authorityVersion": authority, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "intervals": []object{{"startAt": start, "endAt": end, "reservationId": permit["reservationId"]}}, "final": true}
	f.call("guestA", "POST", "/api/v1/playback-sessions/"+id+"/intervals", body, "", 200)
	var title string
	var duration int64
	if e := f.pool.QueryRow(context.Background(), `SELECT s.content_id,sum(u.charged_ms)::bigint FROM usage_intervals u JOIN playback_sessions s ON s.id=u.playback_session_id WHERE s.id=$1 GROUP BY s.content_id`, id).Scan(&title, &duration); e != nil || title != "sample-vod-1" || duration != 10 {
		t.Fatalf("late attribution %q %d %v", title, duration, e)
	}
	if _, e := f.pool.Exec(context.Background(), `UPDATE playback_sessions SET content_id='sample-vod-2' WHERE id=$1`, id); e == nil {
		t.Fatal("database allowed mutable content identity")
	}
	if _, e := f.pool.Exec(context.Background(), `UPDATE quota_reservations SET content_id='sample-vod-2' WHERE id=$1`, permit["reservationId"]); e == nil {
		t.Fatal("database allowed mutable reservation identity")
	}
}
func TestPostgresPremiumCannotDebitAndNoOverlappingSegments(t *testing.T) {
	f := newCoreFixture(t)
	host := f.call("hostA", "POST", "/api/v1/playback-sessions", object{"partyId": f.party, "deviceSessionId": f.host.Device, "deviceEpoch": f.host.Epoch, "connectionGeneration": f.host.Generation, "contentRevision": 1}, "host-open", 200)
	id := host["id"].(string)
	if _, e := f.pool.Exec(context.Background(), `INSERT INTO usage_intervals(playback_session_id,ordinal,account_id,start_at,end_at,charged_ms,certainty,request_hash) SELECT id,0,account_id,started_at,started_at+interval '1 millisecond',1,'CONFIRMED','invalid' FROM playback_sessions WHERE id=$1`, id); e == nil {
		t.Fatal("database allowed premium quota debit")
	}
	if _, e := f.pool.Exec(context.Background(), `INSERT INTO playback_sessions(party_id,account_id,device_session_id,device_epoch,connection_generation,host_epoch,content_id,content_revision,billing_class,entitlement_version,started_at,ended_at) SELECT party_id,account_id,device_session_id,device_epoch,connection_generation,host_epoch,content_id,content_revision,billing_class,entitlement_version,started_at,started_at+interval '1 second' FROM playback_sessions WHERE id=$1`, id); e == nil {
		t.Fatal("database allowed overlapping historical segment")
	}
}
func TestPostgresConcurrentReservationsNeverOverspend(t *testing.T) {
	f := newCoreFixture(t)
	ctx := context.Background()
	var now time.Time
	if e := f.pool.QueryRow(ctx, `SELECT app_now()`).Scan(&now); e != nil {
		t.Fatal(e)
	}
	historical := fixtureID("quota-history")
	if _, e := f.pool.Exec(ctx, `INSERT INTO playback_sessions(id,party_id,account_id,device_session_id,device_epoch,connection_generation,host_epoch,content_id,content_revision,billing_class,entitlement_version,started_at,ended_at) VALUES($1,$2,$3,'historical',1,1,1,'sample-vod-1',1,'SPONSORED',1,$4,$5)`, historical, f.party, fixtureID("guestA"), now.Add(-48*time.Hour), now.Add(-24*time.Hour)); e != nil {
		t.Fatal(e)
	}
	// Real historical five-second reservations and interval rows retain the same database invariants as live usage.
	if _, e := f.pool.Exec(ctx, `INSERT INTO quota_reservations(playback_session_id,content_id,content_revision,account_id,party_id,device_session_id,device_epoch,connection_generation,host_epoch,entitlement_version,request_id,reserved_ms,settled_ms,issued_at,not_before,valid_until,status) SELECT $1,'sample-vod-1',1,$2,$3,'historical',1,1,1,1,'history-'||n,LEAST(5000,86397000-n*5000),LEAST(5000,86397000-n*5000),$4::timestamptz+make_interval(secs=>n*5),$4::timestamptz+make_interval(secs=>n*5),$4::timestamptz+make_interval(secs=>n*5+LEAST(5000,86397000-n*5000)::double precision/1000),'SETTLED' FROM generate_series(0,17279) AS n`, historical, fixtureID("guestA"), f.party, now.Add(-48*time.Hour)); e != nil {
		t.Fatal(e)
	}
	if _, e := f.pool.Exec(ctx, `INSERT INTO usage_intervals(playback_session_id,reservation_id,ordinal,account_id,start_at,end_at,charged_ms,certainty,request_hash) SELECT playback_session_id,id,row_number() OVER(ORDER BY not_before),account_id,not_before,valid_until,reserved_ms,'CONFIRMED',id::text FROM quota_reservations WHERE playback_session_id=$1 ORDER BY not_before`, historical); e != nil {
		t.Fatal(e)
	}
	hostAgain := f.call("hostA", "POST", "/api/v1/parties/"+f.party+"/admissions", object{"deviceSessionId": f.host.Device}, "readmit-after-history", 200)
	f.host = parseLease(hostAgain["deviceLease"])
	f.snapshot = hostAgain["snapshot"].(map[string]any)
	f.readyAndPlay()
	seg := f.openGuest("budget-open")
	var wg sync.WaitGroup
	grants := make(chan int64, 2)
	statuses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			v, status := f.request("guestA", "POST", "/api/v1/parties/"+f.party+"/permits", object{"requestId": fmt.Sprint("race-", n), "playbackSessionId": seg["id"], "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1, "requestedMs": 3000}, "")
			statuses <- status
			if grant, ok := v["reservedMs"].(float64); ok {
				grants <- int64(grant)
			}
		}(i)
	}
	wg.Wait()
	close(grants)
	close(statuses)
	var total int64
	for grant := range grants {
		total += grant
	}
	if total != 3000 {
		t.Fatalf("combined awards %d want3000", total)
	}
	for status := range statuses {
		if status != 200 && status != 403 {
			t.Fatalf("unexpected race status %d", status)
		}
	}
}

func TestPostgresPausedSeekPreviewIsBoundToCanonicalTarget(t *testing.T) {
	f := newCoreFixture(t)
	seek := f.hostCommand("playback.command", "seek-paused", object{"hostEpoch": f.snapshot["hostEpoch"], "contentRevision": 1, "action": "SEEK", "positionMs": 100000}, 200)
	f.snapshot = seek["result"].(map[string]any)["snapshot"].(map[string]any)
	host := f.call("hostA", "POST", "/api/v1/playback-sessions", object{"partyId": f.party, "deviceSessionId": f.host.Device, "deviceEpoch": f.host.Epoch, "connectionGeneration": f.host.Generation, "contentRevision": 1}, "preview-session", 200)
	base := fmt.Sprintf("/internal/media-authorize?partyId=%s&playbackSessionId=%s&deviceSessionId=%s&deviceEpoch=%d&connectionGeneration=%d&bootstrap=true&contentId=sample-vod-1", f.party, host["id"], f.host.Device, f.host.Epoch, f.host.Generation)
	f.call("hostA", "GET", base+"&file=segment-00050.ts&segmentStartMs=100000&segmentEndMs=102000", nil, "", 200)
	f.call("hostA", "GET", base+"&file=segment-00000.ts&segmentStartMs=0&segmentEndMs=2000", nil, "", 423)
	f.call("hostA", "GET", base+"&file=index.m3u8", nil, "", 200)
}
func TestPostgresLiveUsesRealProgramTimeAndFencesRestart(t *testing.T) {
	f := newCoreFixture(t)
	changed := f.hostCommand("playback.command", "choose-live", object{"hostEpoch": f.snapshot["hostEpoch"], "contentRevision": 1, "action": "CHANGE_CONTENT", "contentId": "sample-live-1"}, 200)
	snap := changed["result"].(map[string]any)["snapshot"].(map[string]any)
	program := time.Now().UTC().Add(-10 * time.Second)
	report := object{"mediaSequence": 1, "observedSequence": snap["sequence"], "contentId": "sample-live-1", "contentRevision": 2, "readiness": "READY", "requestedState": "PLAYING", "positionMs": 0, "programTime": program}
	f.hostCommand("lease.renew", "live-ready", object{"expectedEpoch": f.host.Epoch, "hostReport": report}, 200)
	playing := f.hostCommand("playback.command", "live-play", object{"hostEpoch": snap["hostEpoch"], "contentRevision": 2, "action": "PLAY", "mediaSequence": 1}, 200)
	liveSnap := playing["result"].(map[string]any)["snapshot"].(map[string]any)
	if liveSnap["anchorProgramTime"] == nil {
		t.Fatal("live PLAY lacks common program time")
	}
	host := f.call("hostA", "POST", "/api/v1/playback-sessions", object{"partyId": f.party, "deviceSessionId": f.host.Device, "deviceEpoch": f.host.Epoch, "connectionGeneration": f.host.Generation, "contentRevision": 2}, "live-session", 200)
	base := fmt.Sprintf("/internal/media-authorize?partyId=%s&playbackSessionId=%s&deviceSessionId=%s&deviceEpoch=%d&connectionGeneration=%d&file=index.m3u8&contentId=sample-live-1", f.party, host["id"], f.host.Device, f.host.Epoch, f.host.Generation)
	f.call("hostA", "GET", base+"&liveGeneration=source-one", nil, "", 200)
	f.call("hostA", "GET", base+"&liveGeneration=source-two", nil, "", 409)
	var revision int64
	var state string
	var closed bool
	if e := f.pool.QueryRow(context.Background(), `SELECT p.content_revision,p.state,s.ended_at IS NOT NULL FROM playback_states p JOIN playback_sessions s ON s.party_id=p.party_id WHERE s.id=$1`, host["id"]).Scan(&revision, &state, &closed); e != nil || revision != 3 || state != "PAUSED" || !closed {
		t.Fatalf("restart revision=%d state=%s closed=%v err=%v", revision, state, closed, e)
	}
}
func TestPostgresLostReservationUncertaintyAndLateCorrection(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("uncertain-open")
	permit := f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/permits", object{"requestId": "uncertain-permit", "playbackSessionId": seg["id"], "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1, "requestedMs": 100}, "", 200)
	start, _ := time.Parse(time.RFC3339Nano, permit["notBefore"].(string))
	time.Sleep(1200 * time.Millisecond)
	quota := f.call("guestA", "GET", "/api/v1/quota", nil, "", 200)
	if quota["uncertainMs"].(float64) != 100 || quota["reservedMs"].(float64) != 0 {
		t.Fatalf("lost reservation not surfaced separately %+v", quota)
	}
	body := object{"requestId": "late-correction", "ordinal": 0, "authorityVersion": f.snapshot["authorityVersion"], "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "intervals": []object{{"startAt": start.Add(40 * time.Millisecond), "endAt": start.Add(60 * time.Millisecond), "reservationId": permit["reservationId"]}}, "final": false}
	result := f.call("guestA", "POST", "/api/v1/playback-sessions/"+seg["id"].(string)+"/intervals", body, "", 200)
	quota = result["quota"].(map[string]any)
	if quota["confirmedMs"].(float64) != 20 || quota["uncertainMs"].(float64) != 80 {
		t.Fatalf("late correction double counted %+v", quota)
	}
	body["final"] = true
	body["requestId"] = "late-correction-final"
	result = f.call("guestA", "POST", "/api/v1/permits/"+permit["reservationId"].(string)+"/settle", body, "", 200)
	quota = result["quota"].(map[string]any)
	if quota["confirmedMs"].(float64) != 20 || quota["uncertainMs"].(float64) != 0 {
		t.Fatalf("final correction did not release unused %+v", quota)
	}
}

func TestPostgresClosedFuturePermitReleasesEncumbranceAfterDeadline(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("closed-open")
	for i := 0; i < 2; i++ {
		f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/permits", object{"requestId": fmt.Sprint("closing-permit-", i), "playbackSessionId": seg["id"], "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1, "requestedMs": 1000}, "", 200)
	}
	f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/leave", object{"deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch}, "close-before-future", 204)
	if _, e := f.pool.Exec(context.Background(), `UPDATE demo_clock SET offset_ms=offset_ms+4000`); e != nil {
		t.Fatal(e)
	}
	quota := f.call("guestA", "GET", "/api/v1/quota", nil, "", 200)
	if quota["reservedMs"].(float64) != 0 {
		t.Fatalf("closed future permit encumbered forever %+v", quota)
	}
	var invalid int
	if e := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM usage_intervals WHERE playback_session_id=$1 AND end_at<=start_at`, seg["id"]).Scan(&invalid); e != nil || invalid != 0 {
		t.Fatal("zero duration uncertainty inserted", e)
	}
}

func (f *coreFixture) guestPermit(seg object, key string, ms int64) object {
	return f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/permits", object{"requestId": key, "playbackSessionId": seg["id"], "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1, "requestedMs": ms}, "", 200)
}
func (f *coreFixture) intervalBody(permit object, key string, ordinal int64, startOffset, endOffset time.Duration) object {
	start, _ := time.Parse(time.RFC3339Nano, permit["notBefore"].(string))
	return object{"requestId": key, "ordinal": ordinal, "authorityVersion": f.snapshot["authorityVersion"], "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "intervals": []object{{"startAt": start.Add(startOffset), "endAt": start.Add(endOffset), "reservationId": permit["reservationId"]}}, "final": false}
}
func TestPostgresFinalizedPermitRejectsFreshOrdinal(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("final-open")
	permit := f.guestPermit(seg, "final-permit", 1000)
	time.Sleep(50 * time.Millisecond)
	body := f.intervalBody(permit, "first-final", 0, 0, 10*time.Millisecond)
	body["final"] = true
	path := "/api/v1/permits/" + permit["reservationId"].(string) + "/settle"
	f.call("guestA", "POST", path, body, "", 200)
	f.call("guestA", "POST", path, body, "", 200)
	f.call("guestA", "POST", path, f.intervalBody(permit, "fresh-after-final", 1, 20*time.Millisecond, 30*time.Millisecond), "", 409)
}
func TestPostgresIntervalRequestFingerprintSharedAcrossAdapters(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("fingerprint-open")
	permit := f.guestPermit(seg, "fingerprint-permit", 1000)
	time.Sleep(50 * time.Millisecond)
	first := f.intervalBody(permit, "same-request", 0, 0, 10*time.Millisecond)
	path := "/api/v1/playback-sessions/" + seg["id"].(string) + "/intervals"
	f.call("guestA", "POST", path, first, "", 200)
	f.call("guestA", "POST", "/api/v1/permits/"+permit["reservationId"].(string)+"/settle", first, "", 200)
	f.call("guestA", "POST", path, f.intervalBody(permit, "same-request", 1, 20*time.Millisecond, 30*time.Millisecond), "", 409)
}
func TestPostgresHostTransferClosesGuestSegments(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	old := f.openGuest("epoch-old")
	f.call("hostA", "POST", "/api/v1/parties/"+f.party+"/device/transfer", object{"deviceSessionId": "new-host-device", "expectedEpoch": f.host.Epoch}, "epoch-transfer", 200)
	fresh := f.openGuest("epoch-fresh")
	if fresh["id"] == old["id"] || fresh["hostEpoch"].(float64) != 2 {
		t.Fatalf("guest reused old host epoch %+v", fresh)
	}
	var ended bool
	if e := f.pool.QueryRow(context.Background(), `SELECT ended_at IS NOT NULL FROM playback_sessions WHERE id=$1`, old["id"]).Scan(&ended); e != nil || !ended {
		t.Fatal("host transfer left old guest segment open", e)
	}
}
func TestPostgresUncertaintyStopsAtKnownHostPause(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("pause-uncertain")
	permit := f.guestPermit(seg, "pause-permit", 1000)
	time.Sleep(20 * time.Millisecond)
	pause := f.hostCommand("playback.command", "known-pause", object{"hostEpoch": f.snapshot["hostEpoch"], "contentRevision": 1, "action": "PAUSE"}, 200)
	cutoff, _ := time.Parse(time.RFC3339Nano, pause["result"].(map[string]any)["snapshot"].(map[string]any)["anchoredAt"].(string))
	start, _ := time.Parse(time.RFC3339Nano, permit["notBefore"].(string))
	if _, e := f.pool.Exec(context.Background(), `UPDATE demo_clock SET offset_ms=offset_ms+3000`); e != nil {
		t.Fatal(e)
	}
	quota := f.call("guestA", "GET", "/api/v1/quota", nil, "", 200)
	want := cutoff.Sub(start).Milliseconds()
	if got := int64(quota["uncertainMs"].(float64)); got != want {
		t.Fatalf("uncertainty charged known paused time got%d want%d", got, want)
	}
}
func TestPostgresChatReplayCacheContainsAcknowledgementOnly(t *testing.T) {
	f := newCoreFixture(t)
	secret := "private-chat-retention-marker"
	f.call("guestA", "POST", "/internal/command", object{"v": 1, "type": "chat.send", "requestId": "private-chat-request", "partyId": f.party, "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "payload": object{"clientMessageId": "private-chat-client", "text": secret}}, "", 200)
	var beyond bool
	if e := f.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM room_events r JOIN parties p ON p.id=r.party_id WHERE r.party_id=$1 AND r.envelope->>'type'='chat.message' AND r.expires_at>p.expires_at)`, f.party).Scan(&beyond); e != nil || beyond {
		t.Fatal("chat event survives party expiry", e)
	}
	var data []byte
	if e := f.pool.QueryRow(context.Background(), `SELECT result_reference FROM idempotency_keys WHERE account_id=$1 AND scope=$2 AND key='private-chat-request'`, fixtureID("guestA"), "command:"+f.party+":chat.send").Scan(&data); e != nil {
		t.Fatal(e)
	}
	var stored struct {
		Ciphertext []byte `json:"ciphertext"`
	}
	json.Unmarshal(data, &stored)
	plain, e := db.DecryptNotification(stored.Ciphertext, "test-secret")
	if e != nil || bytes.Contains(plain, []byte(secret)) {
		t.Fatalf("chat body cached beyond content retention %v", e)
	}
}
func TestPostgresMediaCannotUseAnotherContentPath(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	host := f.call("hostA", "POST", "/api/v1/playback-sessions", object{"partyId": f.party, "deviceSessionId": f.host.Device, "deviceEpoch": f.host.Epoch, "connectionGeneration": f.host.Generation, "contentRevision": 1}, "media-title", 200)
	base := fmt.Sprintf("/internal/media-authorize?partyId=%s&playbackSessionId=%s&deviceSessionId=%s&deviceEpoch=%d&connectionGeneration=%d&file=index.m3u8&contentId=", f.party, host["id"], f.host.Device, f.host.Epoch, f.host.Generation)
	f.call("hostA", "GET", base+"sample-vod-1", nil, "", 200)
	f.call("hostA", "GET", base+"sample-vod-2", nil, "", 403)
}
func TestPostgresIntervalEventsCarryDistinctLedgerOrdinals(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("event-open")
	permit := f.guestPermit(seg, "event-permit", 1000)
	time.Sleep(50 * time.Millisecond)
	body := f.intervalBody(permit, "two-intervals", 7, 0, 10*time.Millisecond)
	second := f.intervalBody(permit, "unused", 8, 20*time.Millisecond, 30*time.Millisecond)
	body["intervals"] = append(body["intervals"].([]object), second["intervals"].([]object)...)
	f.call("guestA", "POST", "/api/v1/playback-sessions/"+seg["id"].(string)+"/intervals", body, "", 200)
	var count int
	if e := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM outbox_events e JOIN usage_intervals u ON u.id::text=e.payload->>'intervalId' WHERE e.kind='playback.interval' AND u.playback_session_id=$1 AND (e.payload->>'ordinal')::bigint=u.ordinal AND e.payload->>'correctionVersion'='0'`, seg["id"]).Scan(&count); e != nil || count != 2 {
		t.Fatalf("ledger event identity count%d err%v", count, e)
	}
}

func TestPostgresLiveLoadingWithoutProgramMappingCanRenewPaused(t *testing.T) {
	f := newCoreFixture(t)
	changed := f.hostCommand("playback.command", "loading-live", object{"hostEpoch": f.snapshot["hostEpoch"], "contentRevision": 1, "action": "CHANGE_CONTENT", "contentId": "sample-live-1"}, 200)
	snap := changed["result"].(map[string]any)["snapshot"].(map[string]any)
	report := object{"mediaSequence": 1, "observedSequence": snap["sequence"], "contentId": "sample-live-1", "contentRevision": 2, "readiness": "LOADING", "requestedState": "PAUSED", "positionMs": 0, "programTime": nil}
	renewed := f.hostCommand("lease.renew", "loading-live-renew", object{"expectedEpoch": f.host.Epoch, "hostReport": report}, 200)
	snapshot := renewed["result"].(map[string]any)["snapshot"].(map[string]any)
	if snapshot["state"] != "PAUSED" || snapshot["authorityVersion"].(float64) <= snap["authorityVersion"].(float64) {
		t.Fatal("loading renewal failed to publish paused authority")
	}
	report["mediaSequence"] = 2
	report["readiness"] = "READY"
	report["requestedState"] = "PLAYING"
	f.hostCommand("lease.renew", "ready-without-live-program", object{"expectedEpoch": f.host.Epoch, "hostReport": report}, 400)
}

func TestPostgresIntervalRequestCannotToggleFinalization(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("final-toggle-open")
	permit := f.guestPermit(seg, "final-toggle-permit", 1000)
	time.Sleep(30 * time.Millisecond)
	body := f.intervalBody(permit, "same-final-toggle", 0, 0, 10*time.Millisecond)
	path := "/api/v1/permits/" + permit["reservationId"].(string) + "/settle"
	f.call("guestA", "POST", path, body, "", 200)
	body["final"] = true
	f.call("guestA", "POST", path, body, "", 409)
	var status string
	if e := f.pool.QueryRow(context.Background(), `SELECT status FROM quota_reservations WHERE id=$1`, permit["reservationId"]).Scan(&status); e != nil || status != "PARTIALLY_SETTLED" {
		t.Fatalf("conflicting finalization changed permit %s %v", status, e)
	}
}
func TestPostgresEmptyFinalizationRequestBindsTarget(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	seg := f.openGuest("empty-final-open")
	first := f.guestPermit(seg, "empty-final-first", 1000)
	second := f.guestPermit(seg, "empty-final-second", 1000)
	body := object{"requestId": "same-empty-final", "ordinal": 0, "authorityVersion": f.snapshot["authorityVersion"], "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "intervals": []object{}, "final": true}
	firstPath := "/api/v1/permits/" + first["reservationId"].(string) + "/settle"
	f.call("guestA", "POST", firstPath, body, "", 200)
	f.call("guestA", "POST", firstPath, body, "", 200)
	f.call("guestA", "POST", "/api/v1/permits/"+second["reservationId"].(string)+"/settle", body, "", 409)
	f.call("guestA", "POST", "/api/v1/playback-sessions/"+seg["id"].(string)+"/intervals", body, "", 409)
	var status string
	var open bool
	if e := f.pool.QueryRow(context.Background(), `SELECT r.status,s.ended_at IS NULL FROM quota_reservations r JOIN playback_sessions s ON s.id=r.playback_session_id WHERE r.id=$1`, second["reservationId"]).Scan(&status, &open); e != nil || status != "ISSUED" || !open {
		t.Fatalf("conflicting target finalized other authority %s open%v err%v", status, open, e)
	}
}
