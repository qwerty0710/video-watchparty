package worker

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func sampleInterval(account, party, content, billing string, start, end int64) viewingInterval {
	return viewingInterval{Account: account, Party: party, ContentID: content, BillingClass: billing,
		Certainty: "CONFIRMED", Start: time.UnixMilli(start).UTC(), End: time.UnixMilli(end).UTC(), DurationMS: end - start}
}
func TestViewingReportIncludesPremiumAndDistinctAccountOverlap(t *testing.T) {
	intervals := []viewingInterval{
		sampleInterval("host", "room", "A", "PREMIUM", 0, 60000),
		sampleInterval("guest", "room", "A", "PREMIUM", 0, 60000),
		sampleInterval("host", "other-room", "B", "SPONSORED", 10000, 20000),
	}
	intervals[2].ChargedMS = 10000
	report, err := aggregateViewing(intervals)
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.ConfirmedMS != 130000 || report.Summary.PremiumMS != 120000 || report.Summary.ChargedMS != 10000 || report.Summary.GroupMS != 60000 || report.Summary.UniqueViewers != 2 {
		t.Fatalf("universal viewing or group accounting wrong: %+v", report.Summary)
	}
	if len(report.Content) != 2 || report.Content[0].ContentID != "A" || report.Content[0].GroupMS != 60000 {
		t.Fatalf("title attribution: %+v", report.Content)
	}
}
func TestGroupOverlapMergesSameAccountAndTiedEndpoints(t *testing.T) {
	intervals := []viewingInterval{
		sampleInterval("one", "room", "A", "PREMIUM", 0, 20000),
		sampleInterval("one", "room", "A", "PREMIUM", 10000, 30000),
		sampleInterval("two", "room", "A", "PREMIUM", 20000, 40000),
		sampleInterval("three", "room", "A", "PREMIUM", 40000, 50000),
	}
	report, err := aggregateViewing(intervals)
	if err != nil || report.Summary.GroupMS != 10000 {
		t.Fatalf("overlap counted devices or touching endpoints: %+v %v", report.Summary, err)
	}
}
func TestViewingDailySplitsMidnightAndRejectsInvalidIntervals(t *testing.T) {
	start := time.Date(2026, 12, 7, 23, 59, 59, 0, time.UTC).UnixMilli()
	interval := sampleInterval("one", "room", "A", "SPONSORED", start, start+2000)
	interval.ChargedMS = 1000
	report, err := aggregateViewing([]viewingInterval{interval})
	if err != nil || len(report.Daily) != 2 || report.Daily[0].ConfirmedMS != 1000 || report.Daily[1].ChargedMS != 500 {
		t.Fatalf("daily split: %+v %v", report.Daily, err)
	}
	interval.ChargedMS = 3000
	if _, err = aggregateViewing([]viewingInterval{interval}); err == nil {
		t.Fatal("accepted charge exceeding measured duration")
	}
}
func TestAnalyticsHandlerRejectsUnauthorizedAndMethods(t *testing.T) {
	w := &Worker{cfg: Config{OperatorKey: "test-key"}}
	for _, tc := range []struct {
		method, key string
		status      int
	}{{"GET", "", 403}, {"GET", "wrong", 403}, {"POST", "test-key", 405}} {
		request := httptest.NewRequest(tc.method, "/analytics", nil)
		request.Header.Set("X-Demo-Operator-Key", tc.key)
		response := httptest.NewRecorder()
		w.analyticsHandler().ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Fatalf("status=%d want=%d", response.Code, tc.status)
		}
	}
}
func TestIntegrationAnalyticsReportCanonicalCorrectionsAndIsolation(t *testing.T) {
	if os.Getenv("RUN_WORKER_INTEGRATION") != "1" {
		t.Skip("real ClickHouse required")
	}
	w := integrationWorker(t, true)
	ctx := context.Background()
	generation := uuid.NewString()
	now := time.Now().UTC()
	ids := []string{}
	insert := func(kind, session, account, party, content, billing string, ordinal, version, duration, charge int64, gen string, expired bool) {
		id := uuid.NewString()
		ids = append(ids, id)
		expiry := now.Add(time.Hour)
		if expired {
			expiry = now.Add(-time.Second)
		}
		payload, _ := json.Marshal(map[string]any{"playbackSessionId": session, "ordinal": ordinal, "correctionVersion": version,
			"certainty": "CONFIRMED", "contentId": content, "billingClass": billing, "durationMs": duration, "chargedMs": charge,
			"startAt": now.Add(-time.Minute), "endAt": now.Add(-time.Minute).Add(time.Duration(duration) * time.Millisecond),
			"simulated": true, "purchaseId": session})
		for replay := 0; replay < 2; replay++ {
			if err := w.analytics.Exec(ctx, `INSERT INTO watchparty.events(event_id,kind,occurred_at,expires_at,account_key,party_key,payload,version,demo_generation) VALUES(?,?,?,?,?,?,?,?,?)`, id, kind, now, expiry, account, party, string(payload), uint64(1), gen); err != nil {
				t.Fatal(err)
			}
		}
	}
	defer func() {
		for _, id := range ids {
			_ = w.analytics.Exec(ctx, `ALTER TABLE watchparty.events DELETE WHERE event_id=? SETTINGS mutations_sync=1`, id)
		}
	}()
	insert("playback.interval", "host-session", "host", "room", "A", "PREMIUM", 1, 0, 60000, 0, generation, false)
	insert("playback.interval", "guest-session", "guest", "room", "A", "SPONSORED", 1, 0, 10000, 10000, generation, false)
	insert("playback.interval.corrected", "guest-session", "guest", "room", "A", "SPONSORED", 1, 1, 60000, 60000, generation, false)
	insert("playback.interval", "expired", "guest", "room", "B", "PREMIUM", 1, 0, 60000, 0, generation, true)
	insert("playback.interval", "old", "guest", "room", "B", "PREMIUM", 1, 0, 60000, 0, "old-generation", false)
	insert("premium.purchase.succeeded", "purchase", "guest", "", "", "", 0, 0, 0, 0, generation, false)
	report, err := w.queryAnalytics(ctx, analyticsClock{Now: now.Add(time.Second), Generation: generation})
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.ConfirmedMS != 120000 || report.Summary.GroupMS != 60000 || report.Summary.ChargedMS != 60000 || report.Summary.SimulatedPurchases != 1 || len(report.Content) != 1 {
		t.Fatalf("replay/correction/generation/expiry filter failed: %+v", report)
	}
	body, _ := json.Marshal(report)
	if strings.Contains(string(body), "host-session") || strings.Contains(string(body), `"account"`) {
		t.Fatal("report exposed viewer identifiers")
	}
}

func TestViewingDailyConservesSubmillisecondBoundary(t *testing.T) {
	start := time.Date(2026, 12, 7, 23, 59, 59, 500500000, time.UTC)
	interval := viewingInterval{Account: "one", Party: "room", ContentID: "A", BillingClass: "PREMIUM", Certainty: "CONFIRMED", Start: start, End: start.Add(time.Second), DurationMS: 1000}
	report, err := aggregateViewing([]viewingInterval{interval})
	if err != nil || len(report.Daily) != 2 || report.Daily[0].ConfirmedMS+report.Daily[1].ConfirmedMS != 1000 {
		t.Fatalf("lost duration crossing UTC midnight: %+v %v", report.Daily, err)
	}
}

func TestGroupOverlapDoesNotRoundBeyondConfirmedDuration(t *testing.T) {
	start := time.Unix(0, 500000).UTC()
	v := viewingInterval{Account: "one", Party: "room", ContentID: "A", BillingClass: "PREMIUM", Certainty: "CONFIRMED", Start: start, End: start.Add(999900 * time.Microsecond), DurationMS: 999}
	other := v
	other.Account = "two"
	report, err := aggregateViewing([]viewingInterval{v, other})
	if err != nil || report.Summary.GroupMS != 999 {
		t.Fatalf("overlap rounded past confirmed duration: %+v %v", report.Summary, err)
	}
}
