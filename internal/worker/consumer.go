package worker

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"log/slog"
	"time"
)

func (w *Worker) consume(ctx context.Context, sink string) {
	for attempt := 0; ctx.Err() == nil; attempt++ {
		if err := w.consumeSession(ctx, sink); err != nil && ctx.Err() == nil {
			w.failures.Add(1)
			slog.Warn("consumer disconnected; retrying committed offsets", "sink", sink)
		}
		if !wait(ctx, RetryDelay(attempt)) {
			return
		}
	}
}
func (w *Worker) consumeSession(ctx context.Context, sink string) error {
	client, err := kgo.NewClient(kgo.SeedBrokers(w.cfg.KafkaBrokers...), kgo.ConsumerGroup("watchparty-"+sink+"-v1"), kgo.ConsumeTopics(w.cfg.Topic), kgo.DisableAutoCommit(), kgo.BlockRebalanceOnPoll(), kgo.FetchMaxBytes(2<<20))
	if err != nil {
		return err
	}
	defer client.Close()
	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 100)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(fetches.Errors()) > 0 {
			client.AllowRebalance()
			return errors.New("Kafka fetch failed")
		}
		for _, record := range fetches.Records() {
			var e Event
			malformed := json.Unmarshal(record.Value, &e) != nil
			generation, generationErr := w.currentGeneration(ctx)
			if generationErr != nil {
				client.AllowRebalance()
				return generationErr
			}
			// A reset may rewind the domain clock. Obsolete backlog is discarded
			// before timestamp validation so it cannot block the current scenario.
			relevant := !malformed && sameGeneration(e, generation)
			if malformed {
				if err = w.quarantine(ctx, sink, record, "invalid envelope JSON"); err != nil {
					client.AllowRebalance()
					return err
				}
			} else if relevant {
				var now time.Time
				if err = w.pool.QueryRow(ctx, `SELECT app_now()`).Scan(&now); err != nil {
					client.AllowRebalance()
					return err
				}
				if e.ExpiresAt.After(now) {
					_, idErr := uuid.Parse(e.ID)
					if idErr != nil || e.Validate(now) != nil || !validNotificationIntent(e) {
						if err = w.quarantine(ctx, sink, record, "invalid event identity, schema or privacy bounds"); err != nil {
							client.AllowRebalance()
							return err
						}
					} else if err = w.Apply(ctx, sink, e); err != nil {
						client.AllowRebalance()
						return err
					}
				}
			}
			if err = client.CommitRecords(ctx, record); err != nil {
				client.AllowRebalance()
				return err
			}
			w.consumed.Add(1)
			if !relevant {
				e = Event{}
			}
			slog.InfoContext(ctx, "event consumed", "sink", sink, "eventId", e.ID, "kind", e.Kind, "requestId", e.RequestID, "traceId", e.TraceID, "obsolete", !relevant)
		}
		client.AllowRebalance()
	}
	return ctx.Err()
}
func (w *Worker) Apply(ctx context.Context, sink string, e Event) error {
	var now time.Time
	if err := w.pool.QueryRow(ctx, `SELECT app_now()`).Scan(&now); err != nil {
		return err
	}
	if !e.ExpiresAt.After(now) {
		return nil
	}
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(736924102)`); err != nil {
		return err
	}
	var generation string
	if err = tx.QueryRow(ctx, `SELECT generation::text FROM demo_state WHERE id`).Scan(&generation); err != nil {
		return err
	}
	if !sameGeneration(e, generation) {
		return tx.Commit(ctx)
	}
	tag, err := tx.Exec(ctx, `INSERT INTO consumer_receipts(consumer,event_id,processed_at) VALUES($1,$2,app_now()) ON CONFLICT DO NOTHING`, sink, e.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	deliveryID := ""
	switch sink {
	case "notification":
		if e.Kind == "notification.requested" {
			var p struct {
				DeliveryID string `json:"deliveryId"`
			}
			if err = json.Unmarshal(e.Payload, &p); err == nil {
				deliveryID = p.DeliveryID
				err = w.deliver(ctx, tx, p.DeliveryID, now)
			}
		}
	case "analytics":
		if e.Kind != "notification.requested" {
			err = w.ingest(ctx, tx, e)
		}
	default:
		return errors.New("unknown sink")
	}
	if err != nil {
		_ = tx.Rollback(ctx)
		if deliveryID != "" {
			_, _ = w.pool.Exec(ctx, `UPDATE notification_deliveries SET attempts=attempts+1,next_attempt_at=app_now()+least(interval '60 seconds',interval '1 second'*power(2,least(attempts,6))),last_error='notification delivery failed' WHERE id=$1 AND next_attempt_at<=app_now()`, deliveryID)
		}
		return err
	}
	return tx.Commit(ctx)
}

func validNotificationIntent(e Event) bool {
	if e.Kind != "notification.requested" {
		return true
	}
	var intent struct {
		DeliveryID string `json:"deliveryId"`
	}
	if json.Unmarshal(e.Payload, &intent) != nil {
		return false
	}
	_, err := uuid.Parse(intent.DeliveryID)
	return err == nil
}
