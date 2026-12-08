package telemetry

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewareWorksOutsideChiAndPreservesStatus(t *testing.T) {
	w := httptest.NewRecorder()
	Middleware("test")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(409) })).ServeHTTP(w, httptest.NewRequest("POST", "/private-token-do-not-log", nil))
	if w.Code != 409 || w.Header().Get("X-Request-ID") == "" {
		t.Fatal("status or correlation lost")
	}
}
