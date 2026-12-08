package transport

import (
	"context"
	pb "github.com/adithya/watchparty/gen/watchparty/v1"
	"net/http"
	"testing"
)

func TestBridgePreservesJSONIntegersErrorsAndCookie(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "session=opaque" {
			t.Error("cookie dropped")
		}
		w.Header().Set("Set-Cookie", "session=fresh; HttpOnly; SameSite=Lax")
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"error":{"code":"STALE_HOST"},"authorityVersion":123456789}`))
	})
	s := NewServer(handler)
	got, err := s.Execute(context.Background(), &pb.ExecuteRequest{Method: "POST", Path: "/api/v1/parties", Body: []byte(`{}`), Headers: map[string]string{"Cookie": "session=opaque"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != 409 || string(got.Body) != `{"error":{"code":"STALE_HOST"},"authorityVersion":123456789}` {
		t.Fatalf("contract changed: %v", got)
	}
	if got.Headers["Set-Cookie"] == "" {
		t.Fatal("session cookie dropped")
	}
}
func TestBridgeRejectsAbsoluteAndUnboundedTargets(t *testing.T) {
	s := NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Fatal("unsafe route reached handler") }))
	for _, path := range []string{"http://external.example/api/v1/me", "//external.example/x", "/not-internal"} {
		if _, err := s.Execute(context.Background(), &pb.ExecuteRequest{Method: "GET", Path: path}); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
}
