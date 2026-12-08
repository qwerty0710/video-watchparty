package worker

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"time"
)

func (w *Worker) faultEnabled(ctx context.Context, name string) (bool, error) {
	var enabled bool
	err := w.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM demo_faults WHERE name=$1 AND enabled)`, name).Scan(&enabled)
	return enabled, err
}
func (w *Worker) controlHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			rw.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if w.cfg.OperatorKey == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Demo-Operator-Key")), []byte(w.cfg.OperatorKey)) != 1 {
			rw.WriteHeader(http.StatusForbidden)
			return
		}
		var body struct {
			Worker string `json:"worker"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&body) != nil || (body.Worker != "outbox" && body.Worker != "expiry" && body.Worker != "retention") {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		before := w.changed.Load()
		var err error
		if body.Worker == "outbox" {
			before = w.published.Load()
			err = w.PublishBatch(ctx)
		} else {
			err = w.Maintain(ctx)
		}
		if err != nil {
			rw.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		after := w.changed.Load()
		if body.Worker == "outbox" {
			after = w.published.Load()
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]any{"worker": body.Worker, "processed": after - before, "countScope": "concurrent-inclusive", "sandbox": true})
	})
}
