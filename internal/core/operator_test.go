package core

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOperatorNamedScenarioResetAndFaults(t *testing.T) {
	f := newCoreFixture(t)
	first := f.call("", "POST", "/api/v1/demo/operator/scenario", object{"name": "welcome", "confirmReset": true}, "", 200)
	second := f.call("", "POST", "/api/v1/demo/operator/scenario", object{"name": "welcome", "confirmReset": true}, "", 200)
	if first["partyId"] != second["partyId"] || first["demoRunId"] == second["demoRunId"] {
		t.Fatal("reset identity/run invariant failed")
	}
	state := f.call("", "GET", "/api/v1/demo/operator/state", nil, "", 200)
	if state["scenario"] != "welcome" {
		t.Fatal("operator scenario not persisted")
	}
	f.call("", "POST", "/api/v1/demo/operator/faults", object{"name": "outbox.pause", "enabled": true}, "", 200)
	state = f.call("", "GET", "/api/v1/demo/operator/state", nil, "", 200)
	if len(state["faults"].([]any)) != 1 {
		t.Fatal("active fault not visible")
	}
	f.call("", "POST", "/api/v1/demo/operator/faults", object{"name": "unknown", "enabled": true}, "", 400)
	f.call("", "POST", "/api/v1/demo/operator/clock/advance", object{"milliseconds": -1, "reason": "backward"}, "", 400)
	f.call("", "POST", "/api/v1/demo/operator/scenario", object{"name": "expiry", "confirmReset": false}, "", 400)
	f.call("", "POST", "/api/v1/demo/operator/scenario", object{"name": "expiry", "confirmReset": true}, "", 200)
	var remaining int64
	if err := f.pool.QueryRow(context.Background(), `SELECT EXTRACT(epoch FROM(expires_at-app_now()))::bigint FROM parties WHERE status='ACTIVE_UNUSED' LIMIT 1`).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining < 8 || remaining > 10 {
		t.Fatalf("expiry fixture not near boundary: %d", remaining)
	}
}
func TestOperatorEntitlementClosesOriginalSegment(t *testing.T) {
	f := newCoreFixture(t)
	session := f.call("guestA", "POST", "/api/v1/playback-sessions", object{"partyId": f.party, "deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch, "connectionGeneration": f.guest.Generation, "contentRevision": 1}, "segment", 200)
	f.call("", "POST", "/api/v1/demo/operator/entitlement", object{"accountAlias": "guestA", "premium": true}, "", 200)
	var closed bool
	var billing string
	if err := f.pool.QueryRow(context.Background(), `SELECT ended_at IS NOT NULL,billing_class FROM playback_sessions WHERE id=$1`, session["id"]).Scan(&closed, &billing); err != nil {
		t.Fatal(err)
	}
	if !closed || billing != "SPONSORED" {
		t.Fatal("entitlement rewrote historical class or failed cutover")
	}
}
func TestOperatorQuotaFixtureRejectsActiveMutation(t *testing.T) {
	f := newCoreFixture(t)
	result := f.call("", "POST", "/api/v1/demo/operator/quota/fixture", object{"accountAlias": "guestA", "remainingMs": quotaLimit - 1000, "confirmPaused": true}, "", 200)
	if result["availableMs"] != float64(quotaLimit-1000) {
		t.Fatalf("fixture quota mismatch: %+v", result)
	}
	if _, err := f.pool.Exec(context.Background(), `UPDATE playback_states SET state='PLAYING' WHERE party_id=$1`, f.party); err != nil {
		t.Fatal(err)
	}
	f.call("", "POST", "/api/v1/demo/operator/quota/fixture", object{"accountAlias": "guestA", "remainingMs": 0, "confirmPaused": true}, "", 409)
}
func TestOperatorRefusesRemoteAndMissingKey(t *testing.T) {
	f := newCoreFixture(t)
	for _, remote := range []string{"127.0.0.1:1234", "198.51.100.1:1234"} {
		r := httptest.NewRequest("GET", "/api/v1/demo/operator/state", nil)
		r.RemoteAddr = remote
		if strings.HasPrefix(remote, "198.") {
			r.Header.Set("X-Demo-Operator-Key", "test-key")
		}
		w := httptest.NewRecorder()
		f.server.Handler().ServeHTTP(w, r)
		if w.Code != 403 && w.Code != 404 {
			t.Fatalf("operator accepted unauthorized request: %d", w.Code)
		}
	}
}

func TestOperatorQuotaAndCapacityScenarioFixtures(t *testing.T) {
	f := newCoreFixture(t)
	ctx := context.Background()
	for _, name := range []string{"capacity", "used", "near-quota", "exhausted", "rolling", "live", "concurrent", "premium-metrics", "steady-authority", "lost-buffer-pause", "title-switch-late", "unused"} {
		t.Run(name, func(t *testing.T) {
			seeded := f.call("", "POST", "/api/v1/demo/operator/scenario", object{"name": name, "confirmReset": true}, "", 200)
			party := seeded["partyId"].(string)
			if name == "capacity" {
				var roster int
				if err := f.pool.QueryRow(ctx, `SELECT count(*)+1 FROM invitations WHERE party_id=$1`, party).Scan(&roster); err != nil || roster != 100 {
					t.Fatalf("capacity=%d error=%v", roster, err)
				}
			}
			if name == "used" {
				var cooldown bool
				if err := f.pool.QueryRow(ctx, `SELECT p.used_at IS NOT NULL AND p.expires_at<app_now() AND g.blocked_until>app_now() FROM parties p JOIN creator_guards g ON g.party_id=p.id WHERE p.id=$1`, party).Scan(&cooldown); err != nil || !cooldown {
					t.Fatal("historical used fixture invalid", err)
				}
			}
			if name == "near-quota" || name == "exhausted" || name == "rolling" {
				alias := "guestA"
				want := quotaLimit - 10000
				if name == "exhausted" {
					alias = "exhausted"
					want = quotaLimit
				}
				var used int64
				if name == "rolling" {
					if err := f.pool.QueryRow(ctx, `SELECT floor(sum(charged_ms*greatest(0,EXTRACT(epoch FROM(least(end_at,app_now())-greatest(start_at,app_now()-interval '30 days')))*1000)/nullif(EXTRACT(epoch FROM(end_at-start_at))*1000,0)))::bigint FROM usage_intervals WHERE account_id=$1`, fixtureID(alias)).Scan(&used); err != nil {
						t.Fatal(err)
					}
					if used < 58000 || used > 60000 {
						t.Fatalf("rolling boundary=%d", used)
					}
				} else {
					if err := f.pool.QueryRow(ctx, `SELECT sum(charged_ms)::bigint FROM usage_intervals WHERE account_id=$1`, fixtureID(alias)).Scan(&used); err != nil || used != want {
						t.Fatalf("historical usage=%d want=%d error=%v", used, want, err)
					}
				}
			}
		})
	}
}

func TestOperatorEntitlementDoesNotCountAsPurchase(t *testing.T) {
	f := newCoreFixture(t)
	for _, premium := range []bool{true, false} {
		f.call("", "POST", "/api/v1/demo/operator/entitlement", object{"accountAlias": "guestA", "premium": premium}, "", 200)
	}
	var purchases, changes int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FILTER(WHERE kind='premium.purchase.succeeded'),count(*) FILTER(WHERE kind='entitlement.changed' AND payload ? 'premium') FROM outbox_events`).Scan(&purchases, &changes); err != nil {
		t.Fatal(err)
	}
	if purchases != 0 || changes != 2 {
		t.Fatalf("operator inflated purchases=%d entitlementchanges=%d", purchases, changes)
	}
}
func TestOperatorQuotaFixturePreservesPremiumMeasurement(t *testing.T) {
	f := newCoreFixture(t)
	ctx := context.Background()
	account := fixtureID("premiumGuest")
	var session string
	if err := f.pool.QueryRow(ctx, `INSERT INTO playback_sessions(party_id,account_id,device_session_id,device_epoch,connection_generation,host_epoch,content_id,content_revision,billing_class,entitlement_version,started_at,ended_at) VALUES($1,$2,'premium-history',1,1,1,'sample-vod-1',1,'PREMIUM',1,app_now()-interval '10 seconds',app_now()-interval '5 seconds') RETURNING id::text`, f.party, account).Scan(&session); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO usage_intervals(playback_session_id,ordinal,account_id,start_at,end_at,charged_ms,certainty,request_hash) SELECT id,1,account_id,started_at,ended_at,0,'CONFIRMED','premium-fixture' FROM playback_sessions WHERE id=$1`, session); err != nil {
		t.Fatal(err)
	}
	f.call("", "POST", "/api/v1/demo/operator/quota/fixture", object{"accountAlias": "premiumGuest", "remainingMs": quotaLimit, "confirmPaused": true}, "", 200)
	var intervals int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM usage_intervals WHERE playback_session_id=$1`, session).Scan(&intervals); err != nil || intervals != 1 {
		t.Fatal("quota fixture erased Premium viewing measurement", err)
	}
}
