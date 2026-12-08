package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	pb "github.com/adithya/watchparty/gen/watchparty/v1"
	"github.com/adithya/watchparty/internal/config"
	"github.com/adithya/watchparty/internal/core"
	"github.com/adithya/watchparty/internal/db"
	appRuntime "github.com/adithya/watchparty/internal/runtime"
	"github.com/adithya/watchparty/internal/telemetry"
	"github.com/adithya/watchparty/internal/transport"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
)

func main() {
	if err := run(); err != nil {
		slog.Error("core failed", "error", err)
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := config.Load()
	if err := cfg.Validate("core"); err != nil {
		return err
	}
	shutdown, err := telemetry.Setup(ctx, "core")
	if err != nil {
		return err
	}
	defer func() {
		bounded, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(bounded)
	}()
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	poolConfig.MaxConns = 32
	poolConfig.MinConns = 2
	poolConfig.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return err
	}
	defer pool.Close()
	for {
		startup, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = db.Migrate(startup, pool)
		cancel()
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Warn("PostgreSQL not ready; retrying migration")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	handler := core.New(pool, core.Config{Secret: cfg.Secret, Origin: cfg.Origin, Demo: cfg.Demo, OperatorKey: cfg.OperatorKey}).Handler()
	listener, err := net.Listen("tcp", cfg.CoreListenAddr)
	if err != nil {
		return err
	}
	defer listener.Close()
	server := grpc.NewServer(grpc.MaxRecvMsgSize(2<<20), grpc.MaxSendMsgSize(2<<20))
	pb.RegisterCoreServiceServer(server, transport.NewServer(handler))
	health := http.NewServeMux()
	health.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	health.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		bounded, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if pool.Ping(bounded) != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	})
	health.Handle("/metrics", promhttp.Handler())
	failure := make(chan error, 2)
	go func() { failure <- server.Serve(listener) }()
	go func() {
		failure <- appRuntime.Serve(ctx, &http.Server{Addr: cfg.CoreHealthAddr, Handler: health, ReadHeaderTimeout: 5 * time.Second})
	}()
	slog.Info("core listening", "address", cfg.CoreListenAddr)
	select {
	case err = <-failure:
		stop()
	case <-ctx.Done():
	}
	drained := make(chan struct{})
	go func() { server.GracefulStop(); close(drained) }()
	select {
	case <-drained:
	case <-time.After(10 * time.Second):
		server.Stop()
	}
	return err
}
