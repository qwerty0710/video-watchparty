package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOperatorAnalyticsProxyAndUnavailable(t *testing.T) {
	f := newCoreFixture(t)
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("X-Demo-Operator-Key") != "test-key" {
			t.Error("proxy lost authentication")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"source":"ClickHouse","sandbox":true,"content":[]}`))
	}))
	defer sink.Close()
	t.Setenv("WORKER_ANALYTICS_URL", sink.URL)
	got := f.call("", "GET", "/api/v1/demo/operator/analytics", nil, "", 200)
	if got["source"] != "ClickHouse" {
		t.Fatal("missing analytics proxy")
	}
	sink.Close()
	f.call("", "GET", "/api/v1/demo/operator/analytics", nil, "", 503)
}
func TestPurchaseEmitsOneSanitizedAnalyticsEvent(t *testing.T) {
	f := newCoreFixture(t)
	for i := 0; i < 2; i++ {
		f.call("guestA", "POST", "/api/v1/demo/purchases", object{"idempotencyKey": "dashboard-purchase"}, "dashboard-purchase", 200)
	}
	var count int
	var payload []byte
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*),coalesce((jsonb_agg(payload)->0)::text,'{}') FROM outbox_events WHERE kind='premium.purchase.succeeded'`).Scan(&count, &payload); err != nil {
		t.Fatal(err)
	}
	var event object
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatal(err)
	}
	if count != 1 || event["simulated"] != true || event["purchaseId"] == nil {
		t.Fatalf("purchase event missing/doubled: count=%d %+v", count, event)
	}
}
