package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	pb "github.com/adithya/watchparty/gen/watchparty/v1"
	"github.com/adithya/watchparty/internal/config"
	"github.com/adithya/watchparty/internal/gateway"
	appRuntime "github.com/adithya/watchparty/internal/runtime"
	"github.com/adithya/watchparty/internal/telemetry"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway failed", "error", err)
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := config.Load()
	if err := cfg.Validate("gateway"); err != nil {
		return err
	}
	shutdown, err := telemetry.Setup(ctx, "gateway")
	if err != nil {
		return err
	}
	defer func() {
		bounded, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(bounded)
	}()
	connection, err := grpc.NewClient(cfg.CoreAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(2<<20), grpc.MaxCallSendMsgSize(2<<20)))
	if err != nil {
		return err
	}
	defer connection.Close()
	options, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return err
	}
	options.DialTimeout = 250 * time.Millisecond
	options.ReadTimeout = 200 * time.Millisecond
	options.WriteTimeout = 200 * time.Millisecond
	options.MaxRetries = -1
	options.ContextTimeoutEnabled = true
	cache := redis.NewClient(options)
	defer cache.Close()
	handler := gateway.New(cfg, pb.NewCoreServiceClient(connection), cache).Handler()
	server := &http.Server{Addr: cfg.HTTPAddr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	slog.Info("gateway listening", "address", cfg.HTTPAddr)
	healthAddr := os.Getenv("GATEWAY_HEALTH_ADDR")
	if healthAddr == "" {
		healthAddr = ":9094"
	}
	metrics := &http.Server{Addr: healthAddr, Handler: internalMetricsHandler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	failures := make(chan error, 2)
	go func() { failures <- appRuntime.Serve(ctx, server) }()
	go func() { failures <- appRuntime.Serve(ctx, metrics) }()
	remaining := 2
	select {
	case err = <-failures:
		remaining--
		stop()
	case <-ctx.Done():
	}
	// Both Serve calls finish bounded graceful shutdown before dependencies close.
	for i := 0; i < remaining; i++ {
		select {
		case <-failures:
		case <-time.After(12 * time.Second):
			return err
		}
	}
	return err
}

func internalMetricsHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}
