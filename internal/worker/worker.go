package worker

import (
	"context"
	"errors"
	"fmt"
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	DatabaseURL                                                                string
	KafkaBrokers                                                               []string
	ClickHouseAddr, SMTPAddr, EncryptionSecret, HealthAddr, Topic, OperatorKey string
}
type Worker struct {
	cfg                                    Config
	pool                                   *pgxpool.Pool
	producer                               *kgo.Client
	analytics                              driver.Conn
	published, consumed, failures, changed atomic.Uint64
	analyticsMu                            sync.Mutex
	ready                                  atomic.Bool
}

func New(ctx context.Context, cfg Config) (*Worker, error) {
	if cfg.Topic == "" {
		cfg.Topic = "watchparty.events.v1"
	}
	if cfg.HealthAddr == "" {
		cfg.HealthAddr = ":9092"
	}
	if cfg.EncryptionSecret == "" {
		return nil, errors.New("SECRET is required")
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	producer, err := kgo.NewClient(kgo.SeedBrokers(cfg.KafkaBrokers...), kgo.RequiredAcks(kgo.AllISRAcks()), kgo.ProducerBatchMaxBytes(1<<20), kgo.RecordDeliveryTimeout(15*time.Second))
	if err != nil {
		pool.Close()
		return nil, err
	}
	ch, err := clickhouse.Open(&clickhouse.Options{Addr: []string{cfg.ClickHouseAddr}, Auth: clickhouse.Auth{Database: "watchparty", Username: "watchparty", Password: "local_only"}, DialTimeout: 3 * time.Second})
	if err != nil {
		pool.Close()
		producer.Close()
		return nil, err
	}
	return &Worker{cfg: cfg, pool: pool, producer: producer, analytics: ch}, nil
}
func (w *Worker) Close() { w.producer.Close(); _ = w.analytics.Close(); w.pool.Close() }

func (w *Worker) Run(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.Handle("/run", w.controlHandler())
	mux.Handle("/analytics", w.analyticsHandler())
	mux.HandleFunc("GET /health/live", func(rw http.ResponseWriter, r *http.Request) { rw.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /health/ready", func(rw http.ResponseWriter, r *http.Request) {
		if !w.ready.Load() {
			rw.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		rw.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /metrics", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(rw, "watchparty_worker_published_total %d\nwatchparty_worker_consumed_total %d\nwatchparty_worker_failures_total %d\n", w.published.Load(), w.consumed.Load(), w.failures.Load())
	})
	server := &http.Server{Addr: w.cfg.HealthAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	for name, fn := range map[string]func(context.Context) error{"publisher": w.PublishBatch, "maintenance": w.Maintain} {
		wg.Add(1)
		go func(name string, fn func(context.Context) error) { defer wg.Done(); w.loop(ctx, name, fn) }(name, fn)
	}
	for _, sink := range []string{"analytics", "notification"} {
		wg.Add(1)
		go func(s string) { defer wg.Done(); w.consume(ctx, s) }(sink)
	}
	wg.Add(1)
	go func() { defer wg.Done(); _ = server.Serve(listener) }()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(c)
	}()
	<-ctx.Done()
	wg.Wait()
	return nil
}
func (w *Worker) loop(ctx context.Context, name string, fn func(context.Context) error) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			batch, cancel := context.WithTimeout(ctx, 20*time.Second)
			var err error
			paused := false
			if name == "publisher" {
				paused, err = w.faultEnabled(batch, "outbox.pause")
			}
			if err == nil && !paused {
				err = fn(batch)
			}
			cancel()
			if err != nil && ctx.Err() == nil {
				w.failures.Add(1)
				w.ready.Store(false)
				slog.Warn("worker batch failed", "operation", name)
			}
		}
	}
}

func wait(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
