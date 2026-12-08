package core

import (
	"net/http/httptest"
	"testing"
)

func TestOperatorAnalyticsRefusesUnauthorizedBeforeContactingSink(t *testing.T) {
	for _, tc := range []struct {
		name, remote, key, origin string
		demo                      bool
	}{
		{"disabled", "127.0.0.1:1", "test-key", "http://localhost:8080", false},
		{"missing key", "127.0.0.1:1", "", "http://localhost:8080", true},
		{"wrong key", "127.0.0.1:1", "wrong", "http://localhost:8080", true},
		{"remote", "198.51.100.1:1", "test-key", "http://localhost:8080", true},
		{"wrong origin", "127.0.0.1:1", "test-key", "https://example.com", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Server{cfg: Config{Demo: tc.demo, OperatorKey: "test-key", Origin: "http://localhost:8080"}}
			r := httptest.NewRequest("GET", "/api/v1/demo/operator/analytics", nil)
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Demo-Operator-Key", tc.key)
			r.Header.Set("Origin", tc.origin)
			_, err := s.operatorAnalytics(&request{r: r})
			if err == nil {
				t.Fatal("unauthorized analytics access")
			}
		})
	}
}
