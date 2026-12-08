package worker

import (
	"context"
	"errors"
	"time"
)

// The cutoff and generation belong to one captured scenario. A reset can never apply its old cutoff to new data.
func (w *Worker) PruneAnalytics(ctx context.Context, domainNow time.Time, generation string) error {
	if generation == "" {
		return errors.New("analytics cleanup generation required")
	}
	var expired uint64
	if err := w.analytics.QueryRow(ctx, `SELECT count() FROM watchparty.events WHERE demo_generation=? AND expires_at<=?`, generation, domainNow).Scan(&expired); err != nil {
		return err
	}
	if expired == 0 {
		return nil
	}
	if err := w.analytics.Exec(ctx, `ALTER TABLE watchparty.events DELETE WHERE demo_generation=? AND expires_at<=? SETTINGS mutations_sync=1`, generation, domainNow); err != nil {
		return err
	}
	w.changed.Add(expired)
	return nil
}
