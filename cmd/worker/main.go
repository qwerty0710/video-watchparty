package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/adithya/watchparty/internal/telemetry"
	"github.com/adithya/watchparty/internal/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdown, err := telemetry.Setup(ctx, "worker")
	if err != nil {
		slog.Error("telemetry configuration failed")
		return
	}
	defer func() {
		bounded, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(bounded)
	}()
	env := func(key, fallback string) string {
		if s := os.Getenv(key); s != "" {
			return s
		}
		return fallback
	}
	cfg := worker.Config{DatabaseURL: os.Getenv("DATABASE_URL"), OperatorKey: os.Getenv("OPERATOR_KEY"), KafkaBrokers: strings.Split(env("KAFKA_BROKERS", "kafka:9092"), ","), ClickHouseAddr: env("CLICKHOUSE_ADDR", "clickhouse:9000"), SMTPAddr: env("SMTP_ADDR", "mailpit:1025"), EncryptionSecret: os.Getenv("SECRET"), HealthAddr: env("WORKER_HEALTH_ADDR", ":9092"), Topic: env("KAFKA_TOPIC", "watchparty.events.v1")}
	for attempt := 0; ctx.Err() == nil; attempt++ {
		startup, cancel := context.WithTimeout(ctx, 10*time.Second)
		w, err := worker.New(startup, cfg)
		cancel()
		if err == nil {
			err = w.Run(ctx)
			w.Close()
			if err != nil {
				slog.Error("worker stopped")
			}
			return
		}
		slog.Warn("worker dependencies not ready; retrying")
		timer := time.NewTimer(worker.RetryDelay(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
