package worker

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/twmb/franz-go/pkg/kgo"
	"log/slog"
	"time"
)

// Hold the row lock until Kafka acknowledges. A crash before the SQL commit can replay the event.
func (w *Worker) PublishBatch(ctx context.Context) error {
	for i := 0; i < 100; i++ {
		tx, err := w.pool.Begin(ctx)
		if err != nil {
			return err
		}
		var e Event
		var now time.Time
		if err = tx.QueryRow(ctx, "SELECT app_now()").Scan(&now); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		err = tx.QueryRow(ctx, `SELECT event_id::text,kind,schema_version,aggregate_id,occurred_at,expires_at,payload,COALESCE(request_id,''),COALESCE(trace_id,''),demo_generation::text FROM outbox_events e WHERE delivered_at IS NULL AND expires_at>app_now() AND NOT EXISTS(SELECT 1 FROM outbox_failures f WHERE f.event_id=e.event_id) ORDER BY occurred_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&e.ID, &e.Kind, &e.Version, &e.AggregateID, &e.OccurredAt, &e.ExpiresAt, &e.Payload, &e.RequestID, &e.TraceID, &e.Generation)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Rollback(ctx)
			return nil
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err = e.Validate(now); err != nil {
			_, err = tx.Exec(ctx, `INSERT INTO outbox_failures(event_id,reason) VALUES($1,'invalid or private event envelope') ON CONFLICT DO NOTHING`, e.ID)
			if err == nil {
				err = tx.Commit(ctx)
			} else {
				_ = tx.Rollback(ctx)
			}
			if err != nil {
				return err
			}
			continue
		}
		body, err := json.Marshal(e)
		if err == nil {
			err = w.producer.ProduceSync(ctx, &kgo.Record{Topic: w.cfg.Topic, Key: []byte(e.AggregateID), Value: body}).FirstErr()
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			_, _ = w.pool.Exec(ctx, `UPDATE outbox_events SET attempts=attempts+1 WHERE event_id=$1`, e.ID)
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE outbox_events SET delivered_at=app_now(),attempts=attempts+1 WHERE event_id=$1`, e.ID)
		if err == nil {
			err = tx.Commit(ctx)
		} else {
			_ = tx.Rollback(ctx)
		}
		if err != nil {
			return err
		}
		w.published.Add(1)
		slog.InfoContext(ctx, "outbox event published", "eventId", e.ID, "kind", e.Kind, "requestId", e.RequestID, "traceId", e.TraceID)
	}
	return nil
}
