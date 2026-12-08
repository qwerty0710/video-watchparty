package main

import (
	"net/http/httptest"
	"testing"
)

func TestInternalMetricsListenerRoutes(t *testing.T) {
	for _, path := range []string{"/metrics", "/health/live"} {
		response := httptest.NewRecorder()
		internalMetricsHandler().ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 200 {
			t.Fatalf("%s returned %d", path, response.Code)
		}
	}
	response := httptest.NewRecorder()
	internalMetricsHandler().ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/me", nil))
	if response.Code != 404 {
		t.Fatal("application route leaked onto internal listener")
	}
}
