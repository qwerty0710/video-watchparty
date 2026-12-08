package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/adithya/watchparty/internal/db"
	"github.com/twmb/franz-go/pkg/kgo"
	"time"
)

func sameGeneration(e Event, current string) bool {
	return e.Generation != "" && e.Generation == current
}
func (w *Worker) currentGeneration(ctx context.Context) (string, error) {
	var generation string
	err := w.pool.QueryRow(ctx, `SELECT generation::text FROM demo_state WHERE id`).Scan(&generation)
	return generation, err
}
func (w *Worker) quarantine(ctx context.Context, sink string, record *kgo.Record, reason string) error {
	digest := sha256.Sum256(record.Value)
	_, err := w.pool.Exec(ctx, `INSERT INTO consumer_deadletters(consumer,topic,partition_id,record_offset,record_hash,reason) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, sink, record.Topic, record.Partition, record.Offset, hex.EncodeToString(digest[:]), reason)
	return err
}

type analyticsClock struct {
	Now        time.Time
	Generation string
	OffsetMS   int64
}

// Read both control rows in one snapshot; app_now is volatile and could independently reread a reset offset.
func captureAnalyticsClock(ctx context.Context, queries db.DBTX) (analyticsClock, error) {
	var captured analyticsClock
	err := queries.QueryRow(ctx, `SELECT clock_timestamp()+make_interval(secs=>c.offset_ms::double precision/1000),s.generation::text,c.offset_ms FROM demo_clock c CROSS JOIN demo_state s WHERE c.id AND s.id`).Scan(&captured.Now, &captured.Generation, &captured.OffsetMS)
	return captured, err
}

// Hold the reset fence through publication so an old captured runtime cannot overwrite a new scenario.
// Failed synchronization degrades analytics and never affects authorization.
func (w *Worker) SyncAnalyticsRuntime(ctx context.Context) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(736924102)`); err != nil {
		return err
	}
	captured, err := captureAnalyticsClock(ctx, tx)
	if err != nil {
		return err
	}
	if err = w.analytics.Exec(ctx, `INSERT INTO watchparty.runtime_state(slot,domain_offset_ms,demo_generation,version) VALUES(1,?,?,?)`, captured.OffsetMS, captured.Generation, uint64(time.Now().UnixNano())); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
