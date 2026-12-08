package transport

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	pb "github.com/adithya/watchparty/gen/watchparty/v1"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedCoreServiceServer
	handler http.Handler
}

func NewServer(handler http.Handler) *Server { return &Server{handler: handler} }
func (s *Server) Execute(ctx context.Context, req *pb.ExecuteRequest) (*pb.ExecuteResponse, error) {
	target, err := url.ParseRequestURI(req.Path)
	if err != nil || target.IsAbs() || target.Host != "" || strings.HasPrefix(req.Path, "//") || !(strings.HasPrefix(target.Path, "/api/v1/") || strings.HasPrefix(target.Path, "/internal/") || strings.HasPrefix(target.Path, "/health/")) {
		return nil, status.Error(codes.InvalidArgument, "invalid internal request target")
	}
	if len(req.Body) > 1<<20 {
		return nil, status.Error(codes.ResourceExhausted, "request body too large")
	}
	if req.Method != "GET" && req.Method != "POST" {
		return nil, status.Error(codes.InvalidArgument, "unsupported method")
	}
	r := httptest.NewRequest(req.Method, req.Path, bytes.NewReader(req.Body)).WithContext(ctx)
	for name, value := range req.Headers {
		r.Header.Set(name, value)
	}
	r.Header.Set("Content-Type", "application/json")
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.HeaderCarrier(r.Header))
	r = r.WithContext(ctx)
	// Only the private gateway-to-core channel can assert the original peer.
	r.RemoteAddr = req.Headers["X-Forwarded-For"]
	if r.RemoteAddr == "" {
		r.RemoteAddr = "127.0.0.1:0"
	}
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, r)
	headers := map[string]string{}
	for _, name := range []string{"Content-Type", "Set-Cookie", "Retry-After", "X-Request-ID"} {
		if v := recorder.Header().Get(name); v != "" {
			headers[name] = v
		}
	}
	return &pb.ExecuteResponse{Status: int32(recorder.Code), Body: recorder.Body.Bytes(), Headers: headers}, nil
}
