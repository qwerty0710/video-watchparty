package worker

import (
	"context"
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestGenerationFilterRejectsObsoleteBeforeClockValidation(t *testing.T) {
	current := uuid.NewString()
	event := testEvent()
	event.Generation = current
	event.OccurredAt = time.Now().Add(24 * time.Hour)
	if !sameGeneration(event, current) {
		t.Fatal("matching generation discarded")
	}
	event.Generation = uuid.NewString()
	if sameGeneration(event, current) {
		t.Fatal("old scenario accepted")
	}
	event.Generation = ""
	if sameGeneration(event, current) {
		t.Fatal("unscoped legacy backlog accepted")
	}
}
func TestPostgresOldScenarioCannotRecreateReceipt(t *testing.T) {
	w := integrationWorker(t, false)
	ctx := context.Background()
	event := testEvent()
	event.Generation = uuid.NewString()
	event.OccurredAt = time.Now().Add(24 * time.Hour)
	if err := w.Apply(ctx, "notification", event); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM consumer_receipts WHERE event_id=$1`, event.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("obsolete event recreated receipt %d %v", count, err)
	}
}
