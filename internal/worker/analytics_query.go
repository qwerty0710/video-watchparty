package worker

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
)

// Exact overlap is computed in Go for this sandbox; refuse larger runs instead of returning partial totals.
const analyticsIntervalLimit = 100000

func (w *Worker) queryAnalytics(ctx context.Context, clock analyticsClock) (analyticsReport, error) {
	ctx = clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
		"max_execution_time": 5, "max_rows_to_read": 2000000, "max_memory_usage": 134217728,
	}))
	rows, err := w.analytics.Query(ctx, `
 SELECT tupleElement(latest,1),tupleElement(latest,2),tupleElement(latest,3)
 FROM (
  SELECT argMax(tuple(payload,account_key,party_key),
   tuple(JSONExtractUInt(payload,'correctionVersion'),occurred_at,event_id)) AS latest
  FROM watchparty.events FINAL
  WHERE demo_generation=? AND expires_at>? AND occurred_at<=?
   AND kind IN ('playback.interval','playback.interval.corrected')
   AND JSONExtractString(payload,'playbackSessionId')!=''
  GROUP BY JSONExtractString(payload,'playbackSessionId'),JSONExtractUInt(payload,'ordinal')
 ) LIMIT ?`, clock.Generation, clock.Now, clock.Now, analyticsIntervalLimit+1)
	if err != nil {
		return analyticsReport{}, err
	}
	intervals := make([]viewingInterval, 0)
	for rows.Next() {
		var payload, account, party string
		if err = rows.Scan(&payload, &account, &party); err != nil {
			rows.Close()
			return analyticsReport{}, err
		}
		var interval viewingInterval
		if err = json.Unmarshal([]byte(payload), &interval); err != nil {
			rows.Close()
			return analyticsReport{}, err
		}
		interval.Account, interval.Party = account, party
		intervals = append(intervals, interval)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return analyticsReport{}, err
	}
	if len(intervals) > analyticsIntervalLimit {
		return analyticsReport{}, errors.New("sandbox analytics interval limit exceeded")
	}
	report, err := aggregateViewing(intervals)
	if err != nil {
		return report, err
	}
	report.AsOf = clock.Now
	// Support purchases emitted before the producer event-name correction.
	err = w.analytics.QueryRow(ctx, `
 WITH kind IN ('premium.purchase.succeeded','purchase.completed')
  AND (JSONExtractBool(payload,'simulated') OR JSONExtractBool(payload,'sandbox')) AS simulated
 SELECT uniqExactIf(if(JSONExtractString(payload,'purchaseId')='',toString(event_id),JSONExtractString(payload,'purchaseId')),simulated),
  uniqExactIf(account_key,simulated AND account_key!=''),
  countIf(kind='party.created')
 FROM watchparty.events FINAL
 WHERE demo_generation=? AND expires_at>? AND occurred_at<=?`, clock.Generation, clock.Now, clock.Now).
		Scan(&report.Summary.SimulatedPurchases, &report.Summary.PurchasingAccounts, &report.Summary.PartyCreations)
	return report, err
}

func (w *Worker) analyticsHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Cache-Control", "no-store")
		if r.Method != "GET" {
			rw.Header().Set("Allow", "GET")
			rw.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if w.cfg.OperatorKey == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Demo-Operator-Key")), []byte(w.cfg.OperatorKey)) != 1 {
			rw.WriteHeader(http.StatusForbidden)
			return
		}
		if !w.analyticsMu.TryLock() {
			rw.WriteHeader(http.StatusTooManyRequests)
			return
		}
		defer w.analyticsMu.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		report, err := w.readAnalytics(ctx)
		if err != nil {
			rw.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(report)
	})
}
func (w *Worker) readAnalytics(ctx context.Context) (analyticsReport, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return analyticsReport{}, err
	}
	defer tx.Rollback(ctx)
	// Prevent a scenario reset from mixing generations across queries.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(736924102)`); err != nil {
		return analyticsReport{}, err
	}
	clock, err := captureAnalyticsClock(ctx, tx)
	if err != nil {
		return analyticsReport{}, err
	}
	report, err := w.queryAnalytics(ctx, clock)
	if err != nil {
		return report, err
	}
	err = tx.QueryRow(ctx, `
 SELECT count(*) FILTER(WHERE e.delivered_at IS NULL),
  count(*) FILTER(WHERE NOT EXISTS(SELECT 1 FROM consumer_receipts c WHERE c.event_id=e.event_id AND c.consumer='analytics')),
  greatest(0,coalesce(extract(epoch FROM($1::timestamptz-min(e.occurred_at) FILTER(WHERE
   NOT EXISTS(SELECT 1 FROM consumer_receipts c WHERE c.event_id=e.event_id AND c.consumer='analytics')))),0)),
  (SELECT count(*) FROM outbox_failures),
  (SELECT count(*) FROM consumer_deadletters WHERE consumer='analytics' AND expires_at>$1)
 FROM outbox_events e WHERE e.demo_generation=$2::uuid AND e.expires_at>$1`, clock.Now, clock.Generation).
		Scan(&report.Pipeline.PendingPublication, &report.Pipeline.PendingAnalytics, &report.Pipeline.OldestPendingSeconds, &report.Pipeline.FailedPublication, &report.Pipeline.DeadLetters)
	return report, err
}
