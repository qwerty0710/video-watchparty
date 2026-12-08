package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	urlpath "path"
	"path/filepath"
	"strings"
	"time"

	pb "github.com/adithya/watchparty/gen/watchparty/v1"
	"github.com/adithya/watchparty/internal/config"
	"github.com/adithya/watchparty/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

type Server struct {
	cfg    config.Config
	core   pb.CoreServiceClient
	redis  *redis.Client
	hub    *hub
	faults *faultCache
}

func New(cfg config.Config, core pb.CoreServiceClient, cache *redis.Client) *Server {
	return &Server{cfg: cfg, core: core, redis: cache, hub: newHub(), faults: newFaultCache()}
}
func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(telemetry.Middleware("gateway"))
	r.Use(s.security)
	r.Get("/health/live", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200); _, _ = w.Write([]byte("live")) })
	r.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) { s.forward(w, r, "/health/ready") })
	r.Get("/metrics", func(w http.ResponseWriter, r *http.Request) {
		if !s.localOperator(r) {
			problem(w, 403, "AUTH_REQUIRED")
			return
		}
		promhttp.Handler().ServeHTTP(w, r)
	})
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health/live", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
		r.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) { s.forward(w, r, "/health/ready") })
		r.HandleFunc("/*", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/v1/demo/operator") && !s.localOperator(r) {
				problem(w, 403, "AUTH_REQUIRED")
				return
			}
			if r.Method != "GET" && r.Header.Get("Origin") != s.cfg.Origin {
				problem(w, 403, "INVALID_ORIGIN")
				return
			}
			s.forward(w, r, r.URL.RequestURI())
		})
	})
	r.Get("/ws", s.socket)
	r.Get("/media/{contentId}/{file}", s.media)
	r.Handle("/internal/*", http.NotFoundHandler())
	r.Get("/*", s.assets)
	return r
}
func (s *Server) security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self'; worker-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/invite/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) localOperator(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	requestHost, _, e := net.SplitHostPort(r.Host)
	if e != nil {
		requestHost = r.Host
	}
	originOK := r.Header.Get("Origin") == "" || r.Header.Get("Origin") == s.cfg.Origin
	if !config.LoopbackHost(requestHost) || !originOK {
		return false
	}
	return s.cfg.Demo && (config.LoopbackHost(host) || s.cfg.TrustLoopbackPublished) && r.Header.Get("X-Demo-Operator-Key") == s.cfg.OperatorKey && s.cfg.OperatorKey != ""
}
func (s *Server) execute(ctx context.Context, r *http.Request, method, path string, body []byte) (*pb.ExecuteResponse, error) {
	headers := map[string]string{}
	for _, name := range []string{"Cookie", "Origin", "Idempotency-Key", "X-Request-ID", "X-Demo-Operator-Key"} {
		if value := r.Header.Get(name); value != "" {
			headers[name] = value
		}
	}
	headers["X-Forwarded-For"] = r.RemoteAddr
	if s.cfg.TrustLoopbackPublished && strings.HasPrefix(path, "/api/v1/demo/operator") && s.localOperator(r) {
		headers["X-Forwarded-For"] = "127.0.0.1:0"
	}
	if strings.HasPrefix(path, "/internal/faults") {
		headers["X-Demo-Operator-Key"] = s.cfg.OperatorKey
	}
	carrier := propagation.MapCarrier(headers)
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	bounded, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return s.core.Execute(bounded, &pb.ExecuteRequest{Method: method, Path: path, Body: body, Headers: headers})
}
func (s *Server) forward(w http.ResponseWriter, r *http.Request, path string) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		problem(w, 413, "INVALID_INPUT")
		return
	}
	reply, err := s.execute(r.Context(), r, r.Method, path, body)
	if err != nil {
		problem(w, 503, "AUTHORITY_UNAVAILABLE")
		return
	}
	if reply.Status == 200 && s.dropQuotaAck(r.Context(), r, path, body, reply.Body) {
		problem(w, 503, "QUOTA_UNAVAILABLE")
		return
	}
	for name, value := range reply.Headers {
		w.Header().Set(name, value)
	}
	if reply.Status < 100 || reply.Status > 599 {
		problem(w, 503, "AUTHORITY_UNAVAILABLE")
		return
	}
	w.WriteHeader(int(reply.Status))
	_, _ = w.Write(reply.Body)
}
func (s *Server) assets(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/internal/") || strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	path := urlpath.Clean(r.URL.Path)
	if strings.Contains(path, "\\") || strings.Contains(path, "..") {
		http.NotFound(w, r)
		return
	}
	if path != "/" {
		file := filepath.Join(s.cfg.WebDir, filepath.FromSlash(strings.TrimPrefix(path, "/")))
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			http.ServeFile(w, r, file)
			return
		}
	}
	file := filepath.Join(s.cfg.WebDir, "index.html")
	if _, err := os.Stat(file); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, file)
}
func problem(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "message": code, "retryable": status == 503, "requestId": uuid.NewString()}})
}
